package orqcontract

type DSLConstructCategory string

const (
	DSLCategorySchema    DSLConstructCategory = "schema"
	DSLCategoryContract  DSLConstructCategory = "contract"
	DSLCategoryFlow      DSLConstructCategory = "flow"
	DSLCategoryGateway   DSLConstructCategory = "gateway"
	DSLCategoryEvent     DSLConstructCategory = "event"
	DSLCategoryLayout    DSLConstructCategory = "layout"
	DSLCategoryDirective DSLConstructCategory = "directive"
)

type DSLSymbolKind int

const (
	DSLSymbolKindModule DSLSymbolKind = 2
	DSLSymbolKindEnum   DSLSymbolKind = 10
	DSLSymbolKindMethod DSLSymbolKind = 6
	DSLSymbolKindEvent  DSLSymbolKind = 24
	DSLSymbolKindObject DSLSymbolKind = 19
	DSLSymbolKindStruct DSLSymbolKind = 23
)

type DSLConstructMetadata struct {
	Keyword        string
	BlockKind      string
	FlowStepKind   FlowStepKind
	AllowedFields  []string
	VisualLabel    string
	VisualIcon     string
	VisualCategory DSLConstructCategory
	LSPSymbolKind  DSLSymbolKind
	DocsSummary    string
	DocsExample    string
}

var (
	topLevelPreambleKeywords = []string{KeywordSyntax, KeywordPackage, KeywordOption, KeywordImport, KeywordBackends}
	receiverFieldKeywords    = []string{KeywordAccepts, KeywordReturns, KeywordEmits, KeywordBackend, KeywordIdempotencyKey, KeywordTimeout}
	cubeFieldKeywords        = []string{KeywordInput, KeywordOutput, KeywordBackend, KeywordError, KeywordOnError, KeywordOnFail, KeywordRetry}
	retryFieldKeywords       = []string{KeywordMaxAttempts, KeywordBackoff}
	routeKeywords            = []string{KeywordWhen, KeywordDefault}
	loopRouteKeywords        = []string{KeywordRepeat, KeywordExit}
	layoutFieldKeywords      = []string{KeywordBlock}
)

