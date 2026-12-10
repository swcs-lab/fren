// Package api berisi HTTP API (/api/v1) dan dashboard.
package api

import (
	"context"
	"net/http"
	"strconv"
	"sync"
	"time"

	_ "sawang-face-recognition/docs"
	"sawang-face-recognition/internal/config"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
	"sawang-face-recognition/internal/usecase"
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
	uc      *usecase.App
}

func New(cfg *config.Config, st *store.Store, rec *face.Recognizer, uc *usecase.App) *Server {
	s := &Server{
		cfg:      cfg,
		st:       st,
		face:     rec,
		settings: newSettingsCache(st),
		metrics:  newMetrics(),
		limiter:  newRateLimiter(),
		hub:      newWSHub(),
		streams:  newStreamSessions(),
		uc:       uc,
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

const (
	requestIDKey ctxKey = "request_id"
	apiKeyIDKey  ctxKey = "api_key_id"
)

// health godoc
// @Summary Health check
// @Tags system
// @Produce json
// @Success 200 {object} map[string]string
// @Router /health [get]
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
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

// Ikon Phosphor (inline, tanpa CDN).
const (
	iconTrash   = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M216,48H176V40a24,24,0,0,0-24-24H104A24,24,0,0,0,80,40v8H40a8,8,0,0,0,0,16h8V208a16,16,0,0,0,16,16H192a16,16,0,0,0,16-16V64h8a8,8,0,0,0,0-16ZM96,40a8,8,0,0,1,8-8h48a8,8,0,0,1,8,8v8H96Zm96,168H64V64H192ZM112,104v64a8,8,0,0,1-16,0V104a8,8,0,0,1,16,0Zm48,0v64a8,8,0,0,1-16,0V104a8,8,0,0,1,16,0Z"/></svg>`
	iconPencil  = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M227.31,73.37,182.63,28.68a16,16,0,0,0-22.63,0L36.69,152A15.86,15.86,0,0,0,32,163.31V208a16,16,0,0,0,16,16H92.69A15.86,15.86,0,0,0,104,219.31L227.31,96a16,16,0,0,0,0-22.63ZM92.69,208H48V163.31l88-88L180.69,120ZM192,108.68,147.31,64l24-24L216,84.68Z"/></svg>`
	iconVectors = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M216,36H40a8,8,0,0,0-8,8V84a8,8,0,0,0,16,0V52H208V84a8,8,0,0,0,16,0V44A8,8,0,0,0,216,36ZM216,172a8,8,0,0,0-8,8v32H48V180a8,8,0,0,0-16,0v40a8,8,0,0,0,8,8H216a8,8,0,0,0,8-8V180A8,8,0,0,0,216,172ZM88,96a8,8,0,0,0-8,8v48a8,8,0,0,0,16,0V104A8,8,0,0,0,88,96Zm40-16a8,8,0,0,0-8,8v80a8,8,0,0,0,16,0V88A8,8,0,0,0,128,80Zm40,32a8,8,0,0,0-8,8v32a8,8,0,0,0,16,0V120A8,8,0,0,0,168,112Z"/></svg>`
	iconCheck   = `<svg viewBox="0 0 256 256" fill="currentColor" aria-hidden="true"><path d="M232.49,80.49l-128,128a12,12,0,0,1-17,0l-56-56a12,12,0,1,1,17-17L96,183,215.51,63.51a12,12,0,0,1,17,17Z"/></svg>`
)
