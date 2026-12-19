package main

import (
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"testing"
)

func TestIconDIB(t *testing.T) {
	// One padded 24-bit row, red then blue, with the second pixel masked.
	raw := make([]byte, 22+40+8+4)
	raw[2], raw[4], raw[18] = 1, 1, 22
	d := raw[22:]
	d[0], d[4], d[8], d[12], d[14] = 40, 2, 2, 1, 24
	d[42], d[43], d[48] = 255, 255, 0x40
	check := func(r, a uint8) {
		t.Helper()
		binary.LittleEndian.PutUint32(raw[14:], uint32(len(raw)-22))
		im, err := iconRaster(raw)
		if err != nil || im.Bounds().Size() != image.Pt(2, 1) {
			t.Fatal("bad DIB", err)
		}
		first := color.NRGBAModel.Convert(im.At(0, 0)).(color.NRGBA)
		second := color.NRGBAModel.Convert(im.At(1, 0)).(color.NRGBA)
		if first.R != r || first.A != 255 || second.A != a {
			t.Fatal(first, second)
		}
	}
	check(255, 0)
	d[14], d[43], d[47] = 32, 255, 73
	check(255, 73)
	d[43], d[47] = 0, 0
	check(255, 0)
	d[4+1] = 8
	if _, err := iconRaster(raw); err == nil {
		t.Fatal("invalid DIB dimensions accepted")
	}
}

func TestIconWebP(t *testing.T) {
	raw, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAsAAEAdQjF40oxqBiOh/AAA=")
	if err != nil {
		t.Fatal(err)
	}
	im, err := iconRaster(raw)
	if err != nil || im.Bounds().Size() != image.Pt(3, 4) {
		t.Fatal("bad WebP", err)
	}
	// Prepend a VP8X header claiming a smaller canvas than the VP8L frame.
	header := make([]byte, 18)
	copy(header, "VP8X")
	header[4] = 10
	extended := append(append(raw[:12:12], header...), raw[12:]...)
	binary.LittleEndian.PutUint32(extended[4:], uint32(len(extended)-8))
	if _, err := iconRaster(extended); err == nil {
		t.Fatal("inconsistent WebP dimensions accepted")
	}
}
