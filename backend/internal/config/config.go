package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DatabaseURL              string
	SecretKey                string
	AccessTokenExpireMinutes int
	StorageDir               string
	TemplatesDir             string
	CORSOrigins              []string
	SeedAdminPassword        string
	SignerName               string
	Port                     string
	SofficePath              string
}

func Load() Config {
	return Config{
		DatabaseURL:              env("DATABASE_URL", "postgres://calendar:calendar@localhost:5432/calendar?sslmode=disable"),
		SecretKey:                env("SECRET_KEY", "dev-secret-change-me-please-32-bytes"),
		AccessTokenExpireMinutes: envInt("ACCESS_TOKEN_EXPIRE_MINUTES", 60),
		StorageDir:               env("STORAGE_DIR", "./storage"),
		TemplatesDir:             env("TEMPLATES_DIR", "./templates"),
		CORSOrigins:              splitCSV(env("CORS_ORIGINS", "http://localhost:8080,http://localhost:5173")),
		SeedAdminPassword:        env("SEED_ADMIN_PASSWORD", "Passw0rd123"),
		SignerName:               env("SIGNER_NAME", "Иванов Иван Иванович"),
		Port:                     env("PORT", "8000"),
		SofficePath:              env("SOFFICE_PATH", "soffice"),
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
