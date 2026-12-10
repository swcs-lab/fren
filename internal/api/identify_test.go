package api

import (
	"bytes"
	"encoding/json"
	"image/jpeg"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sawang-face-recognition/internal/api/dto"
)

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
