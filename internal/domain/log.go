package domain

type IdentifyLog struct {
	PersonID  string
	APIKeyID  string
	ReviewID  string
	Distance  float64
	Status    string
	Source    string
	RequestID string
	Request   string
	Response  string
}
