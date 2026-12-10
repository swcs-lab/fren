package api

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"time"

	"sawang-face-recognition/internal/api/dto"
	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/config"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
	"sawang-face-recognition/models"
)

const root = "../.."

func testServer(t *testing.T) (*httptest.Server, *store.Store, string, *Server) {
	t.Helper()
	cfg := &config.Config{StorageDir: t.TempDir(), JWTSecret: "test-secret", Port: "0", AppEnv: "development"}
	st, err := store.Open(cfg.DatabasePath(), cfg.PhotosDir(), cfg.ModelsDir())
	if err != nil {
		t.Fatal(err)
	}
	key := "test-api-key-123456"
	if _, err := st.InsertAPIKey("test", key[:8], key[len(key)-4:], auth.HashAPIKey(key)); err != nil {
		t.Fatal(err)
	}
	dir, err := models.EnsureDir(filepath.Join(cfg.StorageDir, "models", "_embedded"))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := face.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rec.Close)
	app := New(cfg, st, rec)
	srv := httptest.NewServer(app.Routes())
	t.Cleanup(srv.Close)
	return srv, st, key, app
}

func multipartImage(t *testing.T, path, field string) (*bytes.Buffer, string) {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // fixture test
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile(field, filepath.Base(path))
	_, _ = fw.Write(data)
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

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

func TestEnrollIdentifyAndLogin(t *testing.T) {
	srv, _, key, _ := testServer(t)

	data, err := os.ReadFile(filepath.Join(root, "dataset", "raffi-ahmad-1.png")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", "raffi-ahmad")
	fw, _ := mw.CreateFormFile("image", "raffi.png")
	_, _ = fw.Write(data)
	_ = mw.Close()
	ct := mw.FormDataContentType()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/persons", &buf)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("X-API-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusCreated {
		t.Fatalf("enroll: %v %v", resp.StatusCode, err)
	}
	_ = resp.Body.Close()

	idBody, ct2 := multipartImage(t, filepath.Join(root, "uji", "raffi-ahmad-3.jpg"), "image")
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/api/v1/identify", idBody)
	req.Header.Set("Content-Type", ct2)
	req.Header.Set("X-API-Key", key)
	resp, err = http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("identify: %v %v", resp.StatusCode, err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(b), `"status":"MATCH"`) {
		t.Fatalf("identify response: %s", b)
	}
	_ = ct

	// login dashboard
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"password": {"12345678"}}
	req, _ = http.NewRequest(http.MethodPost, srv.URL+"/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err = client.Do(req)
	if err != nil || resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login: %v %v", resp.StatusCode, err)
	}
	_ = resp.Body.Close()
	resp, err = client.Get(srv.URL + "/dashboard")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("dashboard status: %d", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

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

// loginSession mengembalikan client dengan cookie sesi dashboard.
func loginSession(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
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
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login = %d", resp.StatusCode)
	}
	return client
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

// Semua aksi hapus wajib memakai dialog reusable (data-confirm-title), bukan window.confirm.
func TestDeleteActionsUseConfirmDialog(t *testing.T) {
	srv, st, _, app := testServer(t)
	client := loginSession(t, srv)
	emb, err := store.EncodeEmbedding([]float32{1, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CreatePerson("alice", "", [][]byte{emb})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertAPIKey("k", "abcdefgh", "1234", auth.HashAPIKey("abcdefgh1234")); err != nil {
		t.Fatal(err)
	}
	// lewat cache server: halaman membaca settingsCache, bukan DB langsung
	if err := app.settings.set("allowed_origins", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	// API key tidak lagi punya aksi hapus: statusnya diatur switch (PATCH).
	for _, p := range []string{"/dataset", "/dataset/" + id, "/origins"} {
		resp, err := client.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		text := string(body)
		if !strings.Contains(text, "dlg-confirm") {
			t.Fatalf("%s tidak memuat dialog konfirmasi", p)
		}
		if !strings.Contains(text, "data-confirm-title=") {
			t.Fatalf("%s tidak punya aksi hapus lewat dialog", p)
		}
		if strings.Contains(text, `data-confirm="`) {
			t.Fatalf("%s masih memakai window.confirm", p)
		}
	}
}

// Setiap datatable wajib punya tombol refresh (data-dt-refresh) dan aksi satu baris.
func TestDatatableRefreshAndActions(t *testing.T) {
	srv, st, _, app := testServer(t)
	client := loginSession(t, srv)
	emb, err := store.EncodeEmbedding([]float32{1, 1, 1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CreatePerson("alice", "", [][]byte{emb})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertAPIKey("k", "abcdefgh", "1234", auth.HashAPIKey("abcdefgh1234")); err != nil {
		t.Fatal(err)
	}
	if err := app.settings.set("allowed_origins", "https://example.com"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"/dataset", "/dataset/" + id, "/api-keys", "/origins"} {
		resp, err := client.Get(srv.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		text := string(body)
		if !strings.Contains(text, "data-dt-refresh") {
			t.Fatalf("%s: tombol refresh wajib ada", p)
		}
		if !strings.Contains(text, `class="dt-action"`) {
			t.Fatalf("%s: aksi tidak dibungkus dt-action (bisa turun ke bawah)", p)
		}
		if p == "/api-keys" && strings.Contains(text, `class="dt-tools"`) && strings.Contains(text, "Buat API key") {
			t.Fatalf("%s: tombol add tidak boleh ada (form create sudah di atas)", p)
		}
		// tidak boleh ada form destructive di luar dt-action
		if strings.Contains(text, `<td class="col-action"><form`) {
			t.Fatalf("%s: form aksi di luar dt-action", p)
		}
		_ = p
	}
}

// Toolbar: ikon add/refresh di kiri field search.
func TestDatatableToolbarBeforeSearch(t *testing.T) {
	srv, _, _, _ := testServer(t)
	client := loginSession(t, srv)
	resp, err := client.Get(srv.URL + "/dataset")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	text := string(body)
	tools := strings.Index(text, `class="dt-tools"`)
	search := strings.Index(text, `class="dt-search"`)
	if tools < 0 || search < 0 {
		t.Fatalf("toolbar/search tidak ditemukan (tools=%d search=%d)", tools, search)
	}
	if tools > search {
		t.Fatal("dt-tools harus dirender sebelum dt-search (ikon di kiri search)")
	}
}

// Pesan sukses dan error form dirender sebagai toast reusable, bukan teks di halaman.
func TestFlashAndErrorBecomeToast(t *testing.T) {
	srv, _, _, _ := testServer(t)
	client := loginSession(t, srv)

	resp, err := client.Get(srv.URL + "/setting?saved=1")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	text := string(body)
	if !strings.Contains(text, `id="toast-stack"`) || !strings.Contains(text, "toast toast-ok") {
		t.Fatal("sukses save tidak memakai toast")
	}
	if strings.Contains(text, `class="flash"`) {
		t.Fatal("masih ada div.flash lama")
	}
	if !strings.Contains(text, "Settings saved") {
		t.Fatal("pesan sukses hilang")
	}

	resp, err = client.Get(srv.URL + "/setting?error=password")
	if err != nil {
		t.Fatal(err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	text = string(body)
	if !strings.Contains(text, "toast toast-error") {
		t.Fatal("error form tidak memakai toast")
	}
	if strings.Contains(text, `<p class="error">`) {
		t.Fatal("masih ada pesan error inline di halaman")
	}
}

// API key: prefix & suffix dipotong di backend, key penuh tidak pernah dikirim ke UI.
func TestAPIKeyListShowsOnlyPrefixSuffix(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	plain := "abcdef1234567890abcdef1234567890abcdef1234567890abcdef1234567890"
	prefix, suffix := plain[:8], plain[len(plain)-4:]
	id, err := st.InsertAPIKey("produksi", prefix, suffix, auth.HashAPIKey(plain))
	if err != nil {
		t.Fatal(err)
	}
	resp, getErr := client.Get(srv.URL + "/api-keys")
	if getErr != nil {
		t.Fatal(getErr)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	text := string(body)
	if !strings.Contains(text, prefix) || !strings.Contains(text, suffix) {
		t.Fatalf("prefix/suffix tidak tampil: prefix=%q suffix=%q", prefix, suffix)
	}
	if strings.Contains(text, plain) {
		t.Fatal("key penuh bocor ke halaman")
	}
	if !strings.Contains(text, ">Suffix<") {
		t.Fatal("kolom suffix tidak ada")
	}
	if strings.Contains(text, "Buat API key") {
		t.Fatal("tombol add tidak boleh ada di datatable API keys")
	}
	if !strings.Contains(text, "data-api-key-toggle") {
		t.Fatal("switch aktif/non-aktif tidak ada")
	}
	// delete (permanen) harus tetap ada berdampingan dengan switch
	if !strings.Contains(text, "/api-keys/"+id+"/delete") || !strings.Contains(text, "data-confirm-title=") {
		t.Fatal("tombol delete permanen tidak ada / tidak memakai dialog")
	}
}

// PATCH /api-keys/{id} menonaktifkan dan mengaktifkan kembali key.
func TestToggleAPIKey(t *testing.T) {
	srv, st, _, _ := testServer(t)
	client := loginSession(t, srv)
	key := "key-untuk-toggle-123456"
	id, err := st.InsertAPIKey("toggle", key[:8], key[len(key)-4:], auth.HashAPIKey(key))
	if err != nil {
		t.Fatal(err)
	}
	patch := func(active string) (int, map[string]any) {
		form := url.Values{"active": {active}}
		req, _ := http.NewRequest(http.MethodPatch, srv.URL+"/api-keys/"+id, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	code, out := patch("false")
	if code != http.StatusOK || out["active"] != false || out["status"] != "disabled" {
		t.Fatalf("nonaktifkan = %d %v", code, out)
	}
	// key non-aktif harus ditolak API
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/persons", http.NoBody)
	req.Header.Set("X-API-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("key non-aktif = %d", resp.StatusCode)
	}

	code, out = patch("true")
	if code != http.StatusOK || out["active"] != true || out["status"] != "active" {
		t.Fatalf("aktifkan = %d %v", code, out)
	}
	req, _ = http.NewRequest(http.MethodGet, srv.URL+"/api/v1/persons", http.NoBody)
	req.Header.Set("X-API-Key", key)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("key aktif = %d", resp.StatusCode)
	}

	// id tak dikenal → 404
	form := url.Values{"active": {"true"}}
	req, _ = http.NewRequest(http.MethodPatch, srv.URL+"/api-keys/tidak-ada", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("id tak dikenal = %d", resp.StatusCode)
	}
}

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

func multipartPairs(t *testing.T, a, b []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, data := range map[string][]byte{"image1": a, "image2": b} {
		fw, err := mw.CreateFormFile(name, name+".img")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(data)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func sideBySideJPEG(t *testing.T, paths ...string) []byte {
	t.Helper()
	imgs := make([]image.Image, 0, len(paths))
	width, height := 0, 0
	for _, p := range paths {
		f, err := os.Open(p) //nolint:gosec // fixture test
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		imgs = append(imgs, img)
		width += img.Bounds().Dx()
		if img.Bounds().Dy() > height {
			height = img.Bounds().Dy()
		}
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	x := 0
	for _, img := range imgs {
		draw.Draw(canvas, image.Rect(x, 0, x+img.Bounds().Dx(), img.Bounds().Dy()), img, image.Point{}, draw.Src)
		x += img.Bounds().Dx()
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func blankJPEG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 200)), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// oversizedPNG membuat header PNG valid berukuran 10000x5000 (50 MP) tanpa data piksel.
func oversizedPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 10000)
	binary.BigEndian.PutUint32(ihdr[4:], 5000)
	ihdr[8], ihdr[9] = 8, 2 // bit depth 8, truecolor
	writeChunk := func(typ string, data []byte) {
		var length [4]byte
		binary.BigEndian.PutUint32(length[:], uint32(len(data))) //nolint:gosec // chunk pendek
		buf.Write(length[:])
		buf.WriteString(typ)
		buf.Write(data)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(typ))
		_, _ = crc.Write(data)
		var sum [4]byte
		binary.BigEndian.PutUint32(sum[:], crc.Sum32())
		buf.Write(sum[:])
	}
	writeChunk("IHDR", ihdr)
	writeChunk("IEND", nil)
	return buf.Bytes()
}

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

func TestPlaygroundMaxPixels(t *testing.T) {
	srv, _, _, _ := testServer(t)
	client := loginSession(t, srv)
	big := oversizedPNG(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("image", "big.png")
	_, _ = fw.Write(big)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/playground", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", srv.URL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusSeeOther || !strings.Contains(loc, "image+is+too+large") {
		t.Fatalf("playground >40MP = %d %q", resp.StatusCode, loc)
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

func mustCIDR(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// rotateCCW membuat salinan gambar diputar 90° berlawanan arah jarum jam.
func rotateCCW(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			dst.Set(y, w-1-x, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func withExifOrientation(t *testing.T, raw []byte, o uint16) []byte {
	t.Helper()
	tiff := make([]byte, 0, 32)
	tiff = append(tiff, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0)
	entry := make([]byte, 12)
	binary.LittleEndian.PutUint16(entry[0:], 0x0112)
	binary.LittleEndian.PutUint16(entry[2:], 3)
	binary.LittleEndian.PutUint32(entry[4:], 1)
	binary.LittleEndian.PutUint16(entry[8:], o)
	tiff = append(tiff, entry...)
	tiff = append(tiff, 0, 0, 0, 0)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := make([]byte, 0, 4+len(payload))
	seg = append(seg, 0xff, 0xe1, 0, 0)
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2)) //nolint:gosec // payload test kecil
	seg = append(seg, payload...)
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg...)
	out = append(out, raw[2:]...)
	return out
}

func TestIdentifyHonorsExifOrientation(t *testing.T) {
	srv, _, key, _ := testServer(t)
	raw, err := os.ReadFile(filepath.Join(root, "uji", "raffi-ahmad-3.jpg")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	origW, origH := img.Bounds().Dx(), img.Bounds().Dy()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, rotateCCW(img), &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	rotated := withExifOrientation(t, buf.Bytes(), 6)

	// Enroll dengan gambar asli supaya identify punya pembanding.
	var enroll bytes.Buffer
	mw := multipart.NewWriter(&enroll)
	_ = mw.WriteField("name", "raffi-exif")
	fw, _ := mw.CreateFormFile("image", "raffi.jpg")
	_, _ = fw.Write(raw)
	_ = mw.Close()
	ereq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/persons", &enroll)
	ereq.Header.Set("Content-Type", mw.FormDataContentType())
	ereq.Header.Set("X-API-Key", key)
	eresp, err := http.DefaultClient.Do(ereq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = eresp.Body.Close() }()
	if eresp.StatusCode != http.StatusCreated {
		t.Fatalf("enroll = %d", eresp.StatusCode)
	}

	post := func(path string) (int, []byte) {
		t.Helper()
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		fw, _ := mw.CreateFormFile("image", "rotated.jpg")
		_, _ = fw.Write(rotated)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, &body)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-API-Key", key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	code, body := post("/api/v1/identify")
	if code != http.StatusOK || !strings.Contains(string(body), `"status":"MATCH"`) {
		t.Fatalf("identify EXIF = %d %s", code, body)
	}

	code, body = post("/api/v1/identify/faces")
	if code != http.StatusOK {
		t.Fatalf("identify/faces EXIF = %d %s", code, body)
	}
	var res dto.FacesResponse
	if err := json.Unmarshal(body, &res); err != nil {
		t.Fatal(err)
	}
	// Gambar tersimpan diputar 90° CCW + EXIF 6 → Normalize memutar balik ke upright.
	if res.Width != origW || res.Height != origH {
		t.Fatalf("dimensi = %dx%d, want %dx%d", res.Width, res.Height, origW, origH)
	}
	if len(res.Faces) != 1 || res.Faces[0].Status != "MATCH" {
		t.Fatalf("faces = %+v", res.Faces)
	}
	b := res.Faces[0].Box
	if b.X < 0 || b.Y < 0 || b.X+b.W > res.Width || b.Y+b.H > res.Height {
		t.Fatalf("box di luar frame: %+v (%dx%d)", b, res.Width, res.Height)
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

func TestMetricsCounters(t *testing.T) {
	srv, _, key, _ := testServer(t)
	img, err := os.ReadFile(filepath.Join(root, "uji", "raffi-ahmad-3.jpg")) //nolint:gosec // fixture
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("image", "face.jpg")
	_, _ = fw.Write(img)
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/identify/faces", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-API-Key", key)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()

	mreq, _ := http.NewRequest(http.MethodGet, srv.URL+"/metrics", http.NoBody)
	mreq.Header.Set("X-API-Key", key)
	mresp, err := http.DefaultClient.Do(mreq)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = mresp.Body.Close() }()
	body, _ := io.ReadAll(mresp.Body)
	text := string(body)
	for _, want := range []string{"http_requests_total{method=", "identify_faces_total", "db_errors_total", `route="/api/v1/identify/faces"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("metrics tidak memuat %q", want)
		}
	}
	if strings.Contains(text, "raffi-ahmad") || strings.Contains(text, "Raffi") {
		t.Fatal("metrics tidak boleh memuat nama person")
	}
}
