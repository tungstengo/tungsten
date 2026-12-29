package admin

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"path"
	"runtime"
	"strings"
	"sync"

	"go.laravel.com/storage"
)

// A picture gets two smaller copies when it is attached: "thumb" for lists
// and pickers, "preview" for the detail page. Go's own decoders read JPEG,
// PNG and GIF; other pictures (WebP, AVIF) are kept as they are, without
// copies. Copies keep transparency as PNG and are JPEG otherwise.
// Largest first: each copy is made from the one before it, so a big
// photo is read in full once.
var conversionSizes = []struct {
	name string
	max  int
}{{"preview", 1280}, {"thumb", 320}}

// maxDecodeBytes caps the memory decoding pictures may take, all that are
// being decoded at once together: about 50 megapixels of an ordinary photo,
// 25 of a 16-bit PNG. A larger picture is kept without copies. A small file
// can claim a huge size in its header, so the size is checked before
// decoding.
const maxDecodeBytes = 192 << 20

// maxScans caps the passes a progressive JPEG is sent in. Each one visits
// the whole picture again, and an empty one is 50 bytes of file: 10 MB of
// them would keep a processor for hours. Cameras and editors write ten or so.
const maxScans = 64

var startOfScan = []byte{0xff, 0xda}

// decoding shares maxDecodeBytes out: small pictures are decoded side by
// side, a large one waits for room and is decoded alone.
var decoding = newBudget(maxDecodeBytes)

// decodeBytes is about what decoding a picture takes, and ok is false for
// one over the cap. raw is the file: a JPEG's and a PNG's header say more
// than cfg does.
func decodeBytes(cfg image.Config, format string, raw []byte) (n int64, ok bool) {
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, false
	}
	perPixel := 4.0 // 8-bit channels
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model, color.Alpha16Model:
		perPixel = 8
	}
	switch format {
	case "jpeg":
		perPixel = jpegBytesPerPixel(raw)
		if cfg.ColorModel != color.YCbCrModel && cfg.ColorModel != color.GrayModel {
			perPixel += 4 // CMYK and RGB are converted to a picture of their own
		}
	case "png":
		// An interlaced PNG is decoded in passes beside the picture itself.
		if len(raw) > 28 && raw[28] != 0 {
			perPixel *= 2
		}
	}
	// In floating point: width times height times bytes can pass an int64.
	size := float64(cfg.Width)*float64(cfg.Height)*perPixel + rowBytes(cfg.Width, cfg.Height)
	if size > maxDecodeBytes {
		return 0, false
	}
	return int64(size), true
}

// rowBytes is about what the rows held beside a w×h picture take: the two
// that Go's PNG decoder works with, of up to 8 bytes a pixel, and those
// shrink converts at a time. Next to nothing in a photo, they are most of
// what a picture takes that is millions of pixels wide and one high.
func rowBytes(w, h int) float64 {
	rows := 0
	for _, c := range conversionSizes {
		_, small := fit(w, h, c.max)
		rows = max(rows, shrinkRows(h, small))
		if small < h {
			break // the next copy is made from this one
		}
	}
	return float64(w) * float64(2*8+4*rows)
}

// shrinkRows is how many rows of a picture shrink holds at a time.
func shrinkRows(from, to int) int { return from/to + 2 }

