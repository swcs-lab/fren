// Package media menormalkan gambar: decode, auto-orient dari EXIF, encode JPEG.
package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"

	_ "image/png" // dukung upload PNG seperti sebelumnya
)

// Normalize men-decode gambar apa pun, memutar sesuai EXIF orientation, lalu
// meng-encode JPEG quality 100 (sama dengan perilaku face.DecodeBytes lama).
func Normalize(raw []byte) ([]byte, int, int, error) {
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, err
	}
	orientation := 1
	if format == "jpeg" {
		orientation = exifOrientation(raw)
	}
	if format == "jpeg" && orientation == 1 {
		b := img.Bounds()
		return raw, b.Dx(), b.Dy(), nil // tanpa re-encode: perilaku lama & hemat CPU
	}
	img = orient(img, orientation)
	b := img.Bounds()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), b.Dx(), b.Dy(), nil
}

// orient memutar gambar sesuai nilai EXIF 1..8.
//
// shortcut: mirror (2/4/5/7) diperlakukan sebagai rotasi setara (0/180/90/270);
// upgrade ke flip sungguhan kalau ada keluhan orientasi.
func orient(src image.Image, o int) image.Image {
	switch o {
	case 3, 4:
		return rotate(src, 180)
	case 5, 6:
		return rotate(src, 90)
	case 7, 8:
		return rotate(src, 270)
	default:
		return src
	}
}

func rotate(src image.Image, deg int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if deg == 180 {
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := range h {
			for x := range w {
				dst.Set(w-1-x, h-1-y, src.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	}
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			if deg == 90 { // searah jarum jam
				dst.Set(h-1-y, x, c)
			} else { // 270: berlawanan jarum jam
				dst.Set(y, w-1-x, c)
			}
		}
	}
	return dst
}

// exifOrientation membaca tag 0x0112 dari APP1/IFD0 JPEG; default 1.
func exifOrientation(raw []byte) int {
	tiff, ok := app1TIFF(raw)
	if !ok {
		return 1
	}
	o, ok := ifd0Orientation(tiff)
	if !ok {
		return 1
	}
	return o
}

func app1TIFF(raw []byte) ([]byte, bool) {
	if len(raw) < 4 || raw[0] != 0xff || raw[1] != 0xd8 {
		return nil, false
	}
	i := 2
	for i+4 <= len(raw) {
		if raw[i] != 0xff {
			return nil, false
		}
		marker := raw[i+1]
		if marker == 0xd8 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			i += 2
			continue
		}
		if marker == 0xda || marker == 0xd9 { // mulai scan / akhir gambar
			return nil, false
		}
		length := int(binary.BigEndian.Uint16(raw[i+2:]))
		if length < 2 || i+2+length > len(raw) {
			return nil, false
		}
		seg := raw[i+4 : i+2+length]
		if marker == 0xe1 && len(seg) >= 6 && string(seg[:4]) == "Exif" {
			return seg[6:], true
		}
		i += 2 + length
	}
	return nil, false
}

func ifd0Orientation(tiff []byte) (int, bool) {
	if len(tiff) < 8 {
		return 0, false
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0, false
	}
	if order.Uint16(tiff[2:]) != 42 {
		return 0, false
	}
	off := int(order.Uint32(tiff[4:]))
	if off < 8 || off+2 > len(tiff) {
		return 0, false
	}
	count := int(order.Uint16(tiff[off:]))
	entry := off + 2
	for range count {
		if entry+12 > len(tiff) {
			return 0, false
		}
		tag := order.Uint16(tiff[entry:])
		typ := order.Uint16(tiff[entry+2:])
		n := order.Uint32(tiff[entry+4:])
		if tag == 0x0112 && typ == 3 && n == 1 {
			v := int(order.Uint16(tiff[entry+8:]))
			if v < 1 || v > 8 {
				return 0, false
			}
			return v, true
		}
		entry += 12
	}
	return 0, false
}
