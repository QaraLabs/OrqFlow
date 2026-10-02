package runtime

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func transitionCoverageStep(definition WorkflowDefinition) (advanceStep, *Request, *[]RequestEvent) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	request := &Request{RequestID: "request", Status: RequestStatusActive, Context: map[string]any{"approved": false}, Blocks: map[string]BlockState{"work": {BlockID: "work", Status: BlockRuntimeStatusActive}}, ActiveExecutions: []ExecutionState{{ExecutionID: "token", BlockID: "work", Status: ExecutionStatusActive, StartedAt: now, UpdatedAt: now}}}
	events := &[]RequestEvent{}
	writes := &[]ServiceJobWrite{}
	return advanceStep{version: WorkflowSnapshot{Definition: definition}, request: request, events: events, now: now, jobWrites: writes}, request, events
}

func TestCoverageBPMNActivityRoutesPreserveFanoutAndRejectMissingSelection(t *testing.T) {
	for _, tt := range []struct {
		name       string
		edges      []FlowEdgeSpec
		wantTokens int
		incident   bool
	}{
		{"fanout", []FlowEdgeSpec{edge("work", "one"), edge("work", "two")}, 2, false},
		{"default", []FlowEdgeSpec{{ID: "conditional", To: "one", Condition: "${approved}"}, {ID: "default", To: "two", IsDefault: true}}, 1, false},
		{"unmatched", []FlowEdgeSpec{{ID: "conditional", To: "one", Condition: "${approved}"}}, 1, true},
		{"malformed", []FlowEdgeSpec{{ID: "invalid", To: "one", Condition: "${approved ==}"}}, 1, true},
		{"no outgoing", nil, 1, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			block := BlockSpec{ID: "work", Kind: BlockKindDefault, Outgoing: tt.edges}
			step, request, events := transitionCoverageStep(WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{block, {ID: "one"}, {ID: "two"}}})
			step.handleLinearBlock(0, request.ActiveExecutions[0], block)
			if tt.incident {
				if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.BlockID != "work" {
					t.Fatalf("unroutable activity lost actionable incident: %+v", request)
				}
				return
			}
			live := filterActiveExecutions(request.ActiveExecutions)
			if len(live) != tt.wantTokens || request.Status != RequestStatusActive {
				t.Fatalf("selected route count: %+v", request)
			}
			if tt.name == "default" && live[0].BlockID != "two" {
				t.Fatalf("default fallback: %+v", live)
			}
			if len(*events) == 0 {
				t.Fatal("routing omitted audit events")
			}
		})
	}
}

func TestCoverageScopeInvalidDefinitionsBecomeIncidentsWithoutCancellingWork(t *testing.T) {
	for _, activity := range []bool{false, true} {
		for _, tt := range []struct {
			name, duration, condition string
			wantIncident              bool
		}{{"timer", "invalid", "", true}, {"condition", "", "approved ==", true}, {"unknown path", "", "not_here == true", false}} {
			t.Run(tt.name+map[bool]string{false: " scope", true: " boundary"}[activity], func(t *testing.T) {
				scope := workflow.ScopeSpec{ID: "scope", Blocks: []string{"work"}, Interrupts: []workflow.ScopeInterruptSpec{{ID: "interrupt", Target: "handler", Duration: tt.duration, Condition: tt.condition}}}
				if activity {
					scope.ActivityID = "work"
				}
				step, request, _ := transitionCoverageStep(WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "work", Kind: BlockKindTask}}, Scopes: []workflow.ScopeSpec{scope}})
				if !step.reconcileScopes() {
					t.Fatal("new interrupt or incident was not persisted")
				}
				if tt.wantIncident {
					if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.ExecutionID != "token" {
						t.Fatalf("invalid interrupt definition should stop attached execution: %+v", request)
					}
				} else {
					if request.Status != RequestStatusActive || request.ActiveExecutions[0].Status != ExecutionStatusActive {
						t.Fatalf("unavailable condition variables prematurely interrupt work: %+v", request)
					}
				}
			})
		}
	}
}

func TestCoverageScopeDisarmsOrphanBoundaryAndRearmsForNewAttachment(t *testing.T) {
	scope := workflow.ScopeSpec{ID: "scope", ActivityID: "work", Interrupts: []workflow.ScopeInterruptSpec{{ID: "timer", Target: "handler", Duration: "1h"}}}
	step, request, _ := transitionCoverageStep(WorkflowDefinition{Blocks: []BlockSpec{{ID: "work", Kind: BlockKindTask}}, Scopes: []workflow.ScopeSpec{scope}})
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "orphan", BlockID: "work", Status: ExecutionStatusWaiting, ScopeID: "scope", ScopeInterruptID: "timer", ParentExecutionID: "previous-instance"})
	if !step.reconcileScopes() {
		t.Fatal("orphan watcher was not reconciled")
	}
	if request.ActiveExecutions[1].Status != ExecutionStatusCancelled || len(request.ActiveExecutions) != 3 || request.ActiveExecutions[2].ParentExecutionID != "token" {
		t.Fatalf("watcher ownership crossed activity instances: %+v", request.ActiveExecutions)
	}
	request.ActiveExecutions[0].Status = ExecutionStatusCompleted
	if !step.reconcileScopes() || request.ActiveExecutions[2].Status != ExecutionStatusCancelled {
		t.Fatalf("completed attachment retained boundary watcher: %+v", request.ActiveExecutions)
	}
}

