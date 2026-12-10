// Package store menyimpan semua state di SQLite.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/viant/sqlite-vec/engine"

	"sawang-face-recognition/internal/domain"
)

type (
	Person         = domain.Person
	Vector         = domain.Vector
	Review         = domain.Review
	IdentifyLog    = domain.IdentifyLog
	Match          = domain.Match
	Stats          = domain.Stats
	VectorPair     = domain.VectorPair
	RecentIdentify = domain.RecentIdentify
	Activity       = domain.Activity
)

const schemaVersion = 4

// Review adalah kandidat training: satu wajah MATCH beserta fotonya.
// Baris dihapus setelah diputuskan Ya/Tidak (bukan ditandai).

// countedDB menghitung error DB untuk metrik db_errors_total.
type countedDB struct {
	*sql.DB
	errs atomic.Int64
}

type countedRow struct {
	*sql.Row
	errs *atomic.Int64
}

func (r *countedRow) Scan(dest ...any) error {
	err := r.Row.Scan(dest...)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		r.errs.Add(1)
	}
	return err
}

func (d *countedDB) Query(query string, args ...any) (*sql.Rows, error) {
	rows, err := d.DB.Query(query, args...)
	if err != nil {
		d.errs.Add(1)
	}
	return rows, err
}

func (d *countedDB) QueryRow(query string, args ...any) *countedRow {
	return &countedRow{Row: d.DB.QueryRow(query, args...), errs: &d.errs}
}

func (d *countedDB) Exec(query string, args ...any) (sql.Result, error) {
	res, err := d.DB.Exec(query, args...)
	if err != nil {
		d.errs.Add(1)
	}
	return res, err
}

func (d *countedDB) Begin() (*sql.Tx, error) {
	tx, err := d.DB.Begin()
	if err != nil {
		d.errs.Add(1)
	}
	return tx, err
}

type Store struct {
	db *countedDB
}

// DBErrors mengembalikan jumlah error DB sejak proses start.
func (s *Store) DBErrors() int64 { return s.db.errs.Load() }

