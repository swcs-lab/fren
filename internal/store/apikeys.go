package store

import (
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"
)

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
