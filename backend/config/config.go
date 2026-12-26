package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	Port               string
	Env                string
	DBHost             string
	DBPort             string
	DBUser             string
	DBPassword         string
	DBName             string
	DBSSLMode          string
	JWTSecret          string
	JWTExpirationHours int
	// MobileTokenDays: umur maksimum satu login aplikasi HP. Sesi HP juga gugur bila tidak dipakai
	// MOBILE_IDLE_HOURS (bawaan 24 jam), dicek di middleware.SessionActive.
	MobileTokenDays    int
	CORSAllowedOrigins string
	// TOTPKey: kunci enkripsi rahasia authenticator (terpisah dari JWT secret)
	TOTPKey string
}

// LegacyJWTSecret: nilai bawaan lama yang pernah tertulis di kode (dan ikut tersimpan di git). Tidak boleh dipakai lagi;
// hanya untuk membuka rahasia authenticator lama lalu mengenkripsinya ulang dengan TOTP_SECRET_KEY.
const LegacyJWTSecret = "super-secret-jwt-key-erp-farmasi-2026-production"

var AppConfig *Config

func LoadConfig() *Config {
	// backend/.env diutamakan; .env di folder induk hanya melengkapi nilai yang belum ada.
	// Dimuat satu per satu agar berkas yang tidak ada tidak membatalkan yang lain.
	for _, f := range []string{".env", "../.env"} {
		_ = godotenv.Load(f)
	}

	expHours, err := strconv.Atoi(getEnv("JWT_EXPIRATION_HOURS", "24"))
	if err != nil {
		expHours = 24
	}

	tokenDays, err := strconv.Atoi(getEnv("MOBILE_TOKEN_DAYS", "30"))
	if err != nil || tokenDays < 1 {
		tokenDays = 30
	}

	AppConfig = &Config{
		Port:               getEnv("PORT", "8080"),
		Env:                getEnv("ENV", "development"),
		DBHost:             getEnv("DB_HOST", "127.0.0.1"),
		DBPort:             getEnv("DB_PORT", "5432"),
		DBUser:             getEnv("DB_USER", "postgres"),
		DBPassword:         getEnv("DB_PASSWORD", ""),
		DBName:             getEnv("DB_NAME", "erp_farmasi_db"),
		DBSSLMode:          getEnv("DB_SSLMODE", "disable"),
		JWTSecret:          getEnv("JWT_SECRET", ""),
		JWTExpirationHours: expHours,
		MobileTokenDays:    tokenDays,
		CORSAllowedOrigins: getEnv("CORS_ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000,http://localhost:3001,http://127.0.0.1:3001"),
		TOTPKey:            getEnv("TOTP_SECRET_KEY", ""),
	}

	// Kunci rahasia wajib diisi di .env dan tidak boleh nilai bawaan lama
	if len(AppConfig.JWTSecret) < 32 || AppConfig.JWTSecret == LegacyJWTSecret {
		log.Fatal("[Config] JWT_SECRET di .env wajib diisi acak minimal 32 karakter (nilai bawaan lama tidak boleh dipakai)")
	}
	if len(AppConfig.TOTPKey) < 32 {
		log.Fatal("[Config] TOTP_SECRET_KEY di .env wajib diisi acak minimal 32 karakter")
	}
	if AppConfig.DBPassword == "" {
		log.Fatal("[Config] DB_PASSWORD di .env wajib diisi")
	}

	log.Printf("[Config] Loaded environment for %s on port %s", AppConfig.Env, AppConfig.Port)
	return AppConfig
}

func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