func TestCoverageSubprocessMappingFailuresAndLeafCompletion(t *testing.T) {
	for _, phase := range []string{"missing child", "input", "output", "leaf complete", "waiting child"} {
		t.Run(phase, func(t *testing.T) {
			block := BlockSpec{ID: "work", Kind: BlockKindSubprocess, ChildStart: "child"}
			step, request, events := transitionCoverageStep(WorkflowDefinition{Semantics: "bpmn"})
			switch phase {
			case "missing child":
				block.ChildStart = ""
			case "input":
				block.InputMappings = []orqgraph.Mapping{{Name: "input", Expression: "${missing}"}}
			case "output":
				block.OutputMappings = []orqgraph.Mapping{{Name: "output", Expression: "${missing}"}}
			}
			step.version.Definition.Blocks = []BlockSpec{block, {ID: "child", Kind: BlockKindEnd, EndStatus: "token", ParentID: "work"}}
			if phase == "output" || phase == "leaf complete" || phase == "waiting child" {
				request.ActiveExecutions[0].Status = ExecutionStatusWaiting
				if phase == "waiting child" {
					request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "child", BlockID: "child", ScopeExecutionID: "token", Status: ExecutionStatusActive})
				}
				changed := step.reconcileSubprocesses()
				if phase == "waiting child" {
					if changed || request.ActiveExecutions[0].Status != ExecutionStatusWaiting {
						t.Fatal("subprocess completed before live child")
					}
					step.handleSubprocessBlock(0, request.ActiveExecutions[0], block)
					if len(request.ActiveExecutions) != 2 {
						t.Fatal("waiting subprocess spawned duplicate child")
					}
					return
				}
				if !changed {
					t.Fatal("subprocess result not reconciled")
				}
			} else {
				step.handleSubprocessBlock(0, request.ActiveExecutions[0], block)
			}
			if phase == "leaf complete" {
				if request.ActiveExecutions[0].Status != ExecutionStatusCompleted || !hasEvent(*events, workflow.EventTypeStepCompleted) {
					t.Fatalf("leaf subprocess did not complete: %+v", request)
				}
			} else if request.Status != RequestStatusIncidentRestartable || request.Incident == nil {
				t.Fatalf("invalid subprocess did not become incident: %+v", request)
			}
		})
	}
}

func TestCoverageTerminatingNestedScopeLeavesOtherBranchesLive(t *testing.T) {
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "nested", Kind: BlockKindSubprocess}}}
	step, request, _ := transitionCoverageStep(definition)
	request.ActiveExecutions = []ExecutionState{{ExecutionID: "end", BlockID: "end", Status: ExecutionStatusCompleted, ScopeExecutionID: "outer"}, {ExecutionID: "nested", BlockID: "nested", Status: ExecutionStatusWaiting, ScopeExecutionID: "outer"}, {ExecutionID: "grandchild", BlockID: "child", Status: ExecutionStatusActive, ScopeExecutionID: "nested"}, {ExecutionID: "other", BlockID: "other", Status: ExecutionStatusActive, ScopeExecutionID: "different"}, {ExecutionID: "already-done", Status: ExecutionStatusCompleted, ScopeExecutionID: "outer"}}
	step.terminateScope(request.ActiveExecutions[0])
	if request.ActiveExecutions[1].Status != ExecutionStatusCancelled || request.ActiveExecutions[2].Status != ExecutionStatusCancelled || request.ActiveExecutions[3].Status != ExecutionStatusActive || request.ActiveExecutions[4].Status != ExecutionStatusCompleted {
		t.Fatalf("terminate escaped nested scope: %+v", request.ActiveExecutions)
	}
}

func TestCoverageInvalidDelayedRouteBecomesIncident(t *testing.T) {
	step, request, _ := transitionCoverageStep(WorkflowDefinition{})
	step.scheduleDelayedRoute(0, request.ActiveExecutions[0], BlockSpec{ID: "work"}, FlowEdgeSpec{ID: "repeat", To: "work", Duration: "${missing}"})
	if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.BlockID != "work" {
		t.Fatalf("invalid route duration lost incident: %+v", request)
	}
}

