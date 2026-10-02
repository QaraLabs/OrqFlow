package orqgen

import (
	"bytes"
	"fmt"
	"go/format"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

// GenerateGraphGo generates untyped handlers and a configured request client for
// a native workflow graph. BPMN graphs carry no contract types, so variables are
// intentionally exposed as JSON objects.
func GenerateGraphGo(definition orqgraph.WorkflowDefinition, options Options) error {
	return GenerateGraphGoWithBindings(definition, options, nil)
}

// GenerateGraphGoWithBindings generates graph bindings using only explicitly declared Go types.
func GenerateGraphGoWithBindings(definition orqgraph.WorkflowDefinition, options Options, bindings *GraphBindings) error {
	if strings.TrimSpace(definition.Name) == "" {
		return fmt.Errorf("workflow name is required")
	}
	pkg := strings.TrimSpace(options.Package)
	if pkg == "" {
		pkg = "workflow"
	}
	if pkg == "_" || !token.IsIdentifier(pkg) || token.Lookup(pkg).IsKeyword() {
		return fmt.Errorf("invalid Go package name %q", pkg)
	}
	topics, err := graphTopics(definition)
	if err != nil {
		return err
	}
	if bindings != nil {
		if err := validateGraphBindings(definition, *bindings); err != nil {
			return err
		}
	}
	source, err := renderGraphGo(definition, pkg, topics, bindings)
	if err != nil {
		return err
	}
	dir := filepath.Join(options.OutDir, pkg)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "workflow.gen.go"), source, 0o644)
}

type graphTopic struct {
	value  string
	symbol string
}

func graphTopics(definition orqgraph.WorkflowDefinition) ([]graphTopic, error) {
	serviceSet, receiveSet := map[string]struct{}{}, map[string]struct{}{}
	for _, block := range definition.Blocks {
		if block.Topic == "" {
			continue
		}
		switch block.Kind {
		case orqgraph.BlockKindService:
			serviceSet[block.Topic] = struct{}{}
		case orqgraph.BlockKindReceive:
			receiveSet[block.Topic] = struct{}{}
		}
	}
	serviceTopics := sortedSet(serviceSet)
	receiveTopics := sortedSet(receiveSet)
	serviceSymbols, err := topicSymbols(serviceTopics, "service")
	if err != nil {
		return nil, err
	}
	receiveSymbols, err := topicSymbols(receiveTopics, "receive")
	if err != nil {
		return nil, err
	}
	// A service topic and receive topic may be identical and use distinct API prefixes.
	all := make([]graphTopic, 0, len(serviceTopics)+len(receiveTopics))
	for _, topic := range serviceTopics {
		all = append(all, graphTopic{value: topic, symbol: serviceSymbols[topic]})
	}
	for _, topic := range receiveTopics {
		if _, exists := serviceSet[topic]; exists {
			continue
		}
		all = append(all, graphTopic{value: topic, symbol: receiveSymbols[topic]})
	}
	return all, nil
}

func sortedSet(set map[string]struct{}) []string {
	values := make([]string, 0, len(set))
	for value := range set {
		values = append(values, value)
	}
	sort.Strings(values)
	return values
}

func topicSymbols(topics []string, kind string) (map[string]string, error) {
	used := map[string]string{}
	result := make(map[string]string, len(topics))
	for _, topic := range topics {
		symbol := goIdentifier(topic)
		if symbol == "" {
			return nil, fmt.Errorf("%s topic %q cannot produce a Go identifier", kind, topic)
		}
		if previous, ok := used[symbol]; ok {
			return nil, fmt.Errorf("%s topics %q and %q produce the same Go identifier %s", kind, previous, topic, symbol)
		}
		used[symbol] = topic
		result[topic] = symbol
	}
	return result, nil
}

func goIdentifier(value string) string {
	parts := strings.FieldsFunc(value, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		runes := []rune(part)
		if len(runes) > 0 {
			runes[0] = []rune(strings.ToUpper(string(runes[0])))[0]
		}
		b.WriteString(string(runes))
	}
	symbol := b.String()
	if symbol == "" {
		return ""
	}
	if !token.IsIdentifier(symbol) || token.Lookup(symbol).IsKeyword() {
		return ""
	}
	return symbol
}

