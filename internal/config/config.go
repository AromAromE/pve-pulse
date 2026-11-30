package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	PVEHost  string
	PVENode  string
	PVEToken string
	Port     string
	CacheTTL time.Duration
	DemoMode bool

	// PVEInsecureTLS skips certificate verification for the self-signed LAN
	// certificate. Default true; set PVE_INSECURE_TLS=false when the Proxmox
	// certificate is signed by a CA the container trusts.
	PVEInsecureTLS bool

	// APIToken protects this API. Empty means "open" (LAN-only mode) and is
	// logged as a warning at startup.
	APIToken string

	// Hermes dead-man's snitch settings.
	CronOverdue      time.Duration
	HermesTriggerURL string // optional outbound webhook for on-demand runs
}

// Load reads configuration from .env and environment variables.
func Load() (*Config, error) {
	// Attempt to load .env file. If it doesn't exist (e.g. in Docker), we don't fail,
	// because environment variables might be passed directly by the OS/container.
	_ = godotenv.Load()

	demoMode := parseBoolDefault(getEnv("DEMO_MODE", "false"), false)
	cacheTTLSeconds := parseInt(getEnv("CACHE_TTL_SECONDS", "4"), 4)
	overdueMinutes := parseInt(getEnv("CRON_OVERDUE_MINUTES", "90"), 90)

	cfg := &Config{
		PVEHost:  getEnv("PVE_HOST", ""),
		PVENode:  getEnv("PVE_NODE", "pve"),
		PVEToken: getEnv("PVE_TOKEN", ""),
		Port:     getEnv("PORT", "8080"),

		CacheTTL:       time.Duration(cacheTTLSeconds) * time.Second,
		DemoMode:       demoMode,
		PVEInsecureTLS: parseBoolDefault(getEnv("PVE_INSECURE_TLS", "true"), true),
		APIToken:       getEnv("API_TOKEN", ""),

		CronOverdue:      time.Duration(overdueMinutes) * time.Minute,
		HermesTriggerURL: getEnv("HERMES_TRIGGER_URL", ""),
	}

	// Fail-fast validation
	if !cfg.DemoMode {
		if cfg.PVEHost == "" {
			return nil, fmt.Errorf("config error: PVE_HOST is required when DEMO_MODE is false")
		}
		if cfg.PVEToken == "" {
			return nil, fmt.Errorf("config error: PVE_TOKEN is required when DEMO_MODE is false")
		}
	}

	return cfg, nil
}

// Helper: Read an env var with a fallback default string
func getEnv(key, defaultVal string) string {
	if val, exists := os.LookupEnv(key); exists && val != "" {
		return val
	}
	return defaultVal
}

// Helper: Convert string to int with a safe fallback.
// A non-positive value also falls back, so a typo cannot silently produce a
// zero TTL (caching disabled) or an already-expired overdue window.
func parseInt(val string, defaultVal int) int {
	res, err := strconv.Atoi(val)
	if err != nil || res <= 0 {
		return defaultVal
	}
	return res
}

// Helper: Convert string to bool, falling back on unparseable input.
func parseBoolDefault(val string, defaultVal bool) bool {
	res, err := strconv.ParseBool(val)
	if err != nil {
		return defaultVal
	}
	return res
}
