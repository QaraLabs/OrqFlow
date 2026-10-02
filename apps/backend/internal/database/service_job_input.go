package database

import (
	"context"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/database/dbgen"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/jackc/pgx/v5/pgtype"
)

// RefreshServiceJobInput persists the BPMN variable view returned with a worker
// lease. The lease token fences this write from expired or superseded workers.
func (s *Store) RefreshServiceJobInput(ctx context.Context, jobID, leaseToken string, input map[string]any, now time.Time) error {
	rows, err := s.queries.RefreshServiceJobInput(ctx, dbgen.RefreshServiceJobInputParams{
		Input:          encode(input),
		Now:            pgtype.Timestamptz{Time: now, Valid: true},
		IdempotencyKey: jobID,
		LeasedStatus:   string(workflow.ServiceCallStatusLeased),
		LeaseToken:     pgtype.Text{String: leaseToken, Valid: leaseToken != ""},
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return workflow.ErrConflict
	}
	return nil
}
