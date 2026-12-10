package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	stdhtml "html"
	"html/template"
	"image"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"sawang-face-recognition/internal/api/dto"
	"sawang-face-recognition/web"
)

// formatBytesCompact seperti formatBytes tanpa spasi untuk log request.
func formatBytesCompact(n int64) string {
	return strings.ReplaceAll(formatBytes(n), " ", "")
}

// formatBytes menampilkan ukuran dengan unit otomatis (B, KB, MB, ...).
func formatBytes(n int64) string {
	const unit = int64(1024)
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := unit, 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errDTO = dto.Error

func (s *Server) fail(w http.ResponseWriter, r *http.Request, status int, msg string) {
	writeJSON(w, status, errDTO{Error: msg, RequestID: reqID(r)})
}

func pageParams(r *http.Request, defSize int) (page, size int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	size, _ = strconv.Atoi(r.URL.Query().Get("per_page"))
	if size <= 0 {
		size = defSize
	}
	if size > 100 {
		size = 100
	}
	return
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func readUpload(w http.ResponseWriter, r *http.Request, field string) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body sudah dibatasi MaxBytesReader
		return nil, fmt.Errorf("invalid upload: %w", err)
	}
	f, _, err := r.FormFile(field)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(f)
}

func imageSize(data []byte) (int, int, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, err
	}
	return cfg.Width, cfg.Height, nil
}

// ---------- API handlers ----------

var errImageTooLarge = errors.New("image is too large")

var errNotImage = errors.New("file is not an image")

// readUploadImage membaca upload dan menolak gambar > 40 MP sebelum deteksi.
func readUploadImage(w http.ResponseWriter, r *http.Request, field string) ([]byte, error) {
	data, err := readUpload(w, r, field)
	if err != nil {
		return nil, err
	}
	wpx, hpx, err := imageSize(data)
	if err != nil {
		return nil, errNotImage
	}
	if wpx*hpx > maxPixels {
		return nil, errImageTooLarge
	}
	return data, nil
}

func verifyErrorStatus(err error) int {
	if errors.Is(err, errImageTooLarge) {
		return http.StatusBadRequest
	}
	return http.StatusUnprocessableEntity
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
