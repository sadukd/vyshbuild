package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL string
	StoragePath string
	HTTPPort    string
	MaxUpload   int64
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL: env("DATABASE_URL", "postgres://store_user:store-local-only@localhost:5432/store_db?sslmode=disable"),
		StoragePath: env("STORAGE_PATH", "./artifacts"),
		HTTPPort:    env("HTTP_PORT", "8081"),
		MaxUpload:   10 << 20,
	}
	if raw := os.Getenv("MAX_UPLOAD_BYTES"); raw != "" {
		limit, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("MAX_UPLOAD_BYTES must be an integer")
		}
		c.MaxUpload = limit
	}
	if c.MaxUpload <= 0 {
		return Config{}, fmt.Errorf("MAX_UPLOAD_BYTES must be positive")
	}
	if port, err := strconv.Atoi(c.HTTPPort); err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("HTTP_PORT must be between 1 and 65535")
	}
	if c.StoragePath == "" || c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL and STORAGE_PATH must be set")
	}
	return c, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func (c Config) Address() string { return net.JoinHostPort("", c.HTTPPort) }
