package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"html/template"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
	"sawang-face-recognition/web"

	"github.com/google/uuid"
	"github.com/viant/sqlite-vec/vector"
)

// ---------- auth middleware ----------

func (s *Server) requireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-API-Key")
		if key == "" {
			s.metrics.inc("api_auth_failed_total")
			s.fail(w, r, http.StatusUnauthorized, "X-API-Key is required")
			return
		}
		k, err := s.st.FindAPIKey(auth.HashAPIKey(key))
		if err != nil {
			s.metrics.inc("api_auth_failed_total")
			s.fail(w, r, http.StatusUnauthorized, "invalid API key")
			return
		}
		// ID key disimpan ke context agar identify_logs.api_key_id terisi (audit per key).
		ctx := context.WithValue(r.Context(), apiKeyIDKey, k.ID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) cookieName() string { return "dash_token" }

func (s *Server) currentPV() string {
	return auth.PasswordVerifier(s.cfg.JWTSecret, s.passwordHash())
}

// requireSessionOrAPIKey menerima sesi dashboard ATAU header X-API-Key.
// Dipakai endpoint yang dibutuhkan dashboard (cookie) dan integrasi (header).
func (s *Server) requireSessionOrAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.hasSession(r) {
			s.noStore(w)
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("X-API-Key") != "" {
			s.requireAPIKey(next).ServeHTTP(w, r)
			return
		}
		s.fail(w, r, http.StatusUnauthorized, "session or X-API-Key is required")
	})
}

// streamConfig godoc
// @Summary Konfigurasi stream (resolusi, fps, batas wajah per frame)
// @Tags stream
// @Produce json
// @Success 200 {object} api.StreamConfig
// @Failure 401 {object} dto.Error
// @Security ApiKeyAuth
// @Router /stream/config [get]
func (s *Server) streamConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.streamSettings())
}

func (s *Server) hasSession(r *http.Request) bool {
	c, err := r.Cookie(s.cookieName())
	if err != nil {
		return false
	}
	return auth.ParseJWT(s.cfg.JWTSecret, c.Value, s.currentPV()) == nil
}

func (s *Server) noStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("Pragma", "no-cache")
}

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.hasSession(r) {
			if r.Method == http.MethodGet {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
				return
			}
			s.fail(w, r, http.StatusUnauthorized, "invalid session")
			return
		}
		s.noStore(w)
		if (r.Method == http.MethodPost || r.Method == http.MethodPatch) && !sameOrigin(r) {
			s.fail(w, r, http.StatusForbidden, "invalid origin")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

// ---------- login ----------

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.noStore(w)
	if s.hasSession(r) {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	help := ""
	switch r.URL.Query().Get("help") {
	case "password":
		help = "Reset password: log in with the current password, then change it in Settings. There is no email reset."
	case "account":
		help = "Dashboard accounts are created by the admin (single-user). Self sign-up is not available."
	}
	s.renderStandalone(w, "login.html", map[string]any{
		"Error": "", "Help": help, "DefaultPassword": s.passwordHash() == "", "AppName": AppName,
	})
}

func (s *Server) loginSubmit(w http.ResponseWriter, r *http.Request) {
	s.noStore(w)
	if s.hasSession(r) {
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
		return
	}
	if !s.limiter.allow("login:"+s.clientIP(r), s.intSetting("login_rate_limit_per_min", 5)) {
		s.renderStandalone(w, "login.html", map[string]any{"Error": "too many attempts, try again later", "Help": "", "DefaultPassword": s.passwordHash() == "", "AppName": AppName})
		return
	}
	pw := r.FormValue("password")
	if !auth.VerifyPassword(pw, s.passwordHash()) {
		s.metrics.inc("login_failed_total")
		s.renderStandalone(w, "login.html", map[string]any{"Error": "wrong password", "Help": "", "DefaultPassword": s.passwordHash() == "", "AppName": AppName})
		return
	}
	token, err := auth.IssueJWT(s.cfg.JWTSecret, s.currentPV(), 24*time.Hour)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to create session")
		return
	}
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // HttpOnly+SameSite diset, Secure dinamis
		Name: s.cookieName(), Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: 86400, Secure: s.isHTTPS(r),
	})
	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

