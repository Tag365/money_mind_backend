// Package config reads the server's settings from environment variables.
//
// A .env file in the working directory is loaded first (see .env.example),
// so local development needs no exported variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds everything the server needs to start.
type Config struct {
	Port        int
	DatabaseURL string
	// APIToken is the shared secret clients send as "Authorization: Bearer <token>".
	APIToken string
	LogLevel slog.Level
}

// Load reads the configuration and reports every missing or invalid value.
func Load() (Config, error) {
	// A missing .env file is fine: in Docker the variables come from the
	// environment instead.
	_ = godotenv.Load()

	cfg := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		APIToken:    os.Getenv("API_TOKEN"),
	}

	// errors.Join collects several errors into one, so the user sees all
	// problems at once rather than fixing them one start at a time.
	var errs []error

	port, err := strconv.Atoi(getenv("PORT", "8080"))
	if err != nil {
		errs = append(errs, fmt.Errorf("PORT: %w", err))
	}
	cfg.Port = port

	if err := cfg.LogLevel.UnmarshalText([]byte(getenv("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}

	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if len(cfg.APIToken) < 16 {
		errs = append(errs, errors.New("API_TOKEN is required and must be at least 16 characters"))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("config: %w", err)
	}
	return cfg, nil
}

// getenv returns the variable's value, or fallback when it is unset or empty.
func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
