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

	"github.com/QaraLabs/OrqFlow/apps/backend/internal/config"
	"github.com/QaraLabs/OrqFlow/apps/backend/internal/workflow"
	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
	"github.com/spf13/cobra"
)

type deployContext struct {
	BaseURL      string
	Token        string
	RemoteName   string
	SourceRemote string
	Local        bool
	Actor        string
	Branch       string
	CI           workflow.DeploymentCI
}

func newDeployCommand() *cobra.Command {
	var url, token, remoteName, sourceRemote string
	var local bool
	cmd := &cobra.Command{
		Use:   "deploy <workflow.orq>...",
		Short: "Deploy workflows from .orq, .orq.json, or BPMN sources",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			deployCfg, err := loadDeployContext(url, token, remoteName, sourceRemote, local)
			if err != nil {
				return err
			}
			workflowPaths := make(map[string]string, len(args))
			for _, path := range args {
				workflowID, err := prevalidateDeploymentFile(path)
				if err != nil {
					return err
				}
				if previous := workflowPaths[workflowID]; previous != "" {
					return fmt.Errorf("duplicate workflow ID %q in %s and %s", workflowID, previous, path)
				}
				workflowPaths[workflowID] = path
			}
			requests := make([]workflow.CreateDeploymentInput, 0, len(args))
			for _, path := range args {
				var request workflow.CreateDeploymentInput
				if deployCfg.Local {
					request, err = deploymentRequestFromLocal(ctx, []string{path}, deployCfg.Actor)
				} else {
					request, err = deploymentRequestFromGit(ctx, []string{path}, deployCfg)
				}
				if err != nil {
					return err
				}
				requests = append(requests, request)
			}
			for _, request := range requests {
				deployment, err := postDeployment(ctx, deployCfg.BaseURL, deployCfg.Token, request)
				if err != nil {
					return err
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Deployed %s as %s\n", deploymentSourceLabel(request.Source), deployment.Snapshot.ShortCommitHash); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&url, "url", "", "OrqFlow API URL (default ORQFLOW_URL, ORQFLOW_API, or http://127.0.0.1:17400)")
	cmd.Flags().StringVar(&token, "token", "", "deployment bearer token (default ORQFLOW_TOKEN, ORQFLOW_CONTROL_TOKEN, or ORQFLOW_DEPLOY_TOKEN)")
	cmd.Flags().StringVar(&remoteName, "remote", "origin", "git remote name")
	cmd.Flags().StringVar(&sourceRemote, "source", "", "override git remote URL sent to the OrqFlow server")
	cmd.Flags().BoolVar(&local, "local", false, "deploy current local workflow file content without requiring a clean git commit")
	return cmd
}

func runDeploy(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	return executeCommand(newDeployCommand(), ctx, args, stdout, stderr)
}

func prevalidateDeploymentFile(path string) (string, error) {
	if !workflow.IsGraphPath(path) {
		doc, err := orqcontract.ParseFile(path)
		if err != nil {
			return "", fmt.Errorf("validate %s: %w", path, err)
		}
		if len(doc.Flows) != 1 {
			return "", fmt.Errorf("validate %s: workflow file must declare exactly one flow, found %d", path, len(doc.Flows))
		}
	}
	definition, _, err := workflow.LoadDefinitionFile(path)
	if err != nil {
		return "", fmt.Errorf("validate %s: %w", path, err)
	}
	return definition.Name, nil
}

func loadDeployContext(flagURL, flagToken, remoteName, sourceRemote string, local bool) (deployContext, error) {
	raw, err := config.LoadDeploy()
	if err != nil {
		return deployContext{}, err
	}
	if flagURL == "" {
		flagURL = raw.BaseURL
	}
	if flagToken == "" {
		flagToken = raw.Token
	}
	return deployContext{
		BaseURL:      strings.TrimRight(flagURL, "/"),
		Token:        flagToken,
		RemoteName:   remoteName,
		SourceRemote: sourceRemote,
		Local:        local,
		Actor:        raw.Actor,
		Branch:       raw.Branch,
		CI:           workflow.DeploymentCI{Provider: raw.CIProvider, RunID: raw.CIRunID, RunURL: raw.CIRunURL, Job: raw.CIJob},
	}, nil
}

func deploymentRequestFromLocal(ctx context.Context, args []string, actor string) (workflow.CreateDeploymentInput, error) {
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
	if !workflow.IsWorkflowPath(workflowPath) {
		return workflow.CreateDeploymentInput{}, fmt.Errorf("workflow path must point to a .orq, .orq.json, or .bpmn file")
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
		Actor: actor,
	}, nil
}

func deploymentSourceLabel(source workflow.DeploymentSource) string {
	if source.Type == "local" {
		return workflow.SourcePrefixLocal + source.Path
	}
	return fmt.Sprintf("%s@%s:%s", source.Remote, source.ShortCommitHash, source.Path)
}

func deploymentRequestFromGit(ctx context.Context, args []string, cfg deployContext) (workflow.CreateDeploymentInput, error) {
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
	if !workflow.IsWorkflowPath(relPath) {
		return workflow.CreateDeploymentInput{}, fmt.Errorf("workflow path must point to a .orq, .orq.json, or .bpmn file")
	}
	if err := ensureTrackedClean(ctx, root, relPath); err != nil {
		return workflow.CreateDeploymentInput{}, err
	}
	remote := cfg.SourceRemote
	if remote == "" {
		remote, err = gitOutputContext(ctx, root, "remote", "get-url", cfg.RemoteName)
		if err != nil {
			return workflow.CreateDeploymentInput{}, err
		}
	}
	commitHash, err := gitOutputContext(ctx, root, "rev-parse", "HEAD")
	if err != nil {
		return workflow.CreateDeploymentInput{}, err
	}
	branch := cfg.Branch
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
		CI:    cfg.CI,
		Actor: cfg.Actor,
	}, nil
}

func discoverSingleOrqFile(ctx context.Context, root string) (string, error) {
	out, err := gitOutputContext(ctx, root, "ls-files", "*.orq", "*.orq.json", "*.bpmn", "*.bpmn2")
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
	defer func() { _ = resp.Body.Close() }()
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
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}
