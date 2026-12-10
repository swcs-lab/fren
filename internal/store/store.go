// Package store menyimpan semua state di SQLite (persons, vectors, reviews, api_keys, logs, settings).
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/viant/sqlite-vec/engine"
	"github.com/viant/sqlite-vec/vector"
)

const schemaVersion = 4

type Person struct {
	ID        string
	Name      string
	Photo     string
	Vectors   int
	Matches   int
	CreatedAt time.Time
}

type Vector struct {
	ID        string
	PersonID  string
	Embedding []byte
}

// Review adalah kandidat training: satu wajah MATCH beserta fotonya.
// Baris dihapus setelah diputuskan Ya/Tidak (bukan ditandai).
type Review struct {
	ID        string
	PersonID  string
	Person    string
	Distance  float64
	PhotoPath string
	BoxJSON   string
	Embedding []byte
	CreatedAt time.Time
}

type APIKey struct {
	ID         string
	Name       string
	Prefix     string
	Suffix     string
	Hash       string
	CreatedAt  time.Time
	LastUsedAt sql.NullTime
	RevokedAt  sql.NullTime
}

type Match struct {
	PersonID string
	Name     string
	Distance float64
}

type Stats struct {
	Persons    int
	Vectors    int
	Identifies int
	PerPerson  []struct {
		Name    string
		Vectors int
	}
	Match7d   int
	Unknown7d int
}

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

