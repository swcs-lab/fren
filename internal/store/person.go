package store

import (
	"database/sql"
	"errors"

	"github.com/google/uuid"
)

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