func TestCoverageActivityThrowsRespectBoundaryGuardsAndWatchers(t *testing.T) {
	for _, phase := range []string{"condition false", "invalid condition", "invalid timer", "existing watcher", "noninterrupting escalation", "scope parent fallback", "deterministic ties"} {
		t.Run(phase, func(t *testing.T) {
			interrupt := workflow.ScopeInterruptSpec{ID: "catch", Target: "handler", ErrorCode: "CODE"}
			scope := workflow.ScopeSpec{ID: "scope", ActivityID: "work", Interrupts: []workflow.ScopeInterruptSpec{interrupt}}
			step, request, events := transitionCoverageStep(WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "work", Kind: BlockKindService}}})
			request.ActiveExecutions[0].Status = ExecutionStatusWaiting
			thrown := ExecutionState{ExecutionID: "throw", BlockID: "throw", ParentExecutionID: "token", Status: ExecutionStatusCompleted, ThrowKind: "error", ThrowCode: "CODE"}
			switch phase {
			case "condition false":
				scope.Interrupts[0].Condition = "${approved}"
			case "invalid condition":
				scope.Interrupts[0].Condition = "${approved ==}"
			case "invalid timer":
				scope.Interrupts[0].Duration = "invalid"
			case "noninterrupting escalation":
				scope.Interrupts[0].ErrorCode = ""
				scope.Interrupts[0].EscalationCode = "CODE"
				scope.Interrupts[0].NonInterrupting = true
				thrown.ThrowKind = "escalation"
			case "scope parent fallback":
				thrown.ParentExecutionID = "missing"
				thrown.ScopeExecutionID = "token"
			}
			request.ActiveExecutions = append(request.ActiveExecutions, thrown)
			if phase == "existing watcher" {
				request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "watcher", ParentExecutionID: "token", BlockID: "work", Status: ExecutionStatusWaiting, ScopeID: "scope", ScopeInterruptID: "catch"})
			}
			step.version.Definition.Scopes = []workflow.ScopeSpec{scope}
			if phase == "deterministic ties" {
				a := scope
				a.ID = "a"
				a.Interrupts = []workflow.ScopeInterruptSpec{{ID: "z", Target: "z-handler", ErrorCode: "CODE"}, {ID: "a", Target: "a-handler", ErrorCode: "CODE"}}
				step.version.Definition.Scopes = append(step.version.Definition.Scopes, a)
			}
			changed := step.reconcileActivityThrows()
			if phase == "condition false" || phase == "invalid condition" {
				if changed || len(request.ActiveExecutions) != 2 || request.ActiveExecutions[0].Status != ExecutionStatusWaiting {
					t.Fatalf("guarded error was caught: %+v", request)
				}
				return
			}
			if !changed {
				t.Fatal("matching boundary did not catch throw")
			}
			if phase == "invalid timer" {
				if request.Status != RequestStatusIncidentRestartable || request.Incident == nil {
					t.Fatalf("invalid throw boundary timer lost incident: %+v", request)
				}
				return
			}
			target := "handler"
			if phase == "deterministic ties" {
				target = "a-handler"
			}
			if request.ActiveExecutions[len(request.ActiveExecutions)-1].BlockID != target {
				t.Fatalf("wrong matching boundary selected: %+v", request.ActiveExecutions)
			}
			if phase == "existing watcher" && hasEvent(*events, workflow.EventTypeScopeArmed) {
				t.Fatal("existing throw watcher was armed twice")
			}
			if phase == "noninterrupting escalation" {
				if request.ActiveExecutions[0].Status != ExecutionStatusWaiting || request.ActiveExecutions[1].ThrowKind != "" || request.ActiveExecutions[1].ThrowCode != "" || step.reconcileActivityThrows() {
					t.Fatalf("noninterrupting escalation repeatedly triggered: %+v", request.ActiveExecutions)
				}
			}
		})
	}
}

func TestCoverageDeclaredServiceFailureDoesNotRetryPastContract(t *testing.T) {
	for _, phase := range []string{"declared fail target", "declared terminal", "exhausted incident"} {
		t.Run(phase, func(t *testing.T) {
			block := BlockSpec{ID: "work", Title: "Charge", Kind: BlockKindService, Topic: "charge", Retry: &workflow.RetryPolicy{MaxAttempts: 2, Backoff: "1m"}}
			step, request, events := transitionCoverageStep(WorkflowDefinition{})
			request.ActiveExecutions[0].Attempts = 2
			failure := "network down"
			if phase != "exhausted incident" {
				block.Errors = []workflow.CubeErrorSpec{{Name: "Declined"}}
				failure = "Declined"
			}
			if phase == "declared fail target" {
				block.FailTarget = "manual"
			}
			step.routeServiceFailure(0, request.ActiveExecutions[0], block, fmt.Errorf("%s", failure))
			if len(*step.jobWrites) != 0 {
				t.Fatal("declared/exhausted failure staged another retry")
			}
			switch phase {
			case "declared fail target":
				if request.ActiveExecutions[0].BlockID != "manual" || !hasEvent(*events, workflow.EventTypeServiceTopicFailed) {
					t.Fatalf("declared failure did not take on_fail: %+v", request)
				}
			case "declared terminal":
				if request.Status != RequestStatusFailed || !hasEvent(*events, workflow.EventTypeRequestFailed) {
					t.Fatalf("declared failure without route did not fail: %+v", request)
				}
			case "exhausted incident":
				if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Blocks["work"].LastError != failure {
					t.Fatalf("exhausted retry lost error: %+v", request)
				}
			}
		})
	}
}

