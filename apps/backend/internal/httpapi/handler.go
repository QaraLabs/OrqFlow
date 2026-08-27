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
	CreateRequest(ctx context.Context, payload map[string]any, correlationID string) (workflow.Request, error)
	CreateRequestWithBusinessKey(ctx context.Context, payload map[string]any, businessKey, correlationID string) (workflow.Request, error)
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
	ActiveWorkflow(ctx context.Context) (workflow.WorkflowSnapshot, error)
	WorkflowByCommitHash(ctx context.Context, commitHash string) (workflow.WorkflowSnapshot, error)
	RuntimeStatus(ctx context.Context) (workflow.RuntimeStatus, error)
}

type Handler struct {
	service                       workflowService
	info                          system.Info
	operatorCreateRequestsEnabled bool
	controlToken                  string
	deployToken                   string
	workerToken                   string
	webDir                        string
}

type Options struct {
	OperatorCreateRequestsEnabled bool
	ControlToken                  string
	DeployToken                   string
	WorkerToken                   string
	WebDir                        string
}

func New(service workflowService, options ...Options) http.Handler {
	opts := Options{}
	if len(options) > 0 {
		opts = options[0]
	}
	h := &Handler{service: service, info: system.Current(), operatorCreateRequestsEnabled: opts.OperatorCreateRequestsEnabled, controlToken: opts.ControlToken, deployToken: opts.DeployToken, workerToken: opts.WorkerToken, webDir: opts.WebDir}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", h.healthz)
	mux.HandleFunc("/readyz", h.readyz)
	mux.HandleFunc("/metrics", h.metrics)
	mux.HandleFunc("/api/v1/system/info", h.systemInfo)
	mux.HandleFunc(routeWorkflow, h.workflow)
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
	snapshot, snapshotErr := h.service.ActiveWorkflow(ctx)
	runtimeStatus, runtimeStatusErr := h.service.RuntimeStatus(ctx)

	storeOK := snapshotErr == nil || runtimeStatusErr == nil || errors.Is(snapshotErr, workflow.ErrNoActiveWorkflow)
	activeWorkflowOK := snapshotErr == nil
	statusKnown := runtimeStatusErr == nil
	statusHealthy := statusKnown && runtimeStatus.Healthy
	ready := storeOK
	status := "ready"
	if !ready {
		status = "not_ready"
	} else if !activeWorkflowOK && errors.Is(snapshotErr, workflow.ErrNoActiveWorkflow) {
		status = "awaiting_workflow"
	} else if statusKnown && !statusHealthy {
		status = "degraded"
	}

	payload := readinessResponse{
		Status:         status,
		Store:          readinessStore{OK: storeOK},
		ActiveWorkflow: readinessActiveWorkflow{OK: activeWorkflowOK},
		WorkflowStatus: readinessWorkflowStatus{OK: statusKnown, Healthy: statusHealthy},
	}
	if snapshotErr == nil {
		payload.ActiveWorkflow.CommitHash = snapshot.CommitHash
		payload.ActiveWorkflow.ShortCommitHash = snapshot.ShortCommitHash
	} else {
		payload.ActiveWorkflow.Error = snapshotErr.Error()
	}
	if runtimeStatusErr == nil {
		payload.WorkflowStatus.CommitHash = runtimeStatus.CommitHash
		payload.WorkflowStatus.ShortCommitHash = runtimeStatus.ShortCommitHash
		payload.WorkflowStatus.SourceRef = runtimeStatus.SourceRef
		payload.WorkflowStatus.SourceGraphHash = runtimeStatus.SourceGraphHash
		payload.WorkflowStatus.ObservedAt = &runtimeStatus.ObservedAt
		payload.WorkflowStatus.LastError = runtimeStatus.LastError
	} else {
		payload.WorkflowStatus.Error = runtimeStatusErr.Error()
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

func (h *Handler) workflow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	version, ok := h.activeWorkflowForRead(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, version)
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
	case http.MethodPost:
		h.createRequest(w, r)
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
	switch r.Method {
	case http.MethodGet:
		h.listRequests(w, r)
	case http.MethodPost:
		if !h.operatorCreateRequestsEnabled {
			writeJSON(w, http.StatusForbidden, APIError{Error: ErrorBody{Code: ErrorCodeOperatorCreateDisabled, Message: "operator request creation is disabled"}})
			return
		}
		h.createRequest(w, r)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Handler) operatorRequestsSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	query := r.URL.Query()
	page, err := h.service.SearchRequests(r.Context(), operator.SearchInput{
		Tab:                query.Get("tab"),
		WorkflowCommitHash: query.Get("workflowCommitHash"),
		RequestSearch:      query.Get("requestSearch"),
		ExecutionSearch:    query.Get("executionSearch"),
		Page:               operator.ParsePositiveInt(query.Get("page"), operator.DefaultPage),
		PageSize:           operator.ParsePositiveInt(query.Get("pageSize"), operator.DefaultPageSize),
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
	summary.OperatorCreateRequestsEnabled = h.operatorCreateRequestsEnabled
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

func (h *Handler) createRequest(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeJSON[CreateRequestInput](w, r, ErrorCodeInvalidRequest, "invalid request body")
	if !ok {
		return
	}
	request, err := h.service.CreateRequestWithBusinessKey(r.Context(), input, strings.TrimSpace(r.Header.Get("X-OrqFlow-Business-Key")), correlationID(r.Context()))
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

func (h *Handler) activeWorkflowForRead(w http.ResponseWriter, r *http.Request) (workflow.WorkflowSnapshot, bool) {
	commitHash := strings.TrimSpace(r.URL.Query().Get("commitHash"))
	var (
		snapshot workflow.WorkflowSnapshot
		err      error
	)
	if commitHash != "" {
		snapshot, err = h.service.WorkflowByCommitHash(r.Context(), commitHash)
	} else {
		snapshot, err = h.service.ActiveWorkflow(r.Context())
	}
	if err != nil {
		if errors.Is(err, workflow.ErrNoActiveWorkflow) {
			writeJSON(w, http.StatusNotFound, APIError{Error: ErrorBody{Code: ErrorCodeNoActiveWorkflow, Message: err.Error()}})
			return workflow.WorkflowSnapshot{}, false
		}
		writeError(w, err)
		return workflow.WorkflowSnapshot{}, false
	}
	return snapshot, true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
