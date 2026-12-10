// Package api berisi HTTP API (/api/v1) dan dashboard.
package api

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"io/fs"
	"log"
	"math"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"sawang-face-recognition/web"

	httpSwagger "github.com/swaggo/http-swagger/v2"
	"github.com/swaggo/swag"

	_ "sawang-face-recognition/docs"

	"sawang-face-recognition/internal/api/dto"
	"sawang-face-recognition/internal/config"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
)

const AppName = "Sawang Face Recognition"

const (
	maxUploadBytes = 10 << 20
	maxPixels      = 40_000_000
	defaultPage    = 20
)

type Server struct {
	cfg      *config.Config
	st       *store.Store
	face     *face.Recognizer
	settings *settingsCache
	metrics  *metrics
	limiter  *rateLimiter

	hub     *wsHub
	streams *streamSessions
	sem     chan struct{}
}

func New(cfg *config.Config, st *store.Store, rec *face.Recognizer) *Server {
	s := &Server{
		cfg:      cfg,
		st:       st,
		face:     rec,
		settings: newSettingsCache(st),
		metrics:  newMetrics(),
		limiter:  newRateLimiter(),
		hub:      newWSHub(),
		streams:  newStreamSessions(),
	}
	s.metrics.dbErrors = st.DBErrors
	if cfg.MaxConcurrentID > 0 {
		s.sem = make(chan struct{}, cfg.MaxConcurrentID)
	}
	if cfg.MaxConcurrentID > 0 {
		s.sem = make(chan struct{}, cfg.MaxConcurrentID)
	}
	return s
}

// ---------- settings ----------

type settingsCache struct {
	mu sync.RWMutex
	m  map[string]string
	st *store.Store
}

func newSettingsCache(st *store.Store) *settingsCache {
	c := &settingsCache{st: st, m: map[string]string{}}
	if m, err := st.Settings(); err == nil {
		c.m = m
	}
	return c
}

func (c *settingsCache) get(key, def string) string {
	c.mu.RLock()
	v, ok := c.m[key]
	c.mu.RUnlock()
	if ok {
		return v
	}
	return def
}

func (c *settingsCache) set(key, value string) error {
	if err := c.st.SetSetting(key, value); err != nil {
		return err
	}
	c.mu.Lock()
	c.m[key] = value
	c.mu.Unlock()
	return nil
}

func (s *Server) threshold() float64 {
	v := s.settings.get("match_threshold", "0.45")
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 || f > 1 {
		return 0.45
	}
	return f
}

func (s *Server) pageSize() int {
	n, err := strconv.Atoi(s.settings.get("page_size", "20"))
	if err != nil || n < 10 || n > 100 {
		return 20
	}
	return n
}

func (s *Server) allowedOrigins() []string {
	if v := s.settings.get("allowed_origins", ""); v != "" {
		return splitCSV(v)
	}
	return s.cfg.CORSOrigins
}

func (s *Server) passwordHash() string { return s.settings.get("dashboard_password_hash", "") }

func (s *Server) swaggerEnabled() bool {
	return s.settings.get("swagger_enabled", "true") != "false"
}

// ---------- konfigurasi stream (Playground Stream) ----------

// streamResolutions adalah nilai resolusi yang diterima; stream_resolution hanya
// menjadi constraint getUserMedia di klien, server memakai dimensi frame nyata.
var streamResolutions = map[string][2]int{
	"320x240":  {320, 240},
	"640x480":  {640, 480},
	"1280x720": {1280, 720},
}

// StreamConfig adalah bentuk JSON GET /api/v1/stream/config.
type StreamConfig struct {
	Width    int `json:"width"`
	Height   int `json:"height"`
	FPS      int `json:"fps"`
	MaxFaces int `json:"max_faces"`
}

const (
	streamFPSMin      = 1
	streamFPSMax      = 30
	streamMaxFacesMin = 1
	streamMaxFacesMax = 20
)

