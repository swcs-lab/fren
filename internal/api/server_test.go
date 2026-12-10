package api

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/store"
)

// Training head dihapus: endpoint model versioning harus 404.
func TestTrainAndModelEndpointsGone(t *testing.T) {
	srv, _, key, _ := testServer(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/train"},
		{http.MethodGet, "/api/v1/models"},
		{http.MethodGet, "/api/v1/model/v1"},
		{http.MethodPost, "/api/v1/model/v1/activate"},
		{http.MethodDelete, "/api/v1/model/v1"},
	} {
		req, _ := http.NewRequest(tc.method, srv.URL+tc.path, http.NoBody)
		req.Header.Set("X-API-Key", key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		// rute sudah tidak ada: 404, atau 405 karena pola "GET /" menangkap path-nya.
		if resp.StatusCode != http.StatusNotFound && resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s = %d, mau 404/405", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestFormatBytesCompact(t *testing.T) {
	cases := map[int64]string{0: "0B", 16: "16B", 111001: "108.4KB", 1258291: "1.2MB"}
	for in, want := range cases {
		if got := formatBytesCompact(in); got != want {
			t.Errorf("formatBytesCompact(%d)=%q want %q", in, got, want)
		}
	}
}

func TestFormatBytes(t *testing.T) {
	cases := map[int64]string{
		0:       "0 B",
		999:     "999 B",
		1024:    "1.0 KB",
		1536:    "1.5 KB",
		1 << 20: "1.0 MB",
		5 << 20: "5.0 MB",
		1 << 30: "1.0 GB",
	}
	for in, want := range cases {
		if got := formatBytes(in); got != want {
			t.Errorf("formatBytes(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestThresholdSetting(t *testing.T) {
	_, _, _, app := testServer(t)
	if got := app.threshold(); got != 0.45 {
		t.Fatalf("default threshold = %v", got)
	}
	if err := app.settings.set("match_threshold", "0.62"); err != nil {
		t.Fatal(err)
	}
	if got := app.threshold(); got != 0.62 {
		t.Fatalf("override threshold = %v", got)
	}
	if err := app.settings.set("match_threshold", "9"); err != nil {
		t.Fatal(err)
	}
	if got := app.threshold(); got != 0.45 {
		t.Fatalf("invalid threshold fallback = %v", got)
	}
}

func TestSwaggerToggle(t *testing.T) {
	srv, _, _, app := testServer(t)
	resp, err := http.Get(srv.URL + "/swagger/doc.json")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("swagger enabled = %d", resp.StatusCode)
	}
	if err := app.settings.set("swagger_enabled", "false"); err != nil {
		t.Fatal(err)
	}
	resp, err = http.Get(srv.URL + "/swagger/doc.json")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("swagger disabled = %d", resp.StatusCode)
	}
}

func TestHTMXFragment(t *testing.T) {
	srv, _, _, _ := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"password": {"12345678"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/dashboard", http.NoBody)
	req.Header.Set("HX-Request", "true")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	text := string(body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("fragment status = %d", resp.StatusCode)
	}
	if strings.Contains(text, "<!doctype") || strings.Contains(text, "<aside") {
		t.Fatalf("fragment masih memuat layout: %.80s", text)
	}
	if !strings.Contains(text, "Recognition analytics") {
		t.Fatalf("fragment tidak memuat konten: %.120s", text)
	}
}

func TestNotFoundPage(t *testing.T) {
	srv, _, _, _ := testServer(t)
	resp, err := http.Get(srv.URL + "/does-not-exist")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), "Page not found") {
		t.Fatalf("body = %.120s", body)
	}
}

// Setiap halaman (termasuk 404 di dalam app) harus bisa dirender utuh:
// layout memakai "confirm" dan "toast", jadi keduanya wajib ikut di-parse.
func TestAllPagesRenderFullLayout(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	emb, err := store.EncodeEmbedding([]float32{0.31, 0.32, 0.33})
	if err != nil {
		t.Fatal(err)
	}
	pid, err := st.CreatePerson("alice", "", [][]byte{emb})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertAPIKey("k", "abcdefgh", "1234", auth.HashAPIKey("abcdefgh1234")); err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateReview(pid, 0.33, filepath.Join(t.TempDir(), "r.jpg"), "{}", emb)
	if err != nil {
		t.Fatal(err)
	}

	pages := []string{
		"/dashboard", "/dataset", "/dataset/" + pid, "/training",
		"/playground", "/api-keys", "/origins", "/setting", "/dataset/new",
		"/dataset/" + pid + "/edit", "/dataset/" + pid + "/new-vector",
		"/does-not-exist",
	}
	for _, p := range pages {
		resp, err := client.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		text := string(body)
		if strings.Contains(text, "no such template") || strings.Contains(text, "template:") {
			t.Fatalf("%s: template error: %.160s", p, text)
		}
		if resp.StatusCode >= 500 {
			t.Fatalf("%s: status %d", p, resp.StatusCode)
		}
		if !strings.Contains(text, "<!doctype") {
			t.Fatalf("%s: layout tidak lengkap", p)
		}
		if p == "/does-not-exist" && !strings.Contains(text, "Page not found") {
			t.Fatalf("%s: halaman 404 tidak dirender", p)
		}
		if !strings.Contains(text, "· Sawang Face Recognition") {
			t.Fatalf("%s: judul produk tidak memakai AppName", p)
		}
		if strings.Contains(text, "· sawang-face-recognition") {
			t.Fatalf("%s: judul masih memakai slug", p)
		}
	}
}
