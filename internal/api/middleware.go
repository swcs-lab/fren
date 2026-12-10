package api

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"sawang-face-recognition/internal/auth"
)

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

func (s *Server) requestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := uuid.Must(uuid.NewV7()).String()
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(withRequestID(r.Context(), id)))
	})
}

type ctxKey string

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