// streamSettings membaca ketiga nilai stream dari tabel settings dengan fallback
// default kode, sekaligus menjaga nilainya tetap di rentang valid.
func (s *Server) streamSettings() StreamConfig {
	res := s.settings.get("stream_resolution", "640x480")
	dim, ok := streamResolutions[res]
	if !ok {
		dim = streamResolutions["640x480"]
	}
	fps := s.intSetting("stream_fps", 5)
	if fps < streamFPSMin || fps > streamFPSMax {
		fps = 5
	}
	maxFaces := s.intSetting("stream_max_faces", 3)
	if maxFaces < streamMaxFacesMin || maxFaces > streamMaxFacesMax {
		maxFaces = 3
	}
	return StreamConfig{Width: dim[0], Height: dim[1], FPS: fps, MaxFaces: maxFaces}
}

// ---------- rate limit & metrics ----------

type rateLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func newRateLimiter() *rateLimiter { return &rateLimiter{hits: map[string][]time.Time{}} }

func (l *rateLimiter) allow(key string, limit int) bool {
	if limit <= 0 {
		return true
	}
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-time.Minute)
	var keep []time.Time
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			keep = append(keep, t)
		}
	}
	if len(keep) >= limit {
		l.hits[key] = keep
		return false
	}
	l.hits[key] = append(keep, now)
	return true
}

type metrics struct {
	mu       sync.Mutex
	m        map[string]int64
	buckets  []int64
	count    int64
	sum      float64
	dbErrors func() int64
}

var durationBuckets = []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5}

func newMetrics() *metrics {
	return &metrics{m: map[string]int64{}, buckets: make([]int64, len(durationBuckets))}
}

func (m *metrics) inc(key string) {
	m.mu.Lock()
	m.m[key]++
	m.mu.Unlock()
}

func (m *metrics) observe(d time.Duration) {
	sec := d.Seconds()
	m.mu.Lock()
	for i, le := range durationBuckets {
		if sec <= le {
			m.buckets[i]++
		}
	}
	m.count++
	m.sum += sec
	m.mu.Unlock()
}

func (m *metrics) handler(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	for k, v := range m.m {
		_, _ = fmt.Fprintf(w, "# TYPE %s counter\n%s %d\n", strings.Split(k, "{")[0], k, v)
	}
	if m.dbErrors != nil {
		_, _ = fmt.Fprintf(w, "# TYPE db_errors_total counter\ndb_errors_total %d\n", m.dbErrors())
	}
	_, _ = fmt.Fprintf(w, "# TYPE identify_duration_seconds histogram\n")
	for i, le := range durationBuckets {
		_, _ = fmt.Fprintf(w, "identify_duration_seconds_bucket{le=\"%g\"} %d\n", le, m.buckets[i])
	}
	_, _ = fmt.Fprintf(w, "identify_duration_seconds_bucket{le=\"+Inf\"} %d\n", m.count)
	_, _ = fmt.Fprintf(w, "identify_duration_seconds_sum %g\n", m.sum)
	_, _ = fmt.Fprintf(w, "identify_duration_seconds_count %d\n", m.count)
}

