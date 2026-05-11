package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

func newDeployCommand() *cobra.Command {
	var (
		url          string
		token        string
		remoteName   string
		sourceRemote string
		local        bool
	)

	cmd := &cobra.Command{
		Use:   "deploy [workflow.orq]",
		Short: "Deploy a committed .orq workflow to a running OrqFlow API",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_ = godotenv.Load()
			var request workflow.CreateDeploymentInput
			var err error
			if local {
				request, err = deploymentRequestFromLocal(cmd.Context(), args)
			} else {
				request, err = deploymentRequestFromGit(cmd.Context(), args, remoteName, sourceRemote)
			}
			if err != nil {
				return err
			}
			baseURL := strings.TrimRight(firstNonEmpty(url, os.Getenv("ORQFLOW_URL"), os.Getenv("ORQFLOW_API"), "http://127.0.0.1:17400"), "/")
			deployToken := firstNonEmpty(token, os.Getenv("ORQFLOW_TOKEN"), os.Getenv("ORQFLOW_DEPLOY_TOKEN"))
			deployment, err := postDeployment(cmd.Context(), baseURL, deployToken, request)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Deployed %s as %s\n", deploymentSourceLabel(request.Source), deployment.Snapshot.ShortCommitHash)
			return nil
		},
	}
	cmd.Flags().StringVar(&url, "url", "", "OrqFlow API URL (default ORQFLOW_URL, ORQFLOW_API, or http://127.0.0.1:17400)")
	cmd.Flags().StringVar(&token, "token", "", "deployment bearer token (default ORQFLOW_TOKEN or ORQFLOW_DEPLOY_TOKEN)")
	cmd.Flags().StringVar(&remoteName, "remote", "origin", "git remote name")
	cmd.Flags().StringVar(&sourceRemote, "source", "", "override git remote URL sent to the OrqFlow server")
	cmd.Flags().BoolVar(&local, "local", false, "deploy current local workflow file content without requiring a clean git commit")
	return cmd
}

func deploymentRequestFromLocal(ctx context.Context, args []string) (workflow.CreateDeploymentInput, error) {
	workflowPath := ""
	readPath := ""
	if len(args) > 0 {
		workflowPath = args[0]
		absPath, err := filepath.Abs(workflowPath)
		if err != nil {
			return workflow.CreateDeploymentInput{}, err
		}
		readPath = absPath
	} else {
		root, err := gitOutputContext(ctx, "", "rev-parse", "--show-toplevel")
		if err != nil {
			return workflow.CreateDeploymentInput{}, err
		}
		workflowPath, err = discoverSingleOrqFile(ctx, root)
		if err != nil {
			return workflow.CreateDeploymentInput{}, err
		}
		readPath = filepath.Join(root, filepath.FromSlash(workflowPath))
	}
	if !strings.HasSuffix(strings.ToLower(workflowPath), ".orq") {
		return workflow.CreateDeploymentInput{}, fmt.Errorf("workflow path must point to a .orq file")
	}
	content, err := os.ReadFile(readPath)
	if err != nil {
		return workflow.CreateDeploymentInput{}, err
	}
	path := filepath.ToSlash(workflowPath)
	return workflow.CreateDeploymentInput{
		Activate: true,
		Source: workflow.DeploymentSource{
			Type:    "local",
			Path:    path,
			Content: string(content),
		},
		Actor: deployActor(),
	}, nil
}

func deploymentSourceLabel(source workflow.DeploymentSource) string {
	if source.Type == "local" {
		return workflow.SourcePrefixLocal + source.Path
	}
	return fmt.Sprintf("%s@%s:%s", source.Remote, source.ShortCommitHash, source.Path)
}

func deploymentRequestFromGit(ctx context.Context, args []string, remoteName string, sourceRemote string) (workflow.CreateDeploymentInput, error) {
	root, err := gitOutputContext(ctx, "", "rev-parse", "--show-toplevel")
	if err != nil {
		return workflow.CreateDeploymentInput{}, err
	}
	workflowPath := ""
	explicitPath := len(args) > 0
	if len(args) > 0 {
		workflowPath = args[0]
	} else {
		workflowPath, err = discoverSingleOrqFile(ctx, root)
		if err != nil {
			return workflow.CreateDeploymentInput{}, err
		}
	}
	absPath := workflowPath
	if !filepath.IsAbs(absPath) {
		if explicitPath {
			absPath, err = filepath.Abs(workflowPath)
			if err != nil {
				return workflow.CreateDeploymentInput{}, err
			}
		} else {
			absPath = filepath.Join(root, workflowPath)
		}
	}
	relPath, err := filepath.Rel(root, absPath)
	if err != nil {
		return workflow.CreateDeploymentInput{}, err
	}
	relPath = filepath.ToSlash(relPath)
	if strings.HasPrefix(relPath, "../") || relPath == ".." {
		return workflow.CreateDeploymentInput{}, fmt.Errorf("workflow path %q is outside git repository", workflowPath)
	}
	if !strings.HasSuffix(strings.ToLower(relPath), ".orq") {
		return workflow.CreateDeploymentInput{}, fmt.Errorf("workflow path must point to a .orq file")
	}
	if err := ensureTrackedClean(ctx, root, relPath); err != nil {
		return workflow.CreateDeploymentInput{}, err
	}
	remote := sourceRemote
	if remote == "" {
		remote, err = gitOutputContext(ctx, root, "remote", "get-url", remoteName)
		if err != nil {
			return workflow.CreateDeploymentInput{}, err
		}
	}
	commitHash, err := gitOutputContext(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return workflow.CreateDeploymentInput{}, err
	}
	branch := ciBranch()
	if branch == "" {
		branch, _ = gitOutputContext(ctx, root, "branch", "--show-current")
	}
	return workflow.CreateDeploymentInput{
		Activate: true,
		Source: workflow.DeploymentSource{
			Type:            "git",
			Remote:          remote,
			CommitHash:      commitHash,
			ShortCommitHash: workflow.ShortCommit(commitHash),
			Branch:          branch,
			Path:            relPath,
		},
		CI:    ciMetadata(),
		Actor: deployActor(),
	}, nil
}

