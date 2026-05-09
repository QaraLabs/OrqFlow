package runtime

import "github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"

type (
	BlockSpec                 = workflow.BlockSpec
	BlockState                = workflow.BlockState
	BlockKind                 = workflow.BlockKind
	ExecutionState            = workflow.ExecutionState
	EntrySpec                 = workflow.EntrySpec
	FlowEdgeSpec              = workflow.FlowEdgeSpec
	GatewaySpec               = workflow.GatewaySpec
	Incident                  = workflow.Incident
	LogEntry                  = workflow.LogEntry
	MockState                 = workflow.MockState
	OperatorAction            = workflow.OperatorAction
	Request                   = workflow.Request
	RequestEvent              = workflow.RequestEvent
	RuntimeSummary            = workflow.RuntimeSummary
	SourceMetadata            = workflow.SourceMetadata
	TeleportInput             = workflow.TeleportInput
	TopicUsage                = workflow.TopicUsage
	ValidationErrors          = workflow.ValidationErrors
	ValidationIssue           = workflow.ValidationIssue
	WatcherStatus             = workflow.WatcherStatus
	WorkflowDefinition        = workflow.WorkflowDefinition
	WorkflowSnapshot          = workflow.WorkflowSnapshot
	WorkflowSnapshotLifecycle = workflow.WorkflowSnapshotLifecycle
)

const (
	BlockKindDefault                 = workflow.BlockKindDefault
	BlockKindExclusiveGateway        = workflow.BlockKindExclusiveGateway
	BlockKindFinish                  = workflow.BlockKindFinish
	BlockKindKill                    = workflow.BlockKindKill
	BlockKindReceive                 = workflow.BlockKindReceive
	BlockKindService                 = workflow.BlockKindService
	BlockKindStart                   = workflow.BlockKindStart
	BlockKindTask                    = workflow.BlockKindTask
	BlockKindTimer                   = workflow.BlockKindTimer
	BlockRuntimeStatusActive         = workflow.BlockRuntimeStatusActive
	BlockRuntimeStatusCompleted      = workflow.BlockRuntimeStatusCompleted
	BlockRuntimeStatusWaiting        = workflow.BlockRuntimeStatusWaiting
	ExecutionStatusActive            = workflow.ExecutionStatusActive
	ExecutionStatusCancelled         = workflow.ExecutionStatusCancelled
	ExecutionStatusCompleted         = workflow.ExecutionStatusCompleted
	ExecutionStatusIncident          = workflow.ExecutionStatusIncident
	ExecutionStatusKilled            = workflow.ExecutionStatusKilled
	ExecutionStatusWaiting           = workflow.ExecutionStatusWaiting
	RequestStatusActive              = workflow.RequestStatusActive
	RequestStatusCancelled           = workflow.RequestStatusCancelled
	RequestStatusCompleted           = workflow.RequestStatusCompleted
	RequestStatusFailed              = workflow.RequestStatusFailed
	RequestStatusIncidentRestartable = workflow.RequestStatusIncidentRestartable
	WorkflowSnapshotLifecycleActive  = workflow.WorkflowSnapshotLifecycleActive
)

var (
	ErrConflict              = workflow.ErrConflict
	ErrInvalidOperator       = workflow.ErrInvalidOperator
	ErrInvalidReceiveState   = workflow.ErrInvalidReceiveState
	ErrNotFound              = workflow.ErrNotFound
	EvaluateCondition        = workflow.EvaluateCondition
	NewEvent                 = workflow.NewEvent
	Set                      = workflow.Set
	SetSystemValue           = workflow.SetSystemValue
	SourceMetadataForContent = workflow.SourceMetadataForContent
	ValidatePayload          = workflow.ValidatePayload
)
