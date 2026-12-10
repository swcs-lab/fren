package media

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
)

func baseJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := range 20 {
		for x := range 40 {
			img.Set(x, y, color.White)
		}
	}
	for y := range 8 {
		for x := range 8 {
			img.Set(x, y, color.RGBA{R: 220, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func withOrientation(t *testing.T, raw []byte, o uint16) []byte {
	t.Helper()
	tiff := make([]byte, 0, 32)
	tiff = append(tiff,
		'I', 'I', 42, 0, // little endian + magic
		8, 0, 0, 0, // offset IFD0
		1, 0, // 1 entry
	)
	entry := make([]byte, 12)
	binary.LittleEndian.PutUint16(entry[0:], 0x0112)
	binary.LittleEndian.PutUint16(entry[2:], 3) // SHORT
	binary.LittleEndian.PutUint32(entry[4:], 1)
	binary.LittleEndian.PutUint16(entry[8:], o)
	tiff = append(tiff, entry...)
	tiff = append(tiff, 0, 0, 0, 0) // next IFD
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := make([]byte, 0, 4+len(payload))
	seg = append(seg, 0xff, 0xe1, 0, 0)
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2)) //nolint:gosec // payload test kecil
	seg = append(seg, payload...)
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg...)
	out = append(out, raw[2:]...)
	return out
}

func isRed(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > 0x8000 && g < 0x4000 && b < 0x4000
}

func TestNormalizeNoEXIF(t *testing.T) {
	raw := baseJPEG(t)
	out, w, h, err := Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	if w != 40 || h != 20 {
		t.Fatalf("dimensi = %dx%d", w, h)
	}
	if !bytes.Equal(out, raw) {
		t.Fatal("JPEG tanpa EXIF harus dikembalikan apa adanya")
	}
}

func TestNormalizeOrientation(t *testing.T) {
	raw := baseJPEG(t)
	cases := []struct {
		o        uint16
		w, h     int
		redX     int
		redY     int
		mirrored bool
	}{
		{o: 1, w: 40, h: 20, redX: 4, redY: 4},
		{o: 2, w: 40, h: 20, redX: 4, redY: 4, mirrored: true}, // mirror diperlakukan rotasi 0
		{o: 3, w: 40, h: 20, redX: 35, redY: 15},
		{o: 6, w: 20, h: 40, redX: 15, redY: 4},
		{o: 8, w: 20, h: 40, redX: 4, redY: 35},
	}
	for _, c := range cases {
		out, w, h, err := Normalize(withOrientation(t, raw, c.o))
		if err != nil {
			t.Fatalf("o=%d: %v", c.o, err)
		}
		if w != c.w || h != c.h {
			t.Fatalf("o=%d dimensi = %dx%d, want %dx%d", c.o, w, h, c.w, c.h)
		}
		img, err := jpeg.Decode(bytes.NewReader(out))
		if err != nil {
			t.Fatal(err)
		}
		if !isRed(img.At(c.redX, c.redY)) {
			t.Fatalf("o=%d piksel (%d,%d) bukan merah", c.o, c.redX, c.redY)
		}
	}
}
