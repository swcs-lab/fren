// Package config memuat konfigurasi bootstrap dari .env (opsional) dan env proses.
package config

import (
	"log"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

//nolint:gosec // sengaja: default dev, production ditolak di Load
const DefaultJWTSecret = "dev-insecure-jwt-secret-change-me"

type Config struct {
	Port             string
	AppEnv           string
	IsDocker         bool
	JWTSecret        string
	BootstrapAPIKey  string
	CORSOrigins      []string
	TrustedProxies   []string
	TrustedProxyNets []*net.IPNet
	MaxConcurrentID  int
	StorageDir       string
}

func Load() *Config {
	// .env opsional; env proses menang (godotenv tidak menimpa yang sudah ada).
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Printf("config: .env tidak dibaca: %v", err)
	}

	cfg := &Config{
		Port:            env("PORT", "5000"),
		AppEnv:          env("APP_ENV", "development"),
		IsDocker:        envBool("IS_DOCKER", false),
		JWTSecret:       env("JWT_SECRET", ""),
		BootstrapAPIKey: env("API_KEY", ""),
		CORSOrigins:     splitCSV(env("CORS_ORIGINS", "")),
		TrustedProxies:  splitCSV(env("TRUSTED_PROXIES", "")),
		MaxConcurrentID: envInt("MAX_CONCURRENT_IDENTIFY", 0),
		StorageDir:      "storage", // fix, relatif cwd
	}

	for _, p := range cfg.TrustedProxies {
		if _, n, err := net.ParseCIDR(p); err == nil {
			cfg.TrustedProxyNets = append(cfg.TrustedProxyNets, n)
		} else if ip := net.ParseIP(p); ip != nil {
			bits := 32
			if ip.To4() == nil {
				bits = 128
			}
			cfg.TrustedProxyNets = append(cfg.TrustedProxyNets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}

	if cfg.JWTSecret == "" {
		cfg.JWTSecret = DefaultJWTSecret
		if cfg.AppEnv == "production" {
			log.Fatal("config: JWT_SECRET wajib diisi saat APP_ENV=production")
		}
	}
	return cfg
}

func (c *Config) DatabasePath() string { return c.StorageDir + "/database/face.db" }
func (c *Config) PhotosDir() string    { return c.StorageDir + "/photos" }
func (c *Config) ModelsDir() string    { return c.StorageDir + "/models" }

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func envInt(key string, def int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
