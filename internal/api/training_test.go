package api

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sawang-face-recognition/internal/store"
)

func TestTrainingReviewApproveAddsVector(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	emb, err := store.EncodeEmbedding([]float32{0.11, 0.12, 0.13})
	if err != nil {
		t.Fatal(err)
	}
	pid, err := st.CreatePerson("alice", "", [][]byte{emb})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	photo := filepath.Join(dir, "review.jpg")
	if err := os.WriteFile(photo, []byte("jpeg"), 0o600); err != nil {
		t.Fatal(err)
	}
	rid, err := st.CreateReview(pid, 0.31, photo, `{"x":1,"y":2,"w":3,"h":4}`, emb)
	if err != nil {
		t.Fatal(err)
	}

	// halaman training memuat kartu + tombol Ya/Tidak
	resp, err := client.Get(srv.URL + "/training")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	text := string(body)
	for _, want := range []string{"Train from identification results", "Yes, add vector", "Decline", "/training/review/" + rid} {
		if !strings.Contains(text, want) {
			t.Fatalf("training page missing %q", want)
		}
	}
	if strings.Contains(text, "Model versions") || strings.Contains(text, "Train new head") {
		t.Fatal("sisa UI train head masih ada")
	}

	// approve: vektor +1, baris review hilang
	form := url.Values{"decision": {"approve"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/training/review/"+rid, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/training" {
		t.Fatalf("approve = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if p, _ := st.GetPerson(pid); p.Vectors != 2 {
		t.Fatalf("vektor = %d, mau 2", p.Vectors)
	}
	if n, _ := st.CountReviews(); n != 0 {
		t.Fatalf("review tersisa = %d", n)
	}
}

func TestTrainingReviewRejectKeepsVectors(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	emb, err := store.EncodeEmbedding([]float32{0.21, 0.22, 0.23})
	if err != nil {
		t.Fatal(err)
	}
	pid, err := st.CreatePerson("bob", "", [][]byte{emb})
	if err != nil {
		t.Fatal(err)
	}
	rid, err := st.CreateReview(pid, 0.44, filepath.Join(t.TempDir(), "r.jpg"), "{}", emb)
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{"decision": {"reject"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/training/review/"+rid, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if p, _ := st.GetPerson(pid); p.Vectors != 1 {
		t.Fatalf("vektor = %d, mau tetap 1", p.Vectors)
	}
	if n, _ := st.CountReviews(); n != 0 {
		t.Fatalf("review tersisa = %d", n)
	}
}
