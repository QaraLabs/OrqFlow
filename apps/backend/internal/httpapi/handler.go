package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/system"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type workflowService interface {
	CreateWorkflowRequest(ctx context.Context, workflowID string, payload map[string]any, correlationID string) (workflow.Request, error)
	CreateWorkflowRequestWithBusinessKey(ctx context.Context, workflowID string, payload map[string]any, businessKey, correlationID string) (workflow.Request, error)
	ListWorkflows(ctx context.Context) ([]workflow.WorkflowSnapshot, error)
	Workflow(ctx context.Context, workflowID string) (workflow.WorkflowSnapshot, error)
	GetRequest(ctx context.Context, requestID string) (workflow.Request, error)
	ListRequests(ctx context.Context, includeCompleted bool, limit int) ([]workflow.Request, error)
	SearchRequests(ctx context.Context, input operator.SearchInput) (operator.RequestsPage, error)
	RuntimeSummary(ctx context.Context) (workflow.RuntimeSummary, error)
	ListJobs(ctx context.Context, limit int) ([]workflow.ServiceCallResult, error)
	ActivateJobs(ctx context.Context, input workflow.ActivateJobsInput) ([]workflow.ServiceCallResult, error)
	CompleteJob(ctx context.Context, jobID string, input workflow.CompleteJobInput) (workflow.ServiceCallResult, error)
	FailJob(ctx context.Context, jobID string, input workflow.FailJobInput) (workflow.ServiceCallResult, error)
	ExtendJob(ctx context.Context, jobID string, input workflow.LeaseJobInput) (workflow.ServiceCallResult, error)
	ReleaseJob(ctx context.Context, jobID string, input workflow.LeaseJobInput) (workflow.ServiceCallResult, error)
	HandleReceive(ctx context.Context, requestID, executionID, topic string, payload map[string]any, correlationID string) (workflow.Request, error)
	CorrelateMessage(ctx context.Context, requestID, businessKey, topic string, payload map[string]any, correlationID string) (workflow.Request, error)
	UpdateVariables(ctx context.Context, requestID string, input workflow.UpdateVariablesInput, correlationID string) (workflow.Request, error)
	CompleteTask(ctx context.Context, input workflow.TaskCompletionInput, correlationID string) (workflow.Request, error)
	ApplyOperatorAction(ctx context.Context, requestID string, action appruntime.OperatorAction) (workflow.Request, error)
	DeployWorkflow(ctx context.Context, input workflow.CreateDeploymentInput) (workflow.WorkflowDeployment, error)
}

type Handler struct {
	service      workflowService
	info         system.Info
	controlToken string
	deployToken  string
	workerToken  string
	webDir       string
}

type Options struct {
	ControlToken string
	DeployToken  string
	WorkerToken  string
	WebDir       string
}

func New(service workflowService, options ...Options) http.Handler {
	opts := Options{}
	if len(options) > 0 {
		opts = options[0]
	}
	h := &Handler{service: service, info: system.Current(), controlToken: opts.ControlToken, deployToken: opts.DeployToken, workerToken: opts.WorkerToken, webDir: opts.WebDir}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", h.healthz)
	mux.HandleFunc("/readyz", h.readyz)
	mux.HandleFunc("/metrics", h.metrics)
	mux.HandleFunc("/api/v1/system/info", h.systemInfo)
	mux.HandleFunc(routeWorkflows, h.workflows)
	mux.HandleFunc(routeWorkflowsByID, h.workflowByID)
	mux.HandleFunc(routeOpenAPI, h.openapi)
	mux.HandleFunc(routePublicOpenAPI, h.openapi)
	mux.HandleFunc(routeDeployments, h.deployments)
	mux.HandleFunc(routeJobsActivate, h.activateJobs)
	mux.HandleFunc(routeJobsByID, h.jobByID)
	mux.HandleFunc(routeMessages, h.correlateMessage)
	mux.HandleFunc(routeRequests, h.requests)
	mux.HandleFunc(routeRequestsByID, h.requestByID)
	mux.HandleFunc(routeTasksByID, h.taskByTopic)
	mux.HandleFunc(routePublicTasksByID, h.taskByTopic)
	mux.HandleFunc(routeOperatorRequestsSearch, h.operatorRequestsSearch)
	mux.HandleFunc(routeOperatorRequests, h.operatorRequests)
	mux.HandleFunc(routeOperatorRequestsByID, h.operatorRequestByID)
	mux.HandleFunc(routeOperatorRuntime, h.operatorRuntime)
	mux.HandleFunc(routeOperatorJobs, h.operatorJobs)
	mux.HandleFunc(routeOperatorStream, h.operatorStream)
	mux.HandleFunc("/", h.web)
	return withMetadata(h.withControlAuth(mux))
}