// ---------- router ----------

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/v1/health", s.health)
	mux.HandleFunc("GET /api/v1/healthz", s.health)
	mux.HandleFunc("GET /api/v1/auth/password-status", s.passwordStatus)
	mux.Handle("GET /metrics", s.requireAPIKey(http.HandlerFunc(s.metrics.handler)))
	mux.Handle("GET /api/v1/stream/config", s.requireSessionOrAPIKey(http.HandlerFunc(s.streamConfig)))

	mux.Handle("POST /api/v1/persons", s.requireAPIKey(http.HandlerFunc(s.enroll)))
	mux.Handle("GET /api/v1/persons", s.requireAPIKey(http.HandlerFunc(s.listPersons)))
	mux.Handle("DELETE /api/v1/person/{id}", s.requireAPIKey(http.HandlerFunc(s.deletePerson)))
	mux.Handle("GET /api/v1/person/{id}", s.requireAPIKey(http.HandlerFunc(s.getPerson)))
	mux.Handle("PATCH /api/v1/person/{id}", s.requireAPIKey(http.HandlerFunc(s.patchPerson)))
	mux.Handle("POST /api/v1/verify", s.requireAPIKey(http.HandlerFunc(s.verify)))
	mux.Handle("POST /api/v1/person/{id}/images", s.requireAPIKey(http.HandlerFunc(s.addPersonImages)))
	mux.Handle("POST /api/v1/identify", s.requireAPIKey(http.HandlerFunc(s.identify)))
	mux.Handle("POST /api/v1/identify/faces", s.requireAPIKey(http.HandlerFunc(s.identifyFaces)))

	// dashboard
	mux.HandleFunc("GET /login", s.loginPage)
	mux.HandleFunc("POST /login", s.loginSubmit)
	mux.Handle("POST /logout", s.requireSession(http.HandlerFunc(s.logout)))
	mux.HandleFunc("GET /", s.root)
	mux.Handle("GET /dashboard", s.requireSession(http.HandlerFunc(s.pageDashboard)))
	mux.Handle("GET /dataset", s.requireSession(http.HandlerFunc(s.pageDataset)))
	mux.Handle("GET /dataset/new", s.requireSession(http.HandlerFunc(s.pageDatasetNew)))
	mux.Handle("POST /dataset/new", s.requireSession(http.HandlerFunc(s.createPersonDash)))
	mux.Handle("GET /dataset/{id}", s.requireSession(http.HandlerFunc(s.pagePerson)))
	mux.Handle("GET /dataset/{id}/edit", s.requireSession(http.HandlerFunc(s.pageDatasetEdit)))
	mux.Handle("POST /dataset/{id}/edit", s.requireSession(http.HandlerFunc(s.renamePersonDash)))
	mux.Handle("POST /dataset/{id}/delete", s.requireSession(http.HandlerFunc(s.deletePersonDash)))
	mux.Handle("POST /dataset/{id}/vectors/{vectorID}/delete", s.requireSession(http.HandlerFunc(s.deleteVectorDash)))
	mux.Handle("GET /dataset/{id}/new-vector", s.requireSession(http.HandlerFunc(s.pageVectorNew)))
	mux.Handle("POST /dataset/{id}/new-vector", s.requireSession(http.HandlerFunc(s.createVectorDash)))
	mux.Handle("GET /training", s.requireSession(http.HandlerFunc(s.pageTraining)))
	mux.Handle("GET /training/photo/{id}", s.requireSession(http.HandlerFunc(s.serveReviewPhoto)))
	mux.Handle("POST /training/review/{id}", s.requireSession(http.HandlerFunc(s.decideReview)))
	mux.Handle("GET /playground/photo/{name}", s.requireSession(http.HandlerFunc(s.serveTmpPhoto)))
	mux.Handle("GET /evaluate", s.requireSession(http.HandlerFunc(s.pageEvaluate)))
	mux.Handle("GET /api/v1/person/{id}/distances", s.requireSession(http.HandlerFunc(s.personDistances)))
	mux.Handle("GET /playground", s.requireSession(http.HandlerFunc(s.pagePlayground)))
	mux.Handle("POST /playground", s.requireSession(http.HandlerFunc(s.playgroundSubmit)))
	mux.Handle("GET /api-keys", s.requireSession(http.HandlerFunc(s.pageAPIKeys)))
	mux.Handle("POST /api-keys", s.requireSession(http.HandlerFunc(s.createAPIKey)))
	mux.Handle("POST /api-keys/{id}/delete", s.requireSession(http.HandlerFunc(s.deleteAPIKey)))
	mux.Handle("PATCH /api-keys/{id}", s.requireSession(http.HandlerFunc(s.toggleAPIKey)))
	mux.Handle("GET /origins", s.requireSession(http.HandlerFunc(s.pageOrigins)))
	mux.Handle("POST /origins", s.requireSession(http.HandlerFunc(s.addOrigin)))
	mux.Handle("POST /origins/delete", s.requireSession(http.HandlerFunc(s.deleteOrigin)))
	mux.Handle("GET /setting", s.requireSession(http.HandlerFunc(s.pageSetting)))
	mux.Handle("POST /setting", s.requireSession(http.HandlerFunc(s.saveSetting)))
	mux.Handle("POST /setting/password", s.requireSession(http.HandlerFunc(s.savePassword)))
	mux.Handle("GET /media/{id}", s.requireSession(http.HandlerFunc(s.serveMedia)))
	mux.Handle("GET /ws/dashboard", s.requireSession(http.HandlerFunc(s.wsDashboard)))
	mux.Handle("GET /ws/stream", s.requireSessionOrAPIKey(http.HandlerFunc(s.wsStream)))

	sub, _ := fs.Sub(web.Dist, "dist")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(sub))))
	mux.HandleFunc("GET /swagger/", s.swaggerUI)
	mux.HandleFunc("GET /swagger/doc.json", s.swaggerDoc)

	return s.recoverer(s.requestID(s.securityHeaders(s.cors(s.logging(mux)))))
}

