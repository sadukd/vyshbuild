package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

type Config struct {
	DatabaseURL string
	StoreURL    string
	HTTPPort    string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL: env("DATABASE_URL", "postgres://build_user:build-local-only@localhost:5432/build_db?sslmode=disable"),
		StoreURL:    env("STORE_URL", "http://localhost:8081"),
		HTTPPort:    env("HTTP_PORT", "8082"),
	}
	port, err := strconv.Atoi(cfg.HTTPPort)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("HTTP_PORT must be between 1 and 65535")
	}
	storeURL, err := url.ParseRequestURI(cfg.StoreURL)
	if err != nil || storeURL.Scheme != "http" && storeURL.Scheme != "https" || storeURL.Host == "" {
		return Config{}, fmt.Errorf("STORE_URL must be an HTTP URL with a host")
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL must be set")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
