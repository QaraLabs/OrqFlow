package workflow

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func nativeGraph(t *testing.T) []byte {
	t.Helper()
	data, err := orqgraph.Canonical(orqgraph.WorkflowDefinition{
		SchemaVersion: orqgraph.SchemaVersion, Semantics: orqgraph.SemanticsBPMN, Name: "Native",
		Blocks: []orqgraph.BlockSpec{
			{ID: "start", Title: "Start", Kind: BlockKindStart, Outgoing: []FlowEdgeSpec{{ID: "edge", From: "start", To: "end"}}},
			{ID: "end", Title: "End", Kind: BlockKindEnd, EndStatus: "token"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNativeGraphLoadAndDeployUseTheSameIdentity(t *testing.T) {
	data := nativeGraph(t)
	path := filepath.Join(t.TempDir(), "workflow.orq.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	file, _, fileMeta, err := LoadDefinitionFileWithMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	local, _, localMeta, err := LoadDefinitionLocalSource(DeploymentSource{Path: "renamed.orq.json", Content: string(data)})
	if err != nil {
		t.Fatal(err)
	}
	inline, _, err := LoadDefinitionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	if file.Name != local.Name || local.Name != inline.Name || fileMeta.SourceGraphHash != localMeta.SourceGraphHash {
		t.Fatalf("native identity depends on source path: %v %v", fileMeta, localMeta)
	}
}

func TestGraphSnapshotIdentityIncludesPresentation(t *testing.T) {
	definition, err := orqgraph.Parse(nativeGraph(t))
	if err != nil {
		t.Fatal(err)
	}
	changed := definition
	changed.Blocks = append([]orqgraph.BlockSpec(nil), definition.Blocks...)
	changed.Blocks[0].Title = "Renamed start"
	semanticBefore, err := orqgraph.Hash(definition)
	if err != nil {
		t.Fatal(err)
	}
	semanticAfter, err := orqgraph.Hash(changed)
	if err != nil {
		t.Fatal(err)
	}
	if semanticBefore != semanticAfter {
		t.Fatal("presentation change altered semantic identity")
	}
	before, err := graphSourceMetadata("flow.orq.json", nil, definition)
	if err != nil {
		t.Fatal(err)
	}
	after, err := graphSourceMetadata("flow.orq.json", nil, changed)
	if err != nil {
		t.Fatal(err)
	}
	if before.SourceGraphHash == after.SourceGraphHash {
		t.Fatal("presentation-only deployment reused an immutable snapshot ID")
	}
}

func TestGitNativeGraphDeploy(t *testing.T) {
	repo := t.TempDir()
	runGit(t, repo, "init")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "Test User")
	if err := os.WriteFile(filepath.Join(repo, "process.orq.json"), nativeGraph(t), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "process.orq.json")
	runGit(t, repo, "commit", "-m", "graph")
	commit := gitOut(t, repo, "rev-parse", "HEAD")
	graph, _, meta, err := LoadDefinitionGitSource(context.Background(), DeploymentSource{Type: "git", Remote: repo, CommitHash: commit, Path: "process.orq.json"})
	if err != nil {
		t.Fatal(err)
	}
	if graph.Name != "Native" || meta.CommitHash != commit {
		t.Fatalf("incorrect Git deployment: %+v %+v", graph, meta)
	}
}

func TestGraphLoadRejectsMalformedSource(t *testing.T) {
	for _, source := range []string{`{"schemaVersion":"future"}`, `<definitions/>`} {
		if _, _, err := LoadDefinitionBytes([]byte(source)); err == nil {
			t.Fatalf("accepted %s", source)
		}
	}
	for _, path := range []string{"a.orq", "a.orq.json", "a.bpmn", "a.BPMN2"} {
		if !IsWorkflowPath(path) {
			t.Fatalf("not a workflow path: %s", path)
		}
	}
	if IsWorkflowPath("a.json") || IsWorkflowPath("a.go") {
		t.Fatal("accepted arbitrary source file")
	}
}
