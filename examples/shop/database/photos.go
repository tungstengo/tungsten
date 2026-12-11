package database

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"

	"go.laravel.com/storage"

	"github.com/tungstengo/tungsten/admin"

	"shop/models"
)

// tints are each category's colours for its made-up product photos.
var tints = map[string][2]color.RGBA{
	"Coffee":      {{0x6b, 0x3f, 0x2a, 255}, {0xd9, 0xb8, 0x94, 255}},
	"Tea":         {{0x3f, 0x6b, 0x3a, 255}, {0xcf, 0xe0, 0xb2, 255}},
	"Brewing":     {{0x2f, 0x4a, 0x5f, 255}, {0xb7, 0xcb, 0xd8, 255}},
	"Mugs & Cups": {{0x8a, 0x4b, 0x5d, 255}, {0xec, 0xc8, 0xcf, 255}},
	"Snacks":      {{0x9a, 0x6a, 0x1c, 255}, {0xf1, 0xd9, 0x9c, 255}},
}

// drawn keeps each photo drawn: three looks per category are enough, and
// drawing is most of a seed's time.
var drawn sync.Map

// productPhoto is a stand-in photo for a product of the category, one of
// three looks.
func productPhoto(category string, n int) []byte {
	key := fmt.Sprintf("%s/%d", category, n%3)
	if b, ok := drawn.Load(key); ok {
		return b.([]byte)
	}
	b := drawPhoto(category, n%3)
	drawn.Store(key, b)
	return b
}

// drawPhoto draws a soft studio backdrop in the category's colours and a
// rounded object on it, varied by n.
func drawPhoto(category string, n int) []byte {
	const size = 600
	t := tints[category]
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size)/2+float64(n%3-1)*30, float64(size)*0.55
	rx, ry := 128+float64(n%4)*15, 158-float64(n%3)*19
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// The backdrop: light at the top, a little deeper at the floor.
			k := float64(y) / size
			c := mix(t[1], color.RGBA{255, 255, 255, 255}, 0.55-0.35*k)
			// A soft shadow under the object.
			if d := math.Hypot((float64(x)-cx)/(rx*1.1), (float64(y)-(cy+ry*0.95))/(ry*0.18)); d < 1 {
				c = mix(c, t[0], 0.35*(1-d))
			}
			// The object, lit from the top left.
			if d := math.Hypot((float64(x)-cx)/rx, (float64(y)-cy)/ry); d < 1 {
				light := 0.25 + 0.75*(1-math.Hypot((float64(x)-cx+rx*0.4)/rx, (float64(y)-cy+ry*0.4)/ry)/2)
				c = mix(t[0], color.RGBA{255, 255, 255, 255}, math.Max(0, math.Min(0.6, light-0.35)))
			}
			o := y*img.Stride + x*4
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = c.R, c.G, c.B, 255
		}
	}
	var buf bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img)
	return buf.Bytes()
}

func mix(a, b color.RGBA, k float64) color.RGBA {
	k = math.Max(0, math.Min(1, k))
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-k) + float64(y)*k) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}

// seedPhotos gives each product on sale one or two photos.
func seedPhotos(ctx context.Context, products []models.Product, categories map[int64]string) error {
	disk := storage.Use("public")
	for i, p := range products {
		if p.Status == models.ProductDraft {
			continue
		}
		for n := range 1 + i%2 {
			path := fmt.Sprintf("seed/products/%s-%d.png", p.SKU, n+1)
			if err := disk.Put(ctx, path, productPhoto(categories[p.CategoryID], i+n)); err != nil {
				return err
			}
			alt := p.Name
			if n == 1 {
				alt = p.Name + ", from the side"
			}
			if _, err := admin.AddMedia(ctx, admin.NewMedia{Resource: "products", RecordID: p.ID, Collection: "photos", Disk: "public", Path: path, Name: p.SKU + ".png", Alt: alt}); err != nil {
				return err
			}
		}
	}
	return nil
}
