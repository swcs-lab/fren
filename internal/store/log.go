package store

import (
	"fmt"
	"time"
)

// InsertIdentifyLog kompatibel untuk pemanggil lama (tanpa audit JSON).
func (s *Store) InsertIdentifyLog(personID, requestID string, distance float64, status, source string) error {
	return s.InsertIdentifyLogEntry(IdentifyLog{PersonID: personID, RequestID: requestID, Distance: distance, Status: status, Source: source})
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
