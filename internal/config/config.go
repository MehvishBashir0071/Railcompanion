package config

import (
	"os"
)

// Config holds all runtime configuration for RailCompanion
type Config struct {
	ServerPort string
	DBURL      string
	RedisURL   string
}

// LoadConfig reads configuration from environment variables with sensible local defaults
func LoadConfig() *Config {
	return &Config{
		ServerPort: getEnv("PORT", "8080"),
		DBURL:      getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/railcompanion?sslmode=disable"),
		RedisURL:   getEnv("REDIS_URL", "localhost:6379"),
	}
}

// getEnv retrieves an environment variable or falls back to a default value
func getEnv(key, defaultValue string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultValue
}
