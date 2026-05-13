package orqcontract

type FlowStepKind string

const (
	FlowStepKindService          FlowStepKind = "service"
	FlowStepKindReceive          FlowStepKind = "receive"
	FlowStepKindTask             FlowStepKind = "task"
	FlowStepKindTimer            FlowStepKind = "timer"
	FlowStepKindKill             FlowStepKind = "kill"
	FlowStepKindFinish           FlowStepKind = "finish"
	FlowStepKindExclusiveGateway FlowStepKind = "exclusive_gateway"
	FlowStepKindLoopGateway      FlowStepKind = "loop_gateway"
	FlowStepKindParallelGateway  FlowStepKind = "parallel_gateway"
	FlowStepKindInclusiveGateway FlowStepKind = "inclusive_gateway"
)

type FlowRouteRole string

const (
	FlowRouteRoleRepeat FlowRouteRole = "repeat"
	FlowRouteRoleExit   FlowRouteRole = "exit"
)

const (
	KeywordSyntax         = "syntax"
	KeywordPackage        = "package"
	KeywordOption         = "option"
	KeywordImport         = "import"
	KeywordBackends       = "backends"
	KeywordType           = "type"
	KeywordEntity         = "entity"
	KeywordEvent          = "event"
	KeywordCommand        = "command"
	KeywordEnum           = "enum"
	KeywordReceiver       = "receiver"
	KeywordCube           = "cube"
	KeywordFlow           = "flow"
	KeywordLayout         = "layout"
	KeywordRelation       = "relation"
	KeywordAccepts        = "accepts"
	KeywordReturns        = "returns"
	KeywordEmits          = "emits"
	KeywordBackend        = "backend"
	KeywordIdempotencyKey = "idempotency_key"
	KeywordTimeout        = "timeout"
	KeywordInput          = "input"
	KeywordOutput         = "output"
	KeywordError          = "error"
	KeywordRetry          = "retry"
	KeywordMaxAttempts    = "max_attempts"
	KeywordBackoff        = "backoff"
	KeywordOnFail         = "on_fail"
	KeywordOnError        = "on_error"
	KeywordReceive        = "receive"
	KeywordStep           = "step"
	KeywordTask           = "task"
	KeywordTimer          = "timer"
	KeywordKill           = "kill"
	KeywordFinish         = "finish"
	KeywordExclusive      = "exclusive"
	KeywordLoop           = "loop"
	KeywordParallel       = "parallel"
	KeywordInclusive      = "inclusive"
	KeywordIf             = "if"
	KeywordRepeat         = "repeat"
	KeywordExit           = "exit"
	KeywordWhen           = "when"
	KeywordDefault        = "default"
	KeywordBlock          = "block"
	KeywordAt             = "at"
	KeywordBy             = "by"
	KeywordColor          = "color"
	KeywordNote           = "note"
)

func DSLKeywords() []string {
	return append([]string(nil), dslKeywords...)
}

func ClosestDSLKeyword(word string) string {
	return closest(word, dslKeywords, 3)
}

func closest(word string, candidates []string, maxDistance int) string {
	best := ""
	bestDistance := maxDistance
	for _, candidate := range candidates {
		distance := levenshtein(word, candidate)
		if distance < bestDistance {
			best = candidate
			bestDistance = distance
		}
	}
	return best
}

func levenshtein(a, b string) int {
	previous := make([]int, len(b)+1)
	current := make([]int, len(b)+1)
	for j := range previous {
		previous[j] = j
	}
	for i := 1; i <= len(a); i++ {
		current[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			current[j] = min(current[j-1]+1, previous[j]+1, previous[j-1]+cost)
		}
		previous, current = current, previous
	}
	return previous[len(b)]
}

func IsBuiltInFlowStepKind(kind FlowStepKind) bool {
	_, ok := FlowStepMetadata(kind)
	return ok
}

func LoopRouteRoles() []FlowRouteRole {
	return []FlowRouteRole{FlowRouteRoleRepeat, FlowRouteRoleExit}
}
