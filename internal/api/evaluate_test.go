package api

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersonDistances(t *testing.T) {
	srv, st, key, _ := testServer(t)

	// Enroll satu person lewat API (memakai fixture dataset).
	data, err := os.ReadFile(filepath.Join(root, "dataset", "raffi-ahmad-1.png")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", "dist-person")
	fw, _ := mw.CreateFormFile("image", "raffi.png")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/persons", &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-API-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("enroll = %d", resp.StatusCode)
	}

	persons, _, err := st.ListPersons(1, 10, "dist-person")
	if err != nil || len(persons) != 1 {
		t.Fatalf("list persons: %v %d", err, len(persons))
	}
	pid := persons[0].ID

	// Idempotent: satu vektor → pairs kosong.
	req, err = http.NewRequest(http.MethodGet, srv.URL+"/api/v1/person/"+pid+"/distances", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err = noRedirect.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	// Tanpa sesi → 401/302 (dashboard-only, bukan API key).
	if resp.StatusCode == http.StatusOK {
		t.Fatalf("tanpa sesi = %d, want bukan 200", resp.StatusCode)
	}

	// Dengan sesi dashboard → 200 dan pairs (array).
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"password": {"12345678"}}
	login, err := http.NewRequest(http.MethodPost, srv.URL+"/login", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	login.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	login.Header.Set("Origin", srv.URL)
	if lr, err := client.Do(login); err == nil {
		_ = lr.Body.Close()
	} else {
		t.Fatal(err)
	}

	resp, err = client.Get(srv.URL + "/api/v1/person/" + pid + "/distances")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dengan sesi = %d: %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"pairs":[]`) {
		t.Fatalf("satu vektor harus pairs kosong: %s", body)
	}

	// Halaman Evaluate ikut terender.
	resp, err = client.Get(srv.URL + "/evaluate")
	if err != nil {
		t.Fatal(err)
	}
	page, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(page), "Add person") {
		t.Fatalf("evaluate page = %d", resp.StatusCode)
	}
}
