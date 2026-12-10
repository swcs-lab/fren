package api

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestDashboardWebSocket(t *testing.T) {
	srv, _, _, app := testServer(t)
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

	u, _ := url.Parse(srv.URL)
	header := http.Header{}
	for _, c := range jar.Cookies(u) {
		header.Add("Cookie", c.Name+"="+c.Value)
	}
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws/dashboard"
	conn, wsResp, err := websocket.DefaultDialer.Dial(wsURL, header)
	if wsResp != nil {
		_ = wsResp.Body.Close()
	}
	if err != nil {
		t.Fatalf("ws dial: %v", err)
	}
	defer func() { _ = conn.Close() }()

	app.notifyDashboard()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ws read: %v", err)
	}
	if !strings.Contains(string(msg), "dashboard:refresh") {
		t.Fatalf("pesan ws = %s", msg)
	}
}

func TestStreamConfig(t *testing.T) {
	srv, _, key, _ := testServer(t)

	get := func(hdr string) *http.Response {
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/stream/config", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		if hdr != "" {
			req.Header.Set("X-API-Key", hdr)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Default: 640x480, fps 5, max 3 wajah.
	resp := get(key)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("stream config status = %d, want 200", resp.StatusCode)
	}
	var cfg StreamConfig
	if err := json.NewDecoder(resp.Body).Decode(&cfg); err != nil {
		t.Fatalf("decode: %v", err)
	}
	_ = resp.Body.Close()
	if cfg.Width != 640 || cfg.Height != 480 || cfg.FPS != 5 || cfg.MaxFaces != 3 {
		t.Fatalf("config default = %+v, want 640x480/5/3", cfg)
	}

	// Tanpa auth → 401.
	unauth := get("")
	if unauth.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth status = %d, want 401", unauth.StatusCode)
	}
	_ = unauth.Body.Close()
}

func TestStreamSettingsValidation(t *testing.T) {
	srv, _, _, app := testServer(t)
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	form := url.Values{"password": {"12345678"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	if resp, err := client.Do(req); err != nil {
		t.Fatal(err)
	} else {
		_ = resp.Body.Close()
	}

	base := url.Values{
		"threshold": {"0.45"}, "verify_threshold": {"0.45"}, "login_limit": {"5"}, "identify_limit": {"30"},
		"log_retention_days": {"30"}, "stream_resolution": {"640x480"},
		"stream_fps": {"5"}, "stream_max_faces": {"3"},
	}
	save := func(v url.Values) string {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/setting", strings.NewReader(v.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.Header.Get("Location")
	}

	for _, bad := range []url.Values{
		{"stream_max_faces": {"21"}},
		{"stream_max_faces": {"0"}},
		{"stream_fps": {"0"}},
		{"stream_fps": {"31"}},
		{"stream_resolution": {"1920x1080"}},
	} {
		form := url.Values{}
		for k, v := range base {
			form[k] = v
		}
		for k, v := range bad {
			form[k] = v
		}
		if loc := save(form); !strings.Contains(loc, "error=stream") {
			t.Fatalf("%v: redirect = %q, want error=stream", bad, loc)
		}
	}

	// Nilai valid tersimpan.
	if loc := save(base); !strings.Contains(loc, "saved=1") {
		t.Fatalf("valid settings redirect = %q, want saved=1", loc)
	}
	if got := app.streamSettings(); got.MaxFaces != 3 || got.FPS != 5 || got.Width != 640 {
		t.Fatalf("settings stream = %+v, want 640x480/5/3", got)
	}
}

func TestStreamSignalingAuth(t *testing.T) {
	srv, _, key, _ := testServer(t)

	// Tanpa sesi & tanpa API key → ditolak sebelum upgrade.
	req, err := http.NewRequest(http.MethodGet, srv.URL+"/ws/stream", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa auth = %d, want 401", resp.StatusCode)
	}

	// Dengan API key tapi tanpa header Upgrade → gorilla menolak (400),
	// jadi ini membuktikan auth lolos dan handler sampai ke upgrader.
	req, err = http.NewRequest(http.MethodGet, srv.URL+"/ws/stream", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-API-Key", key)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		t.Fatalf("dengan API key = %d, want lolos auth", resp.StatusCode)
	}
}

func TestStreamFFmpegMissing(t *testing.T) {
	// Dial ke WS dengan API key, kirim offer kosong; server harus membalas
	// pesan error (bukan menutup tanpa penjelasan) saat ffmpeg tidak ada.
	t.Setenv("PATH", t.TempDir())
	srv, _, key, _ := testServer(t)

	hdr := http.Header{}
	hdr.Set("X-API-Key", key)
	conn, resp, err := websocket.DefaultDialer.Dial(strings.Replace(srv.URL, "http", "ws", 1)+"/ws/stream", hdr)
	if err != nil {
		if resp != nil {
			_ = resp.Body.Close()
		}
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = conn.Close() }()

	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(msg), "ffmpeg not installed") {
		t.Fatalf("pesan = %s, want ffmpeg not installed", msg)
	}
}
