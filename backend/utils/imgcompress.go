package utils

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
)

// Batas foto yang disimpan: cukup tajam untuk dibaca/dicetak, tetapi jauh lebih kecil dari foto asli HP.
const (
	ImageMaxSide     = 1600
	ImageJPEGQuality = 75
)

// CompressImageFile mengecilkan berkas JPG/PNG yang sudah tersimpan di path (ukuran sisi terpanjang
// maksimal ImageMaxSide, JPG kualitas ImageJPEGQuality, PNG kompresi terbaik). Nama & format berkas
// tidak berubah. Berkas lain (PDF, GIF, WEBP, dokumen) dibiarkan. Hasil hanya dipakai bila lebih kecil.
// Mengembalikan ukuran berkas akhir.
func CompressImageFile(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	size := st.Size()
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" {
		return size
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return size
	}
	out, ok := CompressImageBytes(raw)
	if !ok || int64(len(out)) >= size {
		return size
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		log.Printf("[Kompres] gagal menulis %s: %v", path, err)
		return size
	}
	return int64(len(out))
}

// CompressImageBytes mengecilkan isi JPG/PNG dengan format tetap sama. ok=false bila bukan JPG/PNG
// atau gagal dibaca (pemanggil sebaiknya menyimpan berkas asli).
func CompressImageBytes(raw []byte) ([]byte, bool) {
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, false
	}
	if format == "jpeg" {
		img = applyOrientation(img, jpegOrientation(raw))
	}
	img = fitInside(img, ImageMaxSide)

	var buf bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&buf, img, &jpeg.Options{Quality: ImageJPEGQuality})
	} else {
		err = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
	}
	if err != nil {
		return nil, false
	}
	return buf.Bytes(), true
}

func fitInside(img image.Image, max int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= max && h <= max {
		return img
	}
	if w >= h {
		h = h * max / w
		w = max
	} else {
		w = w * max / h
		h = max
	}
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// jpegOrientation membaca tag EXIF Orientation (1–8). Foto HP sering disimpan miring dan hanya
// "diputar" lewat tag ini; karena tag hilang saat disimpan ulang, putaran harus diterapkan ke piksel.
func jpegOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}
	i := 2
	for i+4 <= len(raw) {
		if raw[i] != 0xFF {
			return 1
		}
		marker := raw[i+1]
		segLen := int(binary.BigEndian.Uint16(raw[i+2 : i+4]))
		if marker == 0xDA || segLen < 2 || i+2+segLen > len(raw) {
			return 1
		}
		seg := raw[i+4 : i+2+segLen]
		if marker == 0xE1 && len(seg) > 14 && string(seg[:6]) == "Exif\x00\x00" {
			return tiffOrientation(seg[6:])
		}
		i += 2 + segLen
	}
	return 1
}

func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	off := int(bo.Uint32(t[4:8]))
	if off+2 > len(t) {
		return 1
	}
	n := int(bo.Uint16(t[off : off+2]))
	for k := 0; k < n; k++ {
		e := off + 2 + k*12
		if e+12 > len(t) {
			return 1
		}
		if bo.Uint16(t[e:e+2]) == 0x0112 {
			v := int(bo.Uint16(t[e+8 : e+10]))
			if v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

func applyOrientation(src image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	var dst *image.RGBA
	if o >= 5 {
		dst = image.NewRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewRGBA(image.Rect(0, 0, w, h))
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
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
			dst.Set(dx, dy, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}
