package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/httpapi"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqbpmn"
	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

// These are differential tests against an independently running Camunda 7
// engine. Both engines consume the same source and external inputs. They compare
// externally observable quiescent markings, not internal transaction counts.
// Use a dedicated Camunda instance with automatic job execution disabled.
func TestCamundaReferenceQuiescentTraces(t *testing.T) {
	base := strings.TrimSuffix(os.Getenv("ORQFLOW_CAMUNDA_URL"), "/")
	if base == "" {
		t.Skip("ORQFLOW_CAMUNDA_URL is not set")
	}
	for _, name := range []string{"process_a", "process_b"} {
		for seed := 0; seed < 32; seed++ {
			t.Run(fmt.Sprintf("%s/scenario_%d", name, seed), func(t *testing.T) {
				source, err := os.ReadFile(filepath.Join(testProjectRoot(t), "examples", "bpmn", name+".bpmn"))
				if err != nil {
					t.Fatal(err)
				}
				result, err := orqbpmn.Import(source)
				if err != nil {
					t.Fatal(err)
				}
				rt, _, _ := newPostgresRuntime(t)
				now := time.Now().UTC()
				rt.Service = appruntime.NewServiceWithClock(rt.Store, func() time.Time { return now })
				rt.Service.ConfigureWorker("differential", 100, 1, 30*time.Second)
				rt.HTTPServer.Handler = httpapi.New(rt.Service, httpapi.Options{})
				deployment := deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: name + ".bpmn", Content: string(source)})
				camundaDeploy(t, base, name, source)
				variables := referenceVariables(string(source), seed)
				request := createTestRequest(t, rt, deployment.Snapshot.Definition.Name, variables)
				instance := camundaJSON[struct {
					ID string `json:"id"`
				}](t, base, "POST", "/process-definition/key/"+result.Definition.Name+"/start", map[string]any{"variables": camundaVariables(variables)})
				runDifferentialTrace(t, base, instance.ID, rt, request.RequestID, result.Definition, variables, &now)
			})
		}
	}
}

type camundaExternal struct {
	ID           string `json:"id"`
	ActivityID   string `json:"activityId"`
	ExecutionID  string `json:"executionId"`
	DefinitionID string `json:"processDefinitionId"`
	TopicName    string `json:"topicName"`
}
type camundaExecution struct {
	ID         string
	ActivityID string
}
type camundaActivity struct {
	ActivityID   string            `json:"activityId"`
	ExecutionIDs []string          `json:"executionIds"`
	Children     []camundaActivity `json:"childActivityInstances"`
}

func camundaWaitingExecutions(t *testing.T, base, instanceID string) []camundaExecution {
	t.Helper()
	instances := camundaJSON[[]map[string]any](t, base, "GET", "/process-instance?processInstanceIds="+instanceID, nil)
	if len(instances) == 0 {
		return nil
	}
	tree := camundaJSON[camundaActivity](t, base, "GET", "/process-instance/"+instanceID+"/activity-instances", nil)
	var result []camundaExecution
	var visit func(camundaActivity)
	visit = func(a camundaActivity) {
		for _, id := range a.ExecutionIDs {
			result = append(result, camundaExecution{ID: id, ActivityID: a.ActivityID})
		}
		for _, child := range a.Children {
			visit(child)
		}
	}
	visit(tree)
	return result
}

type camundaJob struct {
	ID               string  `json:"id"`
	DefinitionID     string  `json:"jobDefinitionId"`
	DueDate          *string `json:"dueDate"`
	Retries          int     `json:"retries"`
	ExceptionMessage string  `json:"exceptionMessage"`
}

