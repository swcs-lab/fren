package api

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sawang-face-recognition/internal/store"
)

func TestEnrollValidation(t *testing.T) {
	srv, _, key, _ := testServer(t)
	post := func(name string, data []byte, filename string) int {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("name", name)
		fw, _ := mw.CreateFormFile("image", filename)
		_, _ = fw.Write(data)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/persons", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-API-Key", key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	img, err := os.ReadFile(filepath.Join(root, "dataset", "raffi-ahmad-1.png")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	if code := post("raffi-ahmad", img, "raffi.png"); code != http.StatusCreated {
		t.Fatalf("enroll = %d", code)
	}
	if code := post("raffi-ahmad", img, "raffi.png"); code != http.StatusConflict {
		t.Fatalf("duplicate = %d", code)
	}
	if code := post("bad-file", []byte("not an image"), "x.txt"); code != http.StatusUnprocessableEntity && code != http.StatusBadRequest {
		t.Fatalf("invalid image = %d", code)
	}
}

func TestDatasetRenameAndCreate(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	id, err := st.CreatePerson("alice", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePerson("bob", "", nil); err != nil {
		t.Fatal(err)
	}
	post := func(path, name string) (int, string) {
		form := url.Values{"name": {name}}
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode, resp.Header.Get("Location")
	}

	// rename sukses
	if code, loc := post("/dataset/"+id+"/edit", "alice-baru"); code != http.StatusSeeOther || loc != "/dataset" {
		t.Fatalf("rename = %d %q", code, loc)
	}
	if p, _ := st.GetPerson(id); p.Name != "alice-baru" {
		t.Fatalf("nama = %q", p.Name)
	}

	// nama duplikat: 200 + pesan, bukan redirect
	if code, _ := post("/dataset/"+id+"/edit", "bob"); code != http.StatusOK {
		t.Fatalf("rename duplikat = %d", code)
	}

	// nama kosong ditolak
	if code, _ := post("/dataset/"+id+"/edit", "  "); code != http.StatusOK {
		t.Fatalf("rename kosong = %d", code)
	}

	// tambah person tanpa foto: diarahkan balik dengan pesan
	if code, loc := post("/dataset/new", "tanpa-foto"); code != http.StatusSeeOther ||
		!strings.Contains(loc, "/dataset/new?error=") {
		t.Fatalf("create tanpa foto = %d %q", code, loc)
	}
}

func TestDatasetRowColumns(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	emb, err := store.EncodeEmbedding([]float32{1, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CreatePerson("alice", "", [][]byte{emb})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InsertIdentifyLog(id, "req", 0.2, "MATCH", "api"); err != nil {
		t.Fatal(err)
	}
	resp, err := client.Get(srv.URL + "/dataset")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	text := string(body)
	for _, want := range []string{"View vectors", "Edit name", "Delete person", "of total 1 rows", "Show", "dt-action"} {
		if !strings.Contains(text, want) {
			t.Fatalf("dataset missing %q", want)
		}
	}
	// semua aksi satu baris: satu span dt-action per baris, dan form delete ada DI DALAMnya
	if n := strings.Count(text, `<span class="dt-action">`); n != 1 {
		t.Fatalf("dt-action = %d, mau 1", n)
	}
	open := strings.Index(text, `<span class="dt-action">`)
	close := strings.Index(text[open:], `</span>`)
	form := strings.Index(text, `<form method="post" action="/dataset/`+id+`/delete"`)
	if open < 0 || close < 0 || form < open || form > open+close {
		t.Fatal("form delete harus di dalam dt-action supaya satu baris")
	}
	if !strings.Contains(text, "data-dt-refresh") {
		t.Fatal("tombol refresh wajib ada di datatable")
	}
	if strings.Contains(text, "Validations") || strings.Contains(text, "person-link") {
		t.Fatalf("kolom Validations/link nama masih ada")
	}
	if !strings.Contains(text, "alice") {
		t.Fatal("nama person hilang")
	}
}

func TestDeleteVectorDash(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	emb, err := store.EncodeEmbedding([]float32{1, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CreatePerson("alice", "", [][]byte{emb, emb})
	if err != nil {
		t.Fatal(err)
	}
	vecs, _ := st.PersonVectors(id)
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/dataset/"+id+"/vectors/"+vecs[0].ID+"/delete", http.NoBody)
	req.Header.Set("Origin", srv.URL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/dataset/"+id {
		t.Fatalf("hapus vektor = %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
	if rest, _ := st.PersonVectors(id); len(rest) != 1 {
		t.Fatalf("sisa vektor = %d", len(rest))
	}
}

func TestPersonDetailAndPatch(t *testing.T) {
	srv, st, key, _ := testServer(t)

	aliceID, err := st.CreatePerson("Alice", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	bobID, err := st.CreatePerson("Bob", "", nil)
	if err != nil {
		t.Fatal(err)
	}

	do := func(method, path, body, apiKey string) (int, string) {
		t.Helper()
		var rdr io.Reader
		if body != "" {
			rdr = strings.NewReader(body)
		}
		req, err := http.NewRequest(method, srv.URL+path, rdr)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if apiKey != "" {
			req.Header.Set("X-API-Key", apiKey)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	if code, body := do(http.MethodGet, "/api/v1/person/"+aliceID, "", key); code != http.StatusOK || !strings.Contains(body, `"name":"Alice"`) {
		t.Fatalf("detail = %d %s", code, body)
	}
	if code, _ := do(http.MethodGet, "/api/v1/person/"+aliceID, "", ""); code != http.StatusUnauthorized {
		t.Fatalf("detail tanpa key = %d", code)
	}
	if code, _ := do(http.MethodGet, "/api/v1/person/tidak-ada", "", key); code != http.StatusNotFound {
		t.Fatalf("detail 404 = %d", code)
	}

	if code, body := do(http.MethodPatch, "/api/v1/person/"+aliceID, `{"name":"Alicia"}`, key); code != http.StatusOK || !strings.Contains(body, `"name":"Alicia"`) {
		t.Fatalf("patch = %d %s", code, body)
	}
	if _, body := do(http.MethodGet, "/api/v1/person/"+aliceID, "", key); !strings.Contains(body, `"name":"Alicia"`) {
		t.Fatalf("detail setelah patch = %s", body)
	}
	if code, _ := do(http.MethodPatch, "/api/v1/person/"+aliceID, `{"name":"ALICIA"}`, key); code != http.StatusOK {
		t.Fatalf("patch kapitalisasi = %d", code)
	}
	if code, _ := do(http.MethodPatch, "/api/v1/person/"+aliceID, `{"name":"bob"}`, key); code != http.StatusConflict {
		t.Fatalf("patch duplikat = %d", code)
	}
	if code, _ := do(http.MethodPatch, "/api/v1/person/"+bobID, `{"name":"`+strings.Repeat("x", 65)+`"}`, key); code != http.StatusUnprocessableEntity {
		t.Fatalf("patch nama panjang = %d", code)
	}
	if code, _ := do(http.MethodPatch, "/api/v1/person/"+aliceID, `{}`, key); code != http.StatusUnprocessableEntity {
		t.Fatalf("patch kosong = %d", code)
	}
	if code, _ := do(http.MethodPatch, "/api/v1/person/"+aliceID, `{`, key); code != http.StatusUnprocessableEntity {
		t.Fatalf("patch JSON rusak = %d", code)
	}
	if code, _ := do(http.MethodPatch, "/api/v1/person/tidak-ada", `{"name":"Zed"}`, key); code != http.StatusNotFound {
		t.Fatalf("patch 404 = %d", code)
	}
	if code, _ := do(http.MethodPatch, "/api/v1/person/"+aliceID, `{"name":"Zed"}`, ""); code != http.StatusUnauthorized {
		t.Fatalf("patch tanpa key = %d", code)
	}
	if p, err := st.GetPerson(aliceID); err != nil || p.Name != "ALICIA" {
		t.Fatalf("nama akhir = %q %v", p.Name, err)
	}
}