func (s *Server) logging(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqBody := &countingBody{rc: r.Body}
		r.Body = reqBody
		rw := &statusWriter{ResponseWriter: w}

		mux.ServeHTTP(rw, r)

		if strings.HasPrefix(r.URL.Path, "/static/") {
			return
		}
		status := rw.status
		if status == 0 {
			status = http.StatusOK
		}
		route := "other"
		if _, pattern := mux.Handler(r); pattern != "" {
			if i := strings.LastIndex(pattern, " "); i >= 0 {
				pattern = pattern[i+1:]
			}
			route = pattern
		}
		s.metrics.inc(fmt.Sprintf("http_requests_total{method=%q,route=%q,code=%q}", r.Method, route, strconv.Itoa(status)))

		// GET
		// PUT
		// POST
		// PATCH
		// DELETE
		method := r.Method
		switch method {
		case "GET", "PUT":
			method += "   "
		case "POST":
			method += "  "
		case "PATCH":
			method += " "
		}
		log.Printf("| %d %s %s %s | req=%s res=%s", //nolint:gosec // path disanitasi
			status, method, sanitizeLog(r.URL.Path),
			time.Since(start).Round(time.Millisecond),
			formatBytesCompact(reqBody.n), formatBytesCompact(rw.bytes))
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int64
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// Unwrap dipakai http.ResponseController agar Flush tetap bekerja.
func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Hijack diperlukan untuk upgrade WebSocket.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, errors.New("response writer tidak mendukung hijack")
	}
	return h.Hijack()
}

type countingBody struct {
	rc io.ReadCloser
	n  int64
}

func (c *countingBody) Read(p []byte) (int, error) {
	if c.rc == nil {
		return 0, io.EOF
	}
	n, err := c.rc.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *countingBody) Close() error {
	if c.rc == nil {
		return nil
	}
	return c.rc.Close()
}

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

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.Must(uuid.NewV7()).String()
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(withRequestID(r.Context(), id)))
	})
}

type ctxKey string

const (
	requestIDKey ctxKey = "request_id"
	apiKeyIDKey  ctxKey = "api_key_id"
)

func withRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func reqID(r *http.Request) string {
	if v, ok := r.Context().Value(requestIDKey).(string); ok {
		return v
	}
	return ""
}

func apiKeyID(r *http.Request) string {
	if v, ok := r.Context().Value(apiKeyIDKey).(string); ok {
		return v
	}
	return ""
}

func sanitizeLog(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
}

func (s *Server) cors(next http.Handler) http.Handler {
	allowed := map[string]bool{}
	for _, o := range s.allowedOrigins() {
		allowed[o] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-API-Key")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) swaggerUI(w http.ResponseWriter, r *http.Request) {
	if !s.swaggerEnabled() {
		http.NotFound(w, r)
		return
	}
	httpSwagger.Handler(httpSwagger.DocExpansion("list"), httpSwagger.URL("/swagger/doc.json")).ServeHTTP(w, r)
}

func (s *Server) swaggerDoc(w http.ResponseWriter, r *http.Request) {
	if !s.swaggerEnabled() {
		http.NotFound(w, r)
		return
	}
	doc, err := swag.ReadDoc()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(doc))
}