func runDifferentialTrace(t *testing.T, base, instanceID string, rt *Runtime, requestID string, definition orqgraph.WorkflowDefinition, variables map[string]any, now *time.Time) {
	t.Helper()
	blocks := definition.BlockMap()
	visited := map[string]int{}
	for step := 0; step < 150; step++ {
		drainCamunda(t, base, instanceID)
		for pass := 0; pass < 500; pass++ {
			if advanceEngine(t, rt) == 0 {
				break
			}
			if pass == 499 {
				t.Fatal("OrqFlow did not reach a quiescent marking")
			}
		}
		request := getTestRequest(t, rt, requestID)
		if request.Incident != nil {
			t.Fatalf("OrqFlow incident at %s: %s", request.Incident.BlockID, request.Incident.Reason)
		}
		external := camundaJSON[[]camundaExternal](t, base, "GET", "/external-task?processInstanceId="+instanceID, nil)
		executions := camundaWaitingExecutions(t, base, instanceID)
		left, right := []string{}, []string{}
		for _, job := range external {
			left = append(left, "service:"+job.ActivityID)
		}
		for _, execution := range executions {
			if blocks[execution.ActivityID].Kind == orqgraph.BlockKindReceive {
				left = append(left, "receive:"+execution.ActivityID)
			}
			if blocks[execution.ActivityID].ThrowKind == "conditionCatch" {
				left = append(left, "condition:"+execution.ActivityID)
			}
		}
		for _, execution := range request.ActiveExecutions {
			if execution.ScopeInterruptID != "" || execution.Status != workflow.ExecutionStatusWaiting {
				continue
			}
			kind := blocks[execution.BlockID].Kind
			if kind == orqgraph.BlockKindService || kind == orqgraph.BlockKindReceive {
				right = append(right, string(kind)+":"+execution.BlockID)
			}
			if blocks[execution.BlockID].ThrowKind == "conditionCatch" {
				right = append(right, "condition:"+execution.BlockID)
			}
		}
		timers := camundaTimerJobs(t, base, instanceID)
		for _, timer := range timers {
			left = append(left, "timer:"+timer.ActivityID)
		}
		for _, execution := range request.ActiveExecutions {
			if execution.Status == workflow.ExecutionStatusWaiting && execution.WakeUpAt != nil {
				id := execution.BlockID
				if execution.ScopeInterruptID != "" {
					id = execution.ScopeInterruptID
				}
				right = append(right, "timer:"+id)
			}
		}
		sort.Strings(left)
		sort.Strings(right)
		if !slices.Equal(left, right) {
			t.Fatalf("marking mismatch at step %d after %v\nCamunda=%v\nOrqFlow=%v", step, visited, left, right)
		}
		if len(left) == 0 {
			instances := camundaJSON[[]map[string]any](t, base, "GET", "/process-instance?processInstanceIds="+instanceID, nil)
			if len(instances) == 0 && request.Status != workflow.RequestStatusCompleted {
				t.Fatalf("Camunda completed; OrqFlow status=%s executions=%+v", request.Status, request.ActiveExecutions)
			}
			if len(instances) > 0 && request.Status == workflow.RequestStatusCompleted {
				t.Fatal("OrqFlow completed while Camunda remains active")
			}
			t.Logf("matched %d interactions across %d activities; completed=%t", step, len(visited), len(instances) == 0)
			return
		}
		chosen := left[0]
		// Complete external work before advancing logical timer time. This also
		// exercises timer cancellation when the attached activity completes.
		for _, candidate := range left {
			if strings.HasPrefix(candidate, "service:") || strings.HasPrefix(candidate, "receive:") {
				chosen = candidate
				break
			}
		}
		kind, id, _ := strings.Cut(chosen, ":")
		visited[id]++
		if visited[id] > 3 {
			t.Logf("matched loop prefix after %d interactions; repeated activity=%s", step, id)
			return
		}
		if kind == "timer" {
			var earliest *time.Time
			for _, execution := range request.ActiveExecutions {
				if execution.Status == workflow.ExecutionStatusWaiting && execution.WakeUpAt != nil && (earliest == nil || execution.WakeUpAt.Before(*earliest)) {
					earliest = execution.WakeUpAt
				}
			}
			if earliest == nil {
				t.Fatal("no OrqFlow timer deadline")
			}
			dueIDs := map[string]bool{}
			for _, execution := range request.ActiveExecutions {
				if execution.Status == workflow.ExecutionStatusWaiting && execution.WakeUpAt != nil && !execution.WakeUpAt.After(*earliest) {
					id := execution.BlockID
					if execution.ScopeInterruptID != "" {
						id = execution.ScopeInterruptID
					}
					dueIDs[id] = true
				}
			}
			for _, timer := range timers {
				if !dueIDs[timer.ActivityID] {
					continue
				}
				live := camundaTimerJobs(t, base, instanceID)
				for _, job := range live {
					if job.ID == timer.ID {
						camundaJSON[map[string]any](t, base, "POST", "/job/"+job.ID+"/execute", nil)
						break
					}
				}
			}
			*now = earliest.Add(time.Millisecond)
		} else if kind == "condition" {
			// An unchanged false condition is a stable, externally observable
			// wait. Independent tests exercise false-to-true variable updates.
			t.Logf("matched stable conditional wait after %d interactions at %s", step, id)
			return
		} else if kind == "service" {
			var selected camundaExternal
			for _, job := range external {
				if job.ActivityID == id {
					selected = job
					break
				}
			}
			locked := camundaJSON[[]struct {
				camundaExternal
				Variables map[string]struct {
					Value any `json:"value"`
				} `json:"variables"`
			}](t, base, "POST", "/external-task/fetchAndLock", map[string]any{"workerId": "orqflow-differential", "maxTasks": 100, "topics": []map[string]any{{"topicName": selected.TopicName, "lockDuration": 60000, "processDefinitionId": selected.DefinitionID}}})
			var camundaInput map[string]struct {
				Value any `json:"value"`
			}
			for _, task := range locked {
				if task.ID == selected.ID {
					camundaInput = task.Variables
				} else {
					camundaJSON[map[string]any](t, base, "POST", "/external-task/"+task.ID+"/unlock", nil)
				}
			}
			if camundaInput == nil {
				t.Fatalf("selected Camunda task %s could not be fetched", selected.ID)
			}
			jobs := activateTestJobs(t, rt, []string{selected.TopicName}, 100)
			var job workflow.ServiceCallResult
			for _, candidate := range jobs {
				if candidate.BlockID == id {
					job = candidate
					break
				}
			}
			if job.IdempotencyKey == "" {
				t.Fatalf("no claimable OrqFlow job for %s", id)
			}

			assertCamundaVariables(t, camundaInput, job.Input, "service input at "+id)

			for _, other := range jobs {
				if other.IdempotencyKey != job.IdempotencyKey {
					if _, err := rt.Service.ReleaseJob(context.Background(), other.IdempotencyKey, workflow.LeaseJobInput{LeaseToken: other.LeaseToken}); err != nil {
						t.Fatal(err)
					}
				}
			}
			camundaJSON[map[string]any](t, base, "POST", "/external-task/"+selected.ID+"/complete", map[string]any{"workerId": "orqflow-differential", "variables": camundaVariables(variables)})
			completeTestJobExpectOK(t, rt, job, variables)
		} else {
			var sourceID string
			for _, execution := range executions {
				if execution.ActivityID == id {
					sourceID = execution.ID
					break
				}
			}
			camundaJSON[map[string]any](t, base, "POST", "/execution/"+sourceID+"/signal", map[string]any{"variables": camundaVariables(variables)})
			var targetID string
			for _, execution := range request.ActiveExecutions {
				if execution.BlockID == id {
					targetID = execution.ExecutionID
					break
				}
			}
			if _, err := rt.Service.HandleReceive(context.Background(), requestID, targetID, blocks[id].Topic, variables, "differential"); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Fatal("differential scenario exceeded interaction budget")
}

func drainCamunda(t *testing.T, base, instanceID string) {
	t.Helper()
	for step := 0; step < 500; step++ {
		jobs := camundaJSON[[]camundaJob](t, base, "GET", "/job?processInstanceId="+instanceID, nil)
		progress := false
		for _, job := range jobs {
			if job.ExceptionMessage != "" {
				t.Fatalf("Camunda job failed: %s", job.ExceptionMessage)
			}
			definition := camundaJSON[struct {
				Type string `json:"jobType"`
			}](t, base, "GET", "/job-definition/"+job.DefinitionID, nil)
			if strings.Contains(strings.ToLower(definition.Type), "timer") {
				continue
			}
			camundaJSON[map[string]any](t, base, "POST", "/job/"+job.ID+"/execute", nil)
			progress = true
			break
		}
		if !progress {
			return
		}
	}
	t.Fatal("Camunda did not reach a quiescent marking")
}

type camundaTimer struct{ ID, ActivityID string }

func camundaTimerJobs(t *testing.T, base, instanceID string) []camundaTimer {
	t.Helper()
	jobs := camundaJSON[[]camundaJob](t, base, "GET", "/job?processInstanceId="+instanceID, nil)
	var result []camundaTimer
	for _, job := range jobs {
		definition := camundaJSON[struct {
			ActivityID string `json:"activityId"`
			Type       string `json:"jobType"`
		}](t, base, "GET", "/job-definition/"+job.DefinitionID, nil)
		if strings.Contains(strings.ToLower(definition.Type), "timer") {
			result = append(result, camundaTimer{job.ID, definition.ActivityID})
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ActivityID < result[j].ActivityID })
	return result
}

func camundaVariables(values map[string]any) map[string]any {
	result := map[string]any{}
	for name, value := range values {
		result[name] = map[string]any{"value": value}
	}
	return result
}

var (
	referenceComparison = regexp.MustCompile(`\b([A-Za-z_][A-Za-z_0-9]*)\s*(?:==|!=)\s*('([^']*)'|true|false)`)
	referenceDuration   = regexp.MustCompile(`<bpmn:timeDuration[^>]*>\$\{([A-Za-z_][A-Za-z_0-9]*)\}</bpmn:timeDuration>`)
)

func referenceVariables(source string, seed int) map[string]any {
	return referenceVariablesDomain(source, seed, true)
}

func referenceVariablesDomain(source string, seed int, declaredOnly bool) map[string]any {
	domains := map[string][]any{}
	for _, match := range referenceComparison.FindAllStringSubmatch(source, -1) {
		name := match[1]
		if len(domains[name]) == 0 {
			domains[name] = []any{false, true}
		}
		if match[2] != "true" && match[2] != "false" {
			if _, ok := domains[name][0].(bool); ok {
				domains[name] = []any{"__other__"}
			}
			domains[name] = append(domains[name], match[3])
		}
	}
	names := make([]string, 0, len(domains))
	for name := range domains {
		names = append(names, name)
	}
	sort.Strings(names)
	values := map[string]any{}
	random := rand.New(rand.NewSource(int64(seed)))
	for _, name := range names {
		domain := domains[name]
		index := seed % len(domain)
		if seed > 2 {
			index = random.Intn(len(domain))
			// Later profiles stay inside the declared string domain. A made-up
			// value can legitimately leave an exclusive split without a route.
			if _, isString := domain[0].(string); declaredOnly && isString && len(domain) > 1 {
				index = 1 + random.Intn(len(domain)-1)
			}
		}
		values[name] = domain[index]
	}
	for _, match := range referenceDuration.FindAllStringSubmatch(source, -1) {
		values[match[1]] = "PT1H"
	}
	return values
}

func camundaDeploy(t *testing.T, base, name string, source []byte) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("data", name+".bpmn")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(source); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("deployment-name", "orqflow-differential"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), "POST", base+"/deployment/create", &body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 {
		t.Fatalf("Camunda deployment: %s", raw)
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		camundaJSON[map[string]any](t, base, "DELETE", "/deployment/"+url.PathEscape(result.ID)+"?cascade=true", nil)
	})
}

