package store

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "db", "face.db"), filepath.Join(dir, "photos"), filepath.Join(dir, "models"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func enc(t *testing.T, v float32) []byte {
	t.Helper()
	b, err := EncodeEmbedding([]float32{v, v, v})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSettings(t *testing.T) {
	st := openTest(t)
	if err := st.SetSetting("match_threshold", "0.5"); err != nil {
		t.Fatal(err)
	}
	m, err := st.Settings()
	if err != nil || m["match_threshold"] != "0.5" {
		t.Fatalf("settings = %v, %v", m, err)
	}
}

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

func TestModelsLifecycle(t *testing.T) {
	st := openTest(t)
	if err := st.SeedV0(); err != nil {
		t.Fatal(err)
	}
	active, err := st.ActiveModel()
	if err != nil || active.Version != "v0" {
		t.Fatalf("active = %+v, %v", active, err)
	}
	v, err := st.NextVersion()
	if err != nil || v != "v1" {
		t.Fatalf("version = %q, %v", v, err)
	}
	id, err := st.CreateTrainingModel(v, "models/v1", 128)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetProgress(id, 40); err != nil {
		t.Fatal(err)
	}
	if err := st.FinishTraining(id, 0.9, "abc"); err != nil {
		t.Fatal(err)
	}
	if err := st.ActivateModel(id); err != nil {
		t.Fatal(err)
	}
	active, _ = st.ActiveModel()
	if active.Version != "v1" {
		t.Fatalf("active = %q", active.Version)
	}
	if _, err := st.SoftDeleteModel(id); err == nil {
		t.Fatal("model aktif tidak boleh dihapus")
	}
}

func TestAPIKeys(t *testing.T) {
	st := openTest(t)
	h := uuid.NewString()
	if _, err := st.InsertAPIKey("k", "abcdefgh", "wxyz", h); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindAPIKey(h); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindAPIKey("nope"); err == nil {
		t.Fatal("key salah harus not found")
	}
}

func TestRecentActivityLastHour(t *testing.T) {
	st := openTest(t)
	alice, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.CreatePerson("bob", "", [][]byte{enc(t, 2)})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		pid    string
		status string
	}{
		{alice, "MATCH"}, {alice, "MATCH"}, {bob, "MATCH"}, {alice, "UNKNOWN"},
	} {
		if err := st.InsertIdentifyLog(row.pid, "", "req", 0.3, row.status, "api"); err != nil {
			t.Fatal(err)
		}
	}
	act, err := st.RecentActivityLastHour(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(act) != 2 || act[0].Name != "alice" || act[0].Count != 2 || act[1].Name != "bob" || act[1].Count != 1 {
		t.Fatalf("activity = %+v", act)
	}
}

func TestRenamePerson(t *testing.T) {
	st := openTest(t)
	id, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePerson("bob", "", [][]byte{enc(t, 2)}); err != nil {
		t.Fatal(err)
	}
	if err := st.RenamePerson(id, "alice-baru"); err != nil {
		t.Fatal(err)
	}
	if p, err := st.GetPerson(id); err != nil || p.Name != "alice-baru" {
		t.Fatalf("person = %+v, %v", p, err)
	}
	if err := st.RenamePerson(id, "BOB"); err == nil {
		t.Fatal("rename ke nama person lain harus gagal (UNIQUE)")
	}
	if err := st.RenamePerson(uuid.NewString(), "siapa"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename id tak dikenal = %v", err)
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

func TestDeleteAPIKey(t *testing.T) {
	st := openTest(t)
	h := uuid.NewString()
	id, err := st.InsertAPIKey("k", "abcdefgh", "wxyz", h)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteAPIKey(id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindAPIKey(h); err == nil {
		t.Fatal("key terhapus masih bisa dipakai")
	}
	if err := st.DeleteAPIKey(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hapus ulang = %v", err)
	}
}
