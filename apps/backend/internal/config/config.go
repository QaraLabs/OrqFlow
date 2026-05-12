// Package config loads backend runtime configuration.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	HTTPAddr                      string
	BackendURL                    string
	Backends                      map[string]string
	DatabaseURL                   string
	DeployToken                   string
	LogLevel                      string
	Role                          string
	RuntimeInterval               time.Duration
	WorkerID                      string
	WorkerBatchSize               int
	WorkerConcurrency             int
	WorkerLeaseTTL                time.Duration
	WorkerIdlePollInterval        time.Duration
	WorkerBusyPollInterval        time.Duration
	DBMaxConns                    int32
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
	workerLeaseTTL, err := time.ParseDuration(getenv("ORQFLOW_WORKER_LEASE_TTL", "30s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ORQFLOW_WORKER_LEASE_TTL: %w", err)
	}
	workerIdlePollInterval, err := time.ParseDuration(getenv("ORQFLOW_WORKER_IDLE_POLL_INTERVAL", "500ms"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ORQFLOW_WORKER_IDLE_POLL_INTERVAL: %w", err)
	}
	workerBusyPollInterval, err := time.ParseDuration(getenv("ORQFLOW_WORKER_BUSY_POLL_INTERVAL", runtimeInterval.String()))
	if err != nil {
		return Config{}, fmt.Errorf("parse ORQFLOW_WORKER_BUSY_POLL_INTERVAL: %w", err)
	}
	workerBatchSize, err := getenvInt("ORQFLOW_WORKER_BATCH_SIZE", 32)
	if err != nil {
		return Config{}, err
	}
	workerConcurrency, err := getenvInt("ORQFLOW_WORKER_CONCURRENCY", 4)
	if err != nil {
		return Config{}, err
	}
	dbMaxConns, err := getenvInt("ORQFLOW_DB_MAX_CONNS", 0)
	if err != nil {
		return Config{}, err
	}

	backendURL := getenv("ORQFLOW_BACKEND_URL", "http://127.0.0.1:18080")
	backends, err := parseBackends(backendURL, os.Getenv("ORQFLOW_BACKENDS"))
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		HTTPAddr:                      getenv("ORQFLOW_HTTP_ADDR", ":17400"),
		BackendURL:                    backendURL,
		Backends:                      backends,
		DatabaseURL:                   getenv("ORQFLOW_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable"),
		DeployToken:                   getenv("ORQFLOW_DEPLOY_TOKEN", ""),
		LogLevel:                      getenv("ORQFLOW_LOG_LEVEL", "info"),
		Role:                          getenv("ORQFLOW_ROLE", "all"),
		RuntimeInterval:               runtimeInterval,
		WorkerID:                      getenv("ORQFLOW_WORKER_ID", ""),
		WorkerBatchSize:               workerBatchSize,
		WorkerConcurrency:             workerConcurrency,
		WorkerLeaseTTL:                workerLeaseTTL,
		WorkerIdlePollInterval:        workerIdlePollInterval,
		WorkerBusyPollInterval:        workerBusyPollInterval,
		DBMaxConns:                    int32(dbMaxConns),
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
	if c.Backends != nil {
		for name, url := range c.Backends {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("ORQFLOW_BACKENDS contains an empty backend name")
			}
			if strings.TrimSpace(url) == "" {
				return fmt.Errorf("ORQFLOW_BACKENDS backend %s has an empty URL", name)
			}
		}
		if _, ok := c.Backends["default"]; !ok {
			return fmt.Errorf("ORQFLOW_BACKENDS must include default backend")
		}
	}
	switch c.Role {
	case "all", "api", "worker":
	default:
		return fmt.Errorf("ORQFLOW_ROLE must be all, api, or worker")
	}
	if c.WorkerBatchSize < 1 {
		return fmt.Errorf("ORQFLOW_WORKER_BATCH_SIZE must be positive")
	}
	if c.WorkerConcurrency < 1 {
		return fmt.Errorf("ORQFLOW_WORKER_CONCURRENCY must be positive")
	}
	return nil
}

func parseBackends(defaultURL string, raw string) (map[string]string, error) {
	backends := map[string]string{"default": strings.TrimRight(defaultURL, "/")}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return backends, nil
	}
	var configured map[string]string
	if err := json.Unmarshal([]byte(raw), &configured); err != nil {
		return nil, fmt.Errorf("parse ORQFLOW_BACKENDS: %w", err)
	}
	for name, url := range configured {
		name = strings.TrimSpace(name)
		url = strings.TrimRight(strings.TrimSpace(url), "/")
		if name == "" {
			return nil, fmt.Errorf("ORQFLOW_BACKENDS contains an empty backend name")
		}
		if url == "" {
			return nil, fmt.Errorf("ORQFLOW_BACKENDS backend %s has an empty URL", name)
		}
		backends[name] = url
	}
	return backends, nil
}

func getenv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func getenvInt(key string, fallback int) (int, error) {
	value, ok := os.LookupEnv(key)
	if !ok || value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", key, err)
	}
	return parsed, nil
}
