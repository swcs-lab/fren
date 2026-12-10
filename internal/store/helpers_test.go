package store

import (
	"path/filepath"
	"testing"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	st, err := Open(filepath.Join(dir, "db", "face.db"), filepath.Join(dir, "photos"), filepath.Join(dir, "models"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func enc(t *testing.T, v float32) []byte {
	t.Helper()
	b, err := EncodeEmbedding([]float32{v, v, v})
	if err != nil {
		t.Fatal(err)
	}
	return b
}
