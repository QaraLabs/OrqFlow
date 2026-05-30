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
	cubeFieldKeywords        = []string{KeywordInput, KeywordOutput, KeywordBackend, KeywordError, KeywordOnError, KeywordOnFail, KeywordRetry, KeywordUndo}
	taskFieldKeywords        = []string{KeywordInput, KeywordOutput, KeywordBackend, KeywordTimeout}
	retryFieldKeywords       = []string{KeywordMaxAttempts, KeywordBackoff}
	routeKeywords            = []string{KeywordWhen, KeywordDefault}
	loopRouteKeywords        = []string{KeywordAgain, KeywordExit}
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
	{Keyword: KeywordTask, BlockKind: KeywordTask, AllowedFields: taskFieldKeywords, VisualLabel: "Task", VisualIcon: "square-check", VisualCategory: DSLCategoryContract, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Operator task contract.", DocsExample: "task ReviewOrder { input Order; output Approval; }"},
	{Keyword: KeywordFlow, BlockKind: KeywordFlow, AllowedFields: []string{KeywordStart, KeywordCall, KeywordTask, KeywordWait, KeywordChoose, KeywordFork, KeywordJoin, KeywordRace, KeywordRepeat, KeywordEnd, KeywordReturns}, VisualLabel: "Flow", VisualIcon: "workflow", VisualCategory: DSLCategoryFlow, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Workflow block graph.", DocsExample: "flow CreateOrderFlow { start CreateOrderReceiver -> validate; }"},
	{Keyword: KeywordLayout, BlockKind: KeywordLayout, AllowedFields: layoutFieldKeywords, VisualLabel: "Layout", VisualIcon: "layout-dashboard", VisualCategory: DSLCategoryLayout, LSPSymbolKind: DSLSymbolKindObject, DocsSummary: "Canvas positions for flow blocks.", DocsExample: "layout CreateOrderFlow { block validate at 240,0; }"},
}

var flowBlockMetadata = []DSLConstructMetadata{
	{Keyword: KeywordStart, BlockKind: string(FlowStepKindStart), FlowStepKind: FlowStepKindStart, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Start", VisualIcon: "play", VisualCategory: DSLCategoryEvent, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Starts a flow from a receiver.", DocsExample: "start CreateOrderReceiver -> validate;"},
	{Keyword: KeywordCall, BlockKind: string(FlowStepKindService), FlowStepKind: FlowStepKindService, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Call", VisualIcon: "box", VisualCategory: DSLCategoryFlow, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Runs a cube service.", DocsExample: "call validate ValidateOrder -> route;"},
	{Keyword: KeywordWait, BlockKind: string(FlowStepKindWait), FlowStepKind: FlowStepKindWait, AllowedFields: []string{KeywordTimeout, KeywordColor, KeywordNote}, VisualLabel: "Wait", VisualIcon: "timer", VisualCategory: DSLCategoryEvent, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Waits for a receiver message or duration.", DocsExample: "wait approval ApproveOrderReceiver timeout 24h -> done;"},
	{Keyword: KeywordChoose, BlockKind: string(FlowStepKindChoose), FlowStepKind: FlowStepKindChoose, AllowedFields: routeKeywords, VisualLabel: "Choose", VisualIcon: "git-branch", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Chooses one or many routes with a default.", DocsExample: "choose route { when ok -> done; default -> failed; }"},
	{Keyword: KeywordFork, BlockKind: string(FlowStepKindFork), FlowStepKind: FlowStepKindFork, AllowedFields: routeKeywords, VisualLabel: "Fork", VisualIcon: "git-fork", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Starts one token for every route.", DocsExample: "fork side_work { -> audit; -> notify; }"},
	{Keyword: KeywordJoin, BlockKind: string(FlowStepKindJoin), FlowStepKind: FlowStepKindJoin, VisualLabel: "Join", VisualIcon: "merge", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Waits for branch arrivals.", DocsExample: "join done wait all { audit_done; notify_done; } -> next;"},
	{Keyword: KeywordRace, BlockKind: string(FlowStepKindRace), FlowStepKind: FlowStepKindRace, VisualLabel: "Race", VisualIcon: "timer-reset", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Continues with the first completed event or timer.", DocsExample: "race approval { on wait Approve -> ok; on time 24h -> expired; }"},
	{Keyword: KeywordRepeat, BlockKind: string(FlowStepKindRepeat), FlowStepKind: FlowStepKindRepeat, AllowedFields: loopRouteKeywords, VisualLabel: "Repeat", VisualIcon: "repeat", VisualCategory: DSLCategoryGateway, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Bounded loop with timeout and delayed repeat edges.", DocsExample: "repeat poll timeout 10m -> failed { again when pending after 5s -> poll; exit default -> done; }"},
	{Keyword: KeywordEnd, BlockKind: string(FlowStepKindEnd), FlowStepKind: FlowStepKindEnd, AllowedFields: []string{KeywordReturns}, VisualLabel: "End", VisualIcon: "circle-check", VisualCategory: DSLCategoryEvent, LSPSymbolKind: DSLSymbolKindEvent, DocsSummary: "Terminates the request with ok, failure, or cancel.", DocsExample: "end ok done returns price.output;"},
	{Keyword: KeywordTask, BlockKind: string(FlowStepKindTask), FlowStepKind: FlowStepKindTask, AllowedFields: []string{KeywordColor, KeywordNote}, VisualLabel: "Task", VisualIcon: "square-check", VisualCategory: DSLCategoryFlow, LSPSymbolKind: DSLSymbolKindMethod, DocsSummary: "Creates a pending task from a task contract.", DocsExample: "task review ReviewOrder -> done;"},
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

func TaskFieldKeywords() []string {
	return copyStrings(taskFieldKeywords)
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
		return KeywordCall
	case FlowStepKindReceive, FlowStepKindTask, FlowStepKindTimer, FlowStepKindStart, FlowStepKindWait, FlowStepKindChoose, FlowStepKindFork, FlowStepKindJoin, FlowStepKindRace, FlowStepKindRepeat, FlowStepKindEnd:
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
		taskFieldKeywords,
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
