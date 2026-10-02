package workflow

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

func LoadDefinitionDeploymentSource(ctx context.Context, source DeploymentSource) (WorkflowDefinition, string, SourceMetadata, error) {
	if strings.TrimSpace(source.Type) == "" {
		source.Type = "git"
	}
	switch source.Type {
	case "git":
		return LoadDefinitionGitSource(ctx, source)
	case "local":
		return LoadDefinitionLocalSource(source)
	default:
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("unsupported deployment source type %q", source.Type)
	}
}

func LoadDefinitionLocalSource(source DeploymentSource) (WorkflowDefinition, string, SourceMetadata, error) {
	if strings.TrimSpace(source.Path) == "" {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("deployment source path is required")
	}
	if !IsWorkflowPath(source.Path) {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("deployment source path must point to a .orq, .orq.json, or .bpmn file")
	}
	if strings.TrimSpace(source.Content) == "" {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("deployment source content is required")
	}
	content := []byte(source.Content)
	if IsGraphPath(source.Path) {
		definition, err := loadGraphSource(content)
		if err != nil {
			return WorkflowDefinition{}, "", SourceMetadata{}, err
		}
		meta, err := graphSourceMetadata(source.Path, content, definition)
		meta.SourceRef = SourcePrefixLocal + source.Path
		return definition, string(content), meta, err
	}
	doc, files, err := orqcontract.ResolveBytes(source.Path, content)
	if err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}
	definition, err := LoadDefinitionFromContract(doc)
	if err != nil {
		return definition, string(content), SourceMetadataForResolvedFiles(source.Path, files), err
	}
	meta := SourceMetadataForResolvedFiles(source.Path, files)
	meta.SourceRef = SourcePrefixLocal + source.Path
	for idx := range meta.SourceGraph {
		if meta.SourceGraph[idx].Ref == source.Path {
			continue
		}
		if rel, err := filepath.Rel(filepath.Dir(source.Path), meta.SourceGraph[idx].Ref); err == nil && !strings.HasPrefix(rel, "..") {
			meta.SourceGraph[idx].Ref = filepath.ToSlash(filepath.Join(filepath.Dir(source.Path), rel))
		}
	}
	return definition, string(content), meta, nil
}

func LoadDefinitionGitSource(ctx context.Context, source DeploymentSource) (WorkflowDefinition, string, SourceMetadata, error) {
	if strings.TrimSpace(source.Type) == "" {
		source.Type = "git"
	}
	if source.Type != "git" {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("unsupported deployment source type %q", source.Type)
	}
	if strings.TrimSpace(source.Remote) == "" {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("deployment source remote is required")
	}
	if strings.TrimSpace(source.CommitHash) == "" {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("deployment source commitHash is required")
	}
	if strings.TrimSpace(source.Path) == "" {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("deployment source path is required")
	}
	if !IsWorkflowPath(source.Path) {
		return WorkflowDefinition{}, "", SourceMetadata{}, fmt.Errorf("deployment source path must point to a .orq, .orq.json, or .bpmn file")
	}

	dir, err := os.MkdirTemp("", "orqflow-deploy-*")
	if err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	if err := gitRunContext(ctx, dir, "init"); err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}
	if err := gitRunContext(ctx, dir, "remote", "add", "origin", source.Remote); err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}
	if err := fetchDeploymentCommit(ctx, dir, source); err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}
	if err := gitRunContext(ctx, dir, "checkout", "--detach", source.CommitHash); err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}

	workflowPath := filepath.Join(dir, filepath.FromSlash(source.Path))
	definition, sourceContract, meta, err := LoadDefinitionFileWithMetadata(workflowPath)
	if err != nil {
		return WorkflowDefinition{}, "", SourceMetadata{}, err
	}
	meta.CommitHash = source.CommitHash
	meta.ShortCommitHash = ShortCommit(source.CommitHash)
	meta.SourceRef = fmt.Sprintf("git+%s@%s:%s", source.Remote, source.CommitHash, source.Path)
	for idx := range meta.SourceGraph {
		if rel, err := filepath.Rel(dir, meta.SourceGraph[idx].Ref); err == nil && !strings.HasPrefix(rel, "..") {
			meta.SourceGraph[idx].Ref = filepath.ToSlash(rel)
		}
	}
	return definition, sourceContract, meta, nil
}

func fetchDeploymentCommit(ctx context.Context, dir string, source DeploymentSource) error {
	if err := gitRunContext(ctx, dir, "fetch", "--depth=1", "origin", source.CommitHash); err == nil {
		return nil
	}
	if source.Branch == "" {
		return fmt.Errorf("fetch %s@%s failed and no branch fallback was provided", source.Remote, source.CommitHash)
	}
	if err := gitRunContext(ctx, dir, "fetch", "--depth=50", "origin", source.Branch); err != nil {
		return err
	}
	if err := gitRunContext(ctx, dir, "cat-file", "-e", source.CommitHash+"^{commit}"); err != nil {
		return fmt.Errorf("commit %s was not found after fetching branch %s", source.CommitHash, source.Branch)
	}
	return nil
}

func gitRunContext(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return nil
}
