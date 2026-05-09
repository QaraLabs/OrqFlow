package runtime

import "context"

type Repository interface {
	Bootstrap(ctx context.Context, snapshot WorkflowSnapshot, watcher WatcherStatus) error
	ListRequests(ctx context.Context, includeCompleted bool) ([]Request, error)
	GetRequest(ctx context.Context, requestID string) (Request, error)
	CreateRequest(ctx context.Context, request Request, events []RequestEvent) error
	UpdateRequest(ctx context.Context, request Request, events []RequestEvent, expectedRevision int64) error
	ListEvents(ctx context.Context, requestID string, limit int) ([]RequestEvent, error)
	ListRecentEvents(ctx context.Context, limit int) ([]RequestEvent, error)
	PublishSnapshot(ctx context.Context, snapshot WorkflowSnapshot, watcher WatcherStatus) error
	ActiveSnapshot(ctx context.Context) (WorkflowSnapshot, error)
	WorkflowSnapshot(ctx context.Context, commitHash string) (WorkflowSnapshot, error)
	LatestSnapshotRevision(ctx context.Context, sourceGraphHash string) (int, error)
	UpdateWatcher(ctx context.Context, status WatcherStatus) error
	WatcherStatus(ctx context.Context) (WatcherStatus, error)
}
