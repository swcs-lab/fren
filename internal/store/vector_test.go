package store

import (
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestPersonVectorsAndNearest(t *testing.T) {
	st := openTest(t)
	id, err := st.CreatePerson("alice", "photos/a.jpg", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePerson("bob", "", [][]byte{enc(t, 9)}); err != nil {
		t.Fatal(err)
	}
	p, err := st.GetPerson(id)
	if err != nil || p.Vectors != 1 {
		t.Fatalf("person = %+v, %v", p, err)
	}
	m, err := st.Nearest(enc(t, 1.1))
	if err != nil || m.Name != "alice" {
		t.Fatalf("nearest = %+v, %v", m, err)
	}
	if _, err := st.CreatePerson("ALICE", "", nil); err == nil {
		t.Fatal("nama duplikat case-insensitive harus gagal")
	}
}

func TestDeleteVector(t *testing.T) {
	st := openTest(t)
	id, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1), enc(t, 2)})
	if err != nil {
		t.Fatal(err)
	}
	vecs, err := st.PersonVectors(id)
	if err != nil || len(vecs) != 2 {
		t.Fatalf("vectors = %d, %v", len(vecs), err)
	}
	if err := st.DeleteVector(id, vecs[0].ID); err != nil {
		t.Fatal(err)
	}
	if rest, _ := st.PersonVectors(id); len(rest) != 1 {
		t.Fatalf("sisa vektor = %d", len(rest))
	}
	// person lain tidak boleh menghapus vektor ini
	if err := st.DeleteVector(uuid.NewString(), vecs[1].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hapus lintas person = %v", err)
	}
	if err := st.DeleteVector(id, uuid.NewString()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hapus id tak dikenal = %v", err)
	}
}
