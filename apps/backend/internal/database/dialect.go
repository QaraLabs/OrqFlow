package database

import (
	"fmt"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
)

func (s *Store) bind(query string) string {
	if s.driver != config.StorageDriverPostgres {
		return query
	}
	var builder strings.Builder
	index := 1
	for _, r := range query {
		if r != '?' {
			builder.WriteRune(r)
			continue
		}
		builder.WriteString(fmt.Sprintf("$%d", index))
		index++
	}
	return builder.String()
}

func (s *Store) jsonParam() string {
	if s.driver == config.StorageDriverPostgres {
		return "?::jsonb"
	}
	return "?"
}

func (s *Store) jsonColumn(column string) string {
	if s.driver == config.StorageDriverPostgres {
		return column + "::text"
	}
	return column
}
