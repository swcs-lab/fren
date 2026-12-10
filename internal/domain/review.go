package domain

import "time"

// Review adalah kandidat training: satu wajah beserta fotonya.
// Baris dihapus setelah diputuskan (bukan ditandai).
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
