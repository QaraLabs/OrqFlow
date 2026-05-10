package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func TestLoadDefinitionFileWithMetadataUsesResolvedSourceGraph(t *testing.T) {
	dir := t.TempDir()
	sharedPath := filepath.Join(dir, "shared.orq")
	if err := os.WriteFile(sharedPath, []byte(`syntax = "orq/v1";
package shared.v1;

command SharedCommand {
  id: string = 1;
}

receiver SharedReceiver {
  accepts SharedCommand;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	rootPath := filepath.Join(dir, "root.orq")
	if err := os.WriteFile(rootPath, []byte(`syntax = "orq/v1";
package root.v1;
import "shared.orq" shared;

flow RootFlow {
  receive shared.SharedReceiver;
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	definition, sourceContract, meta, err := LoadDefinitionFileWithMetadata(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if definition.Name != "RootFlow" || !strings.Contains(sourceContract, `import "shared.orq" shared`) {
		t.Fatalf("unexpected definition=%+v source=%q", definition, sourceContract)
	}
	if len(meta.SourceGraph) != 2 || meta.CommitHash != "graph:"+meta.SourceGraphHash || meta.ShortCommitHash != shortCommit(meta.CommitHash) {
		t.Fatalf("unexpected graph metadata: %+v", meta)
	}
	if meta.SourceGraph[0].Ref != rootPath || meta.SourceGraph[1].Ref != sharedPath {
		t.Fatalf("unexpected source graph refs: %+v", meta.SourceGraph)
	}
}

func TestLoadDefinitionFileWithMetadataReturnsMetadataOnResolveError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "broken.orq")
	content := []byte(`syntax = "orq/v1";
package broken.v1;
import "missing.orq" missing;
`)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	_, sourceContract, meta, err := LoadDefinitionFileWithMetadata(path)
	if err == nil {
		t.Fatal("expected missing import error")
	}
	if sourceContract != string(content) {
		t.Fatalf("unexpected source contract %q", sourceContract)
	}
	if meta.SourceRef != path || meta.SourceGraph[0].Ref != path || meta.CommitHash == "" {
		t.Fatalf("expected file metadata despite resolve error, got %+v", meta)
	}
}

func TestSourceMetadataForFileNonGitAndDirtyGitFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workflow.orq")
	content := []byte("syntax = \"orq/v1\";\n")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	nonGitMeta := SourceMetadataForFile(path, content)
	if nonGitMeta.SourceRef != path || nonGitMeta.SourceGraph[0].Ref != path || !strings.HasPrefix(nonGitMeta.CommitHash, "local:") {
		t.Fatalf("unexpected non-git metadata: %+v", nonGitMeta)
	}

	repo := t.TempDir()
	runGit(t, repo, "init")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "Test User")
	gitPath := filepath.Join(repo, "workflow.orq")
	if err := os.WriteFile(gitPath, content, 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "add", "workflow.orq")
	runGit(t, repo, "commit", "-m", "add workflow")
	cleanMeta := SourceMetadataForFile(gitPath, content)
	if cleanMeta.SourceRef != "workflow.orq" || cleanMeta.CommitHash == "" || cleanMeta.ShortCommitHash != cleanMeta.CommitHash[:8] {
		t.Fatalf("unexpected clean git metadata: %+v", cleanMeta)
	}
	if err := os.WriteFile(gitPath, append(content, []byte("// dirty\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	dirtyMeta := SourceMetadataForFile(gitPath, content)
	if dirtyMeta.SourceRef != "workflow.orq" || !strings.HasPrefix(dirtyMeta.CommitHash, "local:") {
		t.Fatalf("unexpected dirty git metadata: %+v", dirtyMeta)
	}
}

func TestSourceMetadataHelpersCoverEmptyGraphAndShortCommits(t *testing.T) {
	meta := SourceMetadataForResolvedFiles("workflow.orq", nil)
	if meta.SourceRef != "local" || len(meta.SourceGraph) != 1 || meta.SourceGraph[0].Ref != "local" {
		t.Fatalf("unexpected empty graph metadata: %+v", meta)
	}

	contentMeta := SourceMetadataForContent([]byte("abc"))
	if contentMeta.ShortCommitHash != contentMeta.CommitHash[:len("local:")+8] {
		t.Fatalf("unexpected local short commit metadata: %+v", contentMeta)
	}
	if shortCommit("abc123") != "abc123" || shortCommit("1234567890") != "12345678" || shortCommit("local:1234567890") != "local:12345678" {
		t.Fatalf("unexpected shortCommit results")
	}
}

func TestSourceMetadataForResolvedSingleFileKeepsFileCommit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workflow.orq")
	content := []byte("syntax = \"orq/v1\";\n")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	meta := SourceMetadataForResolvedFiles(path, []orqcontract.ResolvedFile{{Ref: path, Content: content}})
	if meta.CommitHash != SourceMetadataForFile(path, content).CommitHash || meta.SourceGraphHash == "" || meta.SourceGraph[0].Ref != path {
		t.Fatalf("unexpected single-file resolved metadata: %+v", meta)
	}
}
