package utils

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"testing"
)

func noisyPhoto(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewSource(1))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(x / 8), uint8(y / 8), uint8(r.Intn(60)), 255})
		}
	}
	return img
}

// exifOrientation6 menyisipkan segmen APP1 EXIF (Orientation=6, diputar 90°) setelah SOI.
func withOrientation(j []byte, o uint16) []byte {
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08\x00\x01")
	entry := make([]byte, 12)
	binary.BigEndian.PutUint16(entry[0:], 0x0112)
	binary.BigEndian.PutUint16(entry[2:], 3)
	binary.BigEndian.PutUint32(entry[4:], 1)
	binary.BigEndian.PutUint16(entry[8:], o)
	tiff = append(append(tiff, entry...), 0, 0, 0, 0)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	out := append([]byte{}, j[:2]...)
	out = append(out, seg...)
	out = append(out, payload...)
	return append(out, j[2:]...)
}

func TestCompressImageBytes(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, noisyPhoto(4000, 3000), &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	raw := withOrientation(buf.Bytes(), 6)
	out, ok := CompressImageBytes(raw)
	if !ok {
		t.Fatal("gagal kompres")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(out))
	if err != nil || format != "jpeg" {
		t.Fatalf("hasil bukan jpeg: %v %s", err, format)
	}
	// 4000x3000 diputar 90° → 3000x4000 → muat dalam 1600 → 1200x1600
	if cfg.Width != 1200 || cfg.Height != 1600 {
		t.Fatalf("ukuran %dx%d, harap 1200x1600", cfg.Width, cfg.Height)
	}
	if len(out)*3 > len(raw) {
		t.Fatalf("kurang kecil: %d → %d byte", len(raw), len(out))
	}
	t.Logf("%d KB → %d KB", len(raw)/1024, len(out)/1024)

	if _, ok := CompressImageBytes([]byte("%PDF-1.4 bukan gambar")); ok {
		t.Fatal("PDF tidak boleh diubah")
	}
}
