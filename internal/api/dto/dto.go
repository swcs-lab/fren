// Package dto berisi bentuk response API (tidak pernah memakai struct DB mentah).
package dto

type Person struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Vectors  int    `json:"vectors"`
	Matches  int    `json:"matches"`
	PhotoURL string `json:"photo_url"`
	Created  string `json:"created_at"`
}

type PersonPage struct {
	Data    []Person `json:"data"`
	Page    int      `json:"page"`
	PerPage int      `json:"per_page"`
	Total   int      `json:"total"`
}

type Identify struct {
	CandidateID string  `json:"-"`
	Match       string  `json:"match"`
	PersonID    string  `json:"person_id"`
	Distance    float64 `json:"distance"`
	Status      string  `json:"status"`
	RequestID   string  `json:"request_id"`
}

type Verify struct {
	Match     bool    `json:"match"`
	Distance  float64 `json:"distance"`
	Threshold float64 `json:"threshold"`
}

type Box struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type Face struct {
	Box      Box     `json:"box"`
	Match    string  `json:"match"`
	PersonID string  `json:"person_id"`
	Distance float64 `json:"distance"`
	Status   string  `json:"status"`
}

type FacesResponse struct {
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Faces     []Face `json:"faces"`
	RequestID string `json:"request_id"`
}

type PasswordStatus struct {
	DefaultPassword bool `json:"default_password"`
}

type Error struct {
	Error     string `json:"error"`
	RequestID string `json:"request_id"`
}