func discoverSingleOrqFile(ctx context.Context, root string) (string, error) {
	out, err := gitOutputContext(ctx, root, "ls-files", "*.orq")
	if err != nil {
		return "", err
	}
	files := splitLines(out)
	if len(files) == 0 {
		return "", fmt.Errorf("no tracked .orq files found; pass one explicitly: orqflow deploy path/to/workflow.orq")
	}
	if len(files) > 1 {
		return "", fmt.Errorf("multiple tracked .orq files found; pass one explicitly: %s", strings.Join(files, ", "))
	}
	return files[0], nil
}

func ensureTrackedClean(ctx context.Context, root string, relPath string) error {
	if _, err := gitOutputContext(ctx, root, "ls-files", "--error-unmatch", relPath); err != nil {
		return fmt.Errorf("%s is not tracked by git", relPath)
	}
	status, err := gitOutputContext(ctx, root, "status", "--porcelain", "--", relPath)
	if err != nil {
		return err
	}
	if strings.TrimSpace(status) != "" {
		return fmt.Errorf("%s has uncommitted changes; commit it before deploy", relPath)
	}
	return nil
}

func postDeployment(ctx context.Context, baseURL string, token string, input workflow.CreateDeploymentInput) (workflow.WorkflowDeployment, error) {
	raw, err := json.Marshal(input)
	if err != nil {
		return workflow.WorkflowDeployment{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/deployments", bytes.NewReader(raw))
	if err != nil {
		return workflow.WorkflowDeployment{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return workflow.WorkflowDeployment{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return workflow.WorkflowDeployment{}, fmt.Errorf("deploy failed with %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	var deployment workflow.WorkflowDeployment
	if err := json.NewDecoder(resp.Body).Decode(&deployment); err != nil {
		return workflow.WorkflowDeployment{}, err
	}
	return deployment, nil
}

func gitOutputContext(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return strings.TrimSpace(string(out)), nil
}

func splitLines(out string) []string {
	lines := make([]string, 0)
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func ciBranch() string {
	for _, key := range []string{"GITHUB_HEAD_REF", "GITHUB_REF_NAME", "CI_COMMIT_REF_NAME", "FORGEJO_REF_NAME", "GITEA_REF_NAME"} {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return ""
}

func ciMetadata() workflow.DeploymentCI {
	switch {
	case os.Getenv("GITHUB_ACTIONS") == "true":
		return workflow.DeploymentCI{Provider: "github-actions", RunID: os.Getenv("GITHUB_RUN_ID"), RunURL: githubRunURL(), Job: os.Getenv("GITHUB_JOB")}
	case os.Getenv("GITLAB_CI") == "true":
		return workflow.DeploymentCI{Provider: "gitlab-ci", RunID: os.Getenv("CI_PIPELINE_ID"), RunURL: os.Getenv("CI_PIPELINE_URL"), Job: os.Getenv("CI_JOB_NAME")}
	case os.Getenv("FORGEJO_ACTIONS") == "true" || os.Getenv("GITEA_ACTIONS") == "true":
		return workflow.DeploymentCI{Provider: "forgejo-actions", RunID: os.Getenv("GITHUB_RUN_ID"), RunURL: githubRunURL(), Job: os.Getenv("GITHUB_JOB")}
	default:
		return workflow.DeploymentCI{}
	}
}

func githubRunURL() string {
	if os.Getenv("GITHUB_SERVER_URL") == "" || os.Getenv("GITHUB_REPOSITORY") == "" || os.Getenv("GITHUB_RUN_ID") == "" {
		return ""
	}
	return os.Getenv("GITHUB_SERVER_URL") + "/" + os.Getenv("GITHUB_REPOSITORY") + "/actions/runs/" + os.Getenv("GITHUB_RUN_ID")
}

func deployActor() string {
	for _, key := range []string{"GITHUB_ACTOR", "GITLAB_USER_LOGIN", "FORGEJO_ACTOR", "GITEA_ACTOR", "USER"} {
		if value := os.Getenv(key); value != "" {
			return value
		}
	}
	return ""
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
