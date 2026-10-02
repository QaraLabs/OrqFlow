package orqgen

import (
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestGenerateGraphGoUsesExactTopicsAndVariables(t *testing.T) {
	definition := orqgraph.WorkflowDefinition{
		SchemaVersion: orqgraph.SchemaVersion,
		Semantics:     orqgraph.SemanticsBPMN,
		Name:          "ImportedProcess",
		Blocks: []orqgraph.BlockSpec{
			{ID: "start", Title: "Start", Kind: orqgraph.BlockKindStart, Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-1", From: "start", To: "service-1"}}},
			{ID: "service-1", Title: "Charge 1", Kind: orqgraph.BlockKindService, Topic: "billing.charge-card", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-2", From: "service-1", To: "service-2"}}},
			{ID: "service-2", Title: "Charge 2", Kind: orqgraph.BlockKindService, Topic: "billing.charge-card", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-3", From: "service-2", To: "receive-1"}}},
			{ID: "receive-1", Title: "Decision 1", Kind: orqgraph.BlockKindReceive, Topic: "Decision_Validated", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-4", From: "receive-1", To: "receive-2"}}},
			{ID: "receive-2", Title: "Decision 2", Kind: orqgraph.BlockKindReceive, Topic: "Decision_Validated", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-5", From: "receive-2", To: "end"}}},
			{ID: "end", Title: "End", Kind: orqgraph.BlockKindEnd, EndStatus: "terminate"},
		},
	}
	dir := t.TempDir()
	if err := GenerateGraphGo(definition, Options{OutDir: dir, Package: "imported"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "imported", "workflow.gen.go")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), path, raw, parser.AllErrors); err != nil {
		t.Fatalf("generated source does not parse: %v\n%s", err, raw)
	}
	compileGeneratedPackage(t, dir, "imported")
	source := string(raw)
	for _, expected := range []string{
		`const WorkflowID = "ImportedProcess"`,
		"const SemanticGraphHash =",
		"type BillingChargeCardHandler interface",
		`worker.Handle("billing.charge-card", orqclient.Adapt(handler.Run))`,
		`c.api.SendMessage(ctx, "Decision_Validated", requestID, businessKey, payload)`,
		"variables map[string]any",
	} {
		if !strings.Contains(source, expected) {
			t.Errorf("generated graph code missing %q:\n%s", expected, source)
		}
	}

	positionOnly := definition
	positionOnly.Blocks = append([]orqgraph.BlockSpec(nil), definition.Blocks...)
	positionOnly.Blocks[0].Position = &orqgraph.Position{X: 20, Y: 30, Width: 10, Height: 10}
	other, err := renderGraphGo(positionOnly, "imported", mustGraphTopics(t, positionOnly))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(other), extractHash(source)) {
		t.Fatal("diagram position changed semantic graph hash")
	}

	// A service and message may share an exact topic. Their distinct public
	// APIs must each be generated once and still compile together.
	sharedTopic := definition
	sharedTopic.Blocks = append([]orqgraph.BlockSpec(nil), definition.Blocks...)
	sharedTopic.Blocks[3].Topic = "billing.charge-card"
	sharedTopic.Blocks[4].Topic = "billing.charge-card"
	sharedDir := t.TempDir()
	if err := GenerateGraphGo(sharedTopic, Options{OutDir: sharedDir, Package: "shared"}); err != nil {
		t.Fatal(err)
	}
	compileGeneratedPackage(t, sharedDir, "shared")
	if err := GenerateGraphGo(sharedTopic, Options{OutDir: t.TempDir(), Package: "_"}); err == nil {
		t.Fatal("blank identifier is not a Go package name")
	}
}

func compileGeneratedPackage(t *testing.T, moduleDir, packageDir string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not resolve source path")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "../../.."))
	goMod := "module generatedcheck\n\ngo 1.26.7\n\nrequire github.com/QaraLabs/OrqFlow v0.0.0\n\nreplace github.com/QaraLabs/OrqFlow => " + repoRoot + "\n"
	if err := os.WriteFile(filepath.Join(moduleDir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "test", "./"+packageDir)
	cmd.Dir = moduleDir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated Go package does not compile: %v\n%s", err, output)
	}
}

func TestGenerateGraphGoRejectsTopicIdentifierCollisions(t *testing.T) {
	definition := orqgraph.WorkflowDefinition{SchemaVersion: orqgraph.SchemaVersion, Semantics: orqgraph.SemanticsBPMN, Name: "Process", Blocks: []orqgraph.BlockSpec{
		{ID: "start", Title: "Start", Kind: orqgraph.BlockKindStart, Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-1", From: "start", To: "one"}}},
		{ID: "one", Title: "One", Kind: orqgraph.BlockKindService, Topic: "some-topic", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-2", From: "one", To: "two"}}},
		{ID: "two", Title: "Two", Kind: orqgraph.BlockKindService, Topic: "some_topic", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-3", From: "two", To: "end"}}},
		{ID: "end", Title: "End", Kind: orqgraph.BlockKindEnd, EndStatus: "terminate"},
	}}
	err := GenerateGraphGo(definition, Options{OutDir: t.TempDir(), Package: "generated"})
	if err == nil || !strings.Contains(err.Error(), `produce the same Go identifier SomeTopic`) {
		t.Fatalf("expected deterministic topic collision error, got %v", err)
	}
}

func TestGenerateGraphGoWithoutServiceTopics(t *testing.T) {
	definition := orqgraph.WorkflowDefinition{SchemaVersion: orqgraph.SchemaVersion, Semantics: orqgraph.SemanticsBPMN, Name: "ReceiveOnly", Blocks: []orqgraph.BlockSpec{
		{ID: "start", Title: "Start", Kind: orqgraph.BlockKindStart, Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-1", From: "start", To: "receive"}}},
		{ID: "receive", Title: "Wait for reply", Kind: orqgraph.BlockKindReceive, Topic: "reply.topic", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "edge-2", From: "receive", To: "end"}}},
		{ID: "end", Title: "End", Kind: orqgraph.BlockKindEnd, EndStatus: "terminate"},
	}}
	dir := t.TempDir()
	if err := GenerateGraphGo(definition, Options{OutDir: dir, Package: "receiveonly"}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "receiveonly", "workflow.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "\"fmt\"") {
		t.Fatalf("graph without service topics imports fmt:\n%s", raw)
	}
	compileGeneratedPackage(t, dir, "receiveonly")
}

func TestGenerateGraphGoWithExplicitBindings(t *testing.T) {
	definition := orqgraph.WorkflowDefinition{SchemaVersion: orqgraph.SchemaVersion, Semantics: orqgraph.SemanticsBPMN, Name: "TypedFlow", Entry: orqgraph.EntrySpec{}, Blocks: []orqgraph.BlockSpec{
		{ID: "start", Title: "Start", Kind: orqgraph.BlockKindStart, Outgoing: []orqgraph.FlowEdgeSpec{{ID: "e1", From: "start", To: "service"}}},
		{ID: "service", Title: "Service", Kind: orqgraph.BlockKindService, Topic: "charge-card", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "e2", From: "service", To: "receive"}}},
		{ID: "receive", Title: "Receive", Kind: orqgraph.BlockKindReceive, Topic: "approval-result", Outgoing: []orqgraph.FlowEdgeSpec{{ID: "e3", From: "receive", To: "end"}}},
		{ID: "end", Title: "End", Kind: orqgraph.BlockKindEnd, EndStatus: "token"},
	}}
	bindings := &GraphBindings{Imports: []GoImport{{Path: "net/http", Alias: "http"}}, Start: "http.Request", Services: map[string]ServiceBinding{"charge-card": {Input: "http.Request", Output: "http.Response"}}, Messages: map[string]string{"approval-result": "http.Response"}}
	dir := t.TempDir()
	if err := GenerateGraphGoWithBindings(definition, Options{OutDir: dir, Package: "typed"}, bindings); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "typed", "workflow.gen.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Run(context.Context, http.Request) (http.Response, error)", "Start(ctx context.Context, businessKey string, variables http.Request)", "SendApprovalResult(ctx context.Context, requestID, businessKey string, payload http.Response)", "PublishApprovalResult(ctx context.Context, messageID, requestID, businessKey string, payload http.Response)", "func StartTypedFlow"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("missing %q:\n%s", want, raw)
		}
	}
	compileGeneratedPackage(t, dir, "typed")
	partial := &GraphBindings{Imports: []GoImport{{Path: "net/http", Alias: "http"}}, Services: map[string]ServiceBinding{"charge-card": {Input: "http.Request", Output: "http.Response"}}}
	if err := GenerateGraphGoWithBindings(definition, Options{OutDir: t.TempDir()}, partial); err != nil {
		t.Fatal(err)
	}
}

func TestGraphBindingsRejectInvalidMappings(t *testing.T) {
	definition := orqgraph.WorkflowDefinition{Name: "Flow", Blocks: []orqgraph.BlockSpec{{Kind: orqgraph.BlockKindService, Topic: "charge-card"}, {Kind: orqgraph.BlockKindReceive, Topic: "approval-result"}}}
	base := GraphBindings{Imports: []GoImport{{Path: "net/http", Alias: "http"}}}
	tests := []struct {
		name   string
		mutate func(*GraphBindings)
	}{
		{"unknown service", func(b *GraphBindings) {
			b.Services = map[string]ServiceBinding{"missing": {Input: "http.Request", Output: "http.Response"}}
		}},
		{"partial service DTO", func(b *GraphBindings) { b.Services = map[string]ServiceBinding{"charge-card": {Input: "http.Request"}} }},
		{"unknown message", func(b *GraphBindings) { b.Messages = map[string]string{"missing": "http.Response"} }},
		{"unknown alias", func(b *GraphBindings) { b.Start = "dto.Request" }},
		{"unqualified type", func(b *GraphBindings) { b.Start = "Request" }},
		{"unexported type", func(b *GraphBindings) { b.Start = "http.request" }},
		{"invalid selector member", func(b *GraphBindings) { b.Start = "http.Request[]" }},
		{"reserved alias", func(b *GraphBindings) { b.Imports = []GoImport{{Path: "net/http", Alias: "context"}} }},
		{"generated collision", func(b *GraphBindings) {
			b.Imports = []GoImport{{Path: "net/http", Alias: "WorkflowClient"}}
			b.Start = "WorkflowClient.Request"
		}},
		{"generated publish collision", func(b *GraphBindings) {
			b.Imports = []GoImport{{Path: "net/http", Alias: "PublishApprovalResult"}}
			b.Start = "PublishApprovalResult.Request"
		}},
		{"duplicate alias", func(b *GraphBindings) {
			b.Imports = append(b.Imports, GoImport{Path: "encoding/json", Alias: "http"})
			b.Start = "http.Request"
		}},
		{"duplicate path", func(b *GraphBindings) {
			b.Imports = append(b.Imports, GoImport{Path: "net/http", Alias: "other"})
			b.Start = "http.Request"
		}},
		{"unused import", func(b *GraphBindings) { b.Imports = append(b.Imports, GoImport{Path: "encoding/json", Alias: "json"}) }},
		{"invalid import path", func(b *GraphBindings) { b.Imports = []GoImport{{Path: "../escape", Alias: "dto"}} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			value := base
			value.Imports = append([]GoImport(nil), base.Imports...)
			tt.mutate(&value)
			if err := validateGraphBindings(definition, value); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func mustGraphTopics(t *testing.T, definition orqgraph.WorkflowDefinition) []graphTopic {
	t.Helper()
	topics, err := graphTopics(definition)
	if err != nil {
		t.Fatal(err)
	}
	return topics
}

func extractHash(source string) string {
	const prefix = `const SemanticGraphHash = "`
	start := strings.Index(source, prefix)
	if start < 0 {
		return ""
	}
	start += len(prefix)
	end := strings.IndexByte(source[start:], '"')
	if end < 0 {
		return ""
	}
	return source[start : start+end]
}
