package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	DatabaseURL     string
	JWTSecret       string
	AppVersionToken string
	FrontendURL     string
	Port            string
	StaticDir       string
}

func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:     strings.TrimSpace(os.Getenv("DATABASE_URL")),
		JWTSecret:       strings.TrimSpace(os.Getenv("JWT_SECRET")),
		AppVersionToken: strings.TrimSpace(os.Getenv("APP_VERSION_TOKEN")),
		FrontendURL:     os.Getenv("FRONTEND_URL"),
		Port:            strings.TrimSpace(os.Getenv("PORT")),
		StaticDir:       strings.TrimSpace(os.Getenv("STATIC_DIR")),
	}
	if cfg.Port == "" {
		cfg.Port = strings.TrimSpace(os.Getenv("APP_PORT"))
	}
	if cfg.Port == "" {
		cfg.Port = "7979"
	}
	if cfg.StaticDir == "" {
		cfg.StaticDir = "./public"
	}
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	return cfg, nil
}
