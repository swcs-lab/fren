// Package store menyimpan semua state di SQLite.
package store

import (
	"database/sql"
	"errors"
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

var ErrNotFound = domain.ErrNotFound

// Snapshot menulis salinan konsisten DB ke dest (VACUUM INTO, dest belum ada).
func (s *Store) Snapshot(dest string) error {
	_, err := s.db.Exec(`VACUUM INTO '` + strings.ReplaceAll(dest, "'", "''") + `'`)
	return err
}

// SchemaVersion mengembalikan versi skema yang didukung binary ini.
func SchemaVersion() int { return schemaVersion }
