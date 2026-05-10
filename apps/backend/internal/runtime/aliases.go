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
	OperatorAction            = workflow.OperatorAction
	CreateDeploymentInput     = workflow.CreateDeploymentInput
	Request                   = workflow.Request
	RequestEvent              = workflow.RequestEvent
	RuntimeStatus             = workflow.RuntimeStatus
	RuntimeSummary            = workflow.RuntimeSummary
	SourceMetadata            = workflow.SourceMetadata
	TeleportInput             = workflow.TeleportInput
	TopicUsage                = workflow.TopicUsage
	ValidationErrors          = workflow.ValidationErrors
	ValidationIssue           = workflow.ValidationIssue
	WorkflowDeployment        = workflow.WorkflowDeployment
	WorkflowDeploymentStatus  = workflow.WorkflowDeploymentStatus
	WorkflowDefinition        = workflow.WorkflowDefinition
	WorkflowSnapshot          = workflow.WorkflowSnapshot
	WorkflowSnapshotLifecycle = workflow.WorkflowSnapshotLifecycle
)

const (
	BlockKindDefault                  = workflow.BlockKindDefault
	BlockKindExclusiveGateway         = workflow.BlockKindExclusiveGateway
	BlockKindFinish                   = workflow.BlockKindFinish
	BlockKindKill                     = workflow.BlockKindKill
	BlockKindLoopGateway              = workflow.BlockKindLoopGateway
	BlockKindReceive                  = workflow.BlockKindReceive
	BlockKindService                  = workflow.BlockKindService
	BlockKindStart                    = workflow.BlockKindStart
	BlockKindTask                     = workflow.BlockKindTask
	BlockKindTimer                    = workflow.BlockKindTimer
	BlockRuntimeStatusActive          = workflow.BlockRuntimeStatusActive
	BlockRuntimeStatusCancelled       = workflow.BlockRuntimeStatusCancelled
	BlockRuntimeStatusCompleted       = workflow.BlockRuntimeStatusCompleted
	BlockRuntimeStatusWaiting         = workflow.BlockRuntimeStatusWaiting
	ExecutionStatusActive             = workflow.ExecutionStatusActive
	ExecutionStatusCancelled          = workflow.ExecutionStatusCancelled
	ExecutionStatusCompleted          = workflow.ExecutionStatusCompleted
	ExecutionStatusIncident           = workflow.ExecutionStatusIncident
	ExecutionStatusKilled             = workflow.ExecutionStatusKilled
	ExecutionStatusWaiting            = workflow.ExecutionStatusWaiting
	RequestStatusActive               = workflow.RequestStatusActive
	RequestStatusCancelled            = workflow.RequestStatusCancelled
	RequestStatusCompleted            = workflow.RequestStatusCompleted
	RequestStatusFailed               = workflow.RequestStatusFailed
	RequestStatusIncidentRestartable  = workflow.RequestStatusIncidentRestartable
	WorkflowDeploymentStatusActive    = workflow.WorkflowDeploymentStatusActive
	WorkflowDeploymentStatusUnchanged = workflow.WorkflowDeploymentStatusUnchanged
	WorkflowSnapshotLifecycleActive   = workflow.WorkflowSnapshotLifecycleActive
)

var (
	ErrConflict                    = workflow.ErrConflict
	ErrInvalidOperator             = workflow.ErrInvalidOperator
	ErrInvalidReceiveState         = workflow.ErrInvalidReceiveState
	ErrNoActiveWorkflow            = workflow.ErrNoActiveWorkflow
	ErrNotFound                    = workflow.ErrNotFound
	EvaluateCondition              = workflow.EvaluateCondition
	LoadDefinitionDeploymentSource = workflow.LoadDefinitionDeploymentSource
	LoadDefinitionGitSource        = workflow.LoadDefinitionGitSource
	MatchBlockError                = workflow.MatchBlockError
	NewEvent                       = workflow.NewEvent
	ErrorRouteTarget               = workflow.ErrorRouteTarget
	Set                            = workflow.Set
	SetSystemValue                 = workflow.SetSystemValue
	SourceMetadataForContent       = workflow.SourceMetadataForContent
	ValidatePayload                = workflow.ValidatePayload
)
