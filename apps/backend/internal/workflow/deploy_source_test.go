package workflow

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDefinitionGitSourceFetchesCommittedOrqFile(t *testing.T) {
	repo := t.TempDir()
	runGit(t, repo, "init")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "Test User")
	writeDeployWorkflow(t, filepath.Join(repo, "flows", "orders.orq"))
	runGit(t, repo, "add", "flows/orders.orq")
	runGit(t, repo, "commit", "-m", "add workflow")
	commit := gitOut(t, repo, "rev-parse", "HEAD")

	definition, sourceContract, meta, err := LoadDefinitionGitSource(context.Background(), DeploymentSource{
		Type:       "git",
		Remote:     repo,
		CommitHash: commit,
		Branch:     "master",
		Path:       "flows/orders.orq",
	})
	if err != nil {
		t.Fatal(err)
	}
	if definition.Name != "DeployFlow" || !strings.Contains(sourceContract, "DeployCommand") {
		t.Fatalf("unexpected loaded definition=%+v source=%s", definition, sourceContract)
	}
	if meta.CommitHash != commit || meta.ShortCommitHash != commit[:8] || !strings.Contains(meta.SourceRef, "flows/orders.orq") {
		t.Fatalf("unexpected source metadata: %+v", meta)
	}
}

func TestLoadDefinitionLocalSourceParsesInlineContent(t *testing.T) {
	raw := deployWorkflowContent()
	definition, sourceContract, meta, err := LoadDefinitionLocalSource(DeploymentSource{
		Type:    "local",
		Path:    "flows/orders.orq",
		Content: string(raw),
	})
	if err != nil {
		t.Fatal(err)
	}
	if definition.Name != "DeployFlow" || !strings.Contains(sourceContract, "DeployCommand") {
		t.Fatalf("unexpected loaded definition=%+v source=%s", definition, sourceContract)
	}
	if !strings.HasPrefix(meta.CommitHash, SourcePrefixLocal) || meta.ShortCommitHash != ShortCommit(meta.CommitHash) || meta.SourceRef != SourcePrefixLocal+"flows/orders.orq" || meta.SourceGraph[0].Ref != "flows/orders.orq" {
		t.Fatalf("unexpected source metadata: %+v", meta)
	}
}

func TestLoadDefinitionLocalSourceResolvesImportsFromSourcePath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("steps.orq", []byte(`syntax = "orq/v1";
package imported.v1;

backends {
  order @default
}

command ImportedInput {
  id: string = 1
}

cube ImportedCube {
  input ImportedInput
  output ImportedInput
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	root := `syntax = "orq/v1";
package root.v1;

import "steps.orq" steps

backends {
  orders = order @default
}

receiver CreateOrderReceiver {
  accepts steps.ImportedInput
}

flow DeployFlow {
  start CreateOrderReceiver -> validate
  call validate steps.ImportedCube
}
`

	definition, sourceContract, meta, err := LoadDefinitionLocalSource(DeploymentSource{
		Type:    "local",
		Path:    "workflow.orq",
		Content: root,
	})
	if err != nil {
		t.Fatal(err)
	}
	if definition.Name != "DeployFlow" || !strings.Contains(sourceContract, `import "steps.orq" steps`) {
		t.Fatalf("unexpected loaded definition=%+v source=%s", definition, sourceContract)
	}
	if len(definition.Blocks) < 2 || definition.Blocks[1].Title != "steps.ImportedCube" {
		t.Fatalf("expected imported cube block, got %+v", definition.Blocks)
	}
	if meta.SourceRef != SourcePrefixLocal+"workflow.orq" || len(meta.SourceGraph) != 2 {
		t.Fatalf("unexpected source metadata: %+v", meta)
	}
}

func TestLoadDefinitionDeploymentSourceDispatchesLocalAndGitDefaults(t *testing.T) {
	definition, sourceContract, meta, err := LoadDefinitionDeploymentSource(context.Background(), DeploymentSource{
		Type:    "local",
		Path:    "flows/orders.orq",
		Content: string(deployWorkflowContent()),
	})
	if err != nil {
		t.Fatal(err)
	}
	if definition.Name != "DeployFlow" || !strings.Contains(sourceContract, "DeployCommand") || meta.SourceRef != SourcePrefixLocal+"flows/orders.orq" {
		t.Fatalf("unexpected local dispatch result definition=%+v source=%q meta=%+v", definition, sourceContract, meta)
	}

	_, _, _, err = LoadDefinitionDeploymentSource(context.Background(), DeploymentSource{Path: "flows/orders.orq"})
	if err == nil || !strings.Contains(err.Error(), "deployment source remote is required") {
		t.Fatalf("expected blank type to default to git validation, got %v", err)
	}

	_, _, _, err = LoadDefinitionDeploymentSource(context.Background(), DeploymentSource{Type: "database"})
	if err == nil || !strings.Contains(err.Error(), `unsupported deployment source type "database"`) {
		t.Fatalf("expected unsupported type error, got %v", err)
	}
}

func TestLoadDefinitionLocalSourceRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name    string
		source  DeploymentSource
		wantErr string
	}{
		{name: "missing path", source: DeploymentSource{Type: "local", Content: string(deployWorkflowContent())}, wantErr: "deployment source path is required"},
		{name: "non orq path", source: DeploymentSource{Type: "local", Path: "workflow.yaml", Content: string(deployWorkflowContent())}, wantErr: "deployment source path must point to a .orq file"},
		{name: "missing content", source: DeploymentSource{Type: "local", Path: "workflow.orq"}, wantErr: "deployment source content is required"},
		{name: "invalid content", source: DeploymentSource{Type: "local", Path: "workflow.orq", Content: "not orq"}, wantErr: "invalid top-level statement"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, err := LoadDefinitionLocalSource(tt.source)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadDefinitionLocalSource() error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadDefinitionGitSourceRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name    string
		source  DeploymentSource
		wantErr string
	}{
		{name: "unsupported type", source: DeploymentSource{Type: "local"}, wantErr: `unsupported deployment source type "local"`},
		{name: "missing remote", source: DeploymentSource{Type: "git", CommitHash: "abc", Path: "workflow.orq"}, wantErr: "deployment source remote is required"},
		{name: "missing commit", source: DeploymentSource{Type: "git", Remote: "repo", Path: "workflow.orq"}, wantErr: "deployment source commitHash is required"},
		{name: "missing path", source: DeploymentSource{Type: "git", Remote: "repo", CommitHash: "abc"}, wantErr: "deployment source path is required"},
		{name: "non orq path", source: DeploymentSource{Type: "git", Remote: "repo", CommitHash: "abc", Path: "workflow.yaml"}, wantErr: "deployment source path must point to a .orq file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, err := LoadDefinitionGitSource(context.Background(), tt.source)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("LoadDefinitionGitSource() error = %v, want substring %q", err, tt.wantErr)
			}
		})
	}
}

func writeDeployWorkflow(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, deployWorkflowContent(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func deployWorkflowContent() []byte {
	return []byte(`syntax = "orq/v1";
package deploy.test.v1;
option go_package = "github.com/acme/deploy/testv1;testv1";

command DeployCommand {
  id: string = 1;
}

receiver DeployReceiver {
  accepts DeployCommand;
  returns DeployCommand;
}

flow DeployFlow {
  start DeployReceiver -> done;
  end ok done returns start.output;
}
`)
}

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}
