package main

import (
	"bytes"
	"encoding/binary"
	"image"

	"golang.org/x/image/riff"
	"golang.org/x/image/vp8"
	"golang.org/x/image/vp8l"
	_ "golang.org/x/image/webp"
)

// Extended WebP has independent canvas and compressed frame headers. Check
// both before allocating pixels. Animated WebP is not a static favicon.
func webpFrameMatches(data []byte, cfg image.Config) bool {
	_, r, err := riff.NewReader(bytes.NewReader(data))
	if err != nil {
		return false
	}
	for {
		id, _, chunk, err := r.Next()
		if err != nil {
			return false
		}
		switch string(id[:]) {
		case "VP8L":
			c, err := vp8l.DecodeConfig(chunk)
			return err == nil && c.Width == cfg.Width && c.Height == cfg.Height
		case "VP8 ":
			d := vp8.NewDecoder()
			d.Init(chunk, len(data))
			h, err := d.DecodeFrameHeader()
			return err == nil && h.Width == cfg.Width && h.Height == cfg.Height
		case "ANIM", "ANMF":
			return false
		}
	}
}

// An uncompressed ICO BITMAPINFOHEADER counts both XOR and AND rows.
func dibDimensions(b []byte) (int, int, bool) {
	le := binary.LittleEndian
	if len(b) < 40 || le.Uint32(b) != 40 || le.Uint16(b[12:]) != 1 || le.Uint32(b[16:]) != 0 {
		return 0, 0, false
	}
	w, h := le.Uint32(b[4:]), le.Uint32(b[8:])
	if w == 0 || h == 0 || w > 1024 || h > 2048 || h%2 != 0 {
		return 0, 0, false
	}
	return int(w), int(h / 2), true
}

func decodeDIB(b []byte, w, h int) *image.NRGBA {
	le := binary.LittleEndian
	bits := int(le.Uint16(b[14:]))
	switch bits {
	case 1, 4, 8, 24, 32:
	default:
		return nil
	}
	count := le.Uint32(b[32:])
	if count > 256 || (bits <= 8 && count > 1<<bits) {
		return nil
	}
	if bits <= 8 && count == 0 {
		count = 1 << bits
	}
	offset := 40 + int(count)*4
	stride, maskStride := (w*bits+31)/32*4, (w+31)/32*4
	mask := offset + h*stride
	if len(b) < mask || (len(b) < mask+h*maskStride && !(bits == 32 && len(b) == mask)) {
		return nil
	}
	// Legacy 32-bit icons sometimes use a zero reserved byte throughout.
	alpha := false
	if bits == 32 {
		for i := offset + 3; i < mask; i += 4 {
			if b[i] != 0 {
				alpha = true
				break
			}
		}
	}
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		row := b[offset+y*stride:]
		for x := 0; x < w; x++ {
			src := row[x*bits/8:]
			if bits <= 8 {
				index := int(src[0]) >> (8 - bits - x*bits%8) & (1<<bits - 1)
				if index >= int(count) {
					return nil
				}
				src = b[40+4*index:]
			}
			dst := im.Pix[(h-1-y)*im.Stride+x*4:]
			dst[0], dst[1], dst[2], dst[3] = src[2], src[1], src[0], 255
			if alpha {
				dst[3] = src[3]
			} else if len(b) > mask && b[mask+y*maskStride+x/8]&(0x80>>(x%8)) != 0 {
				dst[3] = 0
			}
		}
	}
	return im
}
