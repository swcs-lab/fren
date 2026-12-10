// Package usecase mengorkestrasi aturan lintas-entitas; hanya bergantung pada port domain.
package usecase

import (
	"github.com/viant/sqlite-vec/vector"

	"sawang-face-recognition/internal/domain"
)

type Deps struct {
	Persons  domain.PersonStore
	Vectors  domain.VectorStore
	Reviews  domain.ReviewStore
	Logs     domain.LogStore
	Settings domain.SettingsStore
}

type App struct {
	persons  domain.PersonStore
	vectors  domain.VectorStore
	reviews  domain.ReviewStore
	logs     domain.LogStore
	settings domain.SettingsStore
}

func New(d Deps) *App { return &App{d.Persons, d.Vectors, d.Reviews, d.Logs, d.Settings} }

type MatchResult struct {
	CandidateID string
	Match       string
	PersonID    string
	Distance    float64
	Status      string
}

// Match membandingkan descriptor dengan vektor terdekat dan ambang MATCH.
func (a *App) Match(desc []float32, threshold float64) MatchResult {
	emb, err := vector.EncodeEmbedding(desc)
	if err != nil {
		return MatchResult{Status: "UNKNOWN"}
	}
	res := MatchResult{Status: "UNKNOWN"}
	m, err := a.vectors.Nearest(emb)
	if err == nil {
		res.Distance = m.Distance
		res.CandidateID = m.PersonID
		if m.Distance <= threshold {
			res.Status, res.Match, res.PersonID = "MATCH", m.Name, m.PersonID
		}
	}
	return res
}

// CreateReview menyimpan kandidat review bila lolos aturan jarak/throttle.
func (a *App) CreateReview(personID string, distance float64, photoPath, boxJSON string, emb []byte, gap int) (string, bool, error) {
	if distance <= 0 {
		return "", false, nil
	}
	return a.reviews.TryCreateReview(personID, distance, photoPath, boxJSON, emb, gap)
}

// Audit menulis satu baris identify_logs.
func (a *App) Audit(e domain.IdentifyLog) error { return a.logs.InsertIdentifyLogEntry(e) }

// DecideReview menerapkan keputusan training dan mengembalikan foto lama.
func (a *App) DecideReview(id, decision, personID, name, newPhotoPath string) (string, error) {
	return a.reviews.DecideReview(id, decision, personID, name, newPhotoPath)
}
