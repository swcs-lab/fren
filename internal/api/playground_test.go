package api

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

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
