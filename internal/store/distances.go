package store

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