// ---------- helpers ----------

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

func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func ipTrusted(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if ip != nil && n.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP memakai X-Forwarded-For hanya bila peer adalah proxy tepercaya;
// ditelusuri dari kanan dan berhenti di hop pertama yang tidak tepercaya.
func (s *Server) clientIP(r *http.Request) string {
	remote := remoteIP(r)
	ip := net.ParseIP(remote)
	if ip == nil || !ipTrusted(ip, s.cfg.TrustedProxyNets) {
		return remote
	}
	parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(parts) - 1; i >= 0; i-- {
		candidate := strings.TrimSpace(parts[i])
		cip := net.ParseIP(candidate)
		if cip == nil {
			continue
		}
		if !ipTrusted(cip, s.cfg.TrustedProxyNets) {
			return candidate
		}
	}
	return remote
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

// health godoc
// @Summary Health check
// @Tags system
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health [get]
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// passwordStatus godoc
// @Summary Check whether the dashboard password is still the default
// @Tags auth
// @Produce json
// @Success 200 {object} dto.PasswordStatus
// @Router /auth/password-status [get]
func (s *Server) passwordStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, dto.PasswordStatus{DefaultPassword: s.passwordHash() == ""})
}

func toPersonDTO(p store.Person) dto.Person {
	photo := ""
	if p.Photo != "" {
		photo = "/media/" + p.ID
	}
	return dto.Person{ID: p.ID, Name: p.Name, Vectors: p.Vectors, Matches: p.Matches, PhotoURL: photo, Created: p.CreatedAt.Format(time.RFC3339)}
}

// enroll godoc
// @Summary Enroll person
// @Description Store a person and vectors; only the first photo is kept.
// @Tags persons
// @Accept multipart/form-data
// @Produce json
// @Param name formData string true "person name"
// @Param image formData file true "one or more images (exactly one face each)"
// @Success 201 {object} dto.Person
// @Failure 400 {object} dto.Error
// @Failure 409 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /persons [post]
func (s *Server) enroll(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		s.fail(w, r, http.StatusBadRequest, "invalid upload")
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 64 {
		s.fail(w, r, http.StatusBadRequest, "name is required (1..64 characters)")
		return
	}
	if _, err := s.st.PersonByName(name); err == nil {
		s.fail(w, r, http.StatusConflict, "name already exists")
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		s.fail(w, r, http.StatusBadRequest, "at least one image is required")
		return
	}
	var embeddings [][]byte
	var photoPath string
	for i, fh := range files {
		emb, jpg, err := s.embedUpload(fh)
		if err != nil {
			s.fail(w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		embeddings = append(embeddings, emb)
		if i == 0 {
			photoPath = filepath.Join(s.cfg.PhotosDir(), uuid.Must(uuid.NewV7()).String()+".jpg")
			if err := os.WriteFile(photoPath, jpg, 0o600); err != nil { //nolint:gosec // path dibuat server
				s.fail(w, r, http.StatusInternalServerError, "failed to save photo")
				return
			}
		}
	}
	id, err := s.st.CreatePerson(name, photoPath, embeddings)
	if err != nil {
		if photoPath != "" {
			_ = os.Remove(photoPath) //nolint:gosec // path dibuat server
		}
		s.fail(w, r, http.StatusInternalServerError, "failed to save person")
		return
	}
	p, _ := s.st.GetPerson(id)
	s.metrics.inc("person_enrolled_total")
	s.notifyDashboard()
	writeJSON(w, http.StatusCreated, toPersonDTO(p))
}

func (s *Server) embedUpload(fh *multipart.FileHeader) ([]byte, []byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxUploadBytes))
	if err != nil {
		return nil, nil, err
	}
	w, h, err := imageSize(data)
	if err != nil {
		return nil, nil, errors.New("file is not an image")
	}
	if w*h > maxPixels {
		return nil, nil, errors.New("image is too large")
	}
	jpg, _, _, err := face.DecodeBytes(data)
	if err != nil {
		return nil, nil, err
	}
	det, err := s.face.DetectSingle(jpg)
	if err != nil {
		return nil, nil, errors.New("exactly one face is required")
	}
	emb, err := store.EncodeEmbedding(det.Descriptor[:])
	return emb, jpg, err
}

