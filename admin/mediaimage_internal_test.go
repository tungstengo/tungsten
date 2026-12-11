package admin

import (
	"image"
	"image/color"
	"testing"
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

func TestDecodeBudgetCountsColourDepth(t *testing.T) {
	photo := image.Config{Width: 6000, Height: 4000, ColorModel: color.YCbCrModel}  // 24 MP JPEG
	deep := image.Config{Width: 6000, Height: 4000, ColorModel: color.NRGBA64Model} // 24 MP 16-bit PNG
	huge := image.Config{Width: 8000, Height: 6000, ColorModel: color.RGBAModel}    // 48 MP
	if decodeBytes(photo) > maxDecodeBytes || decodeBytes(deep) > maxDecodeBytes {
		t.Errorf("a 24 MP picture is over the budget: %d, %d", decodeBytes(photo), decodeBytes(deep))
	}
	if decodeBytes(huge) <= maxDecodeBytes {
		t.Errorf("a 48 MP picture fits the budget: %d", decodeBytes(huge))
	}
	if deep16 := (image.Config{Width: 6000, Height: 5000, ColorModel: color.RGBA64Model}); decodeBytes(deep16) <= maxDecodeBytes {
		t.Errorf("a 30 MP 16-bit picture fits the budget: %d", decodeBytes(deep16))
	}
}
