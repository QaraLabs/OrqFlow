// Package config loads backend and CLI configuration.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type RuntimeConfig struct {
	HTTPAddr                      string
	BackendURL                    string
	Backends                      map[string]string
	DatabaseURL                   string
	ControlToken                  string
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

type runtimeEnvConfig struct {
	HTTPAddr                      string        `env:"ORQFLOW_HTTP_ADDR,notEmpty" envDefault:":17400"`
	BackendURL                    string        `env:"ORQFLOW_BACKEND_URL,notEmpty" envDefault:"http://127.0.0.1:18080"`
	BackendsRaw                   string        `env:"ORQFLOW_BACKENDS"`
	DatabaseURL                   string        `env:"ORQFLOW_DATABASE_URL,notEmpty" envDefault:"postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable"`
	ControlToken                  string        `env:"ORQFLOW_CONTROL_TOKEN"`
	DeployToken                   string        `env:"ORQFLOW_DEPLOY_TOKEN"`
	LogLevel                      string        `env:"ORQFLOW_LOG_LEVEL" envDefault:"info"`
	Role                          string        `env:"ORQFLOW_ROLE,notEmpty" envDefault:"all"`
	RuntimeInterval               time.Duration `env:"ORQFLOW_RUNTIME_INTERVAL" envDefault:"100ms"`
	WorkerID                      string        `env:"ORQFLOW_WORKER_ID"`
	WorkerBatchSize               int           `env:"ORQFLOW_WORKER_BATCH_SIZE" envDefault:"32"`
	WorkerConcurrency             int           `env:"ORQFLOW_WORKER_CONCURRENCY" envDefault:"4"`
	WorkerLeaseTTL                time.Duration `env:"ORQFLOW_WORKER_LEASE_TTL" envDefault:"30s"`
	WorkerIdlePollInterval        time.Duration `env:"ORQFLOW_WORKER_IDLE_POLL_INTERVAL" envDefault:"500ms"`
	WorkerBusyPollInterval        time.Duration `env:"ORQFLOW_WORKER_BUSY_POLL_INTERVAL" envDefault:"100ms"`
	DBMaxConns                    int32         `env:"ORQFLOW_DB_MAX_CONNS" envDefault:"0"`
	OperatorCreateRequestsEnabled bool          `env:"ORQFLOW_OPERATOR_CREATE_REQUESTS" envDefault:"false"`
}

func LoadRuntime() (RuntimeConfig, error) {
	_ = godotenv.Load()

	root, err := os.Getwd()
	if err != nil {
		return RuntimeConfig{}, fmt.Errorf("get working directory: %w", err)
	}

	raw, err := env.ParseAs[runtimeEnvConfig]()
	if err != nil {
		return RuntimeConfig{}, err
	}
	backends, err := parseBackends(raw.BackendURL, raw.BackendsRaw)
	if err != nil {
		return RuntimeConfig{}, err
	}

	cfg := RuntimeConfig{
		HTTPAddr:                      raw.HTTPAddr,
		BackendURL:                    raw.BackendURL,
		Backends:                      backends,
		DatabaseURL:                   raw.DatabaseURL,
		ControlToken:                  raw.ControlToken,
		DeployToken:                   raw.DeployToken,
		LogLevel:                      raw.LogLevel,
		Role:                          raw.Role,
		RuntimeInterval:               raw.RuntimeInterval,
		WorkerID:                      raw.WorkerID,
		WorkerBatchSize:               raw.WorkerBatchSize,
		WorkerConcurrency:             raw.WorkerConcurrency,
		WorkerLeaseTTL:                raw.WorkerLeaseTTL,
		WorkerIdlePollInterval:        raw.WorkerIdlePollInterval,
		WorkerBusyPollInterval:        raw.WorkerBusyPollInterval,
		DBMaxConns:                    raw.DBMaxConns,
		ProjectRoot:                   root,
		OperatorCreateRequestsEnabled: raw.OperatorCreateRequestsEnabled,
	}

	if err := validateRuntimeConfig(cfg); err != nil {
		return RuntimeConfig{}, err
	}

	return cfg, nil
}

func validateRuntimeConfig(cfg RuntimeConfig) error {
	if cfg.Backends != nil {
		for name, url := range cfg.Backends {
			if strings.TrimSpace(name) == "" {
				return fmt.Errorf("ORQFLOW_BACKENDS contains an empty backend name")
			}
			if strings.TrimSpace(url) == "" {
				return fmt.Errorf("ORQFLOW_BACKENDS backend %s has an empty URL", name)
			}
		}
		if _, ok := cfg.Backends["default"]; !ok {
			return fmt.Errorf("ORQFLOW_BACKENDS must include default backend")
		}
	}
	switch cfg.Role {
	case "all", "api", "worker":
	default:
		return fmt.Errorf("ORQFLOW_ROLE must be all, api, or worker")
	}
	if cfg.WorkerBatchSize < 1 {
		return fmt.Errorf("ORQFLOW_WORKER_BATCH_SIZE must be positive")
	}
	if cfg.WorkerConcurrency < 1 {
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
