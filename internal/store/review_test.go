package store

import (
	"errors"
	"testing"
	"time"
)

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
