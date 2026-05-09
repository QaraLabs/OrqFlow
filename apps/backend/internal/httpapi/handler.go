package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/operator"
	appruntime "github.com/QaraLabs/OrqFlow/apps/backend/internal/runtime"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/system"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

type workflowService interface {
	CreateRequest(ctx context.Context, payload map[string]any, correlationID string) (workflow.Request, error)
	GetRequest(ctx context.Context, requestID string) (workflow.Request, error)
	ListRequests(ctx context.Context, includeCompleted bool) ([]workflow.Request, error)
	RuntimeSummary(ctx context.Context) (workflow.RuntimeSummary, error)
	RecentLogs() []workflow.LogEntry
	HandleReceive(ctx context.Context, requestID, executionID, topic string, payload map[string]any, correlationID string) (workflow.Request, error)
	ApplyOperatorAction(ctx context.Context, requestID string, action appruntime.OperatorAction) (workflow.Request, error)
	TeleportRequest(ctx context.Context, requestID string, input appruntime.TeleportInput, correlationID string) (workflow.Request, error)
	DeployWorkflow(ctx context.Context, input workflow.CreateDeploymentInput) (workflow.WorkflowDeployment, error)
	TopicUsages(ctx context.Context) ([]workflow.TopicUsage, error)
	ActiveWorkflow(ctx context.Context) (workflow.WorkflowSnapshot, error)
	RuntimeStatus(ctx context.Context) (workflow.RuntimeStatus, error)
}

type Handler struct {
	service                       workflowService
	info                          system.Info
	operatorCreateRequestsEnabled bool
	deployToken                   string
}

type Options struct {
	OperatorCreateRequestsEnabled bool
	DeployToken                   string
}

func New(service workflowService, options ...Options) http.Handler {
	opts := Options{}
	if len(options) > 0 {
		opts = options[0]
	}
	h := &Handler{service: service, info: system.Current(), operatorCreateRequestsEnabled: opts.OperatorCreateRequestsEnabled, deployToken: opts.DeployToken}
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", h.healthz)
	mux.HandleFunc("/readyz", h.readyz)
	mux.HandleFunc("/metrics", h.metrics)
	mux.HandleFunc("/api/v1/system/info", h.systemInfo)
	mux.HandleFunc("/api/v1/openapi.json", h.openapi)
	mux.HandleFunc("/api/v1/workflow", h.workflow)
	mux.HandleFunc("/api/v1/deployments", h.deployments)
	mux.HandleFunc("/api/v1/requests", h.requests)
	mux.HandleFunc("/api/v1/requests/", h.requestByID)
	mux.HandleFunc("/api/v1/operator/requests/search", h.operatorRequestsSearch)
	mux.HandleFunc("/api/v1/operator/requests", h.operatorRequests)
	mux.HandleFunc("/api/v1/operator/requests/", h.operatorRequestByID)
	mux.HandleFunc("/api/v1/operator/runtime", h.operatorRuntime)
	mux.HandleFunc("/api/v1/operator/topics", h.operatorTopics)
	mux.HandleFunc("/api/v1/operator/stream", h.operatorStream)
	mux.HandleFunc("/api/v1/operator/logs", h.operatorLogs)
	return withMetadata(mux)
}

func (h *Handler) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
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

	payload := map[string]any{
		"status": status,
		"store": map[string]any{
			"ok": storeOK,
		},
		"activeWorkflow": map[string]any{
			"ok": activeWorkflowOK,
		},
		"workflowStatus": map[string]any{
			"ok":      statusKnown,
			"healthy": statusHealthy,
		},
	}
	if snapshotErr == nil {
		payload["activeWorkflow"].(map[string]any)["commitHash"] = snapshot.CommitHash
		payload["activeWorkflow"].(map[string]any)["shortCommitHash"] = snapshot.ShortCommitHash
	} else {
		payload["activeWorkflow"].(map[string]any)["error"] = snapshotErr.Error()
	}
	if runtimeStatusErr == nil {
		payload["workflowStatus"].(map[string]any)["commitHash"] = runtimeStatus.CommitHash
		payload["workflowStatus"].(map[string]any)["shortCommitHash"] = runtimeStatus.ShortCommitHash
		payload["workflowStatus"].(map[string]any)["sourceRef"] = runtimeStatus.SourceRef
		payload["workflowStatus"].(map[string]any)["sourceGraphHash"] = runtimeStatus.SourceGraphHash
		payload["workflowStatus"].(map[string]any)["observedAt"] = runtimeStatus.ObservedAt
		if runtimeStatus.LastError != "" {
			payload["workflowStatus"].(map[string]any)["lastError"] = runtimeStatus.LastError
		}
	} else {
		payload["workflowStatus"].(map[string]any)["error"] = runtimeStatusErr.Error()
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

func (h *Handler) systemInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, h.info)
}

