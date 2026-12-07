package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
)

func personFromFile(path string) string {
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if i := strings.LastIndex(name, "-"); i > 0 && isDigits(name[i+1:]) {
		return name[:i]
	}
	return name
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

func imageFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		switch strings.ToLower(filepath.Ext(e.Name())) {
		case ".jpg", ".jpeg", ".png":
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

func cmdVector(rec *face.Recognizer, path string) error {
	data, _, _, err := face.DecodeFile(path)
	if err != nil {
		return err
	}
	det, err := rec.DetectSingle(data)
	if err != nil {
		return err
	}
	out, err := json.Marshal(det.Descriptor[:])
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(out, '\n'))
	return err
}

func cmdLearn(rec *face.Recognizer, st *store.Store, cfg storageDirs, dir string) error {
	files, err := imageFiles(dir)
	if err != nil {
		return err
	}
	for _, file := range files {
		name := personFromFile(file)
		data, _, _, err := face.DecodeFile(file)
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		det, err := rec.DetectSingle(data)
		if err != nil {
			return fmt.Errorf("%s: wajah harus tepat 1", file)
		}
		emb, err := store.EncodeEmbedding(det.Descriptor[:])
		if err != nil {
			return err
		}
		if p, err := st.PersonByName(name); err == nil {
			if err := st.AddVectors(p.ID, [][]byte{emb}); err != nil {
				return err
			}
			continue
		}
		photo := filepath.Join(cfg.photos, uuid.Must(uuid.NewV7()).String()+".jpg")
		if err := os.WriteFile(photo, data, 0o600); err != nil { //nolint:gosec // path dibuat server
			return err
		}
		if _, err := st.CreatePerson(name, photo, [][]byte{emb}); err != nil {
			_ = os.Remove(photo)
			return err
		}
	}
	fmt.Printf("learned %d files\n", len(files))
	return nil
}

func cmdTest(rec *face.Recognizer, st *store.Store, dir string) error {
	files, err := imageFiles(dir)
	if err != nil {
		return err
	}
	passed := 0
	for _, file := range files {
		data, _, _, err := face.DecodeFile(file)
		if err != nil {
			fmt.Printf("%s ERROR %v\n", file, err)
			continue
		}
		det, err := rec.DetectSingle(data)
		if err != nil {
			fmt.Printf("%s ERROR wajah != 1\n", file)
			continue
		}
		emb, _ := store.EncodeEmbedding(det.Descriptor[:])
		m, err := st.Nearest(emb)
		if err != nil {
			fmt.Printf("%s ERROR tidak ada vektor\n", file)
			continue
		}
		want := personFromFile(file)
		verdict := "PASS"
		if m.Name != want {
			verdict = "FAIL (expected " + want + ")"
		} else {
			passed++
		}
		fmt.Printf("%s -> %s d=%.3f %s\n", file, m.Name, m.Distance, verdict)
	}
	fmt.Printf("\n%d/%d correct\n", passed, len(files))
	if passed != len(files) {
		return errors.New("regression failed")
	}
	return nil
}

type storageDirs struct{ photos, models string }
