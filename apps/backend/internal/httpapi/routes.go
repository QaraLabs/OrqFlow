// Package httpapi serves the OrqFlow HTTP API.
package httpapi

const (
	routeWorkflows     = "/api/v1/workflows"
	routeWorkflowsByID = routeWorkflows + "/"
	routeOpenAPI       = "/api/v1/openapi.json"
	routePublicOpenAPI = "/openapi.json"
	routeDeployments   = "/api/v1/deployments"
	routeJobs          = "/api/v1/jobs"
	routeJobsActivate  = routeJobs + "/activate"
	routeJobsByID      = routeJobs + "/"
	routeMessages      = "/api/v1/messages/"

	routeRequests        = "/api/v1/requests"
	routeRequestsByID    = routeRequests + "/"
	routeRequestDetail   = routeRequests + "/{requestId}"
	routeRequestMessages = routeRequests +
		"/{requestId}/executions/{executionId}/messages/{topic}"
	routeTasks              = "/api/v1/tasks"
	routeTasksByID          = routeTasks + "/"
	routeTaskComplete       = routeTasks + "/{taskTopic}/complete"
	routePublicTasks        = "/tasks"
	routePublicTasksByID    = routePublicTasks + "/"
	routePublicTaskComplete = routePublicTasks + "/{taskTopic}/complete"

	routeOperatorRequests       = "/api/v1/operator/requests"
	routeOperatorRequestsByID   = routeOperatorRequests + "/"
	routeOperatorRequestsSearch = routeOperatorRequests + "/search"
	routeOperatorRequestActions = routeOperatorRequests + "/{requestId}/actions"
	routeOperatorRuntime        = "/api/v1/operator/runtime"
	routeOperatorStream         = "/api/v1/operator/stream"
	routeOperatorJobs           = "/api/v1/operator/jobs"
	routeOperatorTasks          = "/api/v1/operator/tasks"
	routeOperatorTasksByID      = routeOperatorTasks + "/"
	routeOperatorWorkflows      = "/api/v1/operator/workflows/"
	routeOperatorSnapshots      = "/api/v1/operator/snapshots/"
)

const (
	requestPathExecutions = "executions"
	requestPathMessages   = "messages"
	requestPathVariables  = "variables"
	taskPathComplete      = "complete"
	operatorPathActions   = "actions"
)
