package admin

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/storage"
)

func TestShrinkAveragesAndKeepsEdgesClean(t *testing.T) {
	// A 4×4 checkerboard of black and white averages to mid-grey at 2×2.
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			v := uint8(0)
			if (x+y)%2 == 0 {
				v = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{v, v, v, 255})
		}
	}
	got := color.NRGBAModel.Convert(shrink(src, 2, 2).RGBAAt(0, 0)).(color.NRGBA)
	if got.R < 126 || got.R > 128 || got.A != 255 {
		t.Errorf("checkerboard averaged to %v, want grey", got)
	}

	// A red pixel beside a transparent one stays red, half as opaque: the
	// transparent pixel's colour does not darken it.
	edge := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	edge.SetNRGBA(0, 0, color.NRGBA{255, 0, 0, 255})
	edge.SetNRGBA(1, 0, color.NRGBA{0, 0, 0, 0})
	if got := color.NRGBAModel.Convert(shrink(edge, 1, 1).RGBAAt(0, 0)).(color.NRGBA); got != (color.NRGBA{255, 0, 0, 127}) {
		t.Errorf("edge = %v, want half-opaque red", got)
	}

	for _, c := range []struct{ w, h, limit, ww, wh int }{
		{2000, 1000, 320, 320, 160}, {1000, 2000, 320, 160, 320}, {200, 100, 320, 200, 100}, {5000, 1, 320, 320, 1},
	} {
		if w, h := fit(c.w, c.h, c.limit); w != c.ww || h != c.wh {
			t.Errorf("fit(%d, %d, %d) = %d×%d, want %d×%d", c.w, c.h, c.limit, w, h, c.ww, c.wh)
		}
	}
}

// jpegHeader is the start of a JPEG: its frame header alone, for a picture
// of three channels with the colour ones at a quarter of the size.
func jpegHeader(marker byte, w, h int) []byte {
	return []byte{0xff, 0xd8, 0xff, 0xe0, 0, 4, 0, 0, 0xff, marker, 0, 17, 8, byte(h >> 8), byte(h), byte(w >> 8), byte(w), 3, 1, 0x22, 0, 2, 0x11, 0, 3, 0x11, 0}
}

func TestDecodeBudget(t *testing.T) {
	png := make([]byte, 33)
	interlaced := make([]byte, 33)
	interlaced[28] = 1
	for _, c := range []struct {
		name   string
		w, h   int
		model  color.Model
		format string
		raw    []byte
		ok     bool
	}{
		{"a 48 MP photo", 8000, 6000, color.YCbCrModel, "jpeg", jpegHeader(0xc0, 8000, 6000), true},
		{"a 24 MP progressive photo", 6000, 4000, color.YCbCrModel, "jpeg", jpegHeader(0xc2, 6000, 4000), true},
		{"a 48 MP progressive photo", 8000, 6000, color.YCbCrModel, "jpeg", jpegHeader(0xc2, 8000, 6000), false},
		{"a JPEG without a readable frame", 6000, 4000, color.YCbCrModel, "jpeg", []byte{0xff, 0xd8, 0, 0, 0, 0, 0}, false},
		{"a 48 MP PNG", 8000, 6000, color.NRGBAModel, "png", png, true},
		{"a 48 MP interlaced PNG", 8000, 6000, color.NRGBAModel, "png", interlaced, false},
		{"a 24 MP 16-bit PNG", 6000, 4000, color.NRGBA64Model, "png", png, true},
		{"a 30 MP 16-bit PNG", 6000, 5000, color.RGBA64Model, "png", png, false},
		// Times 8 or 12 bytes a pixel these pass an int64, and came out negative.
		{"a size that overflows", 1_000_000_000, 900_000_000, color.NRGBA64Model, "png", png, false},
		{"the largest size a PNG can claim", 1<<31 - 1, 1<<31 - 1, color.NRGBA64Model, "png", png, false},
		{"no size", 0, 10, color.NRGBAModel, "png", png, false},
		// A few KB of file, and four rows of it at once take as much as four
		// pictures.
		{"48 million pixels in one row", 48_000_000, 1, color.NRGBAModel, "png", png, false},
		{"4 million pixels in one row", 4_000_000, 1, color.NRGBAModel, "png", png, true},
		{"48 million pixels in one column", 1, 48_000_000, color.NRGBAModel, "png", png, true},
	} {
		n, ok := decodeBytes(image.Config{Width: c.w, Height: c.h, ColorModel: c.model}, c.format, c.raw)
		if ok != c.ok || n < 0 || n > maxDecodeBytes {
			t.Errorf("%s: %d MB, ok %v, want %v", c.name, n>>20, ok, c.ok)
		}
	}
}

