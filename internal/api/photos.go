package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if err != nil || p.Photo == "" {
		http.NotFound(w, r)
		return
	}
	path := p.Photo
	if !strings.HasPrefix(filepath.Clean(path), filepath.Clean(s.cfg.PhotosDir())+string(os.PathSeparator)) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, path) //nolint:gosec // path sudah divalidasi di bawah photos dir
}

// ---------- dashboard actions ----------
