package config

import (
	"bufio"
	"crypto/rand"
	"encoding/base64"
	"io"
	"log"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port           string
	DBPath         string
	StorageDir     string
	VaultDir       string
	FrontendOrigin string
	SessionTTL     time.Duration
	CookieSecure   bool
	MasterKeyB64   string
	KeyVersion     string
}

func Load() Config {
	loadDotEnv(".env")

	ttlHours := 24
	if raw := os.Getenv("SESSION_TTL_HOURS"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			ttlHours = v
		}
	}

	masterKey := os.Getenv("PMO_MASTER_KEY")
	if masterKey == "" {
		buf := make([]byte, 32)
		if _, err := io.ReadFull(rand.Reader, buf); err == nil {
			masterKey = base64.StdEncoding.EncodeToString(buf)
			clear(buf)
			log.Println("PERINGATAN: PMO_MASTER_KEY belum disetel, menggunakan kunci sementara di memori.")
		}
	}

	return Config{
		Port:           getEnv("PORT", "8080"),
		DBPath:         getEnv("DB_PATH", "./data/pmo.db"),
		StorageDir:     getEnv("STORAGE_DIR", "./storage/uploads"),
		VaultDir:       getEnv("VAULT_DIR", "./storage/vault"),
		FrontendOrigin: getEnv("FRONTEND_ORIGIN", "http://localhost:5173"),
		SessionTTL:     time.Duration(ttlHours) * time.Hour,
		CookieSecure:   getEnv("COOKIE_SECURE", "false") == "true",
		MasterKeyB64:   masterKey,
		KeyVersion:     getEnv("PMO_KEY_VERSION", "v1"),
	}
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
