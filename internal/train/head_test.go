package train

import "testing"

func vec(a float32) []float32 { return []float32{a, a * 2, a * 3} }

func TestTrainAndPredict(t *testing.T) {
	samples := make([]Sample, 0, 20)
	for i := range 10 {
		samples = append(samples,
			Sample{PersonID: "a", Vector: vec(1 + float32(i)/100)},
			Sample{PersonID: "b", Vector: vec(10 + float32(i)/100)})
	}
	h, acc, err := Train(samples, 50, nil)
	if err != nil {
		t.Fatal(err)
	}
	if acc < 0.8 {
		t.Fatalf("akurasi rendah: %v", acc)
	}
	if got := h.Predict(vec(1.01)); got != "a" {
		t.Fatalf("predict a = %q", got)
	}
	if got := h.Predict(vec(10.01)); got != "b" {
		t.Fatalf("predict b = %q", got)
	}
}
