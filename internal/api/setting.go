package api

import (
	"fmt"
	"net/http"
	"strconv"

	"sawang-face-recognition/internal/auth"
)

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