func renderGraphGo(definition orqgraph.WorkflowDefinition, pkg string, topics []graphTopic, bindingArgs ...*GraphBindings) ([]byte, error) {
	var bindings *GraphBindings
	if len(bindingArgs) > 0 {
		bindings = bindingArgs[0]
	}
	hash, err := orqgraph.Hash(definition)
	if err != nil {
		return nil, fmt.Errorf("hash workflow graph: %w", err)
	}
	var b bytes.Buffer
	f := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	serviceTopics := make([]graphTopic, 0)
	receiveTopics := make([]graphTopic, 0)
	for _, topic := range topics {
		foundService, foundReceive := false, false
		for _, block := range definition.Blocks {
			if block.Topic == topic.value {
				foundService = foundService || block.Kind == orqgraph.BlockKindService
				foundReceive = foundReceive || block.Kind == orqgraph.BlockKindReceive
			}
		}
		if foundService {
			serviceTopics = append(serviceTopics, topic)
		}
		if foundReceive {
			receiveTopics = append(receiveTopics, topic)
		}
	}
	f("// Code generated by orqc. DO NOT EDIT.\n\npackage %s\n\n", pkg)
	f("import (\n\t\"context\"\n")
	if len(serviceTopics) > 0 {
		f("\t\"fmt\"\n")
	}
	f("\n\t\"github.com/QaraLabs/OrqFlow/packages/go/orqclient\"\n")
	if bindings != nil {
		imports := append([]GoImport(nil), bindings.Imports...)
		sort.Slice(imports, func(i, j int) bool { return imports[i].Alias < imports[j].Alias })
		for _, item := range imports {
			f("\t%s %q\n", item.Alias, item.Path)
		}
	}
	f(")\n\n")
	f("const WorkflowID = %q\n", definition.Name)
	f("const SemanticGraphHash = %q\n\n", hash)

	for _, topic := range serviceTopics {
		name := topic.symbol
		inputType, outputType := "map[string]any", "map[string]any"
		if bindings != nil {
			if binding, ok := bindings.Services[topic.value]; ok {
				inputType, outputType = binding.Input, binding.Output
			}
		}
		f("type %sHandler interface { Run(context.Context, %s) (%s, error) }\n", name, inputType, outputType)
		f("type %sHandlerFunc func(context.Context, %s) (%s, error)\n", name, inputType, outputType)
		f("func (fn %sHandlerFunc) Run(ctx context.Context, input %s) (%s, error) { return fn(ctx, input) }\n", name, inputType, outputType)
		f("func Register%sHandler(worker *orqclient.Worker, handler %sHandler) { worker.Handle(%q, orqclient.Adapt(handler.Run)) }\n\n", name, name, topic.value)
	}
	if len(serviceTopics) > 0 {
		f("type WorkerHandlers struct {\n")
		for _, topic := range serviceTopics {
			f("%s %sHandler\n", topic.symbol, topic.symbol)
		}
		f("}\n\nfunc (handlers WorkerHandlers) Register(worker *orqclient.Worker) error {\n")
		f("if worker == nil { return fmt.Errorf(\"worker is required\") }\n")
		for _, topic := range serviceTopics {
			f("if handlers.%s == nil { return fmt.Errorf(%q) }\n", topic.symbol, topic.symbol+" handler is required")
		}
		for _, topic := range serviceTopics {
			f("Register%sHandler(worker, handlers.%s)\n", topic.symbol, topic.symbol)
		}
		f("return nil\n}\n\n")
	}
	f("type WorkflowClient struct { api *orqclient.Client }\n")
	f("func NewWorkflowClient(config orqclient.Config) *WorkflowClient { return &WorkflowClient{api: orqclient.NewClient(config)} }\n")
	startType := "map[string]any"
	if bindings != nil && bindings.Start != "" {
		startType = bindings.Start
	}
	f("func (c *WorkflowClient) Start(ctx context.Context, businessKey string, variables %s) (orqclient.Request, error) { return c.api.StartRequest(ctx, WorkflowID, businessKey, variables) }\n", startType)
	if bindings != nil && bindings.Start != "" {
		f("func Start%s(ctx context.Context, baseURL, businessKey string, input %s) (orqclient.Request, error) { return orqclient.StartRequest(ctx, baseURL, WorkflowID, businessKey, input) }\n", goIdentifier(definition.Name), bindings.Start)
	}
	f("func (c *WorkflowClient) GetRequest(ctx context.Context, requestID string) (orqclient.Request, error) { return c.api.GetRequest(ctx, requestID) }\n")
	for _, topic := range receiveTopics {
		payloadType := "map[string]any"
		if bindings != nil {
			if bound, ok := bindings.Messages[topic.value]; ok {
				payloadType = bound
			}
		}
		f("func (c *WorkflowClient) Send%s(ctx context.Context, requestID, businessKey string, payload %s) (orqclient.Request, error) { return c.api.SendMessage(ctx, %q, requestID, businessKey, payload) }\n", topic.symbol, payloadType, topic.value)
		f("func (c *WorkflowClient) Publish%s(ctx context.Context, messageID, requestID, businessKey string, payload %s) (orqclient.MessageReceipt, error) { return c.api.PublishMessage(ctx, %q, orqclient.PublishMessageOptions{WorkflowID: WorkflowID, MessageID: messageID, RequestID: requestID, BusinessKey: businessKey}, payload) }\n", topic.symbol, payloadType, topic.value)
	}
	out, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("format generated graph source: %w\n%s", err, b.String())
	}
	return out, nil
}
