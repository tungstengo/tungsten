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

// pt is a point of a car's side outline: u along its length from the front
// (0) to the back (1), h in pixels above the floor.
type pt struct{ u, h float64 }

// style is how a body style looks from the side.
type style struct {
	length float64 // in pixels
	wheelR float64
	body   []pt      // the outline, roof included (a roadster has none)
	glass  []pt      // the side windows
	posts  []float64 // the pillars between the windows, as u
	screen []pt      // a roadster's windscreen, standing above the body
	seat   []pt      // a roadster's headrest
}

// styles are the body styles' outlines, front on the left. A saloon has
// three boxes; a hatchback is short with a steep tail; an estate carries its
// roof to the back; an SUV stands taller on bigger wheels; a coupe has a
// long bonnet and a sloping back; a convertible has no roof at all.
var styles = map[string]style{
	"Sedan": {length: 660, wheelR: 50,
		body:  []pt{{0, 30}, {0, 62}, {0.04, 80}, {0.27, 90}, {0.42, 148}, {0.63, 150}, {0.77, 98}, {0.96, 94}, {1, 80}, {1, 34}, {0.97, 24}, {0.03, 24}},
		glass: []pt{{0.30, 96}, {0.43, 140}, {0.62, 142}, {0.74, 100}}, posts: []float64{0.53}},
	"Hatchback": {length: 560, wheelR: 48,
		body:  []pt{{0, 30}, {0, 62}, {0.05, 80}, {0.26, 92}, {0.40, 148}, {0.80, 148}, {0.95, 122}, {1, 86}, {1, 34}, {0.97, 24}, {0.03, 24}},
		glass: []pt{{0.29, 98}, {0.41, 140}, {0.79, 140}, {0.90, 104}}, posts: []float64{0.59}},
	"Estate": {length: 700, wheelR: 50,
		body:  []pt{{0, 30}, {0, 62}, {0.04, 80}, {0.24, 90}, {0.36, 148}, {0.94, 148}, {0.99, 124}, {1, 84}, {1, 34}, {0.97, 24}, {0.03, 24}},
		glass: []pt{{0.27, 96}, {0.37, 140}, {0.92, 140}, {0.96, 102}}, posts: []float64{0.56, 0.78}},
	"SUV": {length: 660, wheelR: 62,
		body:  []pt{{0, 44}, {0, 88}, {0.04, 108}, {0.22, 118}, {0.34, 192}, {0.92, 194}, {0.99, 162}, {1, 110}, {1, 48}, {0.97, 38}, {0.03, 38}},
		glass: []pt{{0.26, 126}, {0.36, 184}, {0.90, 186}, {0.955, 130}}, posts: []float64{0.56, 0.77}},
	"Coupe": {length: 650, wheelR: 50,
		body:  []pt{{0, 28}, {0, 56}, {0.05, 72}, {0.36, 84}, {0.50, 132}, {0.64, 134}, {0.90, 88}, {1, 78}, {1, 32}, {0.97, 22}, {0.03, 22}},
		glass: []pt{{0.39, 90}, {0.51, 126}, {0.63, 127}, {0.80, 92}}, posts: []float64{0.645}},
	"Convertible": {length: 580, wheelR: 48,
		body:   []pt{{0, 28}, {0, 56}, {0.05, 70}, {0.40, 82}, {0.94, 84}, {1, 76}, {1, 32}, {0.97, 22}, {0.03, 22}},
		screen: []pt{{0.385, 70}, {0.425, 70}, {0.52, 122}, {0.495, 122}},
		seat:   []pt{{0.60, 70}, {0.605, 112}, {0.625, 116}, {0.655, 116}, {0.67, 110}, {0.67, 70}}},
}

// chaikin rounds a closed outline's corners.
func chaikin(p []pt, times int) []pt {
	for range times {
		out := make([]pt, 0, 2*len(p))
		for i, a := range p {
			b := p[(i+1)%len(p)]
			out = append(out, pt{0.75*a.u + 0.25*b.u, 0.75*a.h + 0.25*b.h}, pt{0.25*a.u + 0.75*b.u, 0.25*a.h + 0.75*b.h})
		}
		p = out
	}
	return p
}

// inside says whether (x, y) is inside the polygon, given in pixels.
func inside(poly [][2]float64, x, y float64) bool {
	in := false
	for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
		a, b := poly[i], poly[j]
		if (a[1] > y) != (b[1] > y) && x < (b[0]-a[0])*(y-a[1])/(b[1]-a[1])+a[0] {
			in = !in
		}
	}
	return in
}

