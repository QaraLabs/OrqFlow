// Package httpapi serves the OrqFlow HTTP API.
package httpapi

const (
	routeOpenAPI     = "/api/v1/openapi.json"
	routeWorkflow    = "/api/v1/workflow"
	routeDeployments = "/api/v1/deployments"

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

	routeOperatorRequests        = "/api/v1/operator/requests"
	routeOperatorRequestsByID    = routeOperatorRequests + "/"
	routeOperatorRequestsSearch  = routeOperatorRequests + "/search"
	routeOperatorRequestActions  = routeOperatorRequests + "/{requestId}/actions"
	routeOperatorRequestTeleport = routeOperatorRequests + "/{requestId}/teleport"
	routeOperatorRuntime         = "/api/v1/operator/runtime"
	routeOperatorRuntimeQueue    = "/api/v1/operator/runtime/queue"
	routeOperatorStream          = "/api/v1/operator/stream"
	routeOperatorLogs            = "/api/v1/operator/logs"
	routeOperatorTopics          = "/api/v1/operator/topics"
	routeOperatorWorkers         = "/api/v1/operator/workers"
)

const (
	requestPathExecutions = "executions"
	requestPathMessages   = "messages"
	taskPathComplete      = "complete"
	operatorPathActions   = "actions"
	operatorPathTeleport  = "teleport"
)
