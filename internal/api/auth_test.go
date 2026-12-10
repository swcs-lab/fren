package api

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"sawang-face-recognition/internal/auth"
)

func TestHealthAndAuth(t *testing.T) {
	srv, _, key, _ := testServer(t)
	resp, err := http.Get(srv.URL + "/api/v1/health")
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("health: %v %v", resp, err)
	}
	_ = resp.Body.Close()

	resp, _ = http.Get(srv.URL + "/api/v1/persons")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("tanpa key = %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/persons", http.NoBody)
	req.Header.Set("X-API-Key", key)
	resp, _ = http.DefaultClient.Do(req)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dengan key = %d", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// status password default (endpoint publik)
	ps, err := http.Get(srv.URL + "/api/v1/auth/password-status")
	if err != nil {
		t.Fatal(err)
	}
	if ps.StatusCode != http.StatusOK {
		t.Fatalf("password-status = %d", ps.StatusCode)
	}
	body, _ := io.ReadAll(ps.Body)
	_ = ps.Body.Close()
	if !strings.Contains(string(body), `"default_password":true`) {
		t.Fatalf("password-status body = %s", body)
	}

	// font yang dirujuk CSS harus tersedia dan bukan text/plain
	cssResp, err := http.Get(srv.URL + "/static/assets/app.css")
	if err != nil {
		t.Fatal(err)
	}
	cssBody, _ := io.ReadAll(cssResp.Body)
	_ = cssResp.Body.Close()
	m := regexp.MustCompile(`/static/assets/poppins-300\.woff2`).Find(cssBody)
	if m == nil {
		t.Fatalf("URL font tidak ada di CSS: %s", cssBody)
	}
	fontResp, err := http.Get(srv.URL + string(m))
	if err != nil {
		t.Fatal(err)
	}
	fontBody, _ := io.ReadAll(fontResp.Body)
	_ = fontResp.Body.Close()
	if fontResp.StatusCode != http.StatusOK || len(fontBody) < 1000 {
		t.Fatalf("font: status=%d bytes=%d", fontResp.StatusCode, len(fontBody))
	}

	// aset CSS harus disajikan sebagai text/css (bukan text/plain)
	resp, err = http.Get(srv.URL + "/static/assets/app.css")
	if err != nil {
		t.Fatal(err)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/css") {
		t.Fatalf("content-type css = %q", ct)
	}
	_ = resp.Body.Close()
}

func TestAuthRedirects(t *testing.T) {
	srv, _, _, _ := testServer(t)
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	resp, err := noRedirect.Get(srv.URL + "/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("dashboard tanpa login: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"password": {"12345678"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/dashboard" {
		t.Fatalf("login: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = client.Get(srv.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/dashboard" {
		t.Fatalf("login saat sudah masuk: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	resp, err = client.Get(srv.URL + "/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard setelah login: %d", resp.StatusCode)
	}
}

func TestPasswordStatusHidesDefaultHint(t *testing.T) {
	srv, _, _, app := testServer(t)
	hash, err := auth.HashPassword("rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.settings.set("dashboard_password_hash", hash); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(srv.URL + "/api/v1/auth/password-status")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(body), `"default_password":false`) {
		t.Fatalf("status = %s", body)
	}
	page, err := http.Get(srv.URL + "/login")
	if err != nil {
		t.Fatal(err)
	}
	htmlBody, _ := io.ReadAll(page.Body)
	_ = page.Body.Close()
	if strings.Contains(string(htmlBody), "12345678") {
		t.Fatal("hint password default harus hilang setelah diganti")
	}
}

func TestExpiredJWT(t *testing.T) {
	srv, _, _, app := testServer(t)
	pv := auth.PasswordVerifier(app.cfg.JWTSecret, "")
	token, err := auth.IssueJWT(app.cfg.JWTSecret, pv, -time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/dashboard", http.NoBody)
	req.AddCookie(&http.Cookie{Name: "dash_token", Value: token, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode})
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("expired jwt: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

func TestChangePasswordWithoutCurrent(t *testing.T) {
	srv, _, _, _ := testServer(t)
	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	login := func(c *http.Client, pw string) int {
		f := url.Values{"password": {pw}}
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/login", strings.NewReader(f.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	client := newClient()
	if code := login(client, "12345678"); code != http.StatusSeeOther {
		t.Fatalf("login awal = %d", code)
	}

	f := url.Values{"new": {"rahasia123"}, "confirm": {"rahasia123"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/setting/password", strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther || resp.Header.Get("Location") != "/login" {
		t.Fatalf("ganti password: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}

	if code := login(newClient(), "rahasia123"); code != http.StatusSeeOther {
		t.Fatalf("login password baru = %d", code)
	}
	if code := login(newClient(), "12345678"); code == http.StatusSeeOther {
		t.Fatal("password lama masih diterima")
	}
}
