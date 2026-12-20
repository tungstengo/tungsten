package main

import (
	"encoding/binary"
	"errors"
)

// webpSize reads a WebP image's width and height from its header, so a
// page can give an <img> its size and the browser keeps its place before
// the picture arrives.
func webpSize(b []byte) (w, h int, err error) {
	if len(b) < 30 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0, errors.New("not a WebP image")
	}
	switch string(b[12:16]) {
	case "VP8X": // extended: 24-bit canvas width and height, minus one
		w = int(b[24]) | int(b[25])<<8 | int(b[26])<<16
		h = int(b[27]) | int(b[28])<<8 | int(b[29])<<16
		return w + 1, h + 1, nil
	case "VP8 ": // lossy: 14-bit sizes after the frame tag and start code
		w = int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
		h = int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		return w, h, nil
	case "VP8L": // lossless: 14-bit sizes, minus one, after the signature byte
		bits := binary.LittleEndian.Uint32(b[21:25])
		return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1, nil
	}
	return 0, 0, errors.New("unknown WebP format")
}
