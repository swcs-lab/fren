package api

import (
	"errors"
	stdhtml "html"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/store"
)

func (s *Server) renderAPIKeys(w http.ResponseWriter, r *http.Request, newKey string) {
	page := dtPage(r)
	size := dtSize(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	keys, total, err := s.st.ListAPIKeys(page, size, q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows := make([]dtRow, 0, len(keys))
	for _, k := range keys {
		active := !k.RevokedAt.Valid
		status := "active"
		if !active {
			status = "disabled"
		}
		last := "-"
		if k.LastUsedAt.Valid {
			last = k.LastUsedAt.Time.Format("02 Jan 2006 15:04")
		}
		action := actionRow(apiKeySwitch(k.ID, active), string(confirmForm("/api-keys/"+stdhtml.EscapeString(k.ID)+"/delete",
			"Delete API key?", "Key \""+k.Name+"\" dihapus permanen dan tidak bisa diaktifkan lagi. Integrasi yang memakainya akan 401.", "Delete API key")))
		rows = append(rows, dtRow{Action: action, Cells: []template.HTML{
			safeHTML(stdhtml.EscapeString(k.Name)),
			safeHTML(stdhtml.EscapeString(k.Prefix)),
			safeHTML(stdhtml.EscapeString(k.Suffix)),
			safeHTML(k.CreatedAt.Format("02 Jan 2006 15:04")),
			safeHTML(last),
			safeHTML(status),
		}})
	}
	data := s.base("API Keys", "api-keys")
	data["NewKey"] = newKey
	dt := buildDT("dt-keys", "/api-keys", "Search key name", q, "/api-keys", []string{"Name", "Prefix", "Suffix", "Created", "Last used", "Status"}, rows, page, size, total)
	dt.RefreshURL = "/api-keys"
	dt.EmptyText = "No API keys yet. Create one with the form above."
	if wantsDTJSON(r) {
		writeDTJSON(w, dt)
		return
	}
	data["DT"] = dt
	s.render(w, r, "apikeys.html", data)
}

func (s *Server) pageAPIKeys(w http.ResponseWriter, r *http.Request) {
	s.renderAPIKeys(w, r, "")
}

func (s *Server) createAPIKey(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" {
		http.Redirect(w, r, "/api-keys", http.StatusSeeOther)
		return
	}
	plain, hash, prefix, suffix, err := auth.NewAPIKey()
	if err != nil {
		http.Error(w, "failed to create key", http.StatusInternalServerError)
		return
	}
	if _, err := s.st.InsertAPIKey(name, prefix, suffix, hash); err != nil {
		http.Error(w, "failed to save key", http.StatusInternalServerError)
		return
	}
	s.renderAPIKeys(w, r, plain)
}

// apiKeySwitch merender switch on/off yang mengirim PATCH ke /api-keys/{id}.
func apiKeySwitch(id string, active bool) string {
	label := "Nonaktifkan key"
	if !active {
		label = "Aktifkan key"
	}
	on := ""
	if active {
		on = " is-on"
	}
	checked := ""
	if active {
		checked = " checked"
	}
	return `<form class="dt-action" data-api-key-toggle>` +
		`<button class="switch` + on + `" type="submit" data-api-key-id="` + stdhtml.EscapeString(id) + `"` +
		` data-api-key-active="` + strconv.FormatBool(active) + `" role="switch" aria-checked="` + strconv.FormatBool(active) + `"` +
		` aria-label="` + stdhtml.EscapeString(label) + `" title="` + stdhtml.EscapeString(label) + `">` +
		`<span class="switch-knob"></span></button>` +
		`<input type="hidden" name="active" value="` + strconv.FormatBool(!active) + `"` + checked + `>` +
		`</form>`
}

// toggleAPIKey memproses PATCH /api-keys/{id} (switch aktif/non-aktif).
func (s *Server) toggleAPIKey(w http.ResponseWriter, r *http.Request) {
	active := r.FormValue("active") == "true"
	err := s.st.SetAPIKeyActive(r.PathValue("id"), active)
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "api key not found")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to update key")
		return
	}
	status := "disabled"
	if active {
		status = "active"
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "active": active, "status": status})
}

func (s *Server) deleteAPIKey(w http.ResponseWriter, r *http.Request) {
	if err := s.st.DeleteAPIKey(r.PathValue("id")); err != nil && !errors.Is(err, store.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.Redirect(w, r, "/api-keys", http.StatusSeeOther)
}