func (h *Handler) withControlAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.controlToken != "" && strings.HasPrefix(r.URL.Path, "/api/v1/operator/") && !authorizedBearer(r, h.controlToken) {
			writeJSON(w, http.StatusUnauthorized, APIError{Error: ErrorBody{Code: ErrorCodeUnauthorized, Message: "control token is required"}})
			return
		}
		if h.workerToken != "" && (r.URL.Path == routeJobs || strings.HasPrefix(r.URL.Path, routeJobsByID)) && !authorizedBearer(r, h.workerToken) {
			writeJSON(w, http.StatusUnauthorized, APIError{Error: ErrorBody{Code: ErrorCodeUnauthorized, Message: "worker token is required"}})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) taskByTopic(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, routeTasksByID)
	if path == r.URL.Path {
		path = strings.TrimPrefix(r.URL.Path, routePublicTasksByID)
	}
	parts := strings.Split(path, "/")
	if len(parts) != 2 || parts[1] != taskPathComplete || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	input, ok := decodeJSON[CompleteTaskInput](w, r, ErrorCodeInvalidRequest, "invalid task completion payload")
	if !ok {
		return
	}
	request, err := h.service.CompleteTask(r.Context(), workflow.TaskCompletionInput{RequestID: input.RequestID, TaskID: input.TaskID, Topic: parts[0], Output: input.Output}, correlationID(r.Context()))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, request)
}

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, healthResponse{Status: "ok"})
}

func (h *Handler) readyz(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	workflows, workflowsErr := h.service.ListWorkflows(ctx)

	storeOK := workflowsErr == nil || errors.Is(workflowsErr, workflow.ErrNoActiveWorkflow)
	activeWorkflowOK := workflowsErr == nil && len(workflows) > 0
	ready := storeOK
	status := "ready"
	if !ready {
		status = "not_ready"
	} else if !activeWorkflowOK {
		status = "awaiting_workflow"
	}

	payload := readinessResponse{
		Status:         status,
		Store:          readinessStore{OK: storeOK},
		ActiveWorkflow: readinessActiveWorkflow{OK: activeWorkflowOK},
	}
	if activeWorkflowOK {
		payload.ActiveWorkflow.CommitHash = workflows[0].CommitHash
		payload.ActiveWorkflow.ShortCommitHash = workflows[0].ShortCommitHash
	} else {
		if workflowsErr != nil {
			payload.ActiveWorkflow.Error = workflowsErr.Error()
		}
	}
	if ready {
		writeJSON(w, http.StatusOK, payload)
		return
	}
	writeJSON(w, http.StatusServiceUnavailable, payload)
}

func (h *Handler) metrics(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	_, _ = w.Write([]byte("# HELP orqflow_runtime_up backend runtime availability\n# TYPE orqflow_runtime_up gauge\norqflow_runtime_up 1\n"))
}

func (h *Handler) web(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/tasks") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if h.webDir == "" {
		writeJSON(w, http.StatusOK, map[string]any{"message": "OrqFlow API is running"})
		return
	}
	path := filepath.Join(h.webDir, filepath.Clean(r.URL.Path))
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		http.ServeFile(w, r, path)
		return
	}
	http.ServeFile(w, r, filepath.Join(h.webDir, "index.html"))
}

