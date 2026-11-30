package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port           string
	DBPath         string
	StorageDir     string
	FrontendOrigin string
	SessionTTL     time.Duration
	CookieSecure   bool
}

func Load() Config {
	ttlHours := 24
	if raw := os.Getenv("SESSION_TTL_HOURS"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			ttlHours = v
		}
	}

	return Config{
		Port:           getEnv("PORT", "8080"),
		DBPath:         getEnv("DB_PATH", "./data/pmo.db"),
		StorageDir:     getEnv("STORAGE_DIR", "./storage/uploads"),
		FrontendOrigin: getEnv("FRONTEND_ORIGIN", "http://localhost:5173"),
		SessionTTL:     time.Duration(ttlHours) * time.Hour,
		CookieSecure:   getEnv("COOKIE_SECURE", "false") == "true",
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
