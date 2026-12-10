package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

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