func (s *Server) isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	for _, n := range s.cfg.TrustedProxyNets {
		if ip != nil && n.Contains(ip) {
			return r.Header.Get("X-Forwarded-Proto") == "https"
		}
	}
	return false
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.noStore(w)
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode}) //nolint:gosec // cookie penghapusan
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (s *Server) root(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		s.notFound(w, r, "The page you are looking for does not exist.", "/dashboard", "Back to dashboard")
		return
	}
	target := "/login"
	if s.hasSession(r) {
		target = "/dashboard"
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// safeHTML menandai string yang sudah di-escape oleh pemanggil.
//
// dtJSON dipakai tombol refresh datatable: klien meminta data, bukan HTML.
type dtJSON struct {
	ID        string       `json:"id"`
	Headers   []string     `json:"headers"`
	Rows      []dtRowJSON  `json:"rows"`
	Total     int          `json:"total"`
	PerPage   int          `json:"per_page"`
	Page      int          `json:"page"`
	Pages     int          `json:"pages"`
	PrevURL   string       `json:"prev_url,omitempty"`
	NextURL   string       `json:"next_url,omitempty"`
	PageLinks []dtPageJSON `json:"page_links"`
}

type dtPageJSON struct {
	Label   string `json:"label"`
	URL     string `json:"url,omitempty"`
	Current bool   `json:"current,omitempty"`
	Gap     bool   `json:"gap,omitempty"`
}

type dtRowJSON struct {
	Action string   `json:"action"`
	Cells  []string `json:"cells"`
}

func wantsDTJSON(r *http.Request) bool { return r.URL.Query().Get("format") == "json" }

// writeDTJSON mengirim isi datatable sebagai JSON. Halaman tetap dirender server;
// refresh tabel dilakukan di klien supaya tidak mengirim ulang seluruh halaman.
func writeDTJSON(w http.ResponseWriter, dt dtData) {
	pages := (dt.Total + dt.PerPage - 1) / dt.PerPage
	if pages < 1 {
		pages = 1
	}
	out := dtJSON{ID: dt.ID, Headers: dt.Headers, Total: dt.Total, PerPage: dt.PerPage, Pages: pages, PrevURL: dt.PrevURL, NextURL: dt.NextURL, Rows: make([]dtRowJSON, 0, len(dt.Rows))}
	for _, pl := range dt.PageLinks {
		out.PageLinks = append(out.PageLinks, dtPageJSON{Label: pl.Label, URL: pl.URL, Current: pl.Current, Gap: pl.Gap})
	}
	for _, row := range dt.Rows {
		cells := make([]string, 0, len(row.Cells))
		for _, c := range row.Cells {
			cells = append(cells, string(c))
		}
		out.Rows = append(out.Rows, dtRowJSON{Action: string(row.Action), Cells: cells})
	}
	writeJSON(w, http.StatusOK, out)
}

// templateFuncs dipakai semua template (dict untuk memanggil komponen dengan argumen).
func templateFuncs() template.FuncMap {
	return template.FuncMap{
		"dict": func(kv ...any) map[string]any {
			m := make(map[string]any, len(kv)/2)
			for i := 0; i+1 < len(kv); i += 2 {
				if k, ok := kv[i].(string); ok {
					m[k] = kv[i+1]
				}
			}
			return m
		},
	}
}

// safeHTML menandai string yang sudah di-escape oleh pemanggil.
//
//nolint:gosec // input sudah di-escape sebelum dipanggil
func safeHTML(s string) template.HTML { return template.HTML(s) }

// confirmForm membuat form hapus dengan ikon (dialog konfirmasi reusable #dlg-confirm).
// Wajib untuk semua aksi hapus: tanpa ini dialog tidak muncul.
func confirmForm(action, title, text, label string, hidden ...string) template.HTML {
	var b strings.Builder
	b.WriteString(`<form method="post" action="` + stdhtml.EscapeString(action) + `" data-confirm-title="` + stdhtml.EscapeString(title) +
		`" data-confirm-text="` + stdhtml.EscapeString(text) + `">`)
	for i := 0; i+1 < len(hidden); i += 2 {
		b.WriteString(`<input type="hidden" name="` + stdhtml.EscapeString(hidden[i]) + `" value="` + stdhtml.EscapeString(hidden[i+1]) + `">`)
	}
	b.WriteString(`<button class="dt-icon danger" type="submit" title="` + stdhtml.EscapeString(label) + `" aria-label="` + stdhtml.EscapeString(label) + `">` + iconTrash + `</button></form>`)
	return safeHTML(b.String())
}

// Ikon Phosphor (inline, tanpa CDN).
const (
	iconTrash   = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M216,48H176V40a24,24,0,0,0-24-24H104A24,24,0,0,0,80,40v8H40a8,8,0,0,0,0,16h8V208a16,16,0,0,0,16,16H192a16,16,0,0,0,16-16V64h8a8,8,0,0,0,0-16ZM96,40a8,8,0,0,1,8-8h48a8,8,0,0,1,8,8v8H96Zm96,168H64V64H192ZM112,104v64a8,8,0,0,1-16,0V104a8,8,0,0,1,16,0Zm48,0v64a8,8,0,0,1-16,0V104a8,8,0,0,1,16,0Z"/></svg>`
	iconPencil  = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M227.31,73.37,182.63,28.68a16,16,0,0,0-22.63,0L36.69,152A15.86,15.86,0,0,0,32,163.31V208a16,16,0,0,0,16,16H92.69A15.86,15.86,0,0,0,104,219.31L227.31,96a16,16,0,0,0,0-22.63ZM92.69,208H48V163.31l88-88L180.69,120ZM192,108.68,147.31,64l24-24L216,84.68Z"/></svg>`
	iconVectors = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M216,36H40a8,8,0,0,0-8,8V84a8,8,0,0,0,16,0V52H208V84a8,8,0,0,0,16,0V44A8,8,0,0,0,216,36ZM216,172a8,8,0,0,0-8,8v32H48V180a8,8,0,0,0-16,0v40a8,8,0,0,0,8,8H216a8,8,0,0,0,8-8V180A8,8,0,0,0,216,172ZM88,96a8,8,0,0,0-8,8v48a8,8,0,0,0,16,0V104A8,8,0,0,0,88,96Zm40-16a8,8,0,0,0-8,8v80a8,8,0,0,0,16,0V88A8,8,0,0,0,128,80Zm40,32a8,8,0,0,0-8,8v32a8,8,0,0,0,16,0V120A8,8,0,0,0,168,112Z"/></svg>`
	iconCheck   = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M232.49,80.49l-128,128a12,12,0,0,1-17,0l-56-56a12,12,0,1,1,17-17L96,183,215.51,63.51a12,12,0,0,1,17,17Z"/></svg>`
)

// actionLink membuat tombol ikon untuk aksi non-destructive.
func actionLink(url, label, icon, extraClass string) string {
	return `<a class="dt-icon ` + extraClass + `" href="` + stdhtml.EscapeString(url) + `" hx-get="` + stdhtml.EscapeString(url) +
		`" hx-target="#page" hx-swap="innerHTML" hx-push-url="true" title="` + stdhtml.EscapeString(label) + `" aria-label="` + stdhtml.EscapeString(label) + `">` + icon + `</a>`
}

// actionRow membungkus semua aksi satu baris tabel jadi satu flex row.
// Jangan pernah menaruh form/aksi di luar sini: tombol akan turun ke bawah.
func actionRow(items ...string) template.HTML {
	return safeHTML(`<span class="dt-action">` + strings.Join(items, "") + `</span>`)
}

// notFound merender halaman 404 di dalam app. Untuk request htmx dikirim fragmen
// supaya tetap masuk ke #page, bukan layout penuh di dalam layout.
// notFound merender 404 memakai layout app kalau sesi masih valid, sehingga sidebar,
// topbar, dan tema tetap sama seperti halaman lain. Tanpa sesi (atau kalau render
// gagal), fallback ke halaman error standalone.
func (s *Server) notFound(w http.ResponseWriter, r *http.Request, message, backURL, backLabel string) {
	if !s.hasSession(r) {
		s.renderError(w, r, http.StatusNotFound, "Page not found", message)
		return
	}
	data := s.base("Page not found", "")
	data["PageTitle"] = "Page not found"
	data["PageDescription"] = message
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {backLabel, backURL}}
	data["Message"] = message
	data["BackURL"] = backURL
	data["BackLabel"] = backLabel

	files := []string{
		"dist/templates/layouts/app.html",
		"dist/templates/components/confirm-dialog.html",
		"dist/templates/components/toast.html",
		"dist/templates/components/page-header.html",
		"dist/templates/views/app/error.html",
	}
	if r.Header.Get("HX-Request") == "true" {
		files = []string{"dist/templates/components/page-header.html", "dist/templates/views/app/error.html"}
	}
	t, err := template.New("x").Funcs(templateFuncs()).ParseFS(web.Dist, files...)
	if err != nil {
		s.renderError(w, r, http.StatusNotFound, "Page not found", message)
		return
	}
	tpl := "layout"
	if r.Header.Get("HX-Request") == "true" {
		tpl = "content"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	s.noStore(w)
	w.WriteHeader(http.StatusNotFound)
	if err := t.ExecuteTemplate(w, tpl, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, code int, title, message string) {
	home, label := "/login", "Back to login"
	if s.hasSession(r) {
		home, label = "/dashboard", "Back to dashboard"
	}
	page := fmt.Sprintf("dist/templates/error/%d.html", code)
	tmpl, err := template.ParseFS(web.Dist, page)
	if err != nil {
		http.Error(w, message, code)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	s.noStore(w)
	w.WriteHeader(code)
	_ = tmpl.Execute(w, map[string]any{
		"Code": title, "Message": message, "Home": home, "HomeLabel": label, "AppName": AppName,
	})
}

const cspStrict = "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
const cspSwagger = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'"

// securityHeaders memasang header keamanan global; hanya /swagger/ yang longgar.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		if s.isHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if strings.HasPrefix(r.URL.Path, "/swagger/") {
			h.Set("Content-Security-Policy", cspSwagger)
		} else {
			h.Set("Content-Security-Policy", cspStrict)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("panic: %v", rec)
				s.renderError(w, r, http.StatusInternalServerError, "Something went wrong", "The server hit an unexpected error. Please try again.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// ---------- render ----------

type pageData map[string]any

type crumb struct {
	Label string
	URL   string
}

// settingErrors memetakan kode ?error= di halaman Setting ke pesan yang sesuai.
var settingErrors = map[string]string{
	"password":  "Passwords do not match or are shorter than 8 characters.",
	"threshold": "Match threshold must be greater than 0.1 and at most 1.0.",
	"limit":     "Rate limit or log retention value is out of range.",
	"stream":    "Nilai stream tidak valid (resolusi, fps 1–30, max wajah 1–20).",
}

var menuDescriptions = map[string]string{
	"dashboard":  "Live snapshot of recognition activity, vectors, and model health.",
	"dataset":    "Manage enrolled people, their reference vectors, and validation results.",
	"training":   "Review MATCH candidates before they join the dataset.",
	"playground": "Upload a face and test identification against the current model.",
	"evaluate":   "Compare vectors of one person to see how consistent they are.",
	"api-keys":   "Create and revoke API keys for backend integrations.",
	"origins":    "Control which browser origins may call the API.",
	"setting":    "Adjust matching thresholds, rate limits, and dashboard access.",
}

func (s *Server) base(title, menu string) pageData {
	desc := menuDescriptions[menu]
	if desc == "" {
		desc = title
	}
	var crumbs []crumb
	if menu != "dashboard" {
		crumbs = append(crumbs, crumb{"Dashboard", "/dashboard"})
	}
	return pageData{
		"Title": title, "Menu": menu,
		"PageTitle": title, "PageDescription": desc, "Breadcrumbs": crumbs, "AppName": AppName,
	}
}

func (s *Server) render(w http.ResponseWriter, r *http.Request, page string, data pageData) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// Semua pesan error form tampil sebagai toast (komponen "toast"), bukan teks di halaman.
	if e, ok := data["Error"].(string); ok && e != "" {
		data["ToastError"] = e
	}
	if r.Header.Get("HX-Request") == "true" {
		t, err := template.New("x").Funcs(templateFuncs()).ParseFS(web.Dist,
			"dist/templates/components/datatable.html",
			"dist/templates/components/page-header.html",
			"dist/templates/components/photo-input.html",
			"dist/templates/components/toast.html",
			"dist/templates/views/app/"+page)
		if err != nil {
			http.Error(w, "template: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if err := t.ExecuteTemplate(w, "content", data); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Toast dikirim lewat out-of-band swap karena berada di luar #page.
		if data["Flash"] != nil || data["ToastError"] != nil {
			data["OOB"] = true
			if err := t.ExecuteTemplate(w, "toast", data); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
			}
		}
		return
	}
	t, err := template.New("x").Funcs(templateFuncs()).ParseFS(web.Dist, "dist/templates/layouts/app.html", "dist/templates/components/confirm-dialog.html", "dist/templates/components/toast.html", "dist/templates/components/datatable.html", "dist/templates/components/page-header.html", "dist/templates/components/photo-input.html", "dist/templates/views/app/"+page)
	if err != nil {
		http.Error(w, "template: "+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := t.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s *Server) renderStandalone(w http.ResponseWriter, page string, data map[string]any) {
	t, err := template.ParseFS(web.Dist, "dist/templates/views/auth/"+page)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = t.Execute(w, data)
}

// ---------- dashboard pages ----------

func (s *Server) pageDashboard(w http.ResponseWriter, r *http.Request) {
	st, err := s.st.Stats()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	trend, err := s.st.IdentifyTrend(7)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	recent, err := s.st.RecentActivityLastHour(8)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	labels := make([]string, 0, len(st.PerPerson))
	values := make([]int, 0, len(st.PerPerson))
	for _, p := range st.PerPerson {
		labels = append(labels, p.Name)
		values = append(values, p.Vectors)
	}
	chartJSON, _ := json.Marshal(map[string]any{"labels": labels, "values": values})
	trendJSON, _ := json.Marshal(trend)

	last7 := 0
	for _, n := range trend {
		last7 += n
	}
	delta := ""
	if len(trend) >= 2 {
		prev := trend[len(trend)-2]
		cur := trend[len(trend)-1]
		if prev > 0 {
			delta = fmt.Sprintf("%+.1f%%", float64(cur-prev)/float64(prev)*100)
		} else if cur > 0 {
			delta = "+100%"
		}
	}

	type activityRow struct {
		Name  string
		Count int
		When  string
	}
	act := make([]activityRow, 0, len(recent))
	for _, a := range recent {
		act = append(act, activityRow{a.Name, a.Count, a.Last.Format("02 Jan 15:04")})
	}

	matchRate := 0
	if last7 > 0 {
		matchRate = st.Match7d * 100 / last7
	}

	data := s.base("Dashboard", "dashboard")
	pending, _ := s.st.CountReviews()
	data["Stats"] = map[string]any{
		"Persons": st.Persons, "Vectors": st.Vectors, "Identifies": st.Identifies,
		"Match7d": st.Match7d, "Unknown7d": st.Unknown7d, "Last7": last7, "Delta": delta,
		"MatchRate": matchRate, "Pending": pending,
	}
	data["ChartJSON"] = string(chartJSON)
	data["TrendJSON"] = string(trendJSON)
	data["Activity"] = act
	s.render(w, r, "dashboard.html", data)
}

func (s *Server) pageDataset(w http.ResponseWriter, r *http.Request) {
	page := dtPage(r)
	size := dtSize(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := s.st.ListPersons(page, size, q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows := make([]dtRow, 0, len(items))
	for _, p := range items {
		id := url.PathEscape(p.ID)
		action := actionRow(
			actionLink("/dataset/"+id, "View vectors", iconVectors, ""),
			actionLink("/dataset/"+id+"/edit", "Edit name", iconPencil, ""),
			string(confirmForm("/dataset/"+id+"/delete", "Delete person?",
				"\""+p.Name+"\" with "+strconv.Itoa(p.Vectors)+" vectors and the photo will be permanently deleted.", "Delete person")),
		)
		rows = append(rows, dtRow{Action: action, Cells: []template.HTML{
			safeHTML(stdhtml.EscapeString(p.Name)),            //nolint:gosec // escaped
			safeHTML(strconv.Itoa(p.Vectors)),                 //nolint:gosec // angka
			safeHTML(strconv.Itoa(p.Matches)),                 //nolint:gosec // angka
			safeHTML(p.CreatedAt.Format("02 Jan 2006 15:04")), //nolint:gosec // timestamp
		}})
	}
	data := s.base("Dataset", "dataset")
	dt := buildDT("dt-dataset", "/dataset", "Search name", q, "/dataset", []string{"Name", "Vectors", "Matches", "Created"}, rows, page, size, total)
	dt.AddURL, dt.AddLabel = "/dataset/new", "Add person"
	dt.RefreshURL = "/dataset"
	dt.EmptyText = "No people yet. Add one with the + button above."
	if wantsDTJSON(r) {
		writeDTJSON(w, dt)
		return
	}
	data["DT"] = dt
	s.render(w, r, "dataset.html", data)
}

func (s *Server) deletePersonDash(w http.ResponseWriter, r *http.Request) {
	if photo, err := s.st.DeletePerson(r.PathValue("id")); err == nil && photo != "" {
		_ = os.Remove(photo) //nolint:gosec // path dari DB, dibuat server
	}
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset", http.StatusSeeOther)
}

func (s *Server) deleteVectorDash(w http.ResponseWriter, r *http.Request) {
	personID := r.PathValue("id")
	if err := s.st.DeleteVector(personID, r.PathValue("vectorID")); err != nil && !errors.Is(err, store.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset/"+url.PathEscape(personID), http.StatusSeeOther)
}

func (s *Server) pageDatasetNew(w http.ResponseWriter, r *http.Request) {
	data := s.base("Add person", "dataset")
	data["PageDescription"] = "Add a new person together with reference vectors from photos."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}}
	data["Action"] = "/dataset/new"
	data["Error"] = r.URL.Query().Get("error")
	s.render(w, r, "dataset-new.html", data)
}

// createPersonDash: form dashboard, bukan API. Validasi bentuk di sini, pemrosesan di embedUpload.
func (s *Server) createPersonDash(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		redirectDatasetError(w, r, "invalid")
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 64 {
		redirectDatasetError(w, r, "name")
		return
	}
	if _, err := s.st.PersonByName(name); err == nil {
		redirectDatasetError(w, r, "duplicate")
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		redirectDatasetError(w, r, "image")
		return
	}
	var embeddings [][]byte
	var photoPath string
	for i, fh := range files {
		emb, jpg, err := s.embedUpload(fh)
		if err != nil {
			s.removePhoto(photoPath)
			redirectDatasetError(w, r, err.Error())
			return
		}
		embeddings = append(embeddings, emb)
		if i == 0 {
			photoPath = filepath.Join(s.cfg.PhotosDir(), uuid.Must(uuid.NewV7()).String()+".jpg")
			if err := os.WriteFile(photoPath, jpg, 0o600); err != nil { //nolint:gosec // path dibuat server
				redirectDatasetError(w, r, "photo")
				return
			}
		}
	}
	if _, err := s.st.CreatePerson(name, photoPath, embeddings); err != nil {
		s.removePhoto(photoPath)
		redirectDatasetError(w, r, "save")
		return
	}
	s.metrics.inc("person_enrolled_total")
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset", http.StatusSeeOther)
}

func (s *Server) removePhoto(path string) {
	if path != "" {
		_ = os.Remove(path) //nolint:gosec // path dibuat server
	}
}

// redirectDatasetError mengirim pesan asli (bukan kode) sebagai query, template yang meng-escape.
func redirectDatasetError(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/dataset/new?error="+url.QueryEscape(msg), http.StatusSeeOther)
}

func (s *Server) pageDatasetEdit(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "The person you want to edit no longer exists.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderDatasetEdit(w, r, p, r.URL.Query().Get("error"))
}

func (s *Server) renderDatasetEdit(w http.ResponseWriter, r *http.Request, p store.Person, msg string) {
	data := s.base("Edit person", "dataset")
	data["PageDescription"] = "Ganti nama person. Vektor dan foto tidak berubah."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}}
	data["Action"] = "/dataset/" + url.PathEscape(p.ID) + "/edit"
	data["PersonID"] = p.ID
	data["Name"] = p.Name
	data["Error"] = msg
	s.render(w, r, "dataset-edit.html", data)
}

func (s *Server) renamePersonDash(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 64 {
		s.renderDatasetEdit(w, r, p, "Name is required, 1 to 64 characters.")
		return
	}
	if name != p.Name {
		if other, err := s.st.PersonByName(name); err == nil && other.ID != p.ID {
			s.renderDatasetEdit(w, r, p, "The name \""+name+"\" is already used by another person.")
			return
		}
		if err := s.st.RenamePerson(p.ID, name); err != nil {
			s.renderDatasetEdit(w, r, p, "Failed to save the name.")
			return
		}
	}
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset", http.StatusSeeOther)
}

func (s *Server) pagePerson(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found. It may have been removed from the dataset.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	vecs, _ := s.st.PersonVectors(p.ID)
	page := dtPage(r)
	size := dtSize(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var all []dtRow
	for _, v := range vecs {
		f, err := vector.DecodeEmbedding(v.Embedding)
		if err != nil {
			continue
		}
		parts := make([]string, 0, len(f))
		for _, x := range f {
			parts = append(parts, strconv.FormatFloat(float64(x), 'f', 4, 32))
		}
		values := strings.Join(parts, " ")
		if q != "" && !strings.Contains(v.ID, q) && !strings.Contains(values, q) {
			continue
		}
		all = append(all, dtRow{Action: actionRow(string(confirmForm("/dataset/"+url.PathEscape(p.ID)+"/vectors/"+url.PathEscape(v.ID)+"/delete",
			"Delete vector?", "One reference vector will be permanently deleted. The person and other vectors stay unchanged.", "Delete vector"))),
			Cells: []template.HTML{
				safeHTML(stdhtml.EscapeString(v.ID)),   //nolint:gosec // escaped
				safeHTML(stdhtml.EscapeString(values)), //nolint:gosec // escaped
			}})
	}
	items, total := paginate(all, page, size)
	photo := ""
	if p.Photo != "" {
		photo = "/media/" + p.ID
	}
	data := s.base(p.Name, "dataset")
	data["PageDescription"] = "Profile, validation summary, and embedding vectors."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}}
	data["Person"] = p
	data["PhotoURL"] = photo
	dt := buildDT("dt-vectors", "/dataset/"+url.PathEscape(p.ID), "Search vector", q, "/dataset/"+url.PathEscape(p.ID), []string{"Vector ID", "Values (128)"}, items, page, size, total)
	dt.AddURL, dt.AddLabel = "/dataset/"+url.PathEscape(p.ID)+"/new-vector", "Add vector"
	dt.RefreshURL = "/dataset/" + url.PathEscape(p.ID)
	dt.EmptyText = "No vectors yet. Add one with the + button above."
	if wantsDTJSON(r) {
		writeDTJSON(w, dt)
		return
	}
	data["DT"] = dt
	s.render(w, r, "person.html", data)
}

func (s *Server) pageVectorNew(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found, cannot add vectors.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	back := "/dataset/" + url.PathEscape(p.ID)
	data := s.base("Add vector", "dataset")
	data["PageDescription"] = "Add reference vectors for " + p.Name + "."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}, {p.Name, back}}
	data["Action"] = back + "/new-vector"
	data["BackURL"] = back
	data["Error"] = r.URL.Query().Get("error")
	s.render(w, r, "vector-new.html", data)
}

func (s *Server) createVectorDash(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	back := "/dataset/" + url.PathEscape(p.ID)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		http.Redirect(w, r, back+"/new-vector?error="+url.QueryEscape("Invalid upload."), http.StatusSeeOther)
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		http.Redirect(w, r, back+"/new-vector?error="+url.QueryEscape("Choose at least one photo."), http.StatusSeeOther)
		return
	}
	var embeddings [][]byte
	for _, fh := range files {
		emb, _, err := s.embedUpload(fh)
		if err != nil {
			http.Redirect(w, r, back+"/new-vector?error="+url.QueryEscape(err.Error()), http.StatusSeeOther)
			return
		}
		embeddings = append(embeddings, emb)
	}
	if err := s.st.AddVectors(p.ID, embeddings); err != nil {
		redirectDatasetError(w, r, "Failed to save vectors.")
		return
	}
	s.notifyDashboard()
	http.Redirect(w, r, back, http.StatusSeeOther)
}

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

func (s *Server) pagePlayground(w http.ResponseWriter, r *http.Request) {
	data := s.base("Playground", "playground")
	data["StreamConfig"] = s.streamSettings()
	if r.URL.Query().Get("error") != "" {
		data["Error"] = r.URL.Query().Get("error")
	}
	s.render(w, r, "playground.html", data)
}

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

func (s *Server) pageSetting(w http.ResponseWriter, r *http.Request) {
	data := s.base("Settings", "setting")
	data["Swagger"] = s.swaggerEnabled()
	data["Threshold"] = s.settings.get("match_threshold", "0.45")
	data["VerifyThreshold"] = s.settings.get("verify_threshold", "0.45")
	data["LoginLimit"] = s.settings.get("login_rate_limit_per_min", "5")
	data["IdentifyLimit"] = s.settings.get("identify_rate_limit_per_min", "30")
	data["PageSize"] = s.pageSize()
	data["AutoActivate"] = s.settings.get("auto_activate_training", "true") != "false"
	data["LogRetention"] = s.settings.get("log_retention_days", "30")
	data["Version"] = "dev"
	sc := s.streamSettings()
	data["StreamResolution"] = fmt.Sprintf("%dx%d", sc.Width, sc.Height)
	data["StreamFPS"] = sc.FPS
	data["StreamMaxFaces"] = sc.MaxFaces
	if e := r.URL.Query().Get("error"); e != "" {
		data["Error"] = settingErrors[e]
	}
	if r.URL.Query().Get("saved") != "" {
		data["Flash"] = "Settings saved"
	}
	s.render(w, r, "setting.html", data)
}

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

func (s *Server) saveSetting(w http.ResponseWriter, r *http.Request) {
	threshold := r.FormValue("threshold")
	tf, err := strconv.ParseFloat(threshold, 64)
	if err != nil || tf <= 0.1 || tf > 1 {
		http.Redirect(w, r, "/setting?error=threshold", http.StatusSeeOther)
		return
	}
	verifyThreshold := r.FormValue("verify_threshold")
	vf, err0 := strconv.ParseFloat(verifyThreshold, 64)
	if err0 != nil || vf <= 0.1 || vf > 1 {
		http.Redirect(w, r, "/setting?error=threshold", http.StatusSeeOther)
		return
	}
	loginLimit, err1 := strconv.Atoi(r.FormValue("login_limit"))
	idLimit, err2 := strconv.Atoi(r.FormValue("identify_limit"))
	retention, err3 := strconv.Atoi(r.FormValue("log_retention_days"))
	if err1 != nil || loginLimit < 1 || loginLimit > 100 || err2 != nil || idLimit < 1 || idLimit > 1000 || err3 != nil || retention < 1 || retention > 365 {
		http.Redirect(w, r, "/setting?error=limit", http.StatusSeeOther)
		return
	}
	resolution := r.FormValue("stream_resolution")
	if resolution == "" {
		resolution = s.settings.get("stream_resolution", "640x480")
	}
	if _, ok := streamResolutions[resolution]; !ok {
		http.Redirect(w, r, "/setting?error=stream", http.StatusSeeOther)
		return
	}
	streamFPS, err4 := strconv.Atoi(r.FormValue("stream_fps"))
	if err4 != nil || streamFPS < streamFPSMin || streamFPS > streamFPSMax {
		http.Redirect(w, r, "/setting?error=stream", http.StatusSeeOther)
		return
	}
	streamMaxFaces, err5 := strconv.Atoi(r.FormValue("stream_max_faces"))
	if err5 != nil || streamMaxFaces < streamMaxFacesMin || streamMaxFaces > streamMaxFacesMax {
		http.Redirect(w, r, "/setting?error=stream", http.StatusSeeOther)
		return
	}
	swagger := "false"
	if r.FormValue("swagger") == "on" {
		swagger = "true"
	}
	auto := "false"
	if r.FormValue("auto_activate") == "on" {
		auto = "true"
	}
	for k, v := range map[string]string{
		"match_threshold": threshold, "verify_threshold": verifyThreshold, "login_rate_limit_per_min": strconv.Itoa(loginLimit),
		"identify_rate_limit_per_min": strconv.Itoa(idLimit), "swagger_enabled": swagger,
		"auto_activate_training": auto, "log_retention_days": strconv.Itoa(retention),
		"stream_resolution": resolution, "stream_fps": strconv.Itoa(streamFPS),
		"stream_max_faces": strconv.Itoa(streamMaxFaces),
	} {
		if err := s.settings.set(k, v); err != nil {
			http.Error(w, "failed to save", http.StatusInternalServerError)
			return
		}
	}
	http.Redirect(w, r, "/setting?saved=1", http.StatusSeeOther)
}

func (s *Server) savePassword(w http.ResponseWriter, r *http.Request) {
	next, confirm := r.FormValue("new"), r.FormValue("confirm")
	if len(next) < 8 || next != confirm {
		http.Redirect(w, r, "/setting?error=password", http.StatusSeeOther)
		return
	}
	hash, err := auth.HashPassword(next)
	if err != nil {
		http.Error(w, "gagal hash", http.StatusInternalServerError)
		return
	}
	if err := s.settings.set("dashboard_password_hash", hash); err != nil {
		http.Error(w, "failed to save", http.StatusInternalServerError)
		return
	}
	// token lama mati karena pv berubah
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode}) //nolint:gosec // cookie penghapusan
	http.Redirect(w, r, "/login", http.StatusSeeOther)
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