func camundaJSON[T any](t *testing.T, base, method, path string, body any) T {
	t.Helper()
	var result T
	var data bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&data).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, base+path, &data)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		t.Fatalf("Camunda %s %s: %d %s", method, path, response.StatusCode, raw)
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
	}
	return result
}

func TestCamundaConditionalCatchReevaluatesVariables(t *testing.T) {
	base := strings.TrimSuffix(os.Getenv("ORQFLOW_CAMUNDA_URL"), "/")
	if base == "" {
		t.Skip("ORQFLOW_CAMUNDA_URL is not set")
	}
	for _, initial := range []bool{false, true} {
		t.Run(fmt.Sprint(initial), func(t *testing.T) {
			source := []byte(`<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:c="http://camunda.org/schema/1.0/bpmn" targetNamespace="urn:orqflow:reference"><process id="ConditionalReference" isExecutable="true"><startEvent id="start"/><intermediateCatchEvent id="wait"><conditionalEventDefinition><condition>${ready == true}</condition></conditionalEventDefinition></intermediateCatchEvent><serviceTask id="work" c:type="external" c:topic="conditional.work"/><endEvent id="end"/><sequenceFlow id="a" sourceRef="start" targetRef="wait"/><sequenceFlow id="b" sourceRef="wait" targetRef="work"/><sequenceFlow id="c" sourceRef="work" targetRef="end"/></process></definitions>`)
			result, err := orqbpmn.Import(source)
			if err != nil {
				t.Fatal(err)
			}
			rt, _, _ := newPostgresRuntime(t)
			deployment := deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "conditional.bpmn", Content: string(source)})
			camundaDeploy(t, base, "conditional", source)
			variables := map[string]any{"ready": initial}
			request := createTestRequest(t, rt, deployment.Snapshot.Definition.Name, variables)
			instance := camundaJSON[struct {
				ID string `json:"id"`
			}](t, base, "POST", "/process-definition/key/ConditionalReference/start", map[string]any{"variables": camundaVariables(variables)})
			for advanceEngine(t, rt) > 0 {
			}
			if !initial {
				current := getTestRequest(t, rt, request.RequestID)
				if current.Incident != nil {
					t.Fatalf("conditional catch raised an incident: %+v", current.Incident)
				}
				waiting := false
				for _, execution := range current.ActiveExecutions {
					if execution.BlockID == "wait" && execution.Status == workflow.ExecutionStatusWaiting && execution.WakeUpAt == nil {
						waiting = true
					}
				}
				if !waiting {
					t.Fatalf("missing durable conditional wait: %+v", current.ActiveExecutions)
				}
				executions := camundaWaitingExecutions(t, base, instance.ID)
				found := false
				for _, execution := range executions {
					if execution.ActivityID == "wait" {
						found = true
					}
				}
				if !found {
					t.Fatalf("Camunda not waiting on condition: %+v", executions)
				}
				variables["ready"] = true
				camundaJSON[map[string]any](t, base, "POST", "/process-instance/"+instance.ID+"/variables", map[string]any{"modifications": camundaVariables(variables)})
				if _, err := rt.Service.UpdateVariables(context.Background(), request.RequestID, workflow.UpdateVariablesInput{ExpectedRevision: current.Revision, Set: variables}, "differential"); err != nil {
					t.Fatal(err)
				}
			}
			now := time.Now().UTC()
			runDifferentialTrace(t, base, instance.ID, rt, request.RequestID, result.Definition, variables, &now)
			if final := getTestRequest(t, rt, request.RequestID); final.Status != workflow.RequestStatusCompleted {
				t.Fatalf("conditional reference did not finish: %s", final.Status)
			}
		})
	}
}

