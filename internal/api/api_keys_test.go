package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"sawang-face-recognition/internal/auth"
)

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
