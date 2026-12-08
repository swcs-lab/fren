package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"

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

func TestReviewLifecycle(t *testing.T) {
	st := openTest(t)
	alice, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	emb := enc(t, 2)
	id, err := st.CreateReview(alice, 0.31, "photos/tmp/a.jpg", `{"x":1,"y":2,"w":3,"h":4}`, emb)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := st.CountReviews(); err != nil || n != 1 {
		t.Fatalf("count = %d, %v", n, err)
	}
	if r, err := st.RandomPendingReview(); err != nil || r.ID != id || r.Person != "alice" {
		t.Fatalf("random review = %+v, %v", r, err)
	}

	// approve menambah tepat satu vektor, baris review hilang, path dikembalikan
	path, err := st.ConsumeReview(id, true)
	if err != nil || path != "photos/tmp/a.jpg" {
		t.Fatalf("consume = %q, %v", path, err)
	}
	p, err := st.GetPerson(alice)
	if err != nil || p.Vectors != 2 {
		t.Fatalf("vektor setelah approve = %d, %v", p.Vectors, err)
	}
	if _, err := st.RandomPendingReview(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("review harus habis, err = %v", err)
	}

	// reject tidak menambah vektor
	id2, err := st.CreateReview(alice, 0.4, "photos/tmp/b.jpg", "{}", emb)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ConsumeReview(id2, false); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.GetPerson(alice); p.Vectors != 2 {
		t.Fatalf("vektor setelah reject = %d", p.Vectors)
	}

	// distance 0 ditolak
	if _, err := st.CreateReview(alice, 0, "photos/tmp/c.jpg", "{}", emb); err == nil {
		t.Fatal("distance 0 harus ditolak")
	}
	// person dihapus -> review ikut hilang (ON DELETE CASCADE)
	if _, err := st.CreateReview(alice, 0.5, "photos/tmp/d.jpg", "{}", emb); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DeletePerson(alice); err != nil {
		t.Fatal(err)
	}
	if n, _ := st.CountReviews(); n != 0 {
		t.Fatalf("review person terhapus = %d", n)
	}
}

func TestPruneReviews(t *testing.T) {
	st := openTest(t)
	alice, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateReview(alice, 0.3, "photos/tmp/a.jpg", "{}", enc(t, 2)); err != nil {
		t.Fatal(err)
	}
	paths, err := st.PruneReviews(24 * time.Hour)
	if err != nil || len(paths) != 0 {
		t.Fatalf("review baru tidak boleh dipangkas: %v %v", paths, err)
	}
	paths, err = st.PruneReviews(-time.Hour)
	if err != nil || len(paths) != 1 {
		t.Fatalf("prune = %v, %v", paths, err)
	}
	if n, _ := st.CountReviews(); n != 0 {
		t.Fatalf("sisa review = %d", n)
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
		if err := st.InsertIdentifyLog(row.pid, "req", 0.3, row.status, "api"); err != nil {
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

func TestReviewThrottleAndDecisions(t *testing.T) {
	st := openTest(t)
	emb := enc(t, 3)
	alice, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	id, created, err := st.TryCreateReview(alice, 0.2, "a.jpg", "{}", emb, 60)
	if err != nil || !created || id == "" {
		t.Fatalf("create = %v %v %v", id, created, err)
	}
	if _, created, _ := st.TryCreateReview(alice, 0.25, "b.jpg", "{}", emb, 60); created {
		t.Fatal("throttle per person gagal")
	}
	if _, created, _ := st.TryCreateReview("", 0, "c.jpg", "{}", emb, 60); created {
		t.Fatal("distance 0 tidak boleh masuk review")
	}

	// UNKNOWN (person NULL) + assign ke alice
	unknownID, created, err := st.TryCreateReview("", 0.4, "u.jpg", "{}", emb, 60)
	if err != nil || !created {
		t.Fatalf("unknown review = %v %v", created, err)
	}
	rev, err := st.ReviewByID(unknownID)
	if err != nil || rev.PersonID != "" {
		t.Fatalf("review unknown = %+v %v", rev, err)
	}
	if _, err := st.DecideReview(unknownID, "assign", alice, "", ""); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.GetPerson(alice); p.Vectors != 2 {
		t.Fatalf("vektor assign = %d", p.Vectors)
	}

	// promote membuat person baru
	promoID, created, err := st.TryCreateReview("", 0.5, "p.jpg", "{}", emb, 60)
	if err != nil || !created {
		t.Fatalf("promote review = %v %v", created, err)
	}
	if _, err := st.DecideReview(promoID, "promote", "", "bob", "photos/bob.jpg"); err != nil {
		t.Fatal(err)
	}
	if p, err := st.PersonByName("bob"); err != nil || p.Photo != "photos/bob.jpg" {
		t.Fatalf("person promote = %+v %v", p, err)
	}

	// approve lama tetap jalan
	id2, _ := st.CreateReview(alice, 0.6, "x.jpg", "{}", emb)
	if _, err := st.ConsumeReview(id2, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := st.GetPerson(alice); p.Vectors != 3 {
		t.Fatalf("vektor approve = %d", p.Vectors)
	}
}

func TestIdentifyLogAuditColumns(t *testing.T) {
	st := openTest(t)
	if err := st.InsertIdentifyLogEntry(IdentifyLog{
		APIKeyID: "", ReviewID: "", Distance: 0.4, Status: "UNKNOWN", Source: "api",
		RequestID: "req-1", Request: `{"a":1}`, Response: `{"b":2}`,
	}); err != nil {
		t.Fatal(err)
	}
	var req, resp, source string
	if err := st.db.QueryRow(`SELECT request, response, source FROM identify_logs`).Scan(&req, &resp, &source); err != nil {
		t.Fatal(err)
	}
	if req != `{"a":1}` || resp != `{"b":2}` || source != "api" {
		t.Fatalf("audit = %q %q %q", req, resp, source)
	}
}

func TestPurgeOldLogs(t *testing.T) {
	st := openTest(t)
	for _, days := range []int{31, 29} {
		if _, err := st.db.Exec(`INSERT INTO identify_logs(distance,status,source,created_at)
			VALUES(0.4,'UNKNOWN','api',datetime('now', ?))`, fmt.Sprintf("-%d days", days)); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PurgeOldLogs(30); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM identify_logs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("log tersisa = %d, mau 1", n)
	}
}
