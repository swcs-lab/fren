package api

import (
	"bytes"
	"context"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSemaphoreLimit(t *testing.T) {
	_, _, _, app := testServer(t)
	if app.sem != nil {
		t.Fatal("sem harus nil saat MAX_CONCURRENT_IDENTIFY=0")
	}
	app.sem = make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if !app.acquire(ctx) {
		t.Fatal("acquire pertama harus berhasil")
	}
	cancel()
	if app.acquire(ctx) {
		t.Fatal("acquire harus gagal saat context cancelled dan slot penuh")
	}
	app.release()
	if cap(app.sem) != 1 {
		t.Fatalf("kapasitas sem = %d", cap(app.sem))
	}
}

func TestMaxPixelsUpload(t *testing.T) {
	srv, _, key, _ := testServer(t)
	big := oversizedPNG(t)

	post := func(path, field string, apiKey string) (int, string) {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, err := mw.CreateFormFile(field, "big.png")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(big)
		_ = mw.Close()
		req, err := http.NewRequest(http.MethodPost, srv.URL+path, &buf)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", mw.FormDataContentType())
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

	if code, body := post("/api/v1/identify", "image", key); code != http.StatusBadRequest || !strings.Contains(body, "image is too large") {
		t.Fatalf("identify >40MP = %d %s", code, body)
	}
	if code, body := post("/api/v1/identify/faces", "image", key); code != http.StatusBadRequest || !strings.Contains(body, "image is too large") {
		t.Fatalf("identify/faces >40MP = %d %s", code, body)
	}
}

func TestClientIPTrustedProxy(t *testing.T) {
	_, _, _, app := testServer(t)
	_, proxyNet, err := net.ParseCIDR("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	mk := func(remote, xff string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
		r.RemoteAddr = remote
		if xff != "" {
			r.Header.Set("X-Forwarded-For", xff)
		}
		return r
	}

	// Tanpa proxy tepercaya: XFF diabaikan.
	if got := app.clientIP(mk("127.0.0.1:1234", "203.0.113.9")); got != "127.0.0.1" {
		t.Fatalf("tanpa trusted proxy = %q", got)
	}

	app.cfg.TrustedProxyNets = []*net.IPNet{proxyNet}
	if got := app.clientIP(mk("127.0.0.1:1234", "203.0.113.9")); got != "203.0.113.9" {
		t.Fatalf("proxy tepercaya = %q", got)
	}
	// Rantai: hop kanan tidak tepercaya menang; entri invalid dilewati.
	if got := app.clientIP(mk("127.0.0.1:1234", "198.51.100.7, 203.0.113.9, invalid")); got != "203.0.113.9" {
		t.Fatalf("rantai XFF = %q", got)
	}
	// Remote tidak tepercaya: XFF tidak dipakai (anti spoof).
	if got := app.clientIP(mk("10.0.0.5:1234", "203.0.113.9")); got != "10.0.0.5" {
		t.Fatalf("remote tidak tepercaya = %q", got)
	}
	// Semua hop tepercaya: pakai remote.
	app.cfg.TrustedProxyNets = append(app.cfg.TrustedProxyNets, mustCIDR(t, "203.0.113.0/24"))
	if got := app.clientIP(mk("127.0.0.1:1234", "203.0.113.9")); got != "127.0.0.1" {
		t.Fatalf("semua hop tepercaya = %q", got)
	}
	// Tanpa XFF.
	if got := app.clientIP(mk("127.0.0.1:1234", "")); got != "127.0.0.1" {
		t.Fatalf("tanpa XFF = %q", got)
	}
}

func TestSecurityHeaders(t *testing.T) {
	srv, _, _, app := testServer(t)
	check := func(path string, wantCSP string) {
		t.Helper()
		resp, err := http.Get(srv.URL + path) //nolint:noctx // test
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if got := resp.Header.Get("Content-Security-Policy"); got != wantCSP {
			t.Fatalf("%s CSP = %q", path, got)
		}
		if resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("%s nosniff = %q", path, resp.Header.Get("X-Content-Type-Options"))
		}
		if resp.Header.Get("Referrer-Policy") != "same-origin" {
			t.Fatalf("%s referrer = %q", path, resp.Header.Get("Referrer-Policy"))
		}
		if resp.Header.Get("Strict-Transport-Security") != "" {
			t.Fatalf("%s HSTS bocor di HTTP", path)
		}
	}
	check("/login", cspStrict)
	check("/swagger/", cspSwagger)

	_, proxyNet, err := net.ParseCIDR("127.0.0.1/32")
	if err != nil {
		t.Fatal(err)
	}
	app.cfg.TrustedProxyNets = []*net.IPNet{proxyNet}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/login", http.NoBody)
	req.Header.Set("X-Forwarded-Proto", "https")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if got := resp.Header.Get("Strict-Transport-Security"); !strings.Contains(got, "max-age=31536000") {
		t.Fatalf("HSTS = %q", got)
	}
}

func TestTemplatesNoInlineStyle(t *testing.T) {
	err := filepath.Walk(filepath.Join(root, "web", "public", "templates"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(path) //nolint:gosec // path fixture repo
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(`style="`)) {
			t.Errorf("%s memuat inline style (diblokir CSP)", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
