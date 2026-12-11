package database

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

// paints are the cars' colours, by name.
var paints = map[string]color.RGBA{
	"White":  {0xee, 0xee, 0xea, 255},
	"Black":  {0x22, 0x24, 0x28, 255},
	"Silver": {0xb8, 0xbc, 0xc2, 255},
	"Grey":   {0x6b, 0x70, 0x78, 255},
	"Blue":   {0x2f, 0x5d, 0x9e, 255},
	"Red":    {0xb3, 0x2b, 0x2b, 255},
	"Green":  {0x3c, 0x6b, 0x4a, 255},
	"Beige":  {0xcf, 0xbf, 0x9f, 255},
}

// drawn keeps each photo drawn once: a body style in a colour from a side
// is all a seed needs, and drawing is most of its time.
var drawn sync.Map

// carPhoto is a stand-in photo of a car: its body style in its colour, from
// the side (view 0) or with the backdrop darker, as if later in the day
// (view 1).
func carPhoto(body, paint string, view int) []byte {
	key := fmt.Sprintf("%s/%s/%d", body, paint, view)
	if b, ok := drawn.Load(key); ok {
		return b.([]byte)
	}
	b := drawCar(body, paints[paint], view)
	drawn.Store(key, b)
	return b
}

// drawCar draws a showroom backdrop, a floor and a car: a body whose roof
// line depends on the style, a window band and two wheels.
func drawCar(body string, paint color.RGBA, view int) []byte {
	const w, h = 960, 600
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sky := [2]color.RGBA{{0xf4, 0xf2, 0xee, 255}, {0xdc, 0xe3, 0xea, 255}}
	if view == 1 {
		sky = [2]color.RGBA{{0xe9, 0xd9, 0xc6, 255}, {0x9d, 0xa9, 0xb8, 255}}
	}
	floorY := 430.0
	// The car's outline, in units of its length (0..1) and height (0..1).
	length, left := 640.0, 160.0
	height, roof := 150.0, 0.55 // body height in px, the cabin's share of it
	cabinFrom, cabinTo := 0.28, 0.78
	switch body {
	case "SUV":
		height, roof, cabinFrom, cabinTo = 190, 0.5, 0.22, 0.86
	case "Estate":
		cabinFrom, cabinTo = 0.25, 0.92
	case "Hatchback":
		length, left, cabinTo = 560, 200, 0.9
	case "Coupe":
		height, roof, cabinFrom, cabinTo = 130, 0.5, 0.33, 0.72
	}
	bottom := floorY - 34
	top := bottom - height
	wheelR := 52.0
	if body == "SUV" {
		wheelR = 60
	}
	wheels := [2]float64{left + length*0.18, left + length*0.8}
	glass := color.RGBA{0x2a, 0x33, 0x3d, 255}
	for y := range h {
		for x := range w {
			fx, fy := float64(x), float64(y)
			c := mix(sky[0], sky[1], fy/floorY)
			if fy > floorY {
				c = mix(color.RGBA{0xc9, 0xc6, 0xbf, 255}, color.RGBA{0xa8, 0xa4, 0x9c, 255}, (fy-floorY)/(h-floorY))
				// The car's shadow on the floor.
				if d := math.Hypot((fx-(left+length/2))/(length*0.56), (fy-floorY-6)/16); d < 1 {
					c = mix(c, color.RGBA{0x40, 0x3c, 0x38, 255}, 0.5*(1-d))
				}
			}
			u := (fx - left) / length
			if u >= 0 && u <= 1 {
				// The lower body: a box whose four corners are rounded.
				lowTop := top + height*roof
				end := math.Min(u, 1-u) * length
				const r = 26.0
				inset := 0.0
				if end < r {
					inset = r - math.Sqrt(r*r-(r-end)*(r-end))
				}
				if fy >= lowTop+inset && fy <= bottom-inset*0.6 {
					shade := 0.15 * (fy - lowTop) / (bottom - lowTop)
					c = mix(paint, color.RGBA{0, 0, 0, 255}, shade)
					if fy > lowTop+4 && fy < lowTop+8 {
						c = mix(paint, color.RGBA{255, 255, 255, 255}, 0.35) // a highlight along the side
					}
				}
				// The cabin: a trapezoid between cabinFrom and cabinTo.
				if u >= cabinFrom && u <= cabinTo && fy >= top && fy < lowTop {
					k := (fy - top) / (lowTop - top) // 0 at the roof, 1 at the waist
					a := cabinFrom + (1-k)*0.06
					b := cabinTo - (1-k)*0.08
					if u >= a && u <= b {
						c = paint
						if fy > top+10 && u > a+0.02 && u < b-0.02 {
							c = mix(glass, color.RGBA{0x9f, 0xb4, 0xc8, 255}, 0.25*(1-k))
							if math.Abs(u-(a+b)/2) < 0.006 {
								c = paint // the pillar between the windows
							}
						}
					}
				}
			}
			for _, cx := range wheels {
				d := math.Hypot(fx-cx, fy-bottom)
				switch {
				case d < wheelR*0.45:
					c = color.RGBA{0xc4, 0xc8, 0xcc, 255}
				case d < wheelR:
					c = color.RGBA{0x1c, 0x1c, 0x1e, 255}
				}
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
