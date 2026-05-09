package config

import (
	"fmt"
	"os"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr                      string
	BackendURL                    string
	DatabaseURL                   string
	DeployToken                   string
	LogLevel                      string
	RuntimeInterval               time.Duration
	ProjectRoot                   string
	OperatorCreateRequestsEnabled bool
}

func Load() (Config, error) {
	_ = godotenv.Load()

	root, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("get working directory: %w", err)
	}

	runtimeInterval, err := time.ParseDuration(getenv("ORQFLOW_RUNTIME_INTERVAL", "100ms"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ORQFLOW_RUNTIME_INTERVAL: %w", err)
	}

	cfg := Config{
		HTTPAddr:                      getenv("ORQFLOW_HTTP_ADDR", ":17400"),
		BackendURL:                    getenv("ORQFLOW_BACKEND_URL", "http://127.0.0.1:18080"),
		DatabaseURL:                   getenv("ORQFLOW_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable"),
		DeployToken:                   getenv("ORQFLOW_DEPLOY_TOKEN", ""),
		LogLevel:                      getenv("ORQFLOW_LOG_LEVEL", "info"),
		RuntimeInterval:               runtimeInterval,
		ProjectRoot:                   root,
		OperatorCreateRequestsEnabled: getenv("ORQFLOW_OPERATOR_CREATE_REQUESTS", "false") == "true",
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if c.DatabaseURL == "" {
		return fmt.Errorf("ORQFLOW_DATABASE_URL is required")
	}
	if c.HTTPAddr == "" {
		return fmt.Errorf("ORQFLOW_HTTP_ADDR is required")
	}
	if c.BackendURL == "" {
		return fmt.Errorf("ORQFLOW_BACKEND_URL is required")
	}
	return nil
}

func getenv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
