package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
)

type Config struct {
	StoreURL string
	BuildURL string
	HTTPPort string
}

func Load() (Config, error) {
	cfg := Config{StoreURL: env("STORE_URL", "http://localhost:8081"), BuildURL: env("BUILD_URL", "http://localhost:8082"), HTTPPort: env("HTTP_PORT", "8080")}
	for name, raw := range map[string]string{"STORE_URL": cfg.StoreURL, "BUILD_URL": cfg.BuildURL} {
		parsed, err := url.ParseRequestURI(raw)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return Config{}, fmt.Errorf("%s must be an absolute HTTP URL", name)
		}
	}
	port, err := strconv.Atoi(cfg.HTTPPort)
	if err != nil || port < 1 || port > 65535 {
		return Config{}, fmt.Errorf("HTTP_PORT must be between 1 and 65535")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
