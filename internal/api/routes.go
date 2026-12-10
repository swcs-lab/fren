package api

import (
	"io/fs"
	"net/http"

	"github.com/swaggo/http-swagger/v2"
	"github.com/swaggo/swag"

	"sawang-face-recognition/web"
)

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
