// Package store menyimpan semua state di SQLite (persons, vectors, reviews, api_keys, logs, settings).
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/viant/sqlite-vec/engine"
	"github.com/viant/sqlite-vec/vector"
)

const schemaVersion = 3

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

type Store struct {
	db *sql.DB
}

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
	s := &Store{db: db}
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
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS persons (
			id TEXT PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE,
			photo TEXT, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE TABLE IF NOT EXISTS vectors (
			id TEXT PRIMARY KEY,
			person_id TEXT NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
			embedding BLOB NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS vectors_person_id ON vectors(person_id)`,
		`CREATE TABLE IF NOT EXISTS identify_reviews (
			id TEXT PRIMARY KEY,
			person_id TEXT NOT NULL REFERENCES persons(id) ON DELETE CASCADE,
			distance REAL NOT NULL CHECK (distance > 0),
			photo_path TEXT NOT NULL,
			box_json TEXT NOT NULL,
			embedding BLOB NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS identify_reviews_created ON identify_reviews(created_at)`,
		`CREATE TABLE IF NOT EXISTS api_keys (
			id TEXT PRIMARY KEY, name TEXT NOT NULL, prefix TEXT NOT NULL,
			suffix TEXT NOT NULL DEFAULT '',
			hash TEXT NOT NULL UNIQUE, created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			last_used_at DATETIME, revoked_at DATETIME)`,
		`CREATE TABLE IF NOT EXISTS identify_log (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			person_id TEXT REFERENCES persons(id) ON DELETE SET NULL,
			distance REAL NOT NULL, status TEXT NOT NULL, source TEXT NOT NULL,
			request_id TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`CREATE INDEX IF NOT EXISTS identify_log_created_at ON identify_log(created_at)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY, value TEXT NOT NULL,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range stmts {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	// DB lama (v1) belum punya kolom suffix: tambahkan tanpa menyentuh baris lain.
	var suffixCols int
	if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info('api_keys') WHERE name='suffix'`).Scan(&suffixCols); err != nil {
		return err
	}
	if suffixCols == 0 {
		if _, err := tx.Exec(`ALTER TABLE api_keys ADD COLUMN suffix TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate suffix: %w", err)
		}
	}
	if err := dropModelTraces(tx); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, schemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// dropModelTraces menghapus tabel models dan kolom identify_log.model_id.
// Idempoten: aman di DB yang belum punya keduanya.
func dropModelTraces(tx *sql.Tx) error {
	if _, err := tx.Exec(`DROP INDEX IF EXISTS models_one_active`); err != nil {
		return fmt.Errorf("migrate: drop index: %w", err)
	}
	if _, err := tx.Exec(`DROP TABLE IF EXISTS models`); err != nil {
		return fmt.Errorf("migrate: drop models: %w", err)
	}
	var hasCol int
	if err := tx.QueryRow(`SELECT count(*) FROM pragma_table_info('identify_log') WHERE name='model_id'`).Scan(&hasCol); err != nil {
		return fmt.Errorf("migrate: cek kolom model_id: %w", err)
	}
	if hasCol == 0 {
		return nil
	}
	if _, err := tx.Exec(`ALTER TABLE identify_log DROP COLUMN model_id`); err == nil {
		return nil
	}
	// fallback SQLite tanpa DROP COLUMN: bangun ulang tabel tanpa kolom itu.
	for _, q := range []string{
		`CREATE TABLE identify_log_new (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			person_id TEXT REFERENCES persons(id) ON DELETE SET NULL,
			distance REAL NOT NULL, status TEXT NOT NULL, source TEXT NOT NULL,
			request_id TEXT NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP)`,
		`INSERT INTO identify_log_new (id, person_id, distance, status, source, request_id, created_at)
			SELECT id, person_id, distance, status, source, request_id, created_at FROM identify_log`,
		`DROP TABLE identify_log`,
		`ALTER TABLE identify_log_new RENAME TO identify_log`,
		`CREATE INDEX IF NOT EXISTS identify_log_created_at ON identify_log(created_at)`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return fmt.Errorf("migrate: rebuild identify_log: %w", err)
		}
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
		(SELECT count(*) FROM identify_log l WHERE l.person_id=p.id AND l.status='MATCH')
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
		(SELECT count(*) FROM vectors v WHERE v.person_id=p.id) FROM persons p WHERE p.id=?`, id).
		Scan(&p.ID, &p.Name, &p.Photo, &p.CreatedAt, &p.Vectors)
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

// CreateReview menyimpan satu kandidat review; distance harus > 0 (dijaga juga oleh CHECK).
func (s *Store) CreateReview(personID string, distance float64, photoPath, boxJSON string, embedding []byte) (string, error) {
	if distance <= 0 {
		return "", errors.New("review: distance harus lebih dari nol")
	}
	id := uuid.Must(uuid.NewV7()).String()
	_, err := s.db.Exec(`INSERT INTO identify_reviews(id, person_id, distance, photo_path, box_json, embedding)
		VALUES(?, ?, ?, ?, ?, ?)`, id, personID, distance, photoPath, boxJSON, embedding)
	return id, err
}

const reviewCols = `SELECT r.id, r.person_id, COALESCE(p.name,''), r.distance, r.photo_path, r.box_json, r.embedding, r.created_at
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

// ConsumeReview memutuskan satu review: approve menambah tepat satu vektor ke person tersebut,
// lalu baris review dihapus. photoPath dikembalikan agar handler menghapus file-nya.
func (s *Store) ConsumeReview(id string, approve bool) (photoPath string, err error) {
	tx, err := s.db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var personID string
	var embedding []byte
	err = tx.QueryRow(`SELECT person_id, embedding, photo_path FROM identify_reviews WHERE id=?`, id).
		Scan(&personID, &embedding, &photoPath)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if approve {
		if _, err := tx.Exec(`INSERT INTO vectors(id, person_id, embedding) VALUES(?, ?, ?)`,
			uuid.Must(uuid.NewV7()).String(), personID, embedding); err != nil {
			return "", err
		}
	}
	if _, err := tx.Exec(`DELETE FROM identify_reviews WHERE id=?`, id); err != nil {
		return "", err
	}
	return photoPath, tx.Commit()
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

// ---------- logs & stats ----------

func (s *Store) InsertIdentifyLog(personID, requestID string, distance float64, status, source string) error {
	var pid any
	if personID != "" {
		pid = personID
	}
	_, err := s.db.Exec(`INSERT INTO identify_log(person_id, distance, status, source, request_id)
		VALUES(?, ?, ?, ?, ?)`, pid, distance, status, source, requestID)
	return err
}

func (s *Store) PurgeOldLogs(days int) error {
	_, err := s.db.Exec(`DELETE FROM identify_log WHERE created_at < datetime('now', ?)`, fmt.Sprintf("-%d days", days))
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
		FROM identify_log l LEFT JOIN persons p ON p.id = l.person_id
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
		FROM identify_log l JOIN persons p ON p.id = l.person_id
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
	rows, err := s.db.Query(`SELECT date(created_at) d, count(*) FROM identify_log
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
		{`SELECT count(*) FROM identify_log`, &st.Identifies},
		{`SELECT count(*) FROM identify_log WHERE status='MATCH' AND created_at >= datetime('now','-7 days')`, &st.Match7d},
		{`SELECT count(*) FROM identify_log WHERE status='UNKNOWN' AND created_at >= datetime('now','-7 days')`, &st.Unknown7d},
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