// addPersonImages godoc
// @Summary Add reference images (vectors) to a person
// @Tags persons
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "person id"
// @Param image formData file true "satu atau lebih gambar"
// @Success 200 {object} dto.Person
// @Failure 404 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id}/images [post]
func (s *Server) addPersonImages(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "person not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		s.fail(w, r, http.StatusBadRequest, "invalid upload")
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		s.fail(w, r, http.StatusBadRequest, "at least one image is required")
		return
	}
	var embeddings [][]byte
	for _, fh := range files {
		emb, _, err := s.embedUpload(fh)
		if err != nil {
			s.fail(w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		embeddings = append(embeddings, emb)
	}
	if err := s.st.AddVectors(p.ID, embeddings); err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to save vectors")
		return
	}
	p, _ = s.st.GetPerson(p.ID)
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, toPersonDTO(p))
}

// listPersons godoc
// @Summary List people (paginated)
// @Tags persons
// @Produce json
// @Param page query int false "page" default(1)
// @Param per_page query int false "page size" default(20)
// @Param q query string false "search name"
// @Success 200 {object} dto.PersonPage
// @Security ApiKeyAuth
// @Router /persons [get]
func (s *Server) listPersons(w http.ResponseWriter, r *http.Request) {
	page, size := pageParams(r, s.pageSize())
	items, total, err := s.st.ListPersons(page, size, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to read data")
		return
	}
	out := make([]dto.Person, 0, len(items))
	for _, p := range items {
		out = append(out, toPersonDTO(p))
	}
	writeJSON(w, http.StatusOK, dto.PersonPage{Data: out, Page: page, PerPage: size, Total: total})
}

// deletePerson godoc
// @Summary Delete person
// @Tags persons
// @Param id path string true "person id"
// @Success 204
// @Failure 404 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id} [delete]
func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	photo, err := s.st.DeletePerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "person not found")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to delete")
		return
	}
	if photo != "" {
		_ = os.Remove(photo) //nolint:gosec // path dari DB, dibuat server
	}
	s.notifyDashboard()
	w.WriteHeader(http.StatusNoContent)
}

// getPerson godoc
// @Summary Get person detail
// @Tags persons
// @Produce json
// @Param id path string true "person id"
// @Success 200 {object} dto.Person
// @Failure 401 {object} dto.Error
// @Failure 404 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id} [get]
func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "person not found")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to read data")
		return
	}
	writeJSON(w, http.StatusOK, toPersonDTO(p))
}

type patchPersonBody struct {
	Name *string `json:"name"`
}

// patchPerson godoc
// @Summary Rename person
// @Description Rename a person. Duplicate names (case-insensitive) are rejected.
// @Tags persons
// @Accept json
// @Produce json
// @Param id path string true "person id"
// @Param payload body patchPersonBody true "new name"
// @Success 200 {object} dto.Person
// @Failure 400 {object} dto.Error
// @Failure 401 {object} dto.Error
// @Failure 404 {object} dto.Error
// @Failure 409 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id} [patch]
func (s *Server) patchPerson(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body patchPersonBody
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "invalid json body")
		return
	}
	if body.Name == nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "name is required")
		return
	}
	name := strings.TrimSpace(*body.Name)
	if name == "" || len(name) > 64 {
		s.fail(w, r, http.StatusUnprocessableEntity, "name must be 1..64 characters")
		return
	}
	if existing, err := s.st.PersonByName(name); err == nil && existing.ID != id {
		s.fail(w, r, http.StatusConflict, "name already exists")
		return
	}
	if err := s.st.RenamePerson(id, name); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, http.StatusNotFound, "person not found")
			return
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			s.fail(w, r, http.StatusConflict, "name already exists")
			return
		}
		s.fail(w, r, http.StatusInternalServerError, "failed to update")
		return
	}
	p, err := s.st.GetPerson(id)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to read data")
		return
	}
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, toPersonDTO(p))
}