func (s *Store) Settings() (map[string]string, error) {
	rows, err := s.db.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value, updated_at) VALUES(?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value, updated_at=CURRENT_TIMESTAMP`, key, value)
	return err
}

func (s *Store) GetSetting(key, def string) string {
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v); err != nil || v == "" {
		return def
	}
	return v
}

// ---------- persons & vectors ----------

func (s *Store) CreatePerson(name, photo string, embeddings [][]byte) (string, error) {
	id := uuid.Must(uuid.NewV7()).String()
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`INSERT INTO persons(id, name, photo) VALUES(?, ?, ?)`, id, name, photo); err != nil {
		return "", err
	}
	for _, e := range embeddings {
		if _, err := tx.Exec(`INSERT INTO vectors(id, person_id, embedding) VALUES(?, ?, ?)`,
			uuid.Must(uuid.NewV7()).String(), id, e); err != nil {
			return "", err
		}
	}
	return id, tx.Commit()
}

func (s *Store) AddVectors(personID string, embeddings [][]byte) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, e := range embeddings {
		if _, err := tx.Exec(`INSERT INTO vectors(id, person_id, embedding) VALUES(?, ?, ?)`,
			uuid.Must(uuid.NewV7()).String(), personID, e); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) DeletePerson(id string) (photo string, err error) {
	err = s.db.QueryRow(`SELECT COALESCE(photo,'') FROM persons WHERE id=?`, id).Scan(&photo)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec(`DELETE FROM persons WHERE id=?`, id)
	return photo, err
}

// DeleteVector menghapus satu vektor milik person tertentu.
func (s *Store) DeleteVector(personID, vectorID string) error {
	res, err := s.db.Exec(`DELETE FROM vectors WHERE id=? AND person_id=?`, vectorID, personID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) ListPersons(page, size int, q string) ([]Person, int, error) {
	where, args := "", []any{}
	if q != "" {
		where = ` WHERE name LIKE ?`
		args = append(args, "%"+q+"%")
	}
	var total int
	if err := s.db.QueryRow(`SELECT count(*) FROM persons`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	//nolint:gosec // where hanya berisi fragmen konstan, nilai lewat placeholder
	rows, err := s.db.Query(`SELECT p.id, p.name, COALESCE(p.photo,''), p.created_at,
		(SELECT count(*) FROM vectors v WHERE v.person_id=p.id),
		(SELECT count(*) FROM identify_logs l WHERE l.person_id=p.id AND l.status='MATCH')
		FROM persons p`+where+` ORDER BY p.name LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	var out []Person
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.Name, &p.Photo, &p.CreatedAt, &p.Vectors, &p.Matches); err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// RenamePerson mengganti nama; duplikat (case-insensitive) ditolak UNIQUE.
func (s *Store) RenamePerson(id, name string) error {
	res, err := s.db.Exec(`UPDATE persons SET name=? WHERE id=?`, name, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) PersonByName(name string) (Person, error) {
	var p Person
	err := s.db.QueryRow(`SELECT p.id, p.name, COALESCE(p.photo,''), p.created_at,
		(SELECT count(*) FROM vectors v WHERE v.person_id=p.id) FROM persons p WHERE p.name=?`, name).
		Scan(&p.ID, &p.Name, &p.Photo, &p.CreatedAt, &p.Vectors)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *Store) GetPerson(id string) (Person, error) {
	var p Person
	err := s.db.QueryRow(`SELECT p.id, p.name, COALESCE(p.photo,''), p.created_at,
		(SELECT count(*) FROM vectors v WHERE v.person_id=p.id),
		(SELECT count(*) FROM identify_logs l WHERE l.person_id=p.id AND l.status='MATCH')
		FROM persons p WHERE p.id=?`, id).
		Scan(&p.ID, &p.Name, &p.Photo, &p.CreatedAt, &p.Vectors, &p.Matches)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *Store) PersonVectors(id string) ([]Vector, error) {
	rows, err := s.db.Query(`SELECT id, person_id, embedding FROM vectors WHERE person_id=? ORDER BY created_at`, id)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Vector
	for rows.Next() {
		var v Vector
		if err := rows.Scan(&v.ID, &v.PersonID, &v.Embedding); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) AllVectors() ([]struct {
	PersonID  string
	Embedding []byte
}, error) {
	rows, err := s.db.Query(`SELECT person_id, embedding FROM vectors`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []struct {
		PersonID  string
		Embedding []byte
	}
	for rows.Next() {
		var v struct {
			PersonID  string
			Embedding []byte
		}
		if err := rows.Scan(&v.PersonID, &v.Embedding); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) Nearest(embedding []byte) (Match, error) {
	var m Match
	err := s.db.QueryRow(`SELECT p.id, p.name, vec_l2(v.embedding, ?) AS d
		FROM vectors v JOIN persons p ON p.id=v.person_id ORDER BY d LIMIT 1`, embedding).
		Scan(&m.PersonID, &m.Name, &m.Distance)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

// ---------- reviews (kandidat training) ----------

// ErrInvalidReview menandai keputusan review yang tidak valid (422).
var ErrInvalidReview = errors.New("invalid review decision")

// TryCreateReview menyimpan kandidat review dengan throttle per person.
// personID kosong = kandidat UNKNOWN (disimpan NULL); distance harus > 0.
func (s *Store) TryCreateReview(personID string, distance float64, photoPath, boxJSON string, embedding []byte, gapSeconds int) (string, bool, error) {
	if distance <= 0 {
		return "", false, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()

	gap := fmt.Sprintf("-%d seconds", gapSeconds)
	var recent int
	if personID != "" {
		if err := tx.QueryRow(`SELECT count(*) FROM persons WHERE id=? AND
			(last_insert_review_at IS NULL OR last_insert_review_at <= datetime('now', ?))`, personID, gap).Scan(&recent); err != nil {
			return "", false, err
		}
	} else {
		if err := tx.QueryRow(`SELECT count(*) FROM identify_reviews WHERE person_id IS NULL
			AND created_at > datetime('now', ?)`, gap).Scan(&recent); err != nil {
			return "", false, err
		}
		if recent > 0 {
			return "", false, nil
		}
		recent = 1
	}
	if recent == 0 {
		return "", false, nil
	}
	id := uuid.Must(uuid.NewV7()).String()
	var pid any
	if personID != "" {
		pid = personID
	}
	if _, err := tx.Exec(`INSERT INTO identify_reviews(id, person_id, distance, photo_path, box_json, embedding)
		VALUES(?, ?, ?, ?, ?, ?)`, id, pid, distance, photoPath, boxJSON, embedding); err != nil {
		return "", false, err
	}
	if personID != "" {
		if _, err := tx.Exec(`UPDATE persons SET last_insert_review_at=CURRENT_TIMESTAMP WHERE id=?`, personID); err != nil {
			return "", false, err
		}
	}
	return id, true, tx.Commit()
}

const reviewCols = `SELECT r.id, COALESCE(r.person_id,''), COALESCE(p.name,''), r.distance, r.photo_path, r.box_json, r.embedding, r.created_at
	FROM identify_reviews r LEFT JOIN persons p ON p.id=r.person_id`

func scanReview(scan func(...any) error) (Review, error) {
	var r Review
	err := scan(&r.ID, &r.PersonID, &r.Person, &r.Distance, &r.PhotoPath, &r.BoxJSON, &r.Embedding, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return r, ErrNotFound
	}
	return r, err
}

// RandomPendingReview mengambil satu review acak; ErrNotFound kalau antrean kosong.
func (s *Store) RandomPendingReview() (Review, error) {
	return scanReview(s.db.QueryRow(reviewCols + ` ORDER BY RANDOM() LIMIT 1`).Scan)
}

// ReviewByID dipakai untuk menyajikan foto review.
func (s *Store) ReviewByID(id string) (Review, error) {
	return scanReview(s.db.QueryRow(reviewCols+` WHERE r.id=?`, id).Scan)
}

func (s *Store) CountReviews() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT count(*) FROM identify_reviews`).Scan(&n)
	return n, err
}

// DecideReview memproses keputusan review.
// approve: tambah vektor ke person kandidat; reject: buang; assign: vektor ke person pilihan;
// promote: buat person baru (foto review dipindah ke newPhotoPath oleh handler).
func (s *Store) DecideReview(id, decision, personID, name, newPhotoPath string) (oldPhoto string, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var revPerson sql.NullString
	var embedding []byte
	if err := tx.QueryRow(`SELECT person_id, embedding, photo_path FROM identify_reviews WHERE id=?`, id).
		Scan(&revPerson, &embedding, &oldPhoto); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}

	switch decision {
	case "reject":
	case "approve":
		if !revPerson.Valid {
			return "", ErrInvalidReview
		}
		if err := addVectorTx(tx, revPerson.String, embedding); err != nil {
			return "", err
		}
	case "assign":
		if revPerson.Valid || personID == "" {
			return "", ErrInvalidReview
		}
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM persons WHERE id=?`, personID).Scan(&n); err != nil {
			return "", err
		}
		if n == 0 {
			return "", ErrInvalidReview
		}
		if err := addVectorTx(tx, personID, embedding); err != nil {
			return "", err
		}
	case "promote":
		if revPerson.Valid || newPhotoPath == "" {
			return "", ErrInvalidReview
		}
		name = strings.TrimSpace(name)
		if name == "" || len(name) > 64 {
			return "", ErrInvalidReview
		}
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM persons WHERE name=?`, name).Scan(&n); err != nil {
			return "", err
		}
		if n > 0 {
			return "", ErrInvalidReview
		}
		newID := uuid.Must(uuid.NewV7()).String()
		if _, err := tx.Exec(`INSERT INTO persons(id, name, photo) VALUES(?, ?, ?)`, newID, name, newPhotoPath); err != nil {
			return "", err
		}
		if err := addVectorTx(tx, newID, embedding); err != nil {
			return "", err
		}
	default:
		return "", ErrInvalidReview
	}

	if _, err := tx.Exec(`DELETE FROM identify_reviews WHERE id=?`, id); err != nil {
		return "", err
	}
	return oldPhoto, tx.Commit()
}

func addVectorTx(tx *sql.Tx, personID string, embedding []byte) error {
	_, err := tx.Exec(`INSERT INTO vectors(id, person_id, embedding) VALUES(?, ?, ?)`,
		uuid.Must(uuid.NewV7()).String(), personID, embedding)
	return err
}

// PruneReviews membuang review yang lebih tua dari durasi dan mengembalikan path file-nya.
func (s *Store) PruneReviews(olderThan time.Duration) ([]string, error) {
	cutoff := time.Now().Add(-olderThan).UTC().Format("2006-01-02 15:04:05")
	rows, err := s.db.Query(`SELECT id, photo_path FROM identify_reviews WHERE created_at < ?`, cutoff)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var ids, paths []string
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			return nil, err
		}
		ids = append(ids, id)
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		if _, err := s.db.Exec(`DELETE FROM identify_reviews WHERE id=?`, id); err != nil {
			return paths, err
		}
	}
	return paths, nil
}

// ---------- api keys ----------

func (s *Store) ListAPIKeys(page, size int, q string) ([]APIKey, int, error) {
	where, args := "", []any{}
	if q != "" {
		where = ` WHERE name LIKE ?`
		args = append(args, "%"+q+"%")
	}
	var total int
	if err := s.db.QueryRow(`SELECT count(*) FROM api_keys`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, size, (page-1)*size)
	//nolint:gosec // where hanya fragmen konstan, nilai lewat placeholder
	rows, err := s.db.Query(`SELECT id, name, prefix, suffix, hash, created_at, last_used_at, revoked_at
		FROM api_keys`+where+` ORDER BY created_at DESC LIMIT ? OFFSET ?`, args...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	var out []APIKey
	for rows.Next() {
		var k APIKey
		if err := rows.Scan(&k.ID, &k.Name, &k.Prefix, &k.Suffix, &k.Hash, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt); err != nil {
			return nil, 0, err
		}
		out = append(out, k)
	}
	return out, total, rows.Err()
}

func (s *Store) InsertAPIKey(name, prefix, suffix, hash string) (string, error) {
	id := uuid.Must(uuid.NewV7()).String()
	_, err := s.db.Exec(`INSERT INTO api_keys(id, name, prefix, suffix, hash) VALUES(?, ?, ?, ?, ?)`, id, name, prefix, suffix, hash)
	return id, err
}

// DeleteAPIKey menghapus baris key permanen. Berbeda dengan menonaktifkan
// (revoked_at), key yang dihapus tidak bisa diaktifkan lagi.
func (s *Store) DeleteAPIKey(id string) error {
	res, err := s.db.Exec(`DELETE FROM api_keys WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetAPIKeyActive mengaktifkan kembali (revoked_at=NULL) atau menonaktifkan key.
func (s *Store) SetAPIKeyActive(id string, active bool) error {
	var res sql.Result
	var err error
	if active {
		res, err = s.db.Exec(`UPDATE api_keys SET revoked_at=NULL WHERE id=?`, id)
	} else {
		res, err = s.db.Exec(`UPDATE api_keys SET revoked_at=CURRENT_TIMESTAMP WHERE id=?`, id)
	}
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) FindAPIKey(hash string) (APIKey, error) {
	var k APIKey
	err := s.db.QueryRow(`SELECT id, name, prefix, suffix, hash, created_at, last_used_at, revoked_at
		FROM api_keys WHERE hash=? AND revoked_at IS NULL`, hash).
		Scan(&k.ID, &k.Name, &k.Prefix, &k.Suffix, &k.Hash, &k.CreatedAt, &k.LastUsedAt, &k.RevokedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return k, ErrNotFound
	}
	if err != nil {
		return k, err
	}
	// throttle: update maks 1x/menit
	if !k.LastUsedAt.Valid || time.Since(k.LastUsedAt.Time) > time.Minute {
		_, _ = s.db.Exec(`UPDATE api_keys SET last_used_at=CURRENT_TIMESTAMP WHERE id=?`, k.ID)
	}
	return k, nil
}

// InsertIdentifyLog kompatibel untuk pemanggil lama (tanpa audit JSON).
func (s *Store) InsertIdentifyLog(personID, requestID string, distance float64, status, source string) error {
	return s.InsertIdentifyLogEntry(IdentifyLog{PersonID: personID, RequestID: requestID, Distance: distance, Status: status, Source: source})
}

// CreateReview kompatibel untuk kandidat MATCH tanpa throttle.
func (s *Store) CreateReview(personID string, distance float64, photoPath, boxJSON string, embedding []byte) (string, error) {
	if distance <= 0 {
		return "", errors.New("review: distance must be greater than zero")
	}
	id, _, err := s.TryCreateReview(personID, distance, photoPath, boxJSON, embedding, 0)
	return id, err
}

// ConsumeReview kompatibel untuk approve/reject lama.
func (s *Store) ConsumeReview(id string, approve bool) (string, error) {
	decision := "reject"
	if approve {
		decision = "approve"
	}
	return s.DecideReview(id, decision, "", "", "")
}

// ---------- logs & stats ----------

type IdentifyLog struct {
	PersonID  string
	APIKeyID  string
	ReviewID  string
	Distance  float64
	Status    string
	Source    string
	RequestID string
	Request   string
	Response  string
}

func (s *Store) InsertIdentifyLogEntry(e IdentifyLog) error {
	var pid, key, review any
	if e.PersonID != "" {
		pid = e.PersonID
	}
	if e.APIKeyID != "" {
		key = e.APIKeyID
	}
	if e.ReviewID != "" {
		review = e.ReviewID
	}
	_, err := s.db.Exec(`INSERT INTO identify_logs(person_id, api_key_id, review_id, distance, status, source, request_id, request, response)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, pid, key, review, e.Distance, e.Status, e.Source, e.RequestID, e.Request, e.Response)
	return err
}

func (s *Store) PurgeOldLogs(days int) error {
	_, err := s.db.Exec(`DELETE FROM identify_logs WHERE created_at < datetime('now', ?)`, fmt.Sprintf("-%d days", days))
	return err
}

type RecentIdentify struct {
	Name     string
	Status   string
	Source   string
	Distance float64
	Created  time.Time
}

// RecentIdentifies mengembalikan log terbaru (terbaru dulu).
func (s *Store) RecentIdentifies(limit int) ([]RecentIdentify, error) {
	rows, err := s.db.Query(`SELECT COALESCE(p.name,'-'), l.status, l.source, l.distance, l.created_at
		FROM identify_logs l LEFT JOIN persons p ON p.id = l.person_id
		ORDER BY l.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []RecentIdentify
	for rows.Next() {
		var r RecentIdentify
		if err := rows.Scan(&r.Name, &r.Status, &r.Source, &r.Distance, &r.Created); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// IdentifyTrend menghitung jumlah identify per hari (lama → baru), panjang = days.
type Activity struct {
	PersonID string
	Name     string
	Count    int
	Last     time.Time
}

// RecentActivityLastHour mengelompokkan MATCH per person dalam 1 jam terakhir.
func (s *Store) RecentActivityLastHour(limit int) ([]Activity, error) {
	rows, err := s.db.Query(`SELECT p.id, p.name, count(*), CAST(strftime('%s', max(l.created_at)) AS INTEGER)
		FROM identify_logs l JOIN persons p ON p.id = l.person_id
		WHERE l.status='MATCH' AND l.created_at >= datetime('now','-1 hour')
		GROUP BY p.id ORDER BY count(*) DESC, max(l.created_at) DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []Activity
	for rows.Next() {
		var a Activity
		var epoch int64
		if err := rows.Scan(&a.PersonID, &a.Name, &a.Count, &epoch); err != nil {
			return nil, err
		}
		a.Last = time.Unix(epoch, 0)
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) IdentifyTrend(days int) ([]int, error) {
	out := make([]int, days)
	rows, err := s.db.Query(`SELECT date(created_at) d, count(*) FROM identify_logs
		WHERE created_at >= date('now', ?) GROUP BY d`, fmt.Sprintf("-%d days", days-1))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	counts := map[string]int{}
	for rows.Next() {
		var day string
		var n int
		if err := rows.Scan(&day, &n); err != nil {
			return nil, err
		}
		counts[day] = n
	}
	for i := range out {
		day := time.Now().AddDate(0, 0, -(days - 1 - i)).Format("2006-01-02")
		out[i] = counts[day]
	}
	return out, rows.Err()
}

func (s *Store) Stats() (Stats, error) {
	var st Stats
	q := []struct {
		sql string
		dst *int
	}{
		{`SELECT count(*) FROM persons`, &st.Persons},
		{`SELECT count(*) FROM vectors`, &st.Vectors},
		{`SELECT count(*) FROM identify_logs`, &st.Identifies},
		{`SELECT count(*) FROM identify_logs WHERE status='MATCH' AND created_at >= datetime('now','-7 days')`, &st.Match7d},
		{`SELECT count(*) FROM identify_logs WHERE status='UNKNOWN' AND created_at >= datetime('now','-7 days')`, &st.Unknown7d},
	}
	for _, item := range q {
		if err := s.db.QueryRow(item.sql).Scan(item.dst); err != nil {
			return st, err
		}
	}
	rows, err := s.db.Query(`SELECT p.name, count(v.id) FROM persons p LEFT JOIN vectors v ON v.person_id=p.id
		GROUP BY p.id ORDER BY p.name`)
	if err != nil {
		return st, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var name string
		var n int
		if err := rows.Scan(&name, &n); err != nil {
			return st, err
		}
		st.PerPerson = append(st.PerPerson, struct {
			Name    string
			Vectors int
		}{name, n})
	}
	return st, rows.Err()
}

var ErrNotFound = errors.New("not found")

func EncodeEmbedding(d []float32) ([]byte, error) { return vector.EncodeEmbedding(d) }

// BootstrapKey membuat key pertama dari env API_KEY bila tabel kosong.
func (s *Store) BootstrapKey(name, key, hash, prefix, suffix string) error {
	if key == "" {
		return nil
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM api_keys`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	_, err := s.InsertAPIKey(name, prefix, suffix, hash)
	return err
}

// VectorPair adalah satu pasangan vektor person yang sama beserta jaraknya.
type VectorPair struct {
	A        string
	B        string
	Distance float64
}

// PersonDistances menghitung jarak antar vektor milik satu person (intra-person).
// Pasangan unik (a.id < b.id) dan pasangan dengan jarak 0 diabaikan.
func (s *Store) PersonDistances(personID string) ([]VectorPair, error) {
	rows, err := s.db.Query(`SELECT a.id, b.id, vec_l2(a.embedding, b.embedding) AS distance
		FROM vectors a
		JOIN vectors b ON a.person_id = b.person_id AND a.id < b.id
		WHERE a.person_id = ?
		  AND vec_l2(a.embedding, b.embedding) > 0
		ORDER BY distance`, personID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []VectorPair
	for rows.Next() {
		var p VectorPair
		if err := rows.Scan(&p.A, &p.B, &p.Distance); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Snapshot menulis salinan konsisten DB ke dest (VACUUM INTO, dest belum ada).
func (s *Store) Snapshot(dest string) error {
	_, err := s.db.Exec(`VACUUM INTO '` + strings.ReplaceAll(dest, "'", "''") + `'`)
	return err
}

// SchemaVersion mengembalikan versi skema yang didukung binary ini.
func SchemaVersion() int { return schemaVersion }