// drawCar draws a showroom backdrop, a floor and a car of the body style,
// from the side.
func drawCar(body string, paint color.RGBA, view int) []byte {
	const w, h = 960, 600
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sky := [2]color.RGBA{{0xf4, 0xf2, 0xee, 255}, {0xdc, 0xe3, 0xea, 255}}
	if view == 1 {
		sky = [2]color.RGBA{{0xe9, 0xd9, 0xc6, 255}, {0x9d, 0xa9, 0xb8, 255}}
	}
	const floorY = 440.0
	const scale = 1.3 // the outlines' heights to pixels
	s, ok := styles[body]
	if !ok {
		s = styles["Sedan"]
	}
	left := (w - s.length) / 2
	px := func(p []pt, round int) [][2]float64 {
		if round > 0 {
			p = chaikin(p, round)
		}
		out := make([][2]float64, len(p))
		for i, q := range p {
			out[i] = [2]float64{left + q.u*s.length, floorY - q.h*scale}
		}
		return out
	}
	outline, glass, screen, seat := px(s.body, 2), px(s.glass, 2), px(s.screen, 1), px(s.seat, 2)
	top := floorY
	for _, q := range outline {
		top = math.Min(top, q[1])
	}
	wheelY := floorY - s.wheelR
	wheels := [2]float64{left + s.length*0.17, left + s.length*0.81}
	glassC := color.RGBA{0x2a, 0x33, 0x3d, 255}
	dark := color.RGBA{0x1c, 0x1c, 0x1e, 255}
	for y := range h {
		for x := range w {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			c := mix(sky[0], sky[1], fy/floorY)
			if fy > floorY {
				c = mix(color.RGBA{0xc9, 0xc6, 0xbf, 255}, color.RGBA{0xa8, 0xa4, 0x9c, 255}, (fy-floorY)/(h-floorY))
				// The car's shadow on the floor.
				if d := math.Hypot((fx-w/2)/(s.length*0.56), (fy-floorY-6)/16); d < 1 {
					c = mix(c, color.RGBA{0x40, 0x3c, 0x38, 255}, 0.5*(1-d))
				}
			}
			u := (fx - left) / s.length
			if len(screen) > 0 && inside(screen, fx, fy) {
				c = mix(glassC, sky[0], 0.55)
			}
			if len(seat) > 0 && inside(seat, fx, fy) {
				c = mix(dark, paint, 0.15)
			}
			if inside(outline, fx, fy) {
				// Darker towards the sills, with a highlight along the waist.
				c = mix(paint, color.RGBA{0, 0, 0, 255}, 0.18*(fy-top)/(floorY-top))
				if hh := (floorY - fy) / scale; hh > 68 && hh < 72 && s.screen == nil || len(s.screen) > 0 && hh > 60 && hh < 63 {
					c = mix(paint, color.RGBA{255, 255, 255, 255}, 0.3)
				}
				if len(glass) > 0 && inside(glass, fx, fy) {
					k := (fy - top) / 60
					c = mix(glassC, color.RGBA{0x9f, 0xb4, 0xc8, 255}, 0.3*(1-k))
				}
				for _, p := range s.posts {
					if math.Abs(u-p) < 5/s.length {
						c = mix(paint, color.RGBA{0, 0, 0, 255}, 0.1)
					}
				}
				// A door's edge, the lights at either end.
				if hh := (floorY - fy) / scale; hh < 100 && hh > 30 && len(s.posts) > 0 && math.Abs(u-s.posts[0]) < 1/s.length {
					c = mix(paint, color.RGBA{0, 0, 0, 255}, 0.35)
				}
				if hh := (floorY - fy) / scale; u < 0.025 && hh > 0.75*heightAt(s.body, 0) && hh < 0.95*heightAt(s.body, 0)+14 {
					c = color.RGBA{0xf3, 0xee, 0xd8, 255}
				}
				if hh := (floorY - fy) / scale; u > 0.98 && hh > 0.62*heightAt(s.body, 1) && hh < heightAt(s.body, 1)-2 {
					c = color.RGBA{0xb0, 0x1e, 0x1e, 255}
				}
			}
			for _, cx := range wheels {
				d := math.Hypot(fx-cx, fy-wheelY)
				switch {
				case d < s.wheelR*0.42:
					c = color.RGBA{0xc4, 0xc8, 0xcc, 255}
					if d < s.wheelR*0.12 {
						c = color.RGBA{0x8a, 0x8e, 0x94, 255}
					}
				case d < s.wheelR:
					c = dark
				case d < s.wheelR+7 && fy < wheelY+s.wheelR*0.35 && inside(outline, fx, fy):
					c = color.RGBA{0x14, 0x14, 0x16, 255} // the wheel arch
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

// heightAt is the outline's highest point at the front (end 0) or the
// back (end 1).
func heightAt(p []pt, end float64) float64 {
	best := 0.0
	for _, q := range p {
		if q.u == end {
			best = math.Max(best, q.h)
		}
	}
	return best
}

func mix(a, b color.RGBA, k float64) color.RGBA {
	k = math.Max(0, math.Min(1, k))
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-k) + float64(y)*k) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 255}
}