func TestCamundaParallelJoinLoopReentry(t *testing.T) {
	base := strings.TrimSuffix(os.Getenv("ORQFLOW_CAMUNDA_URL"), "/")
	if base == "" {
		t.Skip("ORQFLOW_CAMUNDA_URL is not set")
	}
	source, err := os.ReadFile(filepath.Join(testProjectRoot(t), "examples", "bpmn", "process_a.bpmn"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := orqbpmn.Import(source)
	if err != nil {
		t.Fatal(err)
	}
	rt, _, _ := newPostgresRuntime(t)
	now := time.Now().UTC()
	rt.Service = appruntime.NewServiceWithClock(rt.Store, func() time.Time { return now })
	rt.Service.ConfigureWorker("differential", 100, 1, 30*time.Second)
	rt.HTTPServer.Handler = httpapi.New(rt.Service, httpapi.Options{})
	deployTestSource(t, rt, workflow.DeploymentSource{Type: "local", Path: "reentry.bpmn", Content: string(source)})
	camundaDeploy(t, base, "reentry", source)
	variables := referenceVariablesDomain(string(source), 15, false)
	request := createTestRequest(t, rt, result.Definition.Name, variables)
	instance := camundaJSON[struct {
		ID string `json:"id"`
	}](t, base, "POST", "/process-definition/key/"+result.Definition.Name+"/start", map[string]any{"variables": camundaVariables(variables)})
	runDifferentialTrace(t, base, instance.ID, rt, request.RequestID, result.Definition, variables, &now)
}

func assertCamundaVariables(t *testing.T, reference map[string]struct {
	Value any `json:"value"`
}, actual map[string]any, label string,
) {
	t.Helper()
	left, right := map[string]any{}, map[string]any{}
	for name, variable := range reference {
		left[name] = variable.Value
	}
	for name, value := range actual {
		if name != "_orqflow" {
			right[name] = value
		}
	}
	a, err := json.Marshal(left)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(right)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("%s differs\nCamunda=%s\nOrqFlow=%s", label, a, b)
	}
}