func (h *Handler) systemInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.info)
}

func (h *Handler) workflows(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	workflows, err := h.service.ListWorkflows(r.Context())
	if errors.Is(err, workflow.ErrNoActiveWorkflow) {
		writeJSON(w, http.StatusOK, []workflow.WorkflowSnapshot{})
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, workflows)
}

func (h *Handler) workflowByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, routeWorkflowsByID)
	parts := strings.Split(path, "/")
	if len(parts) == 1 && parts[0] != "" && r.Method == http.MethodGet {
		snapshot, err := h.service.Workflow(r.Context(), parts[0])
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, snapshot)
		return
	}
	if len(parts) == 2 && parts[0] != "" && parts[1] == "requests" && r.Method == http.MethodPost {
		h.createWorkflowRequest(w, r, parts[0])
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func (h *Handler) deployments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	token := h.controlToken
	message := "control token is required"
	if token == "" {
		token = h.deployToken
		message = "deployment token is required"
	}
	if token != "" {
		if !authorizedBearer(r, token) {
			writeJSON(w, http.StatusUnauthorized, APIError{Error: ErrorBody{Code: ErrorCodeUnauthorized, Message: message}})
			return
		}
	}
	input, ok := decodeJSON[workflow.CreateDeploymentInput](w, r, ErrorCodeInvalidDeployment, "invalid deployment request body")
	if !ok {
		return
	}
	if !input.Activate {
		input.Activate = true
	}
	if input.Source.Type == "" {
		input.Source.Type = "git"
	}
	if err := validateDeploymentSource(input.Source); err != nil {
		badRequest(w, ErrorCodeInvalidDeployment, err.Error())
		return
	}
	deployment, err := h.service.DeployWorkflow(r.Context(), input)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, deployment)
}

func validateDeploymentSource(source workflow.DeploymentSource) error {
	if source.Path == "" || !strings.HasSuffix(strings.ToLower(source.Path), ".orq") {
		return errors.New("deployment source must include a .orq path")
	}
	switch source.Type {
	case "git":
		if source.Remote == "" || source.CommitHash == "" {
			return errors.New("git deployment source must include remote and commitHash")
		}
	case "local":
		if strings.TrimSpace(source.Content) == "" {
			return errors.New("local deployment source must include content")
		}
	default:
		return errors.New("deployment source type must be git or local")
	}
	return nil
}

func (h *Handler) requests(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		h.listRequests(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Handler) requestByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, routeRequestsByID)
	parts := strings.Split(path, "/")
	if len(parts) == 1 && r.Method == http.MethodGet {
		request, err := h.service.GetRequest(r.Context(), parts[0])
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, request)
		return
	}
	if len(parts) == 5 && parts[1] == requestPathExecutions && parts[3] == requestPathMessages && r.Method == http.MethodPost {
		input, ok := decodeJSON[ReceiveMessageInput](w, r, ErrorCodeInvalidRequest, "invalid receive payload")
		if !ok {
			return
		}
		request, err := h.service.HandleReceive(r.Context(), parts[0], parts[2], parts[4], input.Payload, correlationID(r.Context()))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, request)
		return
	}
	if len(parts) == 2 && parts[1] == requestPathVariables && r.Method == http.MethodPatch {
		input, ok := decodeJSON[workflow.UpdateVariablesInput](w, r, ErrorCodeInvalidRequest, "invalid variables payload")
		if !ok {
			return
		}
		request, err := h.service.UpdateVariables(r.Context(), parts[0], input, correlationID(r.Context()))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, request)
		return
	}
	w.WriteHeader(http.StatusNotFound)
}

