package store

import (
	"database/sql"
	_ "modernc.org/sqlite"
	"os"
	"path/filepath"
	"testing"
)

// TestMigrateV3ToV4 memastikan DB skema v3 lama dapat dimigrasi ke v4 tanpa kehilangan data.
func TestMigrateV3ToV4(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "database", "face.db")
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o750); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+dbPath)
	if err != nil {
		t.Fatal(err)
	}
	v3 := `
CREATE TABLE persons (id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE, photo TEXT, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE vectors (id TEXT PRIMARY KEY, person_id TEXT NOT NULL REFERENCES persons(id) ON DELETE CASCADE, embedding BLOB NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE api_keys (id TEXT PRIMARY KEY, name TEXT NOT NULL, prefix TEXT NOT NULL, suffix TEXT NOT NULL DEFAULT '', hash TEXT NOT NULL UNIQUE, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP, last_used_at DATETIME, revoked_at DATETIME);
CREATE TABLE identify_reviews (id TEXT PRIMARY KEY, person_id TEXT NOT NULL REFERENCES persons(id) ON DELETE CASCADE, distance REAL NOT NULL CHECK (distance > 0), photo_path TEXT NOT NULL, box_json TEXT NOT NULL, embedding BLOB NOT NULL, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE identify_log (id INTEGER PRIMARY KEY AUTOINCREMENT, person_id TEXT REFERENCES persons(id) ON DELETE SET NULL, distance REAL NOT NULL, status TEXT NOT NULL, source TEXT NOT NULL, request_id TEXT NOT NULL DEFAULT '', created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL, updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP);
INSERT INTO persons(id,name,photo) VALUES('p1','alice','photos/a.jpg');
INSERT INTO vectors(id,person_id,embedding) VALUES('v1','p1',x'00');
INSERT INTO identify_log(person_id,distance,status,source,request_id) VALUES('p1',0.2,'MATCH','api','r1');
INSERT INTO settings(key,value) VALUES('match_threshold','0.5');
PRAGMA user_version = 3;`
	if _, err := db.Exec(v3); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	st, err := Open(dbPath, filepath.Join(dir, "photos"), filepath.Join(dir, "models"))
	if err != nil {
		t.Fatalf("migrasi: %v", err)
	}
	defer func() { _ = st.Close() }()

	var version int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != 4 {
		t.Fatalf("user_version = %d, err=%v", version, err)
	}
	if p, err := st.GetPerson("p1"); err != nil || p.Name != "alice" {
		t.Fatalf("person hilang: %+v %v", p, err)
	}
	if got := st.GetSetting("match_threshold", ""); got != "0.5" {
		t.Fatalf("setting hilang: %q", got)
	}
	var apiKeyID, reviewID sql.NullString
	if err := st.db.QueryRow(`SELECT api_key_id, review_id FROM identify_logs`).Scan(&apiKeyID, &reviewID); err != nil {
		t.Fatalf("identify_logs baru: %v", err)
	}
	var fk int
	if err := st.db.QueryRow(`SELECT count(*) FROM pragma_table_info('identify_reviews') WHERE name='person_id'`).Scan(&fk); err != nil || fk != 1 {
		t.Fatal("identify_reviews person_id hilang")
	}
}