// jpegBytesPerPixel reads a JPEG's frame header: a byte a sample, colour
// channels often at a quarter of the size. A progressive one also keeps
// every coefficient, four bytes a sample, until its last scan.
//
// Go's decoder passes over what is out of place in front of the header, by
// rules of its own. A walk that took it for something else could be led to
// another header than the one Go reads, so this one knows only what belongs
// there and takes the worst case for anything else.
func jpegBytesPerPixel(raw []byte) float64 {
	const worst = 4 * 5 // four full channels, progressive
	for i := 2; i+4 <= len(raw); {
		if raw[i] != 0xff {
			return worst
		}
		marker := raw[i+1]
		if marker == 0xff { // padding
			i++
			continue
		}
		size := int(raw[i+2])<<8 | int(raw[i+3])
		if marker < 0xc0 || marker > 0xc2 {
			// The application's data, a comment, tables and the restart
			// interval may come first.
			known := marker >= 0xe0 && marker <= 0xef || marker == 0xfe || marker == 0xc4 || marker == 0xdb || marker == 0xdd
			if !known || size < 2 {
				return worst
			}
			i += 2 + size
			continue
		}
		frame := raw[i+4:]
		if len(frame) < 6 || len(frame) < 6+3*int(frame[5]) {
			return worst
		}
		channels := int(frame[5])
		sum, hMax, vMax := 0, 1, 1
		for c := range channels {
			h, v := int(frame[7+3*c]>>4), int(frame[7+3*c]&15)
			if h == 0 || v == 0 {
				return worst
			}
			sum, hMax, vMax = sum+h*v, max(hMax, h), max(vMax, v)
		}
		samples := float64(sum) / float64(hMax*vMax)
		// Colour channels that are not both the same usual part of the first
		// one (all of it, a half, a quarter, an eighth) are made full size.
		if channels >= 3 {
			h, v := hMax/int(frame[10]>>4), vMax/int(frame[10]&15)
			usual := h == 1 && v == 1 || h == 1 && v == 2 || h == 2 && v == 1 || h == 2 && v == 2 || h == 4 && v == 1 || h == 4 && v == 2
			if !usual || frame[7] != byte(hMax<<4|vMax) || frame[10] != frame[13] {
				samples = float64(channels)
			}
		}
		if marker == 0xc2 {
			return samples * 5
		}
		return samples
	}
	return worst
}

// budget hands out a fixed number of bytes; take waits for its share.
type budget struct {
	mu    sync.Mutex
	free  int64
	freed chan struct{} // closed, and replaced, when bytes come back
}

func newBudget(n int64) *budget { return &budget{free: n, freed: make(chan struct{})} }

// take reserves n bytes, at most the whole budget, and reports whether it
// got them before ctx was done.
func (b *budget) take(ctx context.Context, n int64) bool {
	for {
		b.mu.Lock()
		if b.free >= n {
			b.free -= n
			b.mu.Unlock()
			return true
		}
		freed := b.freed
		b.mu.Unlock()
		select {
		case <-freed:
		case <-ctx.Done():
			return false
		}
	}
}

func (b *budget) give(n int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.free += n
	close(b.freed)
	b.freed = make(chan struct{})
}

// collectAbove is the decoded size from which a picture is collected before
// its share goes to the next: without it the garbage of one large picture
// stays beside the next, and several saves at once take several times the
// budget.
const collectAbove = 32 << 20

// makeConversions writes the copies of a picture next to it and returns
// their paths and the picture's size; ok is false for a file that is not a
// picture Go can read, or one too large to make copies of.
func makeConversions(ctx context.Context, disk *storage.Disk, original string, raw []byte) (map[string]string, int64, int64, bool) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, false
	}
	size, ok := decodeBytes(cfg, format, raw)
	if !ok || format == "jpeg" && bytes.Count(raw, startOfScan) > maxScans || !decoding.take(ctx, size) {
		return nil, 0, 0, false
	}
	defer func() {
		if size > collectAbove {
			runtime.GC()
		}
		decoding.give(size)
	}()
	return convert(ctx, disk, original, raw, cfg, format)
}