func (h *Handler) openapi(w http.ResponseWriter, r *http.Request) {
	version, err := h.service.ActiveWorkflow(r.Context())
	if err != nil {
		if errors.Is(err, workflow.ErrNoActiveWorkflow) {
			writeJSON(w, http.StatusNotFound, APIError{Error: ErrorBody{Code: "no_active_workflow", Message: err.Error()}})
			return
		}
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, BuildOpenAPI(version))
}

func (h *Handler) workflow(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	version, err := h.service.ActiveWorkflow(r.Context())
	if err != nil {
		if errors.Is(err, workflow.ErrNoActiveWorkflow) {
			writeJSON(w, http.StatusNotFound, APIError{Error: ErrorBody{Code: "no_active_workflow", Message: err.Error()}})
			return
		}
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, version)
}

func (h *Handler) deployments(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if h.deployToken != "" {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token == "" || token != h.deployToken {
			writeJSON(w, http.StatusUnauthorized, APIError{Error: ErrorBody{Code: "unauthorized", Message: "deployment token is required"}})
			return
		}
	}
	var input workflow.CreateDeploymentInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: "invalid_deployment", Message: "invalid deployment request body"}})
		return
	}
	if !input.Activate {
		input.Activate = true
	}
	if input.Source.Type == "" {
		input.Source.Type = "git"
	}
	if err := validateDeploymentSource(input.Source); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: "invalid_deployment", Message: err.Error()}})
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
		var input CreateRequestInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: "invalid_request", Message: "invalid request body"}})
			return
		}
		request, err := h.service.CreateRequest(r.Context(), input, correlationID(r.Context()))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, request)
	case http.MethodGet:
		items, err := h.service.ListRequests(r.Context(), true)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, items)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Handler) requestByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/requests/")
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
	if len(parts) == 5 && parts[1] == "executions" && parts[3] == "messages" && r.Method == http.MethodPost {
		var input ReceiveMessageInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: "invalid_request", Message: "invalid receive payload"}})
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
	w.WriteHeader(http.StatusNotFound)
}

func (h *Handler) operatorRequests(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.service.ListRequests(r.Context(), true)
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, items)
	case http.MethodPost:
		if !h.operatorCreateRequestsEnabled {
			writeJSON(w, http.StatusForbidden, APIError{Error: ErrorBody{Code: "operator_create_disabled", Message: "operator request creation is disabled"}})
			return
		}
		var input CreateRequestInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: "invalid_request", Message: "invalid request body"}})
			return
		}
		request, err := h.service.CreateRequest(r.Context(), input, correlationID(r.Context()))
		if err != nil {
			writeError(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, request)
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (h *Handler) operatorRequestsSearch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	items, err := h.service.ListRequests(r.Context(), true)
	if err != nil {
		writeError(w, err)
		return
	}
	query := r.URL.Query()
	page := operator.SearchRequests(items, operator.SearchInput{
		Tab:                query.Get("tab"),
		WorkflowCommitHash: query.Get("workflowCommitHash"),
		RequestSearch:      query.Get("requestSearch"),
		ExecutionSearch:    query.Get("executionSearch"),
		Page:               operator.ParsePositiveInt(query.Get("page"), operator.DefaultPage),
		PageSize:           operator.ParsePositiveInt(query.Get("pageSize"), operator.DefaultPageSize),
	})
	writeJSON(w, http.StatusOK, page)
}

func (h *Handler) operatorRequestByID(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/operator/requests/")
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
	case "actions":
		var input OperatorActionInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: "invalid_request", Message: "invalid operator action payload"}})
			return
		}
		request, err = h.service.ApplyOperatorAction(r.Context(), parts[0], appruntime.OperatorAction{Action: input.Action, ExpectedRevision: input.ExpectedRevision, ExecutionID: input.ExecutionID, BlockID: input.BlockID, CorrelationID: correlationID(r.Context())})
	case "teleport":
		var input TeleportRequestInput
		if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: ErrorBody{Code: "invalid_request", Message: "invalid teleport payload"}})
			return
		}
		request, err = h.service.TeleportRequest(r.Context(), parts[0], appruntime.TeleportInput{TargetWorkflowCommitHash: input.TargetWorkflowCommitHash, TargetBlockID: input.TargetBlockID}, correlationID(r.Context()))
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

func (h *Handler) operatorTopics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	usages, err := h.service.TopicUsages(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, usages)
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

func (h *Handler) operatorLogs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	writeJSON(w, http.StatusOK, h.service.RecentLogs())
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
