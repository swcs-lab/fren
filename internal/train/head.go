// Package train melatih head classifier (softmax) dari vektor yang sudah ada.
// Vektor hanya dibaca; tidak ada penulisan ke tabel vectors.
package train

import (
	"encoding/json"
	"errors"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
)

type Sample struct {
	PersonID string
	Vector   []float32
}

type Head struct {
	Dim    int         `json:"dim"`
	Labels []string    `json:"labels"`
	Weight [][]float64 `json:"weight"`
	Bias   []float64   `json:"bias"`
}

func Train(samples []Sample, epochs int, progress func(int)) (*Head, float64, error) {
	if len(samples) < 2 {
		return nil, 0, errors.New("butuh minimal 2 vektor")
	}
	dim := len(samples[0].Vector)
	labelSet := map[string]bool{}
	for _, s := range samples {
		if len(s.Vector) != dim {
			return nil, 0, errors.New("dimensi vektor tidak konsisten")
		}
		labelSet[s.PersonID] = true
	}
	labels := make([]string, 0, len(labelSet))
	for l := range labelSet {
		labels = append(labels, l)
	}
	sort.Strings(labels)
	if len(labels) < 2 {
		return nil, 0, errors.New("butuh minimal 2 person")
	}
	idx := map[string]int{}
	for i, l := range labels {
		idx[l] = i
	}

	// split validasi: 20%
	//nolint:gosec // split deterministik, bukan untuk kriptografi
	rnd := rand.New(rand.NewSource(42))
	perm := rnd.Perm(len(samples))
	valN := len(samples) / 5
	if valN < 1 {
		valN = 1
	}
	val := perm[:valN]
	trainIdx := perm[valN:]

	h := &Head{Dim: dim, Labels: labels,
		Weight: make([][]float64, len(labels)), Bias: make([]float64, len(labels))}
	for i := range h.Weight {
		h.Weight[i] = make([]float64, dim)
	}

	lr := 0.3
	for e := range epochs {
		for _, si := range trainIdx {
			s := samples[si]
			probs := h.probs(s.Vector)
			y := idx[s.PersonID]
			for c := range labels {
				d := probs[c]
				if c == y {
					d -= 1
				}
				for j, v := range s.Vector {
					h.Weight[c][j] -= lr * d * float64(v)
				}
				h.Bias[c] -= lr * d
			}
		}
		if progress != nil {
			progress((e + 1) * 100 / epochs)
		}
	}

	correct := 0
	for _, vi := range val {
		p := h.Predict(samples[vi].Vector)
		if p == samples[vi].PersonID {
			correct++
		}
	}
	acc := float64(correct) / float64(len(val))
	return h, acc, nil
}

func (h *Head) probs(v []float32) []float64 {
	out := make([]float64, len(h.Labels))
	max := math.Inf(-1)
	for c := range h.Labels {
		z := h.Bias[c]
		for j, x := range v {
			z += h.Weight[c][j] * float64(x)
		}
		out[c] = z
		if z > max {
			max = z
		}
	}
	var sum float64
	for c := range out {
		out[c] = math.Exp(out[c] - max)
		sum += out[c]
	}
	for c := range out {
		out[c] /= sum
	}
	return out
}

func (h *Head) Predict(v []float32) string {
	p := h.probs(v)
	best := 0
	for i := range p {
		if p[i] > p[best] {
			best = i
		}
	}
	return h.Labels[best]
}

func (h *Head) Confidence(v []float32) (string, float64) {
	p := h.probs(v)
	best := 0
	for i := range p {
		if p[i] > p[best] {
			best = i
		}
	}
	return h.Labels[best], p[best]
}

func (h *Head) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	b, err := json.MarshalIndent(h, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func Load(path string) (*Head, error) {
	b, err := os.ReadFile(path) //nolint:gosec // path internal storage
	if err != nil {
		return nil, err
	}
	var h Head
	if err := json.Unmarshal(b, &h); err != nil {
		return nil, err
	}
	return &h, nil
}
