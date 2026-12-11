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
	"strings"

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

// maxDecodeBytes caps the memory one picture may take while its copies
// are made: the decoded picture and its 8-bit RGBA copy. That is 40
// megapixels of an ordinary photo, but only about 27 of a 16-bit PNG. A
// larger picture is kept without copies; a small file can claim a huge
// size in its header, so the size is checked before decoding.
const maxDecodeBytes = 320 << 20

// decoding lets two pictures be decoded at once: saves of large photos
// side by side wait their turn rather than add up in memory.
var decoding = make(chan struct{}, 2)

// decodeBytes is about what decoding a picture of cfg's size and colour
// model, and copying it to RGBA, takes.
func decodeBytes(cfg image.Config) int64 {
	perPixel := int64(4) // 8-bit channels
	switch cfg.ColorModel {
	case color.RGBA64Model, color.NRGBA64Model, color.Gray16Model, color.Alpha16Model:
		perPixel = 8
	}
	return int64(cfg.Width) * int64(cfg.Height) * (perPixel + 4)
}

// makeConversions writes the copies of a picture next to it and returns
// their paths and the picture's size; ok is false for a file that is not a
// picture Go can read, or one too large to make copies of.
func makeConversions(ctx context.Context, disk *storage.Disk, original string, raw []byte) (map[string]string, int64, int64, bool) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || decodeBytes(cfg) > maxDecodeBytes {
		return nil, 0, 0, false
	}
	select {
	case decoding <- struct{}{}:
		defer func() { <-decoding }()
	case <-ctx.Done():
		return nil, 0, 0, false
	}
	var img image.Image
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
	source := img
	for _, c := range conversionSizes {
		w, h := fit(cfg.Width, cfg.Height, c.max)
		if w == cfg.Width && h == cfg.Height && c.name == "preview" {
			continue // already small enough: the original serves
		}
		var buf bytes.Buffer
		ext := ".jpg"
		small := shrink(source, w, h)
		source = small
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
	return out, int64(cfg.Width), int64(cfg.Height), true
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
	src := toRGBA(img)
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0, y1 := y*sh/h, max((y+1)*sh/h, y*sh/h+1)
		for x := 0; x < w; x++ {
			x0, x1 := x*sw/w, max((x+1)*sw/w, x*sw/w+1)
			var r, g, b, a uint64
			for sy := y0; sy < y1; sy++ {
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

// toRGBA gives img as RGBA at the origin; image/draw converts a JPEG's
// YCbCr and other models on its fast paths.
func toRGBA(img image.Image) *image.RGBA {
	if rgba, ok := img.(*image.RGBA); ok && rgba.Rect.Min == (image.Point{}) {
		return rgba
	}
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Rect, img, b.Min, draw.Src)
	return out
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
