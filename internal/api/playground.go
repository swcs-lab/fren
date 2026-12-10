package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"sawang-face-recognition/internal/face"
)

func (s *Server) pagePlayground(w http.ResponseWriter, r *http.Request) {
	data := s.base("Playground", "playground")
	data["StreamConfig"] = s.streamSettings()
	if r.URL.Query().Get("error") != "" {
		data["Error"] = r.URL.Query().Get("error")
	}
	s.render(w, r, "playground.html", data)
}

func (s *Server) playgroundSubmit(w http.ResponseWriter, r *http.Request) {
	data, err := readUploadImage(w, r, "image")
	if errors.Is(err, errImageTooLarge) {
		http.Redirect(w, r, "/playground?error="+url.QueryEscape("image is too large"), http.StatusSeeOther)
		return
	}
	if errors.Is(err, errNotImage) {
		http.Redirect(w, r, "/playground?error="+url.QueryEscape("file is not an image"), http.StatusSeeOther)
		return
	}
	if err != nil {
		http.Redirect(w, r, "/playground?error="+url.QueryEscape("image is required"), http.StatusSeeOther)
		return
	}
	jpg, wpx, hpx, err := face.DecodeBytes(data)
	if err != nil {
		http.Redirect(w, r, "/playground?error="+url.QueryEscape("file is not an image"), http.StatusSeeOther)
		return
	}
	dets, err := s.face.DetectAll(jpg)
	if err != nil || len(dets) == 0 {
		http.Redirect(w, r, "/playground?error="+url.QueryEscape("no face detected"), http.StatusSeeOther)
		return
	}
	results := make([]identifyDTO, 0, len(dets))
	boxes := make([]map[string]any, 0, len(dets))
	headline := identifyDTO{}
	for i, d := range dets {
		res := s.matchFace(d.Descriptor[:], "playground", reqID(r))
		results = append(results, res)
		if i == 0 {
			headline = res
		}
		boxes = append(boxes, map[string]any{
			"x": d.Box.X, "y": d.Box.Y, "w": d.Box.W, "h": d.Box.H,
			"status": res.Status, "match": res.Match,
			"distance": fmt.Sprintf("%.3f", res.Distance),
		})
	}

	// Foto upload disimpan sekali; sekaligus jadi foto kandidat training kalau MATCH.
	jpgs := make([][]byte, len(dets))
	for i := range jpgs {
		jpgs[i] = jpg
	}
	uploadURL := ""
	if len(jpgs) > 0 && len(jpgs[0]) > 0 {
		dir := filepath.Join(s.cfg.PhotosDir(), "tmp")
		if err := os.MkdirAll(dir, 0o750); err == nil {
			path := filepath.Join(dir, uuid.Must(uuid.NewV7()).String()+".jpg")
			if err := os.WriteFile(path, jpgs[0], 0o600); err == nil { //nolint:gosec // path dibuat server
				uploadURL = "/playground/photo/" + url.PathEscape(filepath.Base(path))
				_ = path
			}
		}
	}
	reviews := s.captureReviews(dets, results, jpgs)
	for i, res := range results {
		s.auditIdentify(r, "dashboard", reviews[i], res, boxes[i])
	}

	out := map[string]any{
		"Status": headline.Status, "Distance": fmt.Sprintf("%.3f", headline.Distance),
		"Match": headline.Match, "Count": len(dets),
		"Width": wpx, "Height": hpx, "Boxes": boxes, "UploadURL": uploadURL,
	}
	if headline.PersonID != "" {
		out["PhotoURL"] = "/media/" + url.PathEscape(headline.PersonID)
		out["PersonURL"] = "/dataset/" + url.PathEscape(headline.PersonID)
	}
	s.notifyDashboard()
	dataPage := s.base("Playground", "playground")
	dataPage["Result"] = out
	s.render(w, r, "playground.html", dataPage)
}

// serveTmpPhoto menyajikan foto upload sementara di storage/photos/tmp (nama file divalidasi).
func (s *Server) serveTmpPhoto(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(r.PathValue("name"))
	if name == "" || strings.Contains(name, "..") || !strings.HasSuffix(name, ".jpg") {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(s.cfg.PhotosDir(), "tmp", name)
	if _, err := os.Stat(path); err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path) //nolint:gosec // path sudah dibatasi ke photos/tmp
}

// ---------- reusable data table ----------
