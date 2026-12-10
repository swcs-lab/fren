package store

import (
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestAPIKeys(t *testing.T) {
	st := openTest(t)
	h := uuid.NewString()
	if _, err := st.InsertAPIKey("k", "abcdefgh", "wxyz", h); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindAPIKey(h); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindAPIKey("nope"); err == nil {
		t.Fatal("key salah harus not found")
	}
}

func TestDeleteAPIKey(t *testing.T) {
	st := openTest(t)
	h := uuid.NewString()
	id, err := st.InsertAPIKey("k", "abcdefgh", "wxyz", h)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteAPIKey(id); err != nil {
		t.Fatal(err)
	}
	if _, err := st.FindAPIKey(h); err == nil {
		t.Fatal("key terhapus masih bisa dipakai")
	}
	if err := st.DeleteAPIKey(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("hapus ulang = %v", err)
	}
}
