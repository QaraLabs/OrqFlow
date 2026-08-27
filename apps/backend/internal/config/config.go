// Package config loads backend and CLI configuration.
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type RuntimeConfig struct {
	HTTPAddr                      string
	DatabaseURL                   string
	ControlToken                  string
	DeployToken                   string
	WorkerToken                   string
	LogLevel                      string
	Role                          string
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

func LoadRuntime() (RuntimeConfig, error) {
	_ = loadDotenv()

	root, err := os.Getwd()
	if err != nil {
		return RuntimeConfig{}, fmt.Errorf("get working directory: %w", err)
	}

	workerBatchSize, err := envInt("ORQFLOW_ENGINE_BATCH_SIZE", 32)
	if err != nil {
		return RuntimeConfig{}, err
	}
	workerConcurrency, err := envInt("ORQFLOW_ENGINE_CONCURRENCY", 4)
	if err != nil {
		return RuntimeConfig{}, err
	}
	workerLeaseTTL, err := envDuration("ORQFLOW_ENGINE_LEASE_TTL", 30*time.Second)
	if err != nil {
		return RuntimeConfig{}, err
	}
	workerIdlePollInterval, err := envDuration("ORQFLOW_ENGINE_IDLE_POLL_INTERVAL", 500*time.Millisecond)
	if err != nil {
		return RuntimeConfig{}, err
	}
	workerBusyPollInterval, err := envDuration("ORQFLOW_ENGINE_BUSY_POLL_INTERVAL", 100*time.Millisecond)
	if err != nil {
		return RuntimeConfig{}, err
	}
	dbMaxConns, err := envInt32("ORQFLOW_DB_MAX_CONNS", 0)
	if err != nil {
		return RuntimeConfig{}, err
	}
	operatorCreateRequestsEnabled, err := envBool("ORQFLOW_OPERATOR_CREATE_REQUESTS", false)
	if err != nil {
		return RuntimeConfig{}, err
	}
	cfg := RuntimeConfig{
		HTTPAddr:                      envString("ORQFLOW_HTTP_ADDR", ":17400"),
		DatabaseURL:                   envString("ORQFLOW_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable"),
		ControlToken:                  os.Getenv("ORQFLOW_CONTROL_TOKEN"),
		DeployToken:                   os.Getenv("ORQFLOW_DEPLOY_TOKEN"),
		WorkerToken:                   os.Getenv("ORQFLOW_WORKER_TOKEN"),
		LogLevel:                      envString("ORQFLOW_LOG_LEVEL", "info"),
		Role:                          envString("ORQFLOW_ROLE", "all"),
		WorkerID:                      os.Getenv("ORQFLOW_ENGINE_ID"),
		WorkerBatchSize:               workerBatchSize,
		WorkerConcurrency:             workerConcurrency,
		WorkerLeaseTTL:                workerLeaseTTL,
		WorkerIdlePollInterval:        workerIdlePollInterval,
		WorkerBusyPollInterval:        workerBusyPollInterval,
		DBMaxConns:                    dbMaxConns,
		ProjectRoot:                   root,
		OperatorCreateRequestsEnabled: operatorCreateRequestsEnabled,
	}

	if err := validateRuntimeConfig(cfg); err != nil {
		return RuntimeConfig{}, err
	}

	return cfg, nil
}

func envString(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func envInt(name string, fallback int) (int, error) {
	value := envString(name, strconv.Itoa(fallback))
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}

func envInt32(name string, fallback int32) (int32, error) {
	value := envString(name, strconv.FormatInt(int64(fallback), 10))
	parsed, err := strconv.ParseInt(value, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return int32(parsed), nil
}

func envDuration(name string, fallback time.Duration) (time.Duration, error) {
	value := envString(name, fallback.String())
	parsed, err := time.ParseDuration(value)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}

func envBool(name string, fallback bool) (bool, error) {
	value := envString(name, strconv.FormatBool(fallback))
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("parse %s: %w", name, err)
	}
	return parsed, nil
}

func validateRuntimeConfig(cfg RuntimeConfig) error {
	switch cfg.Role {
	case "all", "api", "engine":
	default:
		return fmt.Errorf("ORQFLOW_ROLE must be all, api, or engine")
	}
	if cfg.WorkerBatchSize < 1 {
		return fmt.Errorf("ORQFLOW_ENGINE_BATCH_SIZE must be positive")
	}
	if cfg.WorkerConcurrency < 1 {
		return fmt.Errorf("ORQFLOW_ENGINE_CONCURRENCY must be positive")
	}
	return nil
}