func TestCoverageRaceRejectsInvalidCasesAndLegacyCaseUsesParentGroup(t *testing.T) {
	for _, phase := range []string{"single case", "invalid duration", "missing target", "legacy parent group"} {
		t.Run(phase, func(t *testing.T) {
			block := BlockSpec{ID: "work", Kind: BlockKindRace, Outgoing: []FlowEdgeSpec{{ID: "message", To: "one", WaitTopic: "approve"}, {ID: "timeout", To: "two", Duration: "1h"}}}
			step, request, _ := transitionCoverageStep(WorkflowDefinition{})
			switch phase {
			case "single case":
				block.Outgoing = block.Outgoing[:1]
			case "invalid duration":
				block.Outgoing[1].Duration = "invalid"
			case "missing target", "legacy parent group":
				request.ActiveExecutions[0].Status = ExecutionStatusWaiting
				request.ActiveExecutions[0].ParentExecutionID = "group"
				if phase == "legacy parent group" {
					request.ActiveExecutions[0].RaceTarget = "one"
				}
				request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "sibling", BlockID: "work", RaceGroupID: "group", Status: ExecutionStatusWaiting})
			}
			step.handleRaceBlock(0, request.ActiveExecutions[0], block)
			if phase == "legacy parent group" {
				if request.ActiveExecutions[0].BlockID != "one" || request.ActiveExecutions[1].Status != ExecutionStatusCancelled {
					t.Fatalf("legacy timer race left sibling live: %+v", request)
				}
			} else if request.Status != RequestStatusIncidentRestartable || request.Incident == nil {
				t.Fatalf("invalid race did not become incident: %+v", request)
			}
		})
	}
}

func TestCoverageRequestEndStatusesCancelSiblingTokens(t *testing.T) {
	for _, tt := range []struct {
		end    string
		status RequestStatus
	}{{"failure", RequestStatusFailed}, {"cancel", RequestStatusCancelled}, {"ok", RequestStatusCompleted}} {
		t.Run(tt.end, func(t *testing.T) {
			step, request, events := transitionCoverageStep(WorkflowDefinition{})
			request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "sibling", BlockID: "review", Status: ExecutionStatusWaiting})
			step.handleEndBlock(0, request.ActiveExecutions[0], BlockSpec{ID: "work", Kind: BlockKindEnd, EndStatus: tt.end})
			if request.Status != tt.status || request.ActiveExecutions[1].Status != ExecutionStatusCancelled || !hasEvent(*events, workflow.EventTypeExecutionCancelledByFinish) {
				t.Fatalf("terminal route leaked sibling or wrong status: %+v", request)
			}
		})
	}
}

func TestCoverageHandlerMappingFailureNeverPublishesPartialResults(t *testing.T) {
	for _, phase := range []string{"missing input execution", "missing output execution", "reserved output", "scalar output path", "invalid expression", "invalid mapping path", "subprocess missing input", "subprocess missing output"} {
		t.Run(phase, func(t *testing.T) {
			_, request, _ := transitionCoverageStep(WorkflowDefinition{})
			request.Context["scalar"] = "unchanged"
			request.ActiveExecutions[0].ActivityVariables = map[string]any{"mapped": true}
			var err error
			switch phase {
			case "missing input execution":
				err = applyHandlerInputs(request, "missing", nil)
			case "missing output execution":
				err = applyHandlerOutputs(request, "missing", nil, nil)
			case "reserved output":
				err = applyHandlerOutputs(request, "token", nil, map[string]any{"__runtime": true})
			case "scalar output path":
				err = applyHandlerOutputs(request, "token", nil, map[string]any{"scalar.child": true})
			case "invalid expression":
				err = applyHandlerOutputs(request, "token", []orqgraph.Mapping{{Name: "result", Expression: "${missing}"}}, nil)
			case "invalid mapping path":
				err = applyHandlerOutputs(request, "token", []orqgraph.Mapping{{Name: "scalar.child", Value: true}}, nil)
			case "subprocess missing input":
				err = applySubprocessInputMappings(request, "missing", nil)
			case "subprocess missing output":
				err = applySubprocessOutputMappings(request, "missing", nil)
			}
			if err == nil {
				t.Fatal("invalid mapping/target accepted")
			}
			if request.Context["scalar"] != "unchanged" || request.Context["result"] != nil || request.ActiveExecutions[0].ActivityVariables["mapped"] != true {
				t.Fatalf("failed output mapping published partial context: %+v", request)
			}
		})
	}
}

