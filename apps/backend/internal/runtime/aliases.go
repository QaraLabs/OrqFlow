// Package runtime executes deployed OrqFlow workflows.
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
	OperatorAction            = workflow.OperatorAction
	CreateDeploymentInput     = workflow.CreateDeploymentInput
	ActivateJobsInput         = workflow.ActivateJobsInput
	CompleteJobInput          = workflow.CompleteJobInput
	FailJobInput              = workflow.FailJobInput
	LeaseJobInput             = workflow.LeaseJobInput
	UpdateVariablesInput      = workflow.UpdateVariablesInput
	Request                   = workflow.Request
	RequestEvent              = workflow.RequestEvent
	RequestStatus             = workflow.RequestStatus
	RuntimeSummary            = workflow.RuntimeSummary
	RuntimeSystem             = workflow.RuntimeSystem
	RequestStatusCounts       = workflow.RequestStatusCounts
	ServiceCallResult         = workflow.ServiceCallResult
	ServiceCallStatus         = workflow.ServiceCallStatus
	SourceMetadata            = workflow.SourceMetadata
	TaskCompletionInput       = workflow.TaskCompletionInput
	ValidationErrors          = workflow.ValidationErrors
	ValidationIssue           = workflow.ValidationIssue
	WorkflowDeployment        = workflow.WorkflowDeployment
	WorkflowDeploymentSummary = workflow.WorkflowDeploymentSummary
	WorkflowDeploymentStatus  = workflow.WorkflowDeploymentStatus
	WorkflowCommitSummary     = workflow.WorkflowCommitSummary
	WorkflowDefinition        = workflow.WorkflowDefinition
	WorkflowExecution         = workflow.WorkflowExecution
	WorkflowExecutionStatus   = workflow.WorkflowExecutionStatus
	WorkflowSnapshot          = workflow.WorkflowSnapshot
	WorkflowSnapshotLifecycle = workflow.WorkflowSnapshotLifecycle
)

const (
	BlockKindDefault                  = workflow.BlockKindDefault
	BlockKindExclusiveGateway         = workflow.BlockKindExclusiveGateway
	BlockKindFinish                   = workflow.BlockKindFinish
	BlockKindKill                     = workflow.BlockKindKill
	BlockKindLoopGateway              = workflow.BlockKindLoopGateway
	BlockKindParallelGateway          = workflow.BlockKindParallelGateway
	BlockKindInclusiveGateway         = workflow.BlockKindInclusiveGateway
	BlockKindChoose                   = workflow.BlockKindChoose
	BlockKindEnd                      = workflow.BlockKindEnd
	BlockKindFork                     = workflow.BlockKindFork
	BlockKindJoin                     = workflow.BlockKindJoin
	BlockKindRace                     = workflow.BlockKindRace
	BlockKindReceive                  = workflow.BlockKindReceive
	BlockKindService                  = workflow.BlockKindService
	BlockKindStart                    = workflow.BlockKindStart
	BlockKindSubprocess               = workflow.BlockKindSubprocess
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
	ServiceCallStatusCompleted        = workflow.ServiceCallStatusCompleted
	ServiceCallStatusAvailable        = workflow.ServiceCallStatusAvailable
	ServiceCallStatusFailed           = workflow.ServiceCallStatusFailed
	ServiceCallStatusInFlight         = workflow.ServiceCallStatusInFlight
	WorkflowDeploymentStatusActive    = workflow.WorkflowDeploymentStatusActive
	WorkflowDeploymentStatusUnchanged = workflow.WorkflowDeploymentStatusUnchanged
	WorkflowExecutionStatusCancelled  = workflow.WorkflowExecutionStatusCancelled
	WorkflowExecutionStatusCompleted  = workflow.WorkflowExecutionStatusCompleted
	WorkflowExecutionStatusIncident   = workflow.WorkflowExecutionStatusIncident
	WorkflowExecutionStatusLeased     = workflow.WorkflowExecutionStatusLeased
	WorkflowExecutionStatusReady      = workflow.WorkflowExecutionStatusReady
	WorkflowExecutionStatusWaiting    = workflow.WorkflowExecutionStatusWaiting
	WorkflowSnapshotLifecycleActive   = workflow.WorkflowSnapshotLifecycleActive
)

var (
	ErrConflict                    = workflow.ErrConflict
	ErrInvalidOperator             = workflow.ErrInvalidOperator
	ErrInvalidReceiveState         = workflow.ErrInvalidReceiveState
	ErrInvalidTaskState            = workflow.ErrInvalidTaskState
	ErrInvalidMessage              = workflow.ErrInvalidMessage
	ErrInvalidMigration            = workflow.ErrInvalidMigration
	ErrNoActiveWorkflow            = workflow.ErrNoActiveWorkflow
	ErrNotFound                    = workflow.ErrNotFound
	EvaluateCondition              = workflow.EvaluateCondition
	LoadDefinitionDeploymentSource = workflow.LoadDefinitionDeploymentSource
	LoadDefinitionGitSource        = workflow.LoadDefinitionGitSource
	MatchBlockError                = workflow.MatchBlockError
	NewEvent                       = workflow.NewEvent
	ErrorRouteTarget               = workflow.ErrorRouteTarget
	IsReservedTopLevelKey          = workflow.IsReservedTopLevelKey
	Set                            = workflow.Set
	SetRequestSystemMetadata       = workflow.SetRequestSystemMetadata
	SetSystemValue                 = workflow.SetSystemValue
	SetWorkflowSystemMetadata      = workflow.SetWorkflowSystemMetadata
	SourceMetadataForContent       = workflow.SourceMetadataForContent
	ValidatePayload                = workflow.ValidatePayload
	ValidateUserContextMutations   = workflow.ValidateUserContextMutations
)
