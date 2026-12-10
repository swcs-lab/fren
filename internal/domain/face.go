package domain

type Box struct{ X, Y, W, H int }

// Descriptor adalah embedding wajah 128 dimensi (resnet dlib).
type Descriptor [128]float32

type Detection struct {
	Box        Box
	Descriptor Descriptor
}