func TestCoverageServiceResultFailuresStayAtTheirExecution(t *testing.T) {
	for _, phase := range []string{"input expression", "output expression", "reserved output", "scalar output", "BPMN unknown code", "BPMN empty error", "DSL scalar mutation", "DSL reserved mutation"} {
		t.Run(phase, func(t *testing.T) {
			block := BlockSpec{ID: "work", Kind: BlockKindService, Topic: "charge", Outgoing: []FlowEdgeSpec{edge("work", "done")}}
			definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{block, {ID: "done", Kind: BlockKindEnd, EndStatus: "token"}}}
			step, request, _ := transitionCoverageStep(definition)
			request.Context["scalar"] = "original"
			base := newBenchmarkRepo(t, benchmarkDefinition())
			step.service = NewService(base)
			step.ctx = context.Background()
			job := ServiceCallResult{IdempotencyKey: serviceCallID(request.RequestID, "token", "work", 0), Status: ServiceCallStatusCompleted, Response: map[string]any{}}
			switch phase {
			case "input expression":
				block.InputMappings = []orqgraph.Mapping{{Name: "input", Expression: "${missing}"}}
			case "output expression":
				block.OutputMappings = []orqgraph.Mapping{{Name: "output", Expression: "${missing}"}}
			case "reserved output":
				job.Response = map[string]any{"_reserved": true}
			case "scalar output":
				job.Response = map[string]any{"scalar.child": true}
			case "BPMN unknown code":
				job.Status = ServiceCallStatusFailed
				job.ErrorCode = "UNKNOWN"
				job.Error = "business declined"
			case "BPMN empty error":
				job.Status = ServiceCallStatusFailed
				job.ErrorCode = "UNKNOWN"
			case "DSL scalar mutation":
				step.version.Definition.Semantics = ""
				job.Response = map[string]any{"scalar.child": true}
			case "DSL reserved mutation":
				step.version.Definition.Semantics = ""
				job.Response = map[string]any{"_reserved": true}
			}
			base.serviceCalls[job.IdempotencyKey] = job
			step.handleServiceBlock(0, request.ActiveExecutions[0], block)
			if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.ExecutionID != "token" || request.ActiveExecutions[0].BlockID != "work" || request.Context["scalar"] != "original" {
				t.Fatalf("invalid service output advanced or mutated request: %+v", request)
			}
			if phase == "BPMN empty error" && request.Incident.Reason != "UNKNOWN" {
				t.Fatalf("error-code fallback lost: %+v", request.Incident)
			}
		})
	}
}

func TestCoverageBPMNGatewayRoutingFailuresAndFanout(t *testing.T) {
	for _, phase := range []string{"inclusive fanout", "parallel single", "inclusive invalid", "inclusive unmatched", "exclusive unmatched", "exclusive invalid", "exclusive default", "inclusive default"} {
		t.Run(phase, func(t *testing.T) {
			block := BlockSpec{ID: "work", Kind: BlockKindInclusiveGateway, Outgoing: []FlowEdgeSpec{edge("work", "one"), edge("work", "two")}}
			step, request, _ := transitionCoverageStep(WorkflowDefinition{Semantics: "bpmn"})
			incident := false
			switch phase {
			case "parallel single":
				block.Kind = BlockKindParallelGateway
				block.Outgoing = block.Outgoing[:1]
			case "inclusive invalid", "exclusive invalid":
				block.Outgoing = []FlowEdgeSpec{{ID: "broken", To: "one", Condition: "${approved ==}"}}
				incident = true
			case "inclusive unmatched", "exclusive unmatched":
				block.Outgoing = []FlowEdgeSpec{{ID: "false", To: "one", Condition: "${approved}"}}
				incident = true
			case "exclusive default", "inclusive default":
				block.Outgoing = []FlowEdgeSpec{{ID: "default", To: "two", IsDefault: true}, {ID: "false", To: "one", Condition: "${approved}"}}
			}
			if strings.HasPrefix(phase, "exclusive") {
				block.Kind = BlockKindExclusiveGateway
				step.handleGatewayBlock(0, request.ActiveExecutions[0], block)
			} else {
				step.advanceBPMNGateway(0, request.ActiveExecutions[0], block)
			}
			if incident {
				if request.Status != RequestStatusIncidentRestartable || request.Incident == nil {
					t.Fatalf("unroutable gateway silently advanced: %+v", request)
				}
				return
			}
			live := filterActiveExecutions(request.ActiveExecutions)
			if phase == "inclusive fanout" {
				if len(live) != 2 || live[0].BlockID != "one" || live[1].BlockID != "two" {
					t.Fatalf("inclusive routing omitted unconditional branches: %+v", live)
				}
			} else {
				target := "two"
				if phase == "parallel single" {
					target = "one"
				}
				if len(live) != 1 || live[0].BlockID != target {
					t.Fatalf("gateway chose incorrect successor: %+v", live)
				}
			}
		})
	}
}

