package main

import (
	"database/sql"
	"os"
	"strings"
	"testing"

	"sawang-face-recognition/internal/config"
	"sawang-face-recognition/internal/store"
)

func TestPersonFromFile(t *testing.T) {
	cases := map[string]string{
		"dataset/maudy-ayunda-1.jpg": "maudy-ayunda",
		"nagita-slavina-2.jpeg":      "nagita-slavina",
		"person-2-photo.jpg":         "person-2-photo",
		"no-number.jpg":              "no-number",
	}
	for in, want := range cases {
		if got := personFromFile(in); got != want {
			t.Errorf("personFromFile(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCLIGuard(t *testing.T) {
	cases := []struct {
		docker string
		args   []string
		want   bool
	}{
		{"true", []string{"vector", "x.png"}, true},
		{"true", []string{"learn", "dataset"}, true},
		{"true", []string{"test", "uji"}, true},
		{"true", []string{"healthcheck"}, false},
		{"true", []string{"serve"}, false},
		{"false", []string{"vector", "x.png"}, false},
		{"false", nil, false},
	}
	for _, c := range cases {
		if got := cliBlocked(c.docker, c.args); got != c.want {
			t.Errorf("cliBlocked(%q,%v)=%v want %v", c.docker, c.args, got, c.want)
		}
	}
}

func testConfig(t *testing.T) *config.Config {
	t.Helper()
	return &config.Config{StorageDir: t.TempDir(), Port: "0", JWTSecret: "test-secret", AppEnv: "development"}
}

func TestBackupAndRestore(t *testing.T) {
	cfg := testConfig(t)
	st, err := store.Open(cfg.DatabasePath(), cfg.PhotosDir(), cfg.ModelsDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreatePerson("alice", "", nil); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()

	backupDir := cfg.StorageDir + "/backup/snap"
	if err := cmdBackup(cfg, []string{backupDir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backupDir + "/face.db"); err != nil {
		t.Fatalf("face.db tidak ada: %v", err)
	}
	if _, err := os.Stat(backupDir + "/models"); err == nil {
		t.Fatal("models/ tidak boleh ikut backup")
	}
	if v, err := dbUserVersion(backupDir + "/face.db"); err != nil || v != store.SchemaVersion() {
		t.Fatalf("user_version backup = %d %v", v, err)
	}

	// Tanpa --force dan storage berisi -> ditolak.
	if err := cmdRestore(cfg, []string{"restore", backupDir}); err == nil || !strings.Contains(err.Error(), "--force") {
		t.Fatalf("restore tanpa force = %v", err)
	}

	// Backup dengan skema lebih baru -> ditolak.
	newer := t.TempDir()
	if err := copyFile(backupDir+"/face.db", newer+"/face.db"); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", newer+"/face.db")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if err := cmdRestore(cfg, []string{"restore", newer, "--force"}); err == nil || !strings.Contains(err.Error(), "lebih baru") {
		t.Fatalf("restore skema baru = %v", err)
	}

	// --force memulihkan data.
	if err := cmdRestore(cfg, []string{"restore", backupDir, "--force"}); err != nil {
		t.Fatal(err)
	}
	st2, err := store.Open(cfg.DatabasePath(), cfg.PhotosDir(), cfg.ModelsDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st2.Close() }()
	list, total, err := st2.ListPersons(1, 10, "")
	if err != nil || total != 1 || list[0].Name != "alice" {
		t.Fatalf("data setelah restore = %v total=%d err=%v", list, total, err)
	}
}

func TestRestoreWithoutBackup(t *testing.T) {
	cfg := testConfig(t)
	if err := cmdRestore(cfg, []string{"restore", t.TempDir()}); err == nil {
		t.Fatal("restore tanpa face.db harus gagal")
	}
}
