package workflow

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoverageFetchDeploymentCommitBranchFallback(t *testing.T) {
	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	working := filepath.Join(root, "working")
	if err := os.Mkdir(working, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "init", "--bare", remote)
	runGit(t, working, "init", "-b", "main")
	runGit(t, working, "config", "user.email", "test@example.com")
	runGit(t, working, "config", "user.name", "Coverage Test")
	if err := os.WriteFile(filepath.Join(working, "tracked.txt"), []byte("commit exists"), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, working, "add", "tracked.txt")
	runGit(t, working, "commit", "-m", "branch target")
	commit := gitOut(t, working, "rev-parse", "HEAD")
	runGit(t, working, "remote", "add", "origin", remote)
	runGit(t, working, "push", "origin", "main")

	fetchDir := filepath.Join(root, "fetch")
	if err := os.Mkdir(fetchDir, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, fetchDir, "init")
	runGit(t, fetchDir, "remote", "add", "origin", remote)

	// A bogus exact revision makes the shallow revision fetch fail; fetching
	// the branch then reaches the explicit not-found validation path.
	err := fetchDeploymentCommit(context.Background(), fetchDir, DeploymentSource{Remote: remote, CommitHash: strings.Repeat("f", 40), Branch: "main"})
	if err == nil || !strings.Contains(err.Error(), "was not found after fetching branch main") {
		t.Fatalf("fallback should report unavailable revision, got %v", err)
	}

	// Explicitly verify the branch fallback does not hide absent branch names.
	err = fetchDeploymentCommit(context.Background(), fetchDir, DeploymentSource{Remote: remote, CommitHash: strings.Repeat("e", 40), Branch: "missing-branch"})
	if err == nil || !strings.Contains(err.Error(), "git fetch") {
		t.Fatalf("missing fallback branch error=%v", err)
	}

	// Directly fetch by the branch's real revision remains the fast path.
	if err := fetchDeploymentCommit(context.Background(), fetchDir, DeploymentSource{Remote: remote, CommitHash: commit, Branch: "main"}); err != nil {
		t.Fatalf("exact commit fetch failed: %v", err)
	}
	if err := fetchDeploymentCommit(context.Background(), fetchDir, DeploymentSource{Remote: remote, CommitHash: strings.Repeat("d", 40)}); err == nil || !strings.Contains(err.Error(), "no branch fallback") {
		t.Fatalf("missing-branch fallback error=%v", err)
	}
}

func TestCoverageLoadDefinitionGitSourceContextAndCheckoutFailures(t *testing.T) {
	if _, _, _, err := LoadDefinitionGitSource(context.Background(), DeploymentSource{Type: "git", Remote: "missing://remote", CommitHash: strings.Repeat("f", 40), Path: "flow.orq"}); err == nil || !strings.Contains(err.Error(), "no branch fallback") {
		t.Fatalf("expected fetch failure to retain git command context, got %v", err)
	}

	repo := t.TempDir()
	runGit(t, repo, "init")
	runGit(t, repo, "config", "user.email", "test@example.com")
	runGit(t, repo, "config", "user.name", "Coverage Test")
	writeDeployWorkflow(t, filepath.Join(repo, "flow.orq"))
	runGit(t, repo, "add", "flow.orq")
	runGit(t, repo, "commit", "-m", "workflow")
	commit := gitOut(t, repo, "rev-parse", "HEAD")
	if _, _, _, err := LoadDefinitionGitSource(context.Background(), DeploymentSource{Type: "git", Remote: repo, CommitHash: commit, Path: "missing.orq"}); err == nil {
		t.Fatal("missing workflow file after checkout should fail")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, _, err := LoadDefinitionGitSource(cancelled, DeploymentSource{Type: "git", Remote: repo, CommitHash: commit, Path: "flow.orq"}); err == nil {
		t.Fatal("cancelled Git load should fail")
	}
}