func TestCoverageSetAssignmentPathFailureBecomesIncident(t *testing.T) {
	step, request, _ := transitionCoverageStep(WorkflowDefinition{})
	request.Context["scalar"] = "original"
	step.handleSetBlock(0, request.ActiveExecutions[0], BlockSpec{ID: "work", Kind: BlockKindDefault, Set: []workflow.SetValue{{Path: "scalar.child", Value: true}}})
	if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Context["scalar"] != "original" {
		t.Fatalf("failed set altered scalar or omitted incident: %+v", request)
	}
}

func TestCoverageReceiveTimeoutDefinitionAndDeadline(t *testing.T) {
	for _, phase := range []string{"invalid duration", "valid deadline"} {
		t.Run(phase, func(t *testing.T) {
			step, request, _ := transitionCoverageStep(WorkflowDefinition{})
			block := BlockSpec{ID: "work", Kind: BlockKindReceive, Topic: "reply", Duration: "1h", Outgoing: []FlowEdgeSpec{edge("work", "done")}}
			if phase == "invalid duration" {
				block.Duration = "${missing}"
			}
			step.handleReceiveBlock(0, request.ActiveExecutions[0], block)
			if phase == "invalid duration" {
				if request.Status != RequestStatusIncidentRestartable || request.Incident == nil {
					t.Fatalf("invalid receive timeout was accepted: %+v", request)
				}
				return
			}
			execution := request.ActiveExecutions[0]
			deadline := step.now.Add(time.Hour)
			if execution.Status != ExecutionStatusWaiting || execution.WaitingTopic != "reply" || execution.WakeUpAt == nil || !execution.WakeUpAt.Equal(deadline) {
				t.Fatalf("receive timeout deadline not persisted: %+v", request)
			}
			if isDueWaitingExecution(execution, block, deadline.Add(-time.Nanosecond)) || !isDueWaitingExecution(execution, block, deadline) {
				t.Fatal("receive timeout violated inclusive deadline")
			}
			step.now = deadline
			step.handleReceiveBlock(0, execution, block)
			if request.ActiveExecutions[0].BlockID != "done" || request.Blocks["work"].WaitingTopic != "" || request.Blocks["work"].WakeUpAt != nil {
				t.Fatalf("timed-out receive retained wait state: %+v", request)
			}
		})
	}
}

func TestCoverageEmptyParallelFanoutIsAnIncident(t *testing.T) {
	step, request, _ := transitionCoverageStep(WorkflowDefinition{})
	step.handleParallelGatewayBlock(0, request.ActiveExecutions[0], BlockSpec{ID: "work", Kind: BlockKindFork})
	if request.Status != RequestStatusIncidentRestartable || request.Incident == nil || request.Incident.BlockID != "work" {
		t.Fatalf("empty fork silently completed: %+v", request)
	}
}

func TestCoverageBPMNProcessTerminateCancelsOnlyLiveSiblingTokens(t *testing.T) {
	step, request, events := transitionCoverageStep(WorkflowDefinition{Semantics: "bpmn"})
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "live", BlockID: "review", Status: ExecutionStatusWaiting}, ExecutionState{ExecutionID: "completed", BlockID: "earlier", Status: ExecutionStatusCompleted})
	step.handleEndBlock(0, request.ActiveExecutions[0], BlockSpec{ID: "work", Kind: BlockKindEnd, EndStatus: "terminate"})
	if request.ActiveExecutions[0].Status != ExecutionStatusCompleted || request.ActiveExecutions[1].Status != ExecutionStatusCancelled || request.ActiveExecutions[2].Status != ExecutionStatusCompleted || !hasEvent(*events, workflow.EventTypeStepCompleted) {
		t.Fatalf("process terminate corrupted prior token history: %+v", request.ActiveExecutions)
	}
}

