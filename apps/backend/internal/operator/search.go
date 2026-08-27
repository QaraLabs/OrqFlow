// Package operator supports operator console queries.
package operator

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
)

const (
	DefaultPage        = 1
	DefaultPageSize    = 30
	MaxPageSize        = 100
	SearchAll          = "all"
	SearchTabActive    = "active"
	SearchTabIncidents = "incidents"
	SearchTabHistory   = "history"
)

type SearchInput struct {
	Tab             string
	WorkflowID      string
	RequestSearch   string
	ExecutionSearch string
	Page            int
	PageSize        int
}

type RequestsPage struct {
	Items    []workflow.Request `json:"items"`
	Total    int                `json:"total"`
	Page     int                `json:"page"`
	PageSize int                `json:"pageSize"`
}

func SearchRequests(items []workflow.Request, input SearchInput) RequestsPage {
	page := Positive(input.Page, DefaultPage)
	pageSize := Positive(input.PageSize, DefaultPageSize)
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}

	requestSearch := strings.TrimSpace(strings.ToLower(input.RequestSearch))
	executionSearch := strings.TrimSpace(strings.ToLower(input.ExecutionSearch))
	filtered := make([]workflow.Request, 0, len(items))
	for _, item := range items {
		if MatchesWorkflowID(item, input.WorkflowID) && MatchesTab(item, input.Tab) && MatchesSearch(item, requestSearch, executionSearch) {
			filtered = append(filtered, item)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		return filtered[i].CreatedAt.After(filtered[j].CreatedAt)
	})

	start := (page - 1) * pageSize
	if start > len(filtered) {
		start = len(filtered)
	}
	end := start + pageSize
	if end > len(filtered) {
		end = len(filtered)
	}
	return RequestsPage{Items: filtered[start:end], Total: len(filtered), Page: page, PageSize: pageSize}
}

func MatchesWorkflowID(request workflow.Request, workflowID string) bool {
	workflowID = strings.TrimSpace(workflowID)
	return workflowID == "" || request.WorkflowID == workflowID
}

func MatchesTab(request workflow.Request, tab string) bool {
	switch tab {
	case SearchTabActive:
		return !IsTerminal(request)
	case SearchTabIncidents:
		return request.Incident != nil || strings.HasPrefix(string(request.Status), "incident")
	case SearchTabHistory:
		return IsTerminal(request)
	case SearchAll, "":
		return true
	default:
		return true
	}
}

func MatchesSearch(request workflow.Request, requestSearch, executionSearch string) bool {
	requestText := strings.ToLower(strings.Join([]string{
		request.RequestID,
		string(request.Status),
		CurrentStep(request),
		BusinessKey(request),
	}, " "))
	executionParts := make([]string, 0, len(request.ActiveExecutions)+len(request.Blocks))
	for _, execution := range request.ActiveExecutions {
		executionParts = append(executionParts, strings.Join([]string{execution.ExecutionID, execution.BlockID, string(execution.Status), execution.WaitingTopic}, " "))
	}
	for _, block := range request.Blocks {
		executionParts = append(executionParts, strings.Join([]string{block.ExecutionID, block.BlockID, string(block.Status), block.WaitingTopic, block.LastError}, " "))
	}
	executionText := strings.ToLower(strings.Join(executionParts, " "))
	return (requestSearch == "" || strings.Contains(requestText, requestSearch)) &&
		(executionSearch == "" || strings.Contains(executionText, executionSearch))
}

func CurrentStep(request workflow.Request) string {
	if request.Incident != nil {
		return request.Incident.BlockID
	}
	if len(request.ActiveExecutions) > 0 {
		blockIDs := make([]string, len(request.ActiveExecutions))
		for i, execution := range request.ActiveExecutions {
			blockIDs[i] = execution.BlockID
		}
		return strings.Join(blockIDs, ", ")
	}
	for _, block := range request.Blocks {
		if block.Status == workflow.BlockRuntimeStatusActive || block.Status == workflow.BlockRuntimeStatusWaiting {
			return block.BlockID
		}
	}
	if IsTerminal(request) {
		return "finished"
	}
	return "pending"
}

func BusinessKey(request workflow.Request) string {
	if request.BusinessKey != "" {
		return request.BusinessKey
	}
	for _, key := range []string{"customer_id", "business_key", "order_id", "id"} {
		value := request.Context[key]
		switch typed := value.(type) {
		case string:
			return typed
		case float64, int, int64:
			return fmt.Sprint(typed)
		}
	}
	return "n/a"
}

func IsTerminal(request workflow.Request) bool {
	return request.Status == workflow.RequestStatusCompleted || request.Status == workflow.RequestStatusCancelled || request.Status == workflow.RequestStatusFailed
}

func ParsePositiveInt(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return Positive(parsed, fallback)
}

func Positive(value, fallback int) int {
	if value < 1 {
		return fallback
	}
	return value
}
