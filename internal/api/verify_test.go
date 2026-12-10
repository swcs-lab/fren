package api

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyEndpoint(t *testing.T) {
	srv, _, key, app := testServer(t)
	post := func(a, b []byte, apiKey string) (int, string) {
		t.Helper()
		body, ct := multipartPairs(t, a, b)
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/verify", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", ct)
		if apiKey != "" {
			req.Header.Set("X-API-Key", apiKey)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		out, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(out)
	}
	load := func(p string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, p)) //nolint:gosec // fixture test
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	raffi1 := load("dataset/raffi-ahmad-1.png")
	raffi3 := load("uji/raffi-ahmad-3.jpg")
	maudy1 := load("dataset/maudy-ayunda-1.jpg")

	if code, body := post(raffi1, raffi3, key); code != http.StatusOK || !strings.Contains(body, `"match":true`) {
		t.Fatalf("verify match = %d %s", code, body)
	}
	if code, body := post(raffi1, maudy1, key); code != http.StatusOK || !strings.Contains(body, `"match":false`) {
		t.Fatalf("verify no-match = %d %s", code, body)
	}
	if code, _ := post(raffi1, raffi3, ""); code != http.StatusUnauthorized {
		t.Fatalf("verify tanpa key = %d", code)
	}
	if code, _ := post(blankJPEG(t), raffi1, key); code != http.StatusUnprocessableEntity {
		t.Fatalf("verify 0 wajah = %d", code)
	}
	if code, _ := post(sideBySideJPEG(t, filepath.Join(root, "dataset", "raffi-ahmad-1.png"), filepath.Join(root, "dataset", "maudy-ayunda-1.jpg")), raffi1, key); code != http.StatusUnprocessableEntity {
		t.Fatalf("verify 2 wajah = %d", code)
	}
	if code, _ := post(oversizedPNG(t), raffi1, key); code != http.StatusBadRequest {
		t.Fatalf("verify >40MP = %d", code)
	}
	if code, _ := post([]byte("not an image"), raffi1, key); code != http.StatusUnprocessableEntity {
		t.Fatalf("verify bukan gambar = %d", code)
	}

	_ = app
}

func TestVerifyRateLimit(t *testing.T) {
	srv, _, key, app := testServer(t)
	if err := app.settings.set("identify_rate_limit_per_min", "1"); err != nil {
		t.Fatal(err)
	}
	raffi1, err := os.ReadFile(filepath.Join(root, "dataset", "raffi-ahmad-1.png")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	raffi3, err := os.ReadFile(filepath.Join(root, "uji", "raffi-ahmad-3.jpg")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	post := func() int {
		t.Helper()
		body, ct := multipartPairs(t, raffi1, raffi3)
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/verify", body)
		req.Header.Set("Content-Type", ct)
		req.Header.Set("X-API-Key", key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode
	}
	if code := post(); code != http.StatusOK {
		t.Fatalf("verify limit pertama = %d", code)
	}
	if code := post(); code != http.StatusTooManyRequests {
		t.Fatalf("verify limit kedua = %d", code)
	}
}

func TestVerifyThresholdSetting(t *testing.T) {
	srv, _, _, app := testServer(t)
	if got := app.thresholdVerify(); got != 0.45 {
		t.Fatalf("default verify threshold = %v", got)
	}
	client := loginSession(t, srv)
	save := func(value string) (int, string) {
		t.Helper()
		form := url.Values{
			"threshold": {"0.45"}, "verify_threshold": {value},
			"login_limit": {"5"}, "identify_limit": {"30"}, "log_retention_days": {"30"},
			"stream_resolution": {"640x480"}, "stream_fps": {"5"}, "stream_max_faces": {"3"},
		}
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/setting", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		return resp.StatusCode, resp.Header.Get("Location")
	}
	if code, loc := save("0.6"); code != http.StatusSeeOther || !strings.Contains(loc, "saved=1") {
		t.Fatalf("simpan valid = %d %q", code, loc)
	}
	if got := app.thresholdVerify(); got != 0.6 {
		t.Fatalf("verify threshold tersimpan = %v", got)
	}
	if code, loc := save("0.05"); code != http.StatusSeeOther || !strings.Contains(loc, "error=threshold") {
		t.Fatalf("simpan invalid = %d %q", code, loc)
	}
	if got := app.thresholdVerify(); got != 0.6 {
		t.Fatalf("nilai invalid mengubah setting = %v", got)
	}
}