func (h *Handler) correlateMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	topic := strings.TrimSpace(strings.TrimPrefix(r.URL.Path, routeMessages))
	if topic == "" || strings.Contains(topic, "/") {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	input, ok := decodeJSON[CorrelateMessageInput](w, r, ErrorCodeInvalidRequest, "invalid message payload")
	if !ok {
		return
	}
	if strings.TrimSpace(input.RequestID) == "" && strings.TrimSpace(input.BusinessKey) == "" {
		badRequest(w, ErrorCodeInvalidRequest, "requestId or businessKey is required")
		return
	}
	request, err := h.service.CorrelateMessage(r.Context(), input.RequestID, input.BusinessKey, topic, input.Payload, correlationID(r.Context()))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, request)
}

func (h *Handler) operatorRequests(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	h.listRequests(w, r)
}

func (h *Handler) operatorRequestsSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	query := r.URL.Query()
	page, err := h.service.SearchRequests(r.Context(), operator.SearchInput{
		Tab:             query.Get("tab"),
		WorkflowID:      query.Get("workflowId"),
		RequestSearch:   query.Get("requestSearch"),
		ExecutionSearch: query.Get("executionSearch"),
		Page:            operator.ParsePositiveInt(query.Get("page"), operator.DefaultPage),
		PageSize:        operator.ParsePositiveInt(query.Get("pageSize"), operator.DefaultPageSize),
	})
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) operatorRequestByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, routeOperatorRequestsByID)
	parts := strings.Split(path, "/")
	if len(parts) != 2 || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	var (
		request workflow.Request
		err     error
	)
	switch parts[1] {
	case operatorPathActions:
		input, ok := decodeJSON[OperatorActionInput](w, r, ErrorCodeInvalidRequest, "invalid operator action payload")
		if !ok {
			return
		}
		request, err = h.service.ApplyOperatorAction(r.Context(), parts[0], appruntime.OperatorAction{Action: input.Action, ExpectedRevision: input.ExpectedRevision, ExecutionID: input.ExecutionID, BlockID: input.BlockID, CorrelationID: correlationID(r.Context())})
	default:
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, request)
}

func (h *Handler) operatorRuntime(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	summary, err := h.service.RuntimeSummary(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

func (h *Handler) operatorJobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	jobs, err := h.service.ListJobs(r.Context(), operator.ParsePositiveInt(r.URL.Query().Get("pageSize"), 100))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}

func (h *Handler) operatorStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	summary, err := h.service.RuntimeSummary(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, summary.RecentEvents)
}

func decodeJSON[T any](w http.ResponseWriter, r *http.Request, code APIErrorCode, message string) (T, bool) {
	var input T
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		badRequest(w, code, message)
		return input, false
	}
	return input, true
}

func badRequest(w http.ResponseWriter, code APIErrorCode, message string) {
	writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: code, Message: message}})
}

func (h *Handler) createWorkflowRequest(w http.ResponseWriter, r *http.Request, workflowID string) {
	input, ok := decodeJSON[CreateRequestInput](w, r, ErrorCodeInvalidRequest, "invalid request body")
	if !ok {
		return
	}
	request, err := h.service.CreateWorkflowRequestWithBusinessKey(r.Context(), workflowID, input, strings.TrimSpace(r.Header.Get("X-OrqFlow-Business-Key")), correlationID(r.Context()))
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, request)
}

func (h *Handler) listRequests(w http.ResponseWriter, r *http.Request) {
	pageSize := operator.ParsePositiveInt(r.URL.Query().Get("pageSize"), operator.MaxPageSize)
	if pageSize > operator.MaxPageSize {
		pageSize = operator.MaxPageSize
	}
	items, err := h.service.ListRequests(r.Context(), true, pageSize)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func authorizedBearer(r *http.Request, token string) bool {
	value := strings.TrimSpace(r.Header.Get("Authorization"))
	prefix, raw, ok := strings.Cut(value, " ")
	return ok && strings.EqualFold(prefix, "Bearer") && subtle.ConstantTimeCompare([]byte(raw), []byte(token)) == 1
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