func TestCoverageConcurrentAttachmentsUseStableBoundarySelection(t *testing.T) {
	scope := workflow.ScopeSpec{ID: "scope", ActivityID: "work", Interrupts: []workflow.ScopeInterruptSpec{{ID: "condition", Condition: "${approved}", Target: "handler"}}}
	step, request, _ := transitionCoverageStep(WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "work", Kind: BlockKindService}}, Scopes: []workflow.ScopeSpec{scope}})
	request.Context["approved"] = true
	request.ActiveExecutions = []ExecutionState{{ExecutionID: "z-token", BlockID: "work", Status: ExecutionStatusWaiting}, {ExecutionID: "a-token", BlockID: "work", Status: ExecutionStatusWaiting}}
	if !step.reconcileActivityScope(scope) {
		t.Fatal("matching condition did not interrupt an instance")
	}
	if request.ActiveExecutions[0].Status != ExecutionStatusWaiting || request.ActiveExecutions[1].Status != ExecutionStatusCancelled || request.ActiveExecutions[len(request.ActiveExecutions)-1].BlockID != "handler" {
		t.Fatalf("attachment ordering changed selected instance: %+v", request.ActiveExecutions)
	}
}

func TestCoverageJoinOptionalArrivalsNeverReplaceRequiredArrivals(t *testing.T) {
	block := BlockSpec{ID: "work", Kind: BlockKindJoin, JoinArrivals: []workflow.JoinArrivalSpec{{ID: "required-one"}, {ID: "required-two"}, {ID: "optional", Optional: true}}, Outgoing: []FlowEdgeSpec{edge("work", "done")}}
	step, request, _ := transitionCoverageStep(WorkflowDefinition{})
	request.ActiveExecutions[0].ParentExecutionID = "group"
	request.ActiveExecutions[0].ArrivalID = "optional"
	step.handleJoinBlock(0, request.ActiveExecutions[0], block)
	if request.ActiveExecutions[0].Status != ExecutionStatusWaiting {
		t.Fatalf("optional arrival satisfied required join: %+v", request.ActiveExecutions)
	}
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "one", BlockID: "work", ParentExecutionID: "group", ArrivalID: "required-one", Status: ExecutionStatusActive})
	step.handleJoinBlock(1, request.ActiveExecutions[1], block)
	if request.ActiveExecutions[1].BlockID != "work" || request.ActiveExecutions[1].Status != ExecutionStatusWaiting {
		t.Fatalf("join completed before all required arrivals: %+v", request.ActiveExecutions)
	}
	request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "two", BlockID: "work", ParentExecutionID: "group", ArrivalID: "required-two", Status: ExecutionStatusActive})
	step.handleJoinBlock(2, request.ActiveExecutions[2], block)
	if request.ActiveExecutions[2].BlockID != "done" || request.ActiveExecutions[0].Status != ExecutionStatusCompleted || request.ActiveExecutions[1].Status != ExecutionStatusCompleted {
		t.Fatalf("complete join left arrivals live: %+v", request.ActiveExecutions)
	}
}

func TestCoverageNestedJoinCompletesOnlyMatchingScopeArrivals(t *testing.T) {
	block := BlockSpec{ID: "work", Kind: BlockKindJoin, JoinMode: "all", JoinArrivals: []workflow.JoinArrivalSpec{{ID: "one"}, {ID: "two"}}, Outgoing: []FlowEdgeSpec{edge("work", "done")}}
	step, request, _ := transitionCoverageStep(WorkflowDefinition{})
	request.ActiveExecutions = []ExecutionState{{ExecutionID: "first", BlockID: "work", ParentExecutionID: "group", ScopeExecutionID: "scope-a", ArrivalID: "one", Status: ExecutionStatusActive}, {ExecutionID: "second", BlockID: "work", ParentExecutionID: "group", ScopeExecutionID: "scope-a", ArrivalID: "two", Status: ExecutionStatusActive}, {ExecutionID: "other", BlockID: "work", ParentExecutionID: "group", ScopeExecutionID: "scope-b", ArrivalID: "one", Status: ExecutionStatusWaiting}}
	step.handleJoinBlock(0, request.ActiveExecutions[0], block)
	step.handleJoinBlock(1, request.ActiveExecutions[1], block)
	if request.ActiveExecutions[0].Status != ExecutionStatusCompleted || request.ActiveExecutions[1].BlockID != "done" || request.ActiveExecutions[2].Status != ExecutionStatusWaiting {
		t.Fatalf("join did not consume exact scoped arrivals: %+v", request.ActiveExecutions)
	}
}