// What the budget counts is what Go's decoder will take, also for a file
// made to look smaller: a header hidden in a comment behind a marker that Go
// skips, and colour channels Go makes full size.
func TestDecodeBudgetReadsTheFrameGoReads(t *testing.T) {
	const side = 5000
	frame := func(marker byte, sampling ...byte) []byte {
		out := []byte{0xff, marker, 0, byte(8 + 3*len(sampling)), 8, side >> 8, side & 0xff, side >> 8, side & 0xff, byte(len(sampling))}
		for i, s := range sampling {
			out = append(out, byte(i+1), s, 0)
		}
		return out
	}
	// One channel of nothing: the size this asks for is 0.
	hidden := []byte{0xff, 0xfe, 0, 15, 0xff, 0xc0, 0, 11, 8, 0, 1, 0, 1, 1, 1, 0x00, 0}
	for _, c := range []struct {
		name     string
		front    []byte
		frame    []byte
		perPixel float64
	}{
		{"an ordinary photo", nil, frame(0xc0, 0x22, 0x11, 0x11), 1.5},
		{"tables and a comment first", []byte{0xff, 0xdb, 0, 3, 0, 0xff, 0xfe, 0, 3, 'x', 0xff, 0xff, 0xdd, 0, 4, 0, 0}, frame(0xc2, 0x22, 0x11, 0x11), 7.5},
		{"grey, whatever sampling it names", nil, frame(0xc0, 0x22), 1},
		{"a restart marker", append([]byte{0xff, 0xd0, 0, 6}, hidden...), frame(0xc2, 0x11, 0x11, 0x11), 15},
		{"a zero after ff", append([]byte{0xff, 0x00, 0, 6}, hidden...), frame(0xc2, 0x11, 0x11, 0x11), 15},
		{"the first channel is the small one", nil, frame(0xc0, 0x11, 0x44, 0x11), 3},
		{"colours of two sizes", nil, frame(0xc0, 0x22, 0x11, 0x21), 3},
		{"four rows to one", nil, frame(0xc0, 0x14, 0x11, 0x11), 3},
	} {
		raw := slices.Concat([]byte{0xff, 0xd8}, c.front, c.frame, []byte{0xff, 0xda, 0, 12})
		cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width != side || cfg.Height != side {
			t.Errorf("%s: Go reads %d×%d, %v", c.name, cfg.Width, cfg.Height, err)
			continue
		}
		needs := int64(side * side * c.perPixel)
		if n, ok := decodeBytes(cfg, format, raw); ok && n < needs {
			t.Errorf("%s: counted as %d MB, and takes %d", c.name, n>>20, needs>>20)
		} else if c.front == nil && ok != (needs <= maxDecodeBytes) {
			t.Errorf("%s: let through %v, and takes %d MB", c.name, ok, needs>>20)
		}
	}
}

// A picture sent in more passes than any camera writes gets no copies: each
// pass visits the whole of it.
func TestAPictureOfManyPassesIsNotDecoded(t *testing.T) {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewGray(image.Rect(0, 0, 400, 400)), nil); err != nil {
		t.Fatal(err)
	}
	// In front of the end marker, where a decoder no longer minds them.
	many := slices.Concat(b.Bytes()[:b.Len()-2], bytes.Repeat(startOfScan, maxScans+1), []byte{0xff, 0xd9})
	disk, err := storage.New(config.Filesystems{Default: "local", Disks: map[string]config.Disk{"local": config.LocalDisk{Root: t.TempDir()}}}, t.TempDir(), slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, ok := makeConversions(t.Context(), disk, "a.jpg", b.Bytes()); !ok {
		t.Error("the picture itself gets no copies")
	}
	if _, _, _, ok := makeConversions(t.Context(), disk, "b.jpg", many); ok {
		t.Error("a picture of many passes was decoded")
	}
}

// Pictures decoded at once share one budget, and one that waits gives up
// with its request.
func TestDecodeBudgetIsShared(t *testing.T) {
	b := newBudget(100)
	var mu sync.Mutex
	var now, most int64
	var wg sync.WaitGroup
	for i := range 40 {
		n := int64(10 + i*2)
		wg.Go(func() {
			if !b.take(t.Context(), n) {
				t.Error("gave up without a reason")
				return
			}
			mu.Lock()
			now += n
			most = max(most, now)
			mu.Unlock()
			time.Sleep(time.Millisecond)
			mu.Lock()
			now -= n
			mu.Unlock()
			b.give(n)
		})
	}
	wg.Wait()
	if most > 100 || b.free != 100 {
		t.Errorf("at most %d of 100 were out, %d are back", most, b.free)
	}

	b.take(t.Context(), 60)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if b.take(ctx, 50) {
		t.Error("a request that ended still got its share")
	}
}