func faceDistance(a, b [128]float32) float64 {
	var sum float64
	for i := range a {
		d := float64(a[i] - b[i])
		sum += d * d
	}
	return math.Sqrt(sum)
}

// verify godoc
// @Summary Verify two faces 1:1
// @Description Compare two images, each with exactly one face, against verify_threshold.
// @Tags identify
// @Accept multipart/form-data
// @Produce json
// @Param image1 formData file true "first image (exactly one face)"
// @Param image2 formData file true "second image (exactly one face)"
// @Success 200 {object} dto.Verify
// @Failure 400 {object} dto.Error
// @Failure 401 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Failure 429 {object} dto.Error
// @Security ApiKeyAuth
// @Router /verify [post]
func (s *Server) verify(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("id:"+s.clientIP(r), s.intSetting("identify_rate_limit_per_min", 30)) {
		w.Header().Set("Retry-After", "60")
		s.fail(w, r, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	if !s.acquire(r.Context()) {
		return
	}
	defer s.release()
	img1, err := readUploadImage(w, r, "image1")
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	img2, err := readUploadImage(w, r, "image2")
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	desc1, err := s.verifyDescriptor(img1)
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	desc2, err := s.verifyDescriptor(img2)
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	distance := faceDistance(desc1, desc2)
	threshold := s.thresholdVerify()
	writeJSON(w, http.StatusOK, dto.Verify{Match: distance <= threshold, Distance: distance, Threshold: threshold})
}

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

func (s *Server) verifyDescriptor(raw []byte) ([128]float32, error) {
	var out [128]float32
	jpg, _, _, err := face.DecodeBytes(raw)
	if err != nil {
		return out, errors.New("file is not an image")
	}
	det, err := s.face.DetectSingle(jpg)
	if err != nil {
		return out, errors.New("exactly one face is required")
	}
	return det.Descriptor, nil
}

type identifyDTO = dto.Identify

// identify godoc
// @Summary Identify a single face
// @Description Exactly one face is required; 0 or >1 returns 422.
// @Tags identify
// @Accept multipart/form-data
// @Produce json
// @Param image formData file true "gambar"
// @Success 200 {object} dto.Identify
// @Failure 422 {object} dto.Error
// @Failure 429 {object} dto.Error
// @Security ApiKeyAuth
// @Router /identify [post]
func (s *Server) identify(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() { s.metrics.observe(time.Since(start)) }()
	if !s.limiter.allow("id:"+s.clientIP(r), s.intSetting("identify_rate_limit_per_min", 30)) {
		s.metrics.inc("identify_rate_limited_total")
		w.Header().Set("Retry-After", "60")
		s.fail(w, r, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	if !s.acquire(r.Context()) {
		return
	}
	defer s.release()
	data, err := readUploadImage(w, r, "image")
	if errors.Is(err, errImageTooLarge) {
		s.fail(w, r, http.StatusBadRequest, "image is too large")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "image is required")
		return
	}
	jpg, _, _, err := face.DecodeBytes(data)
	if err != nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "file is not an image")
		return
	}
	det, err := s.face.DetectSingle(jpg)
	if err != nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "exactly one face is required")
		return
	}
	s.metrics.inc("identify_total")
	res := s.matchFace(det.Descriptor[:], "api", reqID(r))
	reviews := s.captureReviews([]face.Detection{det}, []identifyDTO{res}, s.normalizedJPEGs(data, []face.Detection{det}))
	s.auditIdentify(r, "api", reviews[0], res, res)
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, res)
}

