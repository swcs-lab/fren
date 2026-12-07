// Package dto berisi bentuk response API (tidak pernah memakai struct DB mentah).
package dto

type Person struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Vectors     int    `json:"vectors"`
	Validations int    `json:"validations"`
	Matches     int    `json:"matches"`
	PhotoURL    string `json:"photo_url"`
	Created     string `json:"created_at"`
}

type PersonPage struct {
	Data    []Person `json:"data"`
	Page    int      `json:"page"`
	PerPage int      `json:"per_page"`
	Total   int      `json:"total"`
}

type Model struct {
	ID        string  `json:"id"`
	Version   string  `json:"version"`
	Status    string  `json:"status"`
	Progress  int     `json:"progress"`
	Accuracy  float64 `json:"accuracy"`
	Active    bool    `json:"active"`
	Created   string  `json:"created_at"`
	DeletedAt string  `json:"deleted_at,omitempty"`
}

type ModelPage struct {
	Data    []Model `json:"data"`
	Page    int     `json:"page"`
	PerPage int     `json:"per_page"`
	Total   int     `json:"total"`
}

type Identify struct {
	Match        string  `json:"match"`
	PersonID     string  `json:"person_id"`
	Distance     float64 `json:"distance"`
	Status       string  `json:"status"`
	ModelVersion string  `json:"model_version"`
	RequestID    string  `json:"request_id"`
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
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	ModelVersion string `json:"model_version"`
	Faces        []Face `json:"faces"`
	RequestID    string `json:"request_id"`
}

type Train struct {
	ModelID  string `json:"model_id"`
	Version  string `json:"version"`
	Status   string `json:"status"`
	Progress int    `json:"progress"`
}

type PasswordStatus struct {
	DefaultPassword bool `json:"default_password"`
}

type Error struct {
	Error     string `json:"error"`
	RequestID string `json:"request_id"`
}
