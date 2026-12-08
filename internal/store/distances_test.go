package store

import (
	"math"
	"testing"
)

func TestPersonDistances(t *testing.T) {
	s, err := Open(":memory:", t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })

	pid, err := s.CreatePerson("dist-test", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	// Tiga vektor: dua identik (jarak 0) dan satu berbeda.
	emb := func(v float32) []byte {
		d := make([]float32, 128)
		d[0] = v
		e, err := EncodeEmbedding(d)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	for _, v := range []float32{1, 1, 5} {
		if err := s.AddVectors(pid, [][]byte{emb(v)}); err != nil {
			t.Fatal(err)
		}
	}

	pairs, err := s.PersonDistances(pid)
	if err != nil {
		t.Fatal(err)
	}
	// 3 vektor → 3 pasangan, tapi pasangan jarak 0 (dua vektor identik) dibuang.
	if len(pairs) != 2 {
		t.Fatalf("pasangan = %d, want 2 (pasangan jarak 0 dibuang)", len(pairs))
	}
	for _, p := range pairs {
		if p.Distance <= 0 {
			t.Fatalf("pasangan %v punya distance %v, want > 0", p, p.Distance)
		}
		if p.A == p.B {
			t.Fatalf("pasangan menunjuk vektor yang sama: %v", p)
		}
		if math.Abs(p.Distance-4) > 0.001 {
			t.Fatalf("distance = %v, want 4 (|1-5|)", p.Distance)
		}
	}

	// Person dengan satu vektor → tidak ada pasangan.
	pid2, err := s.CreatePerson("single", "", [][]byte{emb(2)})
	if err != nil {
		t.Fatal(err)
	}
	pairs, err = s.PersonDistances(pid2)
	if err != nil {
		t.Fatal(err)
	}
	if len(pairs) != 0 {
		t.Fatalf("pasangan = %d, want 0", len(pairs))
	}
}
