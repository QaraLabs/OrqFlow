package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Environment                   Environment
	StorageDriver                 StorageDriver
	HTTPAddr                      string
	DatabaseURL                   string
	SQLitePath                    string
	WorkflowFile                  string
	LogLevel                      string
	MockEnabled                   bool
	MockAddr                      string
	WatchInterval                 time.Duration
	RuntimeInterval               time.Duration
	ProjectRoot                   string
	WorkflowSource                string
	OperatorCreateRequestsEnabled bool
}

type Environment string

const (
	EnvironmentLocal Environment = "local"
)

type StorageDriver string

const (
	StorageDriverPostgres StorageDriver = "postgres"
	StorageDriverSQLite   StorageDriver = "sqlite"
)

func Load() (Config, error) {
	_ = godotenv.Load()

	root, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("get working directory: %w", err)
	}

	watchInterval, err := time.ParseDuration(getenv("ORQFLOW_WATCH_INTERVAL", "2s"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ORQFLOW_WATCH_INTERVAL: %w", err)
	}
	runtimeInterval, err := time.ParseDuration(getenv("ORQFLOW_RUNTIME_INTERVAL", "100ms"))
	if err != nil {
		return Config{}, fmt.Errorf("parse ORQFLOW_RUNTIME_INTERVAL: %w", err)
	}

	cfg := Config{
		Environment:                   Environment(getenv("ORQFLOW_ENV", string(EnvironmentLocal))),
		StorageDriver:                 StorageDriver(getenv("ORQFLOW_STORAGE_DRIVER", string(StorageDriverSQLite))),
		HTTPAddr:                      getenv("ORQFLOW_HTTP_ADDR", ":17400"),
		DatabaseURL:                   getenv("ORQFLOW_DATABASE_URL", "postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable"),
		SQLitePath:                    getenv("ORQFLOW_SQLITE_PATH", filepath.Join(".orqflow", "orqflow.sqlite")),
		WorkflowFile:                  getenv("ORQFLOW_WORKFLOW_FILE", "workflow.orq"),
		LogLevel:                      getenv("ORQFLOW_LOG_LEVEL", "info"),
		MockEnabled:                   getenv("ORQFLOW_MOCK_ENABLED", "true") == "true",
		MockAddr:                      getenv("ORQFLOW_MOCK_ADDR", ":17401"),
		WatchInterval:                 watchInterval,
		RuntimeInterval:               runtimeInterval,
		ProjectRoot:                   root,
		OperatorCreateRequestsEnabled: getenv("ORQFLOW_OPERATOR_CREATE_REQUESTS", "false") == "true",
	}
	cfg.WorkflowSource = filepath.Join(root, cfg.WorkflowFile)

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func (c Config) Validate() error {
	if c.StorageDriver != StorageDriverSQLite && c.StorageDriver != StorageDriverPostgres {
		return fmt.Errorf("ORQFLOW_STORAGE_DRIVER must be sqlite or postgres")
	}
	if c.StorageDriver == StorageDriverSQLite && c.SQLitePath == "" {
		return fmt.Errorf("ORQFLOW_SQLITE_PATH is required when ORQFLOW_STORAGE_DRIVER=sqlite")
	}
	if c.StorageDriver == StorageDriverPostgres && c.DatabaseURL == "" {
		return fmt.Errorf("ORQFLOW_DATABASE_URL is required when ORQFLOW_STORAGE_DRIVER=postgres")
	}
	if c.WorkflowFile == "" {
		return fmt.Errorf("ORQFLOW_WORKFLOW_FILE is required")
	}
	if c.HTTPAddr == "" {
		return fmt.Errorf("ORQFLOW_HTTP_ADDR is required")
	}
	if c.MockEnabled && c.MockAddr == "" {
		return fmt.Errorf("ORQFLOW_MOCK_ADDR is required when ORQFLOW_MOCK_ENABLED=true")
	}
	return nil
}

func getenv(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}
