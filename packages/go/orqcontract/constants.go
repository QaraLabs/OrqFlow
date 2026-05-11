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

var dslKeywords = []string{
	KeywordSyntax,
	KeywordPackage,
	KeywordOption,
	KeywordImport,
	KeywordType,
	KeywordEntity,
	KeywordEvent,
	KeywordCommand,
	KeywordEnum,
	KeywordReceiver,
	KeywordCube,
	KeywordFlow,
	KeywordLayout,
	KeywordRelation,
	KeywordAccepts,
	KeywordReturns,
	KeywordEmits,
	KeywordIdempotencyKey,
	KeywordTimeout,
	KeywordInput,
	KeywordOutput,
	KeywordError,
	KeywordRetry,
	KeywordMaxAttempts,
	KeywordBackoff,
	KeywordOnFail,
	KeywordOnError,
	KeywordReceive,
	KeywordStep,
	KeywordTask,
	KeywordTimer,
	KeywordKill,
	KeywordFinish,
	KeywordExclusive,
	KeywordLoop,
	KeywordIf,
	KeywordRepeat,
	KeywordExit,
	KeywordWhen,
	KeywordDefault,
	KeywordBlock,
	KeywordAt,
	KeywordBy,
	KeywordColor,
	KeywordNote,
}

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
	switch kind {
	case FlowStepKindService,
		FlowStepKindReceive,
		FlowStepKindTask,
		FlowStepKindTimer,
		FlowStepKindKill,
		FlowStepKindFinish,
		FlowStepKindExclusiveGateway,
		FlowStepKindLoopGateway:
		return true
	default:
		return false
	}
}

func LoopRouteRoles() []FlowRouteRole {
	return []FlowRouteRole{FlowRouteRoleRepeat, FlowRouteRoleExit}
}
