package api

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
