package api

import (
	"net/http"
	"time"

	"sawang-face-recognition/internal/api/dto"
	"sawang-face-recognition/internal/auth"
)

// passwordStatus godoc
// @Summary Check whether the dashboard password is still the default
// @Tags auth
// @Produce json
// @Success 200 {object} dto.PasswordStatus
// @Router /auth/password-status [get]
func (s *Server) passwordStatus(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, dto.PasswordStatus{DefaultPassword: s.passwordHash() == ""})
}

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