// convert decodes the picture and writes its copies. It is a function of
// its own so that the decoded picture is garbage once it returns.
func convert(ctx context.Context, disk *storage.Disk, original string, raw []byte, cfg image.Config, format string) (map[string]string, int64, int64, bool) {
	var img image.Image
	var err error
	switch format {
	case "jpeg":
		img, err = jpeg.Decode(bytes.NewReader(raw))
	case "png":
		img, err = png.Decode(bytes.NewReader(raw))
	case "gif":
		img, err = gif.Decode(bytes.NewReader(raw))
	default:
		return nil, int64(cfg.Width), int64(cfg.Height), true
	}
	if err != nil {
		return nil, 0, 0, false
	}

	out := map[string]string{}
	dir, file := path.Split(original)
	base := strings.TrimSuffix(file, path.Ext(file))
	alpha := format != "jpeg" && hasAlpha(img)
	// A phone's photo is turned upright, after it is made small: turning
	// the full picture would take its memory a second time.
	turn := 1
	if format == "jpeg" {
		turn = jpegOrientation(raw)
	}
	width, height := cfg.Width, cfg.Height
	if turnsSideways(turn) {
		width, height = height, width
	}
	source := img
	for _, c := range conversionSizes {
		w, h := fit(width, height, c.max)
		if w == width && h == height && c.name == "preview" {
			continue // already small enough: the original serves, and browsers turn it
		}
		var buf bytes.Buffer
		ext := ".jpg"
		sw, sh := w, h
		if turnsSideways(turn) {
			sw, sh = h, w
		}
		shrunk := shrink(source, sw, sh)
		source = shrunk
		small := orient(shrunk, turn)
		if alpha {
			ext = ".png"
			err = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, small)
		} else {
			err = jpeg.Encode(&buf, flatten(small), &jpeg.Options{Quality: 82})
		}
		if err != nil {
			continue
		}
		p := dir + "conversions/" + base + "-" + c.name + ext
		if disk.Put(ctx, p, buf.Bytes()) == nil {
			out[c.name] = p
		}
	}
	return out, int64(width), int64(height), true
}

// fit scales w×h down to fit in max×max, keeping the proportions; a smaller
// picture keeps its size.
func fit(w, h, limit int) (int, int) {
	if w <= limit && h <= limit {
		return w, h
	}
	if w >= h {
		return limit, max(1, h*limit/w)
	}
	return max(1, w*limit/h), limit
}

// shrink scales img down to w×h by averaging every source pixel each
// target pixel covers (area averaging): sharp, without the shimmer of
// nearest-neighbour sampling, and needs no package beyond Go's own. It
// works on premultiplied RGBA, so transparent pixels do not darken the
// edges of what is drawn, straight on the pixel bytes: a 12-megapixel
// photo takes a fraction of a second.
func shrink(img image.Image, w, h int) *image.RGBA {
	b := img.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	// The rows behind one target row are converted at a time: a whole RGBA
	// copy of the picture would double what it takes.
	src := image.NewRGBA(image.Rect(0, 0, sw, shrinkRows(sh, h)))
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, max((y+1)*sh/h, y*sh/h+1)
		draw.Draw(src, image.Rect(0, 0, sw, y1-y0), img, image.Pt(b.Min.X, b.Min.Y+y0), draw.Src)
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, max((x+1)*sw/w, x*sw/w+1)
			var r, g, b, a uint64
			for sy := range y1 - y0 {
				row := src.Pix[sy*src.Stride+x0*4 : sy*src.Stride+x1*4]
				for i := 0; i < len(row); i += 4 {
					r += uint64(row[i])
					g += uint64(row[i+1])
					b += uint64(row[i+2])
					a += uint64(row[i+3])
				}
			}
			n := uint64((y1 - y0) * (x1 - x0))
			o := y*dst.Stride + x*4
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = uint8(r/n), uint8(g/n), uint8(b/n), uint8(a/n)
		}
	}
	return dst
}

func hasAlpha(img image.Image) bool {
	b := img.Bounds()
	step := max(1, b.Dx()*b.Dy()/40_000) // a sample is enough
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if i%step == 0 {
				if _, _, _, a := img.At(x, y).RGBA(); a < 0xffff {
					return true
				}
			}
			i++
		}
	}
	return false
}

// flatten lays a picture on white for JPEG, which has no transparency.
func flatten(img *image.RGBA) *image.RGBA {
	out := image.NewRGBA(img.Bounds())
	for i := 0; i < len(img.Pix); i += 4 {
		a := uint32(img.Pix[i+3])
		for c := 0; c < 3; c++ {
			// Premultiplied: the colour is already scaled by its alpha.
			out.Pix[i+c] = uint8(uint32(img.Pix[i+c]) + 255*(255-a)/255)
		}
		out.Pix[i+3] = 255
	}
	return out
}