// Open membuka DB, membuat folder, dan menjalankan migrasi.
func Open(dbPath, photosDir, modelsDir string) (*Store, error) {
	for _, dir := range []string{filepath.Dir(dbPath), photosDir, modelsDir} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, err
		}
	}
	if err := engine.RegisterVectorFunctions(nil); err != nil {
		return nil, err
	}
	db, err := engine.Open("file:" + dbPath + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: &countedDB{DB: db}}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	var v int
	if err := s.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return err
	}
	if v >= schemaVersion {
		return nil
	}
	var tables int
	if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='persons'`).Scan(&tables); err != nil {
		return err
	}
	if tables == 0 {
		return s.createSchema()
	}
	return s.migrateLegacy()
}

const schemaV4 = `
CREATE TABLE IF NOT EXISTS persons (
  id VARCHAR(36) PRIMARY KEY,
  name VARCHAR(64) NOT NULL UNIQUE COLLATE NOCASE,
  photo VARCHAR(255),
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_insert_review_at DATETIME
);
CREATE TABLE IF NOT EXISTS vectors (
  id VARCHAR(36) PRIMARY KEY,
  person_id VARCHAR(36) NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
  embedding BLOB NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS api_keys (
  id VARCHAR(36) PRIMARY KEY,
  name VARCHAR(64) NOT NULL,
  prefix VARCHAR(8) NOT NULL,
  suffix VARCHAR(4) NOT NULL DEFAULT '',
  hash VARCHAR(64) NOT NULL UNIQUE,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  last_used_at DATETIME,
  revoked_at DATETIME
);
CREATE TABLE IF NOT EXISTS identify_reviews (
  id VARCHAR(36) PRIMARY KEY,
  person_id VARCHAR(36) REFERENCES persons(id) ON DELETE CASCADE,
  distance REAL NOT NULL CHECK (distance > 0),
  photo_path VARCHAR(255) NOT NULL,
  box_json VARCHAR(255) NOT NULL,
  embedding BLOB NOT NULL,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS identify_logs (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  person_id VARCHAR(36) REFERENCES persons(id) ON DELETE SET NULL,
  api_key_id VARCHAR(36) REFERENCES api_keys(id) ON DELETE SET NULL,
  review_id VARCHAR(36) REFERENCES identify_reviews(id) ON DELETE SET NULL,
  distance REAL NOT NULL,
  status VARCHAR(16) NOT NULL,
  source VARCHAR(16) NOT NULL,
  request_id VARCHAR(64) NOT NULL DEFAULT '',
  request TEXT,
  response TEXT,
  created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE TABLE IF NOT EXISTS settings (
  key TEXT PRIMARY KEY,
  value TEXT NOT NULL,
  updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS vectors_person_id ON vectors(person_id);
CREATE INDEX IF NOT EXISTS identify_reviews_created ON identify_reviews(created_at);
CREATE INDEX IF NOT EXISTS identify_logs_created ON identify_logs(created_at);
CREATE INDEX IF NOT EXISTS identify_logs_api_key ON identify_logs(api_key_id);
CREATE INDEX IF NOT EXISTS identify_logs_review ON identify_logs(review_id);
`

func (s *Store) createSchema() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(schemaV4); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) migrateLegacy() error {
	if _, err := s.db.Exec(`PRAGMA foreign_keys=OFF`); err != nil {
		return err
	}
	defer func() { _, _ = s.db.Exec(`PRAGMA foreign_keys=ON`) }()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	exists := func(name string) (bool, error) {
		var n int
		err := tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, name).Scan(&n)
		return n > 0, err
	}
	hasColumn := func(table, col string) (bool, error) {
		var n int
		err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE name=?`, table, col).Scan(&n)
		return n > 0, err
	}

	// Bangun semua tabel v4 dengan akhiran sementara agar nama final tidak bentrok.
	tmp := strings.NewReplacer(
		"CREATE TABLE IF NOT EXISTS persons", "CREATE TABLE persons__v4",
		"CREATE TABLE IF NOT EXISTS vectors", "CREATE TABLE vectors__v4",
		"CREATE TABLE IF NOT EXISTS api_keys", "CREATE TABLE api_keys__v4",
		"CREATE TABLE IF NOT EXISTS identify_reviews", "CREATE TABLE identify_reviews__v4",
		"CREATE TABLE IF NOT EXISTS identify_logs", "CREATE TABLE identify_logs__v4",
		"CREATE TABLE IF NOT EXISTS settings", "CREATE TABLE settings__v4",
	)
	var createOnly []string
	for _, stmt := range strings.Split(schemaV4, ";") {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" || !strings.HasPrefix(stmt, "CREATE TABLE") {
			continue
		}
		createOnly = append(createOnly, tmp.Replace(stmt))
	}
	for _, stmt := range createOnly {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migrate v4: create: %w", err)
		}
	}

	// Salin data dari skema lama (v1/v3). Kolom baru diisi NULL/default.
	if ok, err := exists("persons"); err != nil {
		return err
	} else if ok {
		if _, err := tx.Exec(`INSERT INTO persons__v4(id,name,photo,created_at,last_insert_review_at)
			SELECT id,name,photo,created_at,NULL FROM persons`); err != nil {
			return fmt.Errorf("migrate v4: persons: %w", err)
		}
	}
	if ok, err := exists("vectors"); err != nil {
		return err
	} else if ok {
		if _, err := tx.Exec(`INSERT INTO vectors__v4(id,person_id,embedding,created_at)
			SELECT id,person_id,embedding,created_at FROM vectors`); err != nil {
			return fmt.Errorf("migrate v4: vectors: %w", err)
		}
	}
	if ok, err := exists("api_keys"); err != nil {
		return err
	} else if ok {
		suffix := `''`
		if has, err := hasColumn("api_keys", "suffix"); err != nil {
			return err
		} else if has {
			suffix = `COALESCE(suffix,'')`
		}
		if _, err := tx.Exec(`INSERT INTO api_keys__v4(id,name,prefix,suffix,hash,created_at,last_used_at,revoked_at)
			SELECT id,name,prefix,` + suffix + `,hash,created_at,last_used_at,revoked_at FROM api_keys`); err != nil {
			return fmt.Errorf("migrate v4: api_keys: %w", err)
		}
	}
	if ok, err := exists("identify_reviews"); err != nil {
		return err
	} else if ok {
		if _, err := tx.Exec(`INSERT INTO identify_reviews__v4(id,person_id,distance,photo_path,box_json,embedding,created_at)
			SELECT id,person_id,distance,photo_path,box_json,embedding,created_at FROM identify_reviews`); err != nil {
			return fmt.Errorf("migrate v4: reviews: %w", err)
		}
	}
	// Skema lama memakai nama tunggal identify_log.
	oldLogs := ""
	if ok, err := exists("identify_log"); err != nil {
		return err
	} else if ok {
		oldLogs = "identify_log"
	} else if ok, err := exists("identify_logs"); err != nil {
		return err
	} else if ok {
		oldLogs = "identify_logs"
	}
	if oldLogs != "" {
		if _, err := tx.Exec(`INSERT INTO identify_logs__v4(id,person_id,distance,status,source,request_id,created_at)
			SELECT id,person_id,distance,status,source,request_id,created_at FROM ` + oldLogs); err != nil {
			return fmt.Errorf("migrate v4: logs: %w", err)
		}
	}
	if ok, err := exists("settings"); err != nil {
		return err
	} else if ok {
		if _, err := tx.Exec(`INSERT INTO settings__v4(key,value,updated_at) SELECT key,value,updated_at FROM settings`); err != nil {
			return fmt.Errorf("migrate v4: settings: %w", err)
		}
	}

	// Hapus tabel lama lalu ganti nama tabel v4 ke nama final.
	for _, name := range []string{"identify_logs", "identify_reviews", "vectors", "api_keys", "persons", "settings"} {
		if ok, err := exists(name); err != nil {
			return err
		} else if ok {
			if _, err := tx.Exec(`DROP TABLE ` + name); err != nil {
				return fmt.Errorf("migrate v4: drop %s: %w", name, err)
			}
		}
	}
	for _, name := range []string{"persons", "vectors", "api_keys", "identify_reviews", "identify_logs", "settings"} {
		if _, err := tx.Exec(`ALTER TABLE ` + name + `__v4 RENAME TO ` + name); err != nil {
			return fmt.Errorf("migrate v4: rename %s: %w", name, err)
		}
	}
	for _, stmt := range []string{
		`CREATE INDEX IF NOT EXISTS vectors_person_id ON vectors(person_id)`,
		`CREATE INDEX IF NOT EXISTS identify_reviews_created ON identify_reviews(created_at)`,
		`CREATE INDEX IF NOT EXISTS identify_logs_created ON identify_logs(created_at)`,
		`CREATE INDEX IF NOT EXISTS identify_logs_api_key ON identify_logs(api_key_id)`,
		`CREATE INDEX IF NOT EXISTS identify_logs_review ON identify_logs(review_id)`,
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("migrate v4: index: %w", err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}

// ---------- settings ----------

var ErrNotFound = domain.ErrNotFound

// Snapshot menulis salinan konsisten DB ke dest (VACUUM INTO, dest belum ada).
func (s *Store) Snapshot(dest string) error {
	_, err := s.db.Exec(`VACUUM INTO '` + strings.ReplaceAll(dest, "'", "''") + `'`)
	return err
}

// SchemaVersion mengembalikan versi skema yang didukung binary ini.
func SchemaVersion() int { return schemaVersion }