// Shrinking converts a few rows at a time; every kind of picture comes out
// as it would from a whole copy.
func TestShrinkReadsEveryColourModel(t *testing.T) {
	at := func(x, y int) color.NRGBA { return color.NRGBA{uint8(x * 3), uint8(y * 5), uint8(x + y), 255} }
	r := image.Rect(3, 2, 70, 47) // not at the origin
	ycc := image.NewYCbCr(r, image.YCbCrSubsampleRatio444)
	deep, flat := image.NewNRGBA64(r), image.NewRGBA(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := at(x, y)
			deep.Set(x, y, c)
			flat.Set(x, y, c)
			yy, cb, cr := color.RGBToYCbCr(c.R, c.G, c.B)
			ycc.Y[ycc.YOffset(x, y)], ycc.Cb[ycc.COffset(x, y)], ycc.Cr[ycc.COffset(x, y)] = yy, cb, cr
		}
	}
	want := shrink(flat, 10, 7)
	// One target pixel, averaged by hand.
	x0, x1, y0, y1 := 4*67/10, 5*67/10, 3*45/7, 4*45/7
	sum, n := 0, 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			sum, n = sum+int(at(x+3, y+2).R), n+1
		}
	}
	if got := int(want.RGBAAt(4, 3).R); got != sum/n {
		t.Errorf("averaged to %d, want %d", got, sum/n)
	}
	for name, img := range map[string]image.Image{"YCbCr": ycc, "16-bit": deep} {
		got := shrink(img, 10, 7)
		for i := range got.Pix {
			if d := int(got.Pix[i]) - int(want.Pix[i]); d < -2 || d > 2 {
				t.Fatalf("%s differs at byte %d: %d, want %d", name, i, got.Pix[i], want.Pix[i])
			}
		}
	}
}

// A see-through pixel would be black in a JPEG; on white it looks as it
// does on the page.
func TestFlattenLaysAPictureOnWhite(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 1))
	src.Set(0, 0, color.NRGBA{10, 20, 30, 255})
	src.Set(1, 0, color.NRGBA{255, 0, 0, 128})
	out := flatten(src)
	for x, want := range []color.RGBA{{10, 20, 30, 255}, {255, 127, 127, 255}, {255, 255, 255, 255}} {
		if got := out.RGBAAt(x, 0); got != want {
			t.Errorf("pixel %d = %v, want %v", x, got, want)
		}
	}
}

// Each EXIF orientation turns a 3×2 picture so its first pixel lands where
// the standard puts it, and the tag is read in either byte order.
func TestOrient(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.SetRGBA(0, 0, color.RGBA{255, 0, 0, 255})
	for o, want := range map[int]struct{ w, h, x, y int }{
		1: {3, 2, 0, 0}, 2: {3, 2, 2, 0}, 3: {3, 2, 2, 1}, 4: {3, 2, 0, 1},
		5: {2, 3, 0, 0}, 6: {2, 3, 1, 0}, 7: {2, 3, 1, 2}, 8: {2, 3, 0, 2},
	} {
		got := orient(src, o)
		if b := got.Bounds(); b.Dx() != want.w || b.Dy() != want.h {
			t.Errorf("orientation %d: %d×%d, want %d×%d", o, b.Dx(), b.Dy(), want.w, want.h)
			continue
		}
		if got.RGBAAt(want.x, want.y).R != 255 {
			t.Errorf("orientation %d: the first pixel is not at %d,%d", o, want.x, want.y)
		}
	}
	for _, c := range []struct {
		tiff []byte
		want int
	}{
		{[]byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, 6, 0, 0}, 6},
		{[]byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 0x01, 3, 0, 1, 0, 0, 0, 8, 0, 0, 0}, 8},
		{[]byte{'I', 'I', 42, 0, 200, 0, 0, 0}, 1},                 // the IFD is past the end
		{[]byte{'M', 'M', 0, 42, 0, 0, 0, 8, 0, 9, 0x01, 0x12}, 1}, // cut short
	} {
		seg := append([]byte("Exif\x00\x00"), c.tiff...)
		n := len(seg) + 2
		jpg := append([]byte{0xff, 0xd8, 0xff, 0xe1, byte(n >> 8), byte(n)}, seg...)
		jpg = append(jpg, 0xff, 0xd9)
		if got := jpegOrientation(jpg); got != c.want {
			t.Errorf("orientation of % x = %d, want %d", c.tiff, got, c.want)
		}
	}
	if got := jpegOrientation([]byte{0xff, 0xd8, 0xff, 0xe1, 0xff, 0xff}); got != 1 {
		t.Errorf("a segment longer than the file: %d", got)
	}
}
