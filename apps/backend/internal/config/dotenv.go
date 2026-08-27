package config

import (
	"fmt"
	"os"
	"strings"
)

// loadDotenv loads .env when present, retaining explicitly supplied environment values.
func loadDotenv() error {
	contents, err := os.ReadFile(".env")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}

	values, err := parseDotenv(string(contents))
	if err != nil {
		return err
	}
	for name, value := range values {
		if _, exists := os.LookupEnv(name); !exists {
			if err := os.Setenv(name, value); err != nil {
				return fmt.Errorf("set %s: %w", name, err)
			}
		}
	}
	return nil
}

func parseDotenv(contents string) (map[string]string, error) {
	values := make(map[string]string)
	for lineNumber, line := range strings.Split(strings.TrimPrefix(contents, "\ufeff"), "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		name, value, found := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if !found || name == "" {
			return nil, fmt.Errorf("parse .env line %d", lineNumber+1)
		}
		value, err := dotenvValue(value)
		if err != nil {
			return nil, fmt.Errorf("parse .env line %d: %w", lineNumber+1, err)
		}
		values[name] = value
	}
	return values, nil
}

func dotenvValue(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if value[0] == '\'' || value[0] == '"' {
		quote := value[0]
		end := strings.LastIndexByte(value, quote)
		if end == 0 {
			return "", fmt.Errorf("unterminated quote")
		}
		return value[1:end], nil
	}
	if comment := strings.IndexByte(value, '#'); comment >= 0 && (comment == 0 || value[comment-1] == ' ' || value[comment-1] == '\t') {
		value = value[:comment]
	}
	return strings.TrimSpace(value), nil
}