type dtRow struct {
	Action template.HTML
	Cells  []template.HTML
}

type dtPageLink struct {
	Label    string
	URL      string
	Current  bool
	Disabled bool
	Gap      bool
}

type dtSizeOption struct {
	Value    int
	URL      string
	Selected bool
}

type dtData struct {
	ID                string
	HasSearch         bool
	SearchURL         string
	SearchPlaceholder string
	SearchValue       string
	AddURL            string
	AddLabel          string
	RefreshURL        string
	EmptyText         string
	BaseURL           string
	Query             string
	Headers           []string
	Rows              []dtRow
	PageLinks         []dtPageLink
	PrevURL           string
	NextURL           string
	SizeOptions       []dtSizeOption
	Total             int
	PerPage           int
	Colspan           int
}

func dtPage(r *http.Request) int {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		return 1
	}
	return page
}

func dtSize(r *http.Request) int {
	size, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	switch size {
	case 10, 25, 50, 100:
		return size
	}
	return 10
}

func paginate[T any](items []T, page, size int) ([]T, int) {
	total := len(items)
	if page < 1 {
		page = 1
	}
	start := (page - 1) * size
	if start >= total {
		return []T{}, total
	}
	end := start + size
	if end > total {
		end = total
	}
	return items[start:end], total
}

