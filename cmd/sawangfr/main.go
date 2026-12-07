// @title sawang-face-recognition
// @version 1.0
// @description Enroll wajah, identify single/multi wajah, dan training head dari vektor.
// @BasePath /api/v1
// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name X-API-Key
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sawang-face-recognition/internal/api"
	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/config"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
	"sawang-face-recognition/models"
)

// dockerBuild di-set lewat -ldflags di image Docker.
var dockerBuild = "false"

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg := config.Load()
	args := os.Args[1:]

	if len(args) > 0 && (dockerBuild == "true" || cfg.IsDocker) {
		switch args[0] {
		case "vector", "learn", "test":
			return errors.New("test mode disabled in container")
		}
	}

	st, err := store.Open(cfg.DatabasePath(), cfg.PhotosDir(), cfg.ModelsDir())
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if err := st.SeedV0(); err != nil {
		return err
	}
	if cfg.BootstrapAPIKey != "" {
		if err := st.BootstrapKey("bootstrap", cfg.BootstrapAPIKey, auth.HashAPIKey(cfg.BootstrapAPIKey), prefix(cfg.BootstrapAPIKey)); err != nil {
			return err
		}
	}
	_ = st.PurgeOldLogs(90)

	modelDir, err := models.EnsureDir(cfg.ModelsDir() + "/_embedded")
	if err != nil {
		return err
	}
	rec, err := face.New(modelDir)
	if err != nil {
		return fmt.Errorf("recognizer: %w", err)
	}
	defer rec.Close()

	switch {
	case len(args) == 0 || args[0] == "serve":
		return serve(cfg, st, rec)
	case args[0] == "healthcheck":
		return healthcheck(cfg.Port)
	case args[0] == "vector" && len(args) == 2:
		return cmdVector(rec, args[1])
	case args[0] == "learn" && len(args) == 2:
		return cmdLearn(rec, st, storageDirs{cfg.PhotosDir(), cfg.ModelsDir()}, args[1])
	case args[0] == "test" && len(args) == 2:
		return cmdTest(rec, st, args[1])
	default:
		return errors.New("usage: sawangfr [serve|healthcheck|vector <img>|learn <dir>|test <dir>]")
	}
}

func prefix(key string) string {
	if len(key) >= 8 {
		return key[:8]
	}
	return key
}

func serve(cfg *config.Config, st *store.Store, rec *face.Recognizer) error {
	srv := api.New(cfg, st, rec)
	httpSrv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("sawangfr listening on :%s", cfg.Port)
		errCh <- httpSrv.ListenAndServe()
	}()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-sig:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(ctx); err != nil {
			return err
		}
	}
	return nil
}

func healthcheck(port string) error {
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + port + "/api/v1/health")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("health: %s", resp.Status)
	}
	return nil
}
