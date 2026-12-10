package api

import (
	stdhtml "html"
	"html/template"
	"net/http"
	"net/url"
	"strings"
)

func (s *Server) pageOrigins(w http.ResponseWriter, r *http.Request) {
	page := dtPage(r)
	size := dtSize(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var all []dtRow
	for _, o := range s.allowedOrigins() {
		if q != "" && !strings.Contains(o, q) {
			continue
		}
		all = append(all, dtRow{Action: actionRow(string(confirmForm("/origins/delete", "Delete origin?",
			"Origin "+o+" tidak lagi diizinkan memanggil API.", "Delete origin", "origin", o))),
			Cells: []template.HTML{safeHTML(stdhtml.EscapeString(o))}})
	}
	items, total := paginate(all, page, size)
	data := s.base("Origins", "origins")
	dt := buildDT("dt-origins", "/origins", "Search origin", q, "/origins", []string{"Origin"}, items, page, size, total)
	dt.AddURL, dt.AddLabel = "/origins", "Add origin"
	dt.RefreshURL = "/origins"
	dt.EmptyText = "No extra origins yet. Same-origin is always allowed."
	if wantsDTJSON(r) {
		writeDTJSON(w, dt)
		return
	}
	data["DT"] = dt
	s.render(w, r, "origins.html", data)
}

func (s *Server) addOrigin(w http.ResponseWriter, r *http.Request) {
	origin := strings.TrimSpace(r.FormValue("origin"))
	u, err := url.Parse(origin)
	if err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" {
		http.Redirect(w, r, "/origins?error=invalid", http.StatusSeeOther)
		return
	}
	list := s.allowedOrigins()
	for _, o := range list {
		if o == origin {
			http.Redirect(w, r, "/origins", http.StatusSeeOther)
			return
		}
	}
	list = append(list, origin)
	_ = s.settings.set("allowed_origins", strings.Join(list, ","))
	http.Redirect(w, r, "/origins", http.StatusSeeOther)
}

func (s *Server) deleteOrigin(w http.ResponseWriter, r *http.Request) {
	origin := r.FormValue("origin")
	var keep []string
	for _, o := range s.allowedOrigins() {
		if o != origin {
			keep = append(keep, o)
		}
	}
	_ = s.settings.set("allowed_origins", strings.Join(keep, ","))
	http.Redirect(w, r, "/origins", http.StatusSeeOther)
}
