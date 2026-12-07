// Package models meng-embed model dlib baseline (v0).
// go-face membutuhkan file di disk, jadi isinya diekstrak ke storage/models/_embedded saat start.
package models

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed *.dat
var FS embed.FS

// EnsureDir mengekstrak model embedded ke dir (kalau belum ada) dan mengembalikan dir.
func EnsureDir(dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", err
	}
	entries, err := fs.ReadDir(FS, ".")
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		target := filepath.Join(dir, e.Name())
		if _, err := os.Stat(target); err == nil {
			continue
		}
		data, err := FS.ReadFile(e.Name())
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return "", err
		}
	}
	return dir, nil
}
