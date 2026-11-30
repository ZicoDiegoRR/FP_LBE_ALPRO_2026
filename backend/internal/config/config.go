package config

import (
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

// Config menyimpan seluruh konfigurasi aplikasi
type Config struct {
	Port            string
	GinMode         string
	AppName         string
	DBDriver        string
	DBName          string
	JWTSecret       string
	CryptoKeyAES    string
	CryptoKeyDES    string
	CryptoKeyRC4    string
	CryptoMasterKey string
	StoragePath     string
}

// LoadConfig membaca environment variable dari file .env atau sistem OS
func LoadConfig() *Config {
	err := godotenv.Load()
	if err != nil {
		log.Println("[INFO] File .env tidak ditemukan, menggunakan environment OS bawaan")
	}

	cryptoKeyAES := strings.TrimSpace(getEnv("CRYPTO_KEY_AES", "12345678901234567890123456789012")) // 32 byte
	cryptoMasterKey := strings.TrimSpace(getEnv("CRYPTO_MASTER_KEY", cryptoKeyAES))                 // 32 byte KEK (fallback ke CRYPTO_KEY_AES)

	if len(cryptoMasterKey) != 32 {
		log.Fatalf("[FATAL] CRYPTO_MASTER_KEY harus berukuran tepat 32 byte (saat ini %d byte)", len(cryptoMasterKey))
	}
	if os.Getenv("CRYPTO_MASTER_KEY") == "" || cryptoMasterKey == cryptoKeyAES {
		log.Println("[WARN] CRYPTO_MASTER_KEY belum diset terpisah atau sama dengan CRYPTO_KEY_AES; disarankan mengisi 32 byte unik di .env")
	}

	return &Config{
		Port:            getEnv("PORT", "8080"),
		GinMode:         getEnv("GIN_MODE", "debug"),
		AppName:         getEnv("APP_NAME", "PMO-Backend"),
		DBDriver:        getEnv("DB_DRIVER", "sqlite"),
		DBName:          getEnv("DB_NAME", "pmo.db"),
		JWTSecret:       getEnv("JWT_SECRET", "default_insecure_jwt_secret_change_me"),
		CryptoKeyAES:    cryptoKeyAES,
		CryptoKeyDES:    getEnv("CRYPTO_KEY_DES", "12345678"),         // 8 byte
		CryptoKeyRC4:    getEnv("CRYPTO_KEY_RC4", "1234567890123456"), // 16 byte
		CryptoMasterKey: cryptoMasterKey,
		StoragePath:     getEnv("STORAGE_PATH", "./storage/encrypted"),
	}
}

// Helper untuk membaca env dengan nilai default jika kosong
func getEnv(key, fallback string) string {
	val := os.Getenv(key)
	if val == "" {
		return fallback
	}
	return val
}