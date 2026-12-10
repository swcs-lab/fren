package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
)

// captureReviews menyimpan kandidat review untuk setiap wajah dengan distance > 0.
// Throttle per person (atau global untuk UNKNOWN) dijaga di store.
func (s *Server) captureReviews(dets []face.Detection, results []identifyDTO, jpgs [][]byte) []string {
	ids := make([]string, len(results))
	gap := s.intSetting("review_min_gap_seconds", 60)
	dir := filepath.Join(s.cfg.PhotosDir(), "tmp")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return ids
	}
	for i, res := range results {
		if res.Distance <= 0 || i >= len(dets) || i >= len(jpgs) || len(jpgs[i]) == 0 {
			continue
		}
		personID := ""
		if res.Status == "MATCH" {
			personID = res.PersonID
		}
		path := filepath.Join(dir, uuid.Must(uuid.NewV7()).String()+".jpg")
		if err := os.WriteFile(path, jpgs[i], 0o600); err != nil { //nolint:gosec // path dibuat server
			continue
		}
		emb, err := store.EncodeEmbedding(dets[i].Descriptor[:])
		if err != nil {
			s.removePhoto(path)
			continue
		}
		box := fmt.Sprintf(`{"x":%d,"y":%d,"w":%d,"h":%d}`, dets[i].Box.X, dets[i].Box.Y, dets[i].Box.W, dets[i].Box.H)
		id, created, err := s.st.TryCreateReview(personID, res.Distance, path, box, emb, gap)
		if err != nil || !created {
			s.removePhoto(path)
			continue
		}
		ids[i] = id
	}
	return ids
}

// auditIdentify menyimpan satu baris identify_logs lengkap dengan request/response JSON.
func (s *Server) auditIdentify(r *http.Request, source, reviewID string, res identifyDTO, response any) {
	requestJSON, _ := json.Marshal(map[string]any{
		"method": r.Method, "path": r.URL.Path, "source": source,
		"api_key_id": apiKeyID(r), "request_id": reqID(r),
	})
	responseJSON, _ := json.Marshal(response)
	_ = s.st.InsertIdentifyLogEntry(store.IdentifyLog{
		PersonID: res.CandidateID, APIKeyID: apiKeyID(r), ReviewID: reviewID,
		Distance: res.Distance, Status: res.Status, Source: source,
		RequestID: reqID(r), Request: string(requestJSON), Response: string(responseJSON),
	})
}

func (s *Server) pageTraining(w http.ResponseWriter, r *http.Request) {
	pending, _ := s.st.CountReviews()
	persons, _, _ := s.st.ListPersons(1, 1000, "")
	opts := make([]map[string]string, 0, len(persons))
	for _, p := range persons {
		opts = append(opts, map[string]string{"ID": p.ID, "Name": p.Name})
	}
	data := s.base("Training", "training")
	data["Pending"] = pending
	data["Persons"] = opts
	rev, err := s.st.RandomPendingReview()
	if errors.Is(err, store.ErrNotFound) {
		if wantsDTJSON(r) {
			writeJSON(w, http.StatusOK, map[string]any{"pending": 0, "review": nil})
			return
		}
		s.render(w, r, "training.html", data)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if wantsDTJSON(r) {
		writeJSON(w, http.StatusOK, map[string]any{"pending": pending, "review": reviewDTO(rev)})
		return
	}
	unknown := rev.PersonID == ""
	review := map[string]any{
		"ID": rev.ID, "Unknown": unknown, "Name": rev.Person,
		"Distance": fmt.Sprintf("%.3f", rev.Distance), "Box": rev.BoxJSON,
		"PhotoURL": "/training/photo/" + url.PathEscape(rev.ID),
		"Created":  rev.CreatedAt.Format("02 Jan 2006 15:04"),
	}
	if !unknown {
		review["PersonURL"] = "/dataset/" + url.PathEscape(rev.PersonID)
		review["PersonPhoto"] = "/media/" + url.PathEscape(rev.PersonID)
	}
	data["Review"] = review
	s.render(w, r, "training.html", data)
}

// reviewDTO bentuk JSON untuk refresh CSR halaman training.
func reviewDTO(rev store.Review) map[string]any {
	out := map[string]any{
		"id": rev.ID, "unknown": rev.PersonID == "", "name": rev.Person, "distance": rev.Distance,
		"photo_url": "/training/photo/" + url.PathEscape(rev.ID),
		"created":   rev.CreatedAt.Format("02 Jan 2006 15:04"),
	}
	if rev.PersonID != "" {
		out["person_photo"] = "/media/" + url.PathEscape(rev.PersonID)
		out["person_url"] = "/dataset/" + url.PathEscape(rev.PersonID)
	}
	return out
}

// serveReviewPhoto menyajikan foto review; hanya untuk sesi dashboard.
func (s *Server) serveReviewPhoto(w http.ResponseWriter, r *http.Request) {
	rev, err := s.st.ReviewByID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !strings.HasPrefix(filepath.Clean(rev.PhotoPath), filepath.Clean(s.cfg.PhotosDir())+string(os.PathSeparator)) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, rev.PhotoPath) //nolint:gosec // path divalidasi di bawah photos dir
}

// decideReview memproses keputusan review (approve|reject|assign|promote).
func (s *Server) decideReview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	decision := r.FormValue("decision")
	rev, err := s.st.ReviewByID(id)
	if errors.Is(err, store.ErrNotFound) {
		http.Redirect(w, r, "/training", http.StatusSeeOther)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	newPhoto := ""
	oldPhoto := rev.PhotoPath
	if decision == "promote" {
		newPhoto = filepath.Join(s.cfg.PhotosDir(), uuid.Must(uuid.NewV7()).String()+".jpg")
		if err := os.Rename(oldPhoto, newPhoto); err != nil {
			http.Error(w, "failed to move review photo", http.StatusInternalServerError)
			return
		}
	}
	_, err = s.st.DecideReview(id, decision, r.FormValue("person_id"), r.FormValue("name"), newPhoto)
	if errors.Is(err, store.ErrInvalidReview) {
		if newPhoto != "" {
			_ = os.Rename(newPhoto, oldPhoto)
		}
		http.Error(w, "invalid review decision", http.StatusUnprocessableEntity)
		return
	}
	if errors.Is(err, store.ErrNotFound) {
		http.Redirect(w, r, "/training", http.StatusSeeOther)
		return
	}
	if err != nil {
		if newPhoto != "" {
			_ = os.Rename(newPhoto, oldPhoto)
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if decision != "promote" {
		s.removePhoto(oldPhoto)
	}
	s.notifyDashboard()
	http.Redirect(w, r, "/training", http.StatusSeeOther)
}

// normalizedJPEGs menormalkan foto upload satu kali (JPEG) untuk dipakai sebagai
// foto kandidat review. Satu potongan per wajah agar mudah dipilih handler.
func (s *Server) normalizedJPEGs(raw []byte, dets []face.Detection) [][]byte {
	jpg, _, _, err := face.DecodeBytes(raw)
	if err != nil {
		return nil
	}
	out := make([][]byte, len(dets))
	for i := range out {
		out[i] = jpg
	}
	return out
}
