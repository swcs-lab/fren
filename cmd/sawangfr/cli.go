package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"sawang-face-recognition/internal/config"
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

// backup copies face.db + photos/ into a timestamped folder (models/ is embedded).
func cmdBackup(cfg *config.Config, args []string) error {
	dir := filepath.Join(cfg.StorageDir, "backup", time.Now().Format("2006-01-02T15-04-05"))
	if len(args) > 0 && args[0] != "" {
		dir = args[0]
	}
	if err := os.MkdirAll(dir, 0o750); err != nil { //nolint:gosec // path dari argumen CLI
		return err
	}
	st, err := store.Open(cfg.DatabasePath(), cfg.PhotosDir(), cfg.ModelsDir())
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	dbDest := filepath.Join(dir, "face.db")
	_ = os.Remove(dbDest) //nolint:gosec // path backup dari admin
	if err := st.Snapshot(dbDest); err != nil {
		return err
	}
	if err := copyTree(cfg.PhotosDir(), filepath.Join(dir, "photos")); err != nil {
		return err
	}
	fmt.Printf("backup: %s\n", dir)
	return nil
}

// restore replaces storage/ with a backup; refuses while the server runs.
func cmdRestore(cfg *config.Config, args []string) error {
	if len(args) < 2 {
		return errors.New("usage: sawangfr restore <dir> [--force]")
	}
	src := args[1]
	force := false
	for _, a := range args[2:] {
		if a == "--force" {
			force = true
		}
	}
	if serverUp(cfg.Port) {
		return errors.New("server is running on port " + cfg.Port + "; stop it before restore")
	}
	if entries, err := os.ReadDir(cfg.StorageDir); err == nil && len(entries) > 0 && !force {
		return errors.New("storage is not empty; use --force to overwrite")
	}
	srcDB := filepath.Join(src, "face.db")
	version, err := dbUserVersion(srcDB)
	if err != nil {
		return fmt.Errorf("backup face.db tidak valid: %w", err)
	}
	if version > store.SchemaVersion() {
		return fmt.Errorf("backup schema v%d lebih baru dari binary (v%d)", version, store.SchemaVersion())
	}
	destDB := cfg.DatabasePath()
	for _, p := range []string{destDB, destDB + "-wal", destDB + "-shm"} {
		_ = os.Remove(p)
	}
	if err := os.MkdirAll(filepath.Dir(destDB), 0o750); err != nil {
		return err
	}
	if err := copyFile(srcDB, destDB); err != nil {
		return err
	}
	srcPhotos := filepath.Join(src, "photos")
	if _, err := os.Stat(srcPhotos); err == nil { //nolint:gosec // path backup dari admin
		if err := os.RemoveAll(cfg.PhotosDir()); err != nil {
			return err
		}
		if err := copyTree(srcPhotos, cfg.PhotosDir()); err != nil {
			return err
		}
	}
	fmt.Printf("restore: %s -> %s (schema v%d)\n", src, cfg.StorageDir, version)
	return nil
}

func serverUp(port string) bool {
	client := &http.Client{Timeout: time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/api/v1/health")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func dbUserVersion(path string) (int, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return 0, err
	}
	defer func() { _ = db.Close() }()
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return 0, err
	}
	return v, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src) //nolint:gosec // path dari argumen CLI backup
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.Create(dst) //nolint:gosec // path dibuat server
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func copyTree(src, dst string) error {
	if _, err := os.Stat(src); err != nil { //nolint:gosec // path backup dari admin
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(dst, 0o750); err != nil { //nolint:gosec // path dibuat server
		return err
	}
	return os.CopyFS(dst, os.DirFS(src))
}