func buildDT(id, searchURL, placeholder, q, baseURL string, headers []string, rows []dtRow, page, perPage, total int) dtData {
	if perPage <= 0 {
		perPage = 10
	}
	pages := (total + perPage - 1) / perPage
	if pages < 1 {
		pages = 1
	}
	if page > pages {
		page = pages
	}
	mkURL := func(p int) string {
		return fmt.Sprintf("%s?page=%d&per_page=%d&q=%s", baseURL, p, perPage, url.QueryEscape(q))
	}
	d := dtData{
		ID: id, HasSearch: searchURL != "", SearchURL: searchURL, SearchPlaceholder: placeholder,
		SearchValue: q, BaseURL: baseURL, Query: q, Headers: headers, Rows: rows,
		Total: total, PerPage: perPage, Colspan: len(headers) + 1,
	}
	if page > 1 {
		d.PrevURL = mkURL(page - 1)
	}
	if page < pages {
		d.NextURL = mkURL(page + 1)
	}
	pageLink := func(p int, label string, current bool) dtPageLink {
		return dtPageLink{Label: label, URL: mkURL(p), Current: current}
	}
	switch {
	case pages <= 7:
		for p := 1; p <= pages; p++ {
			d.PageLinks = append(d.PageLinks, pageLink(p, strconv.Itoa(p), p == page))
		}
	default:
		last := 0
		add := func(p int, label string) {
			d.PageLinks = append(d.PageLinks, pageLink(p, label, p == page))
			last = p
		}
		add(1, "1")
		if page > 3 {
			d.PageLinks = append(d.PageLinks, dtPageLink{Gap: true, Label: "…"})
		}
		start := page - 1
		if start < 2 {
			start = 2
		}
		end := page + 1
		if end > pages-1 {
			end = pages - 1
		}
		for p := start; p <= end; p++ {
			if p > last {
				add(p, strconv.Itoa(p))
			}
		}
		if page < pages-2 {
			d.PageLinks = append(d.PageLinks, dtPageLink{Gap: true, Label: "…"})
		}
		if last < pages {
			add(pages, strconv.Itoa(pages))
		}
	}
	for _, size := range []int{10, 25, 50, 100} {
		d.SizeOptions = append(d.SizeOptions, dtSizeOption{
			Value: size, Selected: size == perPage,
			URL: fmt.Sprintf("%s?page=1&per_page=%d&q=%s", baseURL, size, url.QueryEscape(q)),
		})
	}
	return d
}

// ---------- training berbasis review ----------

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
