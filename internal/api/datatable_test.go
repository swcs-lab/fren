package api

import (
	"io"
	"strings"
	"testing"

	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/store"
)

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