func TestCoverageBPMNInclusiveJoinWaitsForReachableTokensAndDrainsItsScope(t *testing.T) {
	join := BlockSpec{ID: "work", Kind: BlockKindInclusiveGateway}
	definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "left", Kind: BlockKindDefault, Outgoing: []FlowEdgeSpec{{ID: "from-left", To: "work"}}}, {ID: "right", Kind: BlockKindDefault, Outgoing: []FlowEdgeSpec{{ID: "from-right", To: "work"}}}, join}}
	step, request, _ := transitionCoverageStep(definition)
	request.ActiveExecutions = []ExecutionState{{ExecutionID: "first", BlockID: "work", ScopeExecutionID: "scope-a", ArrivalID: "from-left", Status: ExecutionStatusWaiting}, {ExecutionID: "second", BlockID: "work", ScopeExecutionID: "scope-a", ArrivalID: "from-right", Status: ExecutionStatusWaiting}, {ExecutionID: "pending", BlockID: "left", ScopeExecutionID: "scope-a", Status: ExecutionStatusActive}, {ExecutionID: "other-join", BlockID: "work", ScopeExecutionID: "scope-b", Status: ExecutionStatusWaiting}, {ExecutionID: "other-pending", BlockID: "right", ScopeExecutionID: "scope-b", Status: ExecutionStatusActive}, {ExecutionID: "unknown", BlockID: "missing", Status: ExecutionStatusWaiting}}
	step.setJoinArrivals("work", "scope-a", map[string]bool{"from-left": true, "from-right": true})
	if step.reconcileBPMNJoins() {
		t.Fatal("inclusive join released while an upstream live token can still arrive")
	}
	request.ActiveExecutions[2].Status = ExecutionStatusCompleted
	if !step.reconcileBPMNJoins() {
		t.Fatal("join with no reachable live upstream token stayed blocked")
	}
	if request.ActiveExecutions[0].Status != ExecutionStatusCompleted || request.ActiveExecutions[1].Status != ExecutionStatusCompleted || request.ActiveExecutions[3].Status != ExecutionStatusWaiting || request.ActiveExecutions[4].Status != ExecutionStatusActive || len(step.joinArrivals("work", "scope-a")) != 0 {
		t.Fatalf("inclusive join drained wrong scope or retained arrivals: %+v", request)
	}
}

func TestCoverageBPMNParallelJoinTracksFallbackArrivalsAndInclusiveWaitMode(t *testing.T) {
	for _, inclusive := range []bool{false, true} {
		t.Run(map[bool]string{false: "parallel", true: "inclusive"}[inclusive], func(t *testing.T) {
			join := BlockSpec{ID: "work", Kind: BlockKindParallelGateway, Outgoing: []FlowEdgeSpec{edge("work", "done")}}
			definition := WorkflowDefinition{Semantics: "bpmn", Blocks: []BlockSpec{{ID: "left", Outgoing: []FlowEdgeSpec{{ID: "work", To: "work"}}}, {ID: "right", Outgoing: []FlowEdgeSpec{{ID: "second", To: "work"}}}, join}}
			step, request, _ := transitionCoverageStep(definition)
			if !step.handleBPMNGatewayJoin(0, request.ActiveExecutions[0], join, inclusive) || request.ActiveExecutions[0].Status != ExecutionStatusWaiting || !step.joinArrivals("work", "root")["work"] {
				t.Fatalf("fallback arrival did not persist waiting join: %+v", request)
			}
			if inclusive {
				return
			}
			request.ActiveExecutions = append(request.ActiveExecutions, ExecutionState{ExecutionID: "other", BlockID: "work", ArrivalID: "second", Status: ExecutionStatusActive})
			if !step.handleBPMNGatewayJoin(1, request.ActiveExecutions[1], join, false) || request.ActiveExecutions[1].BlockID != "done" || request.ActiveExecutions[0].Status != ExecutionStatusCompleted {
				t.Fatalf("completed parallel join did not consume both arrivals: %+v", request)
			}
		})
	}
}

func TestCoverageJoinAnyAndQuorumRequirements(t *testing.T) {
	step, _, _ := transitionCoverageStep(WorkflowDefinition{})
	block := BlockSpec{JoinArrivals: []workflow.JoinArrivalSpec{{ID: "required"}, {ID: "optional", Optional: true}}}
	block.JoinMode = "any"
	if step.joinReady(block, map[string]bool{}) || !step.joinReady(block, map[string]bool{"optional": true}) {
		t.Fatal("any join did not require exactly an arrived declared branch")
	}
	block.JoinMode = "quorum"
	block.JoinQuorum = 2
	if step.joinReady(block, map[string]bool{"required": true}) || !step.joinReady(block, map[string]bool{"required": true, "optional": true}) {
		t.Fatal("quorum join ignored configured count")
	}
}

func TestCoverageGatewayReachabilityHandlesCyclesWithoutHanging(t *testing.T) {
	step, _, _ := transitionCoverageStep(WorkflowDefinition{Blocks: []BlockSpec{{ID: "a", Outgoing: []FlowEdgeSpec{edge("a", "b")}}, {ID: "b", Outgoing: []FlowEdgeSpec{edge("b", "a")}}}})
	if step.canReach("a", "missing") || !step.canReach("a", "b") {
		t.Fatal("cycle reachability returned impossible route")
	}
}