var topLevelBlockMetadata = []DSLConstructMetadata{
	{Keyword: KeywordBackends, BlockKind: KeywordBackends, VisualLabel: "Backends", VisualIcon: "server", VisualCategory: DSLCategoryContract, LSPSymbolKind: DSLSymbolKindObject, DocsSummary: "Logical runtime backend names.", DocsExample: "backends { orders = order, legacy_order @default; pricing; }"},
	{Keyword: KeywordEntity, BlockKind: KeywordEntity, AllowedFields: []string{KeywordRelation}, VisualLabel: "Entity", VisualIcon: "database", VisualCategory: DSLCategorySchema, LSPSymbolKind: DSLSymbolKindStruct, DocsSummary: "Persistent domain object.", DocsExample: "entity Customer { id: uuid = 1; }"},
	{Keyword: KeywordType, BlockKind: KeywordType, VisualLabel: "Type", VisualIcon: "braces", VisualCategory: DSLCategorySchema, LSPSymbolKind: DSLSymbolKindStruct, DocsSummary: "Reusable struct or type alias.", DocsExample: "type Money = decimal;"},
	{Keyword: KeywordEvent, BlockKind: KeywordEvent, VisualLabel: "Event", VisualIcon: "radio", VisualCategory: DSLCategorySchema, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Message emitted by workflow activity.", DocsExample: "event OrderCreated { id: uuid = 1; }"},
	{Keyword: KeywordCommand, BlockKind: KeywordCommand, VisualLabel: "Command", VisualIcon: "send", VisualCategory: DSLCategorySchema, LSPSymbolKind: DSLSymbolKindStruct, DocsSummary: "Request payload accepted by receivers.", DocsExample: "command CreateOrder { id: uuid = 1; }"},
	{Keyword: KeywordEnum, BlockKind: KeywordEnum, VisualLabel: "Enum", VisualIcon: "list", VisualCategory: DSLCategorySchema, LSPSymbolKind: DSLSymbolKindEnum, DocsSummary: "Closed set of named values.", DocsExample: "enum OrderStatus { ORDER_STATUS_PENDING = 1; }"},
	{Keyword: KeywordReceiver, BlockKind: KeywordReceiver, AllowedFields: receiverFieldKeywords, VisualLabel: "Receiver", VisualIcon: "inbox", VisualCategory: DSLCategoryContract, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "External entry point for messages.", DocsExample: "receiver CreateOrderReceiver { backend = orders; accepts CreateOrder; }"},
	{Keyword: KeywordCube, BlockKind: KeywordCube, AllowedFields: cubeFieldKeywords, VisualLabel: "Cube", VisualIcon: "box", VisualCategory: DSLCategoryContract, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Service unit used by a workflow step.", DocsExample: "cube ValidateOrder { backend = orders; input CreateOrder; output CreateOrder; }"},
	{Keyword: KeywordFlow, BlockKind: KeywordFlow, AllowedFields: []string{KeywordReceive, KeywordStep, KeywordTask, KeywordTimer, KeywordKill, KeywordFinish, KeywordExclusive, KeywordIf, KeywordLoop, KeywordParallel, KeywordInclusive, KeywordReturns}, VisualLabel: "Flow", VisualIcon: "workflow", VisualCategory: DSLCategoryFlow, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Workflow block graph.", DocsExample: "flow CreateOrderFlow { receive CreateOrderReceiver; }"},
	{Keyword: KeywordLayout, BlockKind: KeywordLayout, AllowedFields: layoutFieldKeywords, VisualLabel: "Layout", VisualIcon: "layout-dashboard", VisualCategory: DSLCategoryLayout, LSPSymbolKind: DSLSymbolKindObject, DocsSummary: "Canvas positions for flow blocks.", DocsExample: "layout CreateOrderFlow { block validate at 240,0; }"},
}

var flowBlockMetadata = []DSLConstructMetadata{
	{Keyword: KeywordReceive, BlockKind: string(FlowStepKindReceive), FlowStepKind: FlowStepKindReceive, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Receiver", VisualIcon: "inbox", VisualCategory: DSLCategoryEvent, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Waits for an incoming receiver message.", DocsExample: "receive approval = ApproveOrderReceiver -> validate;"},
	{Keyword: KeywordStep, BlockKind: string(FlowStepKindService), FlowStepKind: FlowStepKindService, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Cube", VisualIcon: "box", VisualCategory: DSLCategoryFlow, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Runs a cube service.", DocsExample: "step validate = ValidateOrder -> route;"},
	{Keyword: KeywordTask, BlockKind: string(FlowStepKindTask), FlowStepKind: FlowStepKindTask, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Task", VisualIcon: "square-check", VisualCategory: DSLCategoryFlow, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Marks an operator-visible task block.", DocsExample: "task review -> finish;"},
	{Keyword: KeywordTimer, BlockKind: string(FlowStepKindTimer), FlowStepKind: FlowStepKindTimer, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Timer", VisualIcon: "timer", VisualCategory: DSLCategoryEvent, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Waits for a duration before continuing.", DocsExample: "timer wait = 2s -> review;"},
	{Keyword: KeywordKill, BlockKind: string(FlowStepKindKill), FlowStepKind: FlowStepKindKill, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Kill", VisualIcon: "octagon-x", VisualCategory: DSLCategoryEvent, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Terminates the request unsuccessfully.", DocsExample: "kill reject;"},
	{Keyword: KeywordFinish, BlockKind: string(FlowStepKindFinish), FlowStepKind: FlowStepKindFinish, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Finish", VisualIcon: "circle-check", VisualCategory: DSLCategoryEvent, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Completes the request.", DocsExample: "finish done;"},
	{Keyword: KeywordExclusive, BlockKind: string(FlowStepKindExclusiveGateway), FlowStepKind: FlowStepKindExclusiveGateway, AllowedFields: routeKeywords, VisualLabel: "Exclusive Gateway", VisualIcon: "git-branch", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Chooses one route by condition with a default.", DocsExample: "exclusive route { when ok -> done; default -> reject; }"},
	{Keyword: KeywordIf, BlockKind: string(FlowStepKindExclusiveGateway), FlowStepKind: FlowStepKindExclusiveGateway, AllowedFields: routeKeywords, VisualLabel: "If Gateway", VisualIcon: "git-branch-plus", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Compact exclusive gateway with a shared condition.", DocsExample: "if approved when score > 10 { -> done; default -> reject; }"},
	{Keyword: KeywordLoop, BlockKind: string(FlowStepKindLoopGateway), FlowStepKind: FlowStepKindLoopGateway, AllowedFields: loopRouteKeywords, VisualLabel: "Loop Gateway", VisualIcon: "repeat", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Routes loop repeats and exits.", DocsExample: "loop retry { repeat when tries < 3 -> validate; exit default -> done; }"},
	{Keyword: KeywordParallel, BlockKind: string(FlowStepKindParallelGateway), FlowStepKind: FlowStepKindParallelGateway, AllowedFields: routeKeywords, VisualLabel: "Parallel Gateway", VisualIcon: "git-fork", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Starts one token for every outgoing branch.", DocsExample: "parallel notify { -> email; -> audit; }"},
	{Keyword: KeywordInclusive, BlockKind: string(FlowStepKindInclusiveGateway), FlowStepKind: FlowStepKindInclusiveGateway, AllowedFields: routeKeywords, VisualLabel: "Inclusive Gateway", VisualIcon: "git-pull-request", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Starts tokens for every matching condition, with a default fallback.", DocsExample: "inclusive notify { when email -> email_user; when audit -> audit_log; default -> skip; }"},
}

var (
	flowFieldKeywords = buildFlowFieldKeywords()
	dslKeywords       = buildDSLKeywords()
)

func DSLConstructs() []DSLConstructMetadata {
	constructs := make([]DSLConstructMetadata, 0, len(topLevelBlockMetadata)+len(flowBlockMetadata))
	constructs = append(constructs, cloneConstructs(topLevelBlockMetadata)...)
	constructs = append(constructs, cloneConstructs(flowBlockMetadata)...)
	return constructs
}

func TopLevelBlockMetadata() []DSLConstructMetadata {
	return cloneConstructs(topLevelBlockMetadata)
}

func FlowBlockMetadata() []DSLConstructMetadata {
	return cloneConstructs(flowBlockMetadata)
}

func FlowStepMetadata(kind FlowStepKind) (DSLConstructMetadata, bool) {
	for _, metadata := range flowBlockMetadata {
		if metadata.FlowStepKind == kind {
			return cloneConstruct(metadata), true
		}
	}
	return DSLConstructMetadata{}, false
}

func TopLevelKeywords() []string {
	return append(copyStrings(topLevelPreambleKeywords), TopLevelBlockKeywords()...)
}

func TopLevelBlockKeywords() []string {
	return constructKeywords(topLevelBlockMetadata)
}

func IsTopLevelBlockKeyword(keyword string) bool {
	return hasKeyword(topLevelBlockMetadata, keyword)
}

func ReceiverFieldKeywords() []string {
	return copyStrings(receiverFieldKeywords)
}

func CubeFieldKeywords() []string {
	return copyStrings(cubeFieldKeywords)
}

func RetryFieldKeywords() []string {
	return copyStrings(retryFieldKeywords)
}

func FlowFieldKeywords() []string {
	return copyStrings(flowFieldKeywords)
}

func RouteKeywords() []string {
	return copyStrings(routeKeywords)
}

func LoopRouteKeywords() []string {
	return copyStrings(loopRouteKeywords)
}

func LayoutFieldKeywords() []string {
	return copyStrings(layoutFieldKeywords)
}

func BuiltInFlowStepKinds() []FlowStepKind {
	seen := map[FlowStepKind]struct{}{}
	var kinds []FlowStepKind
	for _, metadata := range flowBlockMetadata {
		if metadata.FlowStepKind == "" {
			continue
		}
		if _, ok := seen[metadata.FlowStepKind]; ok {
			continue
		}
		kinds = append(kinds, metadata.FlowStepKind)
		seen[metadata.FlowStepKind] = struct{}{}
	}
	return kinds
}

func FlowStepKeyword(kind FlowStepKind) string {
	switch kind {
	case FlowStepKindService:
		return KeywordStep
	case FlowStepKindReceive, FlowStepKindTask, FlowStepKindTimer:
		if metadata, ok := FlowStepMetadata(kind); ok {
			return metadata.Keyword
		}
	}
	return string(kind)
}

func buildFlowFieldKeywords() []string {
	keywords := constructKeywords(flowBlockMetadata)
	keywords = append(keywords, KeywordReturns)
	return keywords
}

func buildDSLKeywords() []string {
	var keywords []string
	for _, group := range [][]string{
		topLevelPreambleKeywords,
		TopLevelBlockKeywords(),
		{KeywordRelation},
		receiverFieldKeywords,
		cubeFieldKeywords,
		retryFieldKeywords,
		flowFieldKeywords,
		routeKeywords,
		loopRouteKeywords,
		layoutFieldKeywords,
		{KeywordAt, KeywordBy, KeywordColor, KeywordNote},
	} {
		keywords = appendUniqueStrings(keywords, group...)
	}
	return keywords
}

func constructKeywords(constructs []DSLConstructMetadata) []string {
	keywords := make([]string, 0, len(constructs))
	for _, metadata := range constructs {
		keywords = append(keywords, metadata.Keyword)
	}
	return keywords
}

func hasKeyword(constructs []DSLConstructMetadata, keyword string) bool {
	for _, metadata := range constructs {
		if metadata.Keyword == keyword {
			return true
		}
	}
	return false
}

func cloneConstructs(constructs []DSLConstructMetadata) []DSLConstructMetadata {
	copied := make([]DSLConstructMetadata, 0, len(constructs))
	for _, construct := range constructs {
		copied = append(copied, cloneConstruct(construct))
	}
	return copied
}

func cloneConstruct(construct DSLConstructMetadata) DSLConstructMetadata {
	construct.AllowedFields = copyStrings(construct.AllowedFields)
	return construct
}

func copyStrings(values []string) []string {
	return append([]string(nil), values...)
}

func appendUniqueStrings(values []string, next ...string) []string {
	seen := map[string]struct{}{}
	for _, value := range values {
		seen[value] = struct{}{}
	}
	for _, value := range next {
		if _, ok := seen[value]; ok {
			continue
		}
		values = append(values, value)
		seen[value] = struct{}{}
	}
	return values
}
