package store

import (
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"github.com/viant/sqlite-vec/vector"
)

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

func addVectorTx(tx *sql.Tx, personID string, embedding []byte) error {
	_, err := tx.Exec(`INSERT INTO vectors(id, person_id, embedding) VALUES(?, ?, ?)`,
		uuid.Must(uuid.NewV7()).String(), personID, embedding)
	return err
}

func EncodeEmbedding(d []float32) ([]byte, error) { return vector.EncodeEmbedding(d) }
