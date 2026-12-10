package api

import (
	"errors"
	"fmt"
	"net/http"

	"sawang-face-recognition/internal/store"
)

// personDistances mengembalikan jarak antar vektor milik satu person.
// Hanya untuk dashboard (sesi), jadi sengaja TIDAK dianotasi swaggo.
func (s *Server) personDistances(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if _, err := s.st.GetPerson(id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, http.StatusNotFound, "person not found")
			return
		}
		s.fail(w, r, http.StatusInternalServerError, "failed to read person")
		return
	}
	pairs, err := s.st.PersonDistances(id)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to compute distances")
		return
	}
	out := make([]map[string]any, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, map[string]any{"a": p.A, "b": p.B, "distance": p.Distance})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"person_id": id, "threshold": s.threshold(), "pairs": out,
	})
}

// pageEvaluate merender halaman evaluasi intra-person (state hanya di memori).
func (s *Server) pageEvaluate(w http.ResponseWriter, r *http.Request) {
	data := s.base("Evaluate", "evaluate")
	persons, _, _ := s.st.ListPersons(1, 1000, "")
	var opts []map[string]string
	if len(persons) > 0 {
		opts = make([]map[string]string, 0, len(persons))
	}
	for _, p := range persons {
		opts = append(opts, map[string]string{"ID": p.ID, "Name": p.Name})
	}
	data["Persons"] = opts
	data["Threshold"] = fmt.Sprintf("%.2f", s.threshold())
	s.render(w, r, "evaluate.html", data)
}
