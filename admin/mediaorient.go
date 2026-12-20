package admin

import (
	"encoding/binary"
	"image"
)

// A phone stores a photo as its sensor saw it and says in the JPEG's EXIF
// how to turn it upright (the Orientation tag, 1 to 8). Browsers turn the
// original as they show it; the copies the panel makes have no EXIF, so it
// turns them itself.

// jpegOrientation is the EXIF orientation of a JPEG, or 1 (upright) when it
// has none or it cannot be read.
func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
		return 1
	}
	for i := 2; i+4 <= len(raw); {
		if raw[i] != 0xff {
			return 1
		}
		marker := raw[i+1]
		if marker == 0xff { // fill byte
			i++
			continue
		}
		if marker == 0xda || marker == 0xd9 { // the image data, or the end
			return 1
		}
		n := int(raw[i+2])<<8 | int(raw[i+3])
		if n < 2 || i+2+n > len(raw) {
			return 1
		}
		segment := raw[i+4 : i+2+n]
		if marker == 0xe1 && len(segment) >= 6 && string(segment[:6]) == "Exif\x00\x00" {
			return tiffOrientation(segment[6:])
		}
		i += 2 + n
	}
	return 1
}

// tiffOrientation reads the Orientation tag (0x0112) of the first IFD of
// an EXIF block, which is TIFF in either byte order.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(t[2:]) != 42 {
		return 1
	}
	at := order.Uint32(t[4:])
	if at < 8 || uint64(at)+2 > uint64(len(t)) {
		return 1
	}
	ifd := t[at:]
	count := int(order.Uint16(ifd))
	for k := range count {
		e := 2 + 12*k
		if e+12 > len(ifd) {
			return 1
		}
		if order.Uint16(ifd[e:]) != 0x0112 {
			continue
		}
		// A SHORT, whose value sits in the entry's first two value bytes.
		if order.Uint16(ifd[e+2:]) != 3 {
			return 1
		}
		if v := int(order.Uint16(ifd[e+8:])); v >= 1 && v <= 8 {
			return v
		}
		return 1
	}
	return 1
}

// turnsSideways reports whether orientation o swaps width and height.
func turnsSideways(o int) bool { return o >= 5 && o <= 8 }

// orient turns img upright as EXIF orientation o says: 2 mirrors it, 3
// turns it half round, 4 flips it, 5 to 8 turn it a quarter (mirrored for 5
// and 7).
func orient(img *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if turnsSideways(o) {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			s := img.PixOffset(b.Min.X+x, b.Min.Y+y)
			d := dst.PixOffset(dx, dy)
			copy(dst.Pix[d:d+4], img.Pix[s:s+4])
		}
	}
	return dst
}
