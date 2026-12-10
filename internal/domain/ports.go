package domain

import "time"

type PersonStore interface {
	CreatePerson(name, photo string, embeddings [][]byte) (string, error)
	GetPerson(id string) (Person, error)
	ListPersons(page, size int, q string) ([]Person, int, error)
	PersonByName(name string) (Person, error)
	RenamePerson(id, name string) error
	DeletePerson(id string) (string, error)
}

type VectorStore interface {
	AddVectors(personID string, embeddings [][]byte) error
	DeleteVector(personID, vectorID string) error
	PersonVectors(id string) ([]Vector, error)
	Nearest(embedding []byte) (Match, error)
	PersonDistances(personID string) ([]VectorPair, error)
}

type ReviewStore interface {
	TryCreateReview(personID string, distance float64, photoPath, boxJSON string, embedding []byte, gapSeconds int) (string, bool, error)
	RandomPendingReview() (Review, error)
	ReviewByID(id string) (Review, error)
	CountReviews() (int, error)
	DecideReview(id, decision, personID, name, newPhotoPath string) (string, error)
	PruneReviews(olderThan time.Duration) ([]string, error)
}

type LogStore interface {
	InsertIdentifyLogEntry(e IdentifyLog) error
	PurgeOldLogs(days int) error
	RecentIdentifies(limit int) ([]RecentIdentify, error)
	RecentActivityLastHour(limit int) ([]Activity, error)
	IdentifyTrend(days int) ([]int, error)
	Stats() (Stats, error)
}

type SettingsStore interface {
	Settings() (map[string]string, error)
	SetSetting(key, value string) error
	GetSetting(key, def string) string
}

// FaceEngine detects faces and builds embeddings; implemented by internal/face.
type FaceEngine interface {
	DetectAll(imgData []byte) ([]Detection, error)
	DetectSingle(imgData []byte) (Detection, error)
	DecodeBytes(raw []byte) ([]byte, int, int, error)
	DecodeFile(path string) ([]byte, int, int, error)
}

// Metrics dipakai usecase untuk menghitung kejadian tanpa mengimpor internal/api.
type Metrics interface {
	Inc(name string)
	Observe(d time.Duration)
}
