// @title sawang-face-recognition
// @version 1.0
// @description Enroll wajah, identify single/multi wajah, dan review kandidat MATCH.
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
	"runtime"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/term"

	bannerui "sawang-face-recognition"
	"sawang-face-recognition/internal/api"
	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/config"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
	"sawang-face-recognition/models"
)

// di-set lewat -ldflags saat rilis.
var (
	dockerBuild = "false"
	version     = "dev"
	commit      = ""
	buildDate   = ""
)

// cliBlocked menolak mode test di image Docker; healthcheck tetap diizinkan.
func cliBlocked(docker string, args []string) bool {
	if docker != "true" || len(args) == 0 || args[0] == "healthcheck" {
		return false
	}
	switch args[0] {
	case "vector", "learn", "test":
		return true
	}
	return false
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg := config.Load()
	args := os.Args[1:]

	if cliBlocked(dockerBuild, args) {
		return errors.New("test mode disabled in container")
	}

	if len(args) > 0 && args[0] == "backup" {
		return cmdBackup(cfg, args[1:])
	}
	if len(args) > 0 && args[0] == "restore" {
		return cmdRestore(cfg, args)
	}

	if len(args) == 0 || args[0] == "serve" {
		printBanner(cfg)
	}

	st, err := store.Open(cfg.DatabasePath(), cfg.PhotosDir(), cfg.ModelsDir())
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if cfg.BootstrapAPIKey != "" {
		kp, ks := auth.KeyParts(cfg.BootstrapAPIKey)
		if err := st.BootstrapKey("bootstrap", cfg.BootstrapAPIKey, auth.HashAPIKey(cfg.BootstrapAPIKey), kp, ks); err != nil {
			return err
		}
	}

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
		return errors.New("usage: sawangfr [serve|healthcheck|vector <img>|learn <dir>|test <dir>|backup [dir]|restore <dir> [--force]]")
	}
}

func serve(cfg *config.Config, st *store.Store, rec *face.Recognizer) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go startScheduler(ctx, st, cfg.PhotosDir(), retentionDays(st))

	srv := api.New(cfg, st, rec, newUseCase(st))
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
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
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

func printBanner(cfg *config.Config) {
	if os.Getenv("NO_BANNER") == "1" {
		return
	}
	fd := int(os.Stdout.Fd())
	tty := term.IsTerminal(fd)
	width, _, err := term.GetSize(fd)
	if err != nil || width == 0 {
		width, _ = strconv.Atoi(os.Getenv("COLUMNS"))
	}
	color := os.Getenv("BANNER_COLOR") == "1" && os.Getenv("NO_COLOR") == ""
	pwd, _ := os.Getwd()
	info := bannerui.Info{
		Name:         api.AppName,
		Version:      buildVersion(),
		Commit:       buildCommit(),
		BuildDate:    buildTimestamp(),
		GoVersion:    runtime.Version(),
		OSArch:       runtime.GOOS + "/" + runtime.GOARCH,
		Port:         cfg.Port,
		Storage:      pwd + "/" + cfg.StorageDir,
		DashboardURL: "http://127.0.0.1:" + cfg.Port,
		HealthURL:    "http://127.0.0.1:" + cfg.Port + "/api/v1/health",
	}
	_, _ = bannerui.Print(os.Stdout, info, bannerui.Options{TTY: tty, Width: width, Color: color})
}

func buildVersion() string {
	if version != "" && version != "dev" {
		return version
	}
	return "dev"
}

func buildCommit() string {
	if commit != "" {
		return commit
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" {
				return s.Value
			}
		}
	}
	return ""
}

func buildTimestamp() string {
	if buildDate != "" {
		return buildDate
	}
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.time" {
				return s.Value
			}
		}
	}
	return time.Now().Format("2006-01-02")
}
