// Package face membungkus go-face (dlib). cgo hanya ada di package ini.
package face

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"os"

	_ "image/png"

	gofface "github.com/Kagami/go-face"
)

type Box struct{ X, Y, W, H int }

type Detection struct {
	Box        Box
	Descriptor gofface.Descriptor
}

type Recognizer struct {
	rec *gofface.Recognizer
}

func New(modelsDir string) (*Recognizer, error) {
	rec, err := gofface.NewRecognizer(modelsDir)
	if err != nil {
		return nil, err
	}
	return &Recognizer{rec: rec}, nil
}

func (r *Recognizer) Close() { r.rec.Close() }

// toJPEG memastikan input bisa dibaca go-face (hanya JPEG).
func toJPEG(data []byte) ([]byte, error) {
	if _, format, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return nil, err
	} else if format == "jpeg" {
		return data, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// DecodeBytes mengubah gambar apa pun ke JPEG dan mengembalikan dimensi.
func DecodeBytes(raw []byte) ([]byte, int, int, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, 0, 0, err
	}
	b := img.Bounds()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		return nil, 0, 0, err
	}
	return buf.Bytes(), b.Dx(), b.Dy(), nil
}

// DecodeFile membaca file dan mengembalikan bytes JPEG + dimensi.
func DecodeFile(path string) ([]byte, int, int, error) {
	//nolint:gosec // path berasal dari argumen CLI / folder dataset yang dikelola sendiri
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, 0, err
	}
	return DecodeBytes(raw)
}

// DetectAll mendeteksi semua wajah. Koordinat dalam piksel gambar yang diberikan.
func (r *Recognizer) DetectAll(imgData []byte) ([]Detection, error) {
	jpg, err := toJPEG(imgData)
	if err != nil {
		return nil, err
	}
	faces, err := r.rec.Recognize(jpg)
	if err != nil {
		return nil, err
	}
	out := make([]Detection, 0, len(faces))
	for _, f := range faces {
		out = append(out, Detection{
			Box:        Box{X: f.Rectangle.Min.X, Y: f.Rectangle.Min.Y, W: f.Rectangle.Dx(), H: f.Rectangle.Dy()},
			Descriptor: f.Descriptor,
		})
	}
	return out, nil
}

// DetectSingle menolak 0 atau >1 wajah.
func (r *Recognizer) DetectSingle(imgData []byte) (Detection, error) {
	det, err := r.DetectAll(imgData)
	if err != nil {
		return Detection{}, err
	}
	if len(det) != 1 {
		return Detection{}, ErrFaceCount
	}
	return det[0], nil
}

var ErrFaceCount = errors.New("image must contain exactly one face")
