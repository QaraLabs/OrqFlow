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
	if !strings.HasPrefix(meta.CommitHash, "local:") || meta.SourceRef != "local:flows/orders.orq" || meta.SourceGraph[0].Ref != "flows/orders.orq" {
		t.Fatalf("unexpected source metadata: %+v", meta)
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
  receive DeployReceiver;
  returns start.output;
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