// identifyFaces godoc
// @Summary Identify all faces
// @Description All faces (max 20) with pixel boxes in the original image.
// @Tags identify
// @Accept multipart/form-data
// @Produce json
// @Param image formData file true "gambar"
// @Success 200 {object} dto.FacesResponse
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /identify/faces [post]
func (s *Server) identifyFaces(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() { s.metrics.observe(time.Since(start)) }()
	if !s.limiter.allow("id:"+s.clientIP(r), s.intSetting("identify_rate_limit_per_min", 30)) {
		w.Header().Set("Retry-After", "60")
		s.fail(w, r, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	if !s.acquire(r.Context()) {
		return
	}
	defer s.release()
	data, err := readUploadImage(w, r, "image")
	if errors.Is(err, errImageTooLarge) {
		s.fail(w, r, http.StatusBadRequest, "image is too large")
		return
	}
	if errors.Is(err, errNotImage) {
		s.fail(w, r, http.StatusBadRequest, "file is not an image")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "image is required")
		return
	}
	jpg, wpx, hpx, err := face.DecodeBytes(data)
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "file is not an image")
		return
	}
	dets, err := s.face.DetectAll(jpg)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to detect faces")
		return
	}
	if len(dets) > 20 {
		s.fail(w, r, http.StatusUnprocessableEntity, "too many faces (max 20)")
		return
	}

	out := make([]dto.Face, 0, len(dets))
	results := make([]identifyDTO, 0, len(dets))
	for _, d := range dets {
		s.metrics.inc("identify_faces_total")
		res := s.matchFace(d.Descriptor[:], "api", reqID(r))
		results = append(results, res)
		out = append(out, dto.Face{
			Box:   dto.Box{X: d.Box.X, Y: d.Box.Y, W: d.Box.W, H: d.Box.H},
			Match: res.Match, PersonID: res.PersonID, Distance: res.Distance, Status: res.Status,
		})
	}
	reviews := s.captureReviews(dets, results, s.normalizedJPEGs(data, dets))
	for i, res := range results {
		faceResp := dto.Face{Box: dto.Box{X: dets[i].Box.X, Y: dets[i].Box.Y, W: dets[i].Box.W, H: dets[i].Box.H}, Match: res.Match, PersonID: res.PersonID, Distance: res.Distance, Status: res.Status}
		s.auditIdentify(r, "api", reviews[i], res, faceResp)
	}
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, dto.FacesResponse{
		Width: wpx, Height: hpx, Faces: out, RequestID: reqID(r),
	})
}

func (s *Server) matchFace(desc []float32, _ string, requestID string) identifyDTO {
	emb, _ := store.EncodeEmbedding(desc)
	m, err := s.st.Nearest(emb)
	status := "UNKNOWN"
	match := ""
	dist := 0.0
	pid := ""
	logPID := ""
	if err == nil {
		dist = m.Distance
		logPID = m.PersonID // kandidat terdekat tetap dicatat untuk statistik validasi
		if m.Distance <= s.threshold() {
			status, match, pid = "MATCH", m.Name, m.PersonID
		}
	}
	s.metrics.inc("identify_status_" + status)
	return identifyDTO{CandidateID: logPID, Match: match, PersonID: pid, Distance: dist, Status: status, RequestID: requestID}
}

// acquire membatasi deteksi bersamaan; tanpa batas bila MAX_CONCURRENT_IDENTIFY<=0.
func (s *Server) acquire(ctx context.Context) bool {
	if s.sem == nil {
		return true
	}
	select {
	case s.sem <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (s *Server) release() {
	if s.sem != nil {
		<-s.sem
	}
}

func (s *Server) thresholdVerify() float64 {
	v := s.settings.get("verify_threshold", "0.45")
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0.1 || f > 1 {
		return 0.45
	}
	return f
}

func (s *Server) intSetting(key string, def int) int {
	n, err := strconv.Atoi(s.settings.get(key, strconv.Itoa(def)))
	if err != nil {
		return def
	}
	return n
}
