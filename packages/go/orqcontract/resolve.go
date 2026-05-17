package orqcontract

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type ResolvedFile struct {
	Ref     string
	Content []byte
}

func ResolveFile(path string) (*Document, []ResolvedFile, error) {
	return resolveFile(path, map[string]bool{})
}

// ResolveBytes parses root content while resolving imports relative to path.
func ResolveBytes(path string, content []byte) (*Document, []ResolvedFile, error) {
	return resolveContent(path, content, map[string]bool{})
}

func IsRemoteImportPath(path string) bool {
	return isRemoteImport(path)
}

func resolveFile(path string, stack map[string]bool) (*Document, []ResolvedFile, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	return resolveContent(path, content, stack)
}

func resolveContent(path string, content []byte, stack map[string]bool) (*Document, []ResolvedFile, error) {
	key := path
	if abs, err := filepath.Abs(path); err == nil {
		key = abs
	}
	if stack[key] {
		return nil, nil, fmt.Errorf("import cycle at %s", path)
	}
	stack[key] = true
	defer delete(stack, key)

	doc, err := ParseBytes(content)
	if err != nil {
		return nil, nil, err
	}
	files := []ResolvedFile{{Ref: path, Content: content}}
	baseDir := filepath.Dir(path)
	for _, item := range doc.Imports {
		imported, importedFiles, err := resolveImport(baseDir, item, stack)
		if err != nil {
			return nil, nil, fmt.Errorf("import %s: %w", item.Alias, err)
		}
		mergeImported(doc, item.Alias, imported)
		files = append(files, importedFiles...)
	}
	return doc, files, nil
}

func resolveImport(baseDir string, item Import, stack map[string]bool) (*Document, []ResolvedFile, error) {
	if isRemoteImport(item.Path) {
		if localPath, ok := resolveRemoteImportFromLocalCheckout(baseDir, item.Path); ok {
			return resolveFile(localPath, stack)
		}
		content, ref, err := fetchRemoteImport(item.Path)
		if err != nil {
			return nil, nil, err
		}
		doc, err := ParseBytes(content)
		if err != nil {
			return nil, nil, err
		}
		if len(doc.Imports) > 0 {
			return nil, nil, fmt.Errorf("remote nested imports are not supported yet")
		}
		return doc, []ResolvedFile{{Ref: ref, Content: content}}, nil
	}
	path := item.Path
	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}
	return resolveFile(path, stack)
}

func resolveRemoteImportFromLocalCheckout(baseDir string, importPath string) (string, bool) {
	root, ok := findGitRoot(baseDir)
	if !ok {
		return "", false
	}
	filePath, ok := localGitRemoteImportFilePath(root, importPath)
	if !ok {
		return "", false
	}
	path := filepath.Join(root, filepath.FromSlash(filePath))
	if _, err := os.Stat(path); err != nil {
		return "", false
	}
	return path, true
}

func findGitRoot(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		next := filepath.Dir(dir)
		if next == dir {
			return "", false
		}
		dir = next
	}
}

func localGitRemoteImportFilePath(root string, importPath string) (string, bool) {
	out, err := gitOutput(root, "remote", "get-url", "origin")
	if err != nil {
		return "", false
	}
	repoPath := normalizeRemoteRepo(out)
	importPath = normalizeRemoteRepo(normalizeRemoteImportPath(importPath))
	if !strings.HasPrefix(importPath, repoPath+"/") {
		return "", false
	}
	filePath := strings.TrimPrefix(importPath, repoPath+"/")
	if filePath == "" {
		return "", false
	}
	return filePath, true
}

func normalizeRemoteRepo(remote string) string {
	remote = strings.TrimSpace(remote)
	remote = strings.TrimSuffix(remote, ".git")
	remote = strings.TrimPrefix(remote, "https://")
	remote = strings.TrimPrefix(remote, "http://")
	if strings.HasPrefix(remote, "git@") {
		remote = strings.TrimPrefix(remote, "git@")
		remote = strings.Replace(remote, ":", "/", 1)
	}
	return strings.Trim(remote, "/")
}

func isRemoteImport(path string) bool {
	path = strings.TrimSpace(path)
	if path == "" || filepath.IsAbs(path) || strings.HasPrefix(path, ".") {
		return false
	}
	first, rest, ok := strings.Cut(path, "/")
	if !ok || rest == "" {
		return false
	}
	return strings.Contains(first, ".") || strings.Contains(first, ":")
}

type remoteImportSpec struct {
	Host     string
	RepoPath string
	FilePath string
	Ref      string
}

func fetchRemoteImport(path string) ([]byte, string, error) {
	spec, err := parseRemoteImport(path)
	if err != nil {
		return nil, "", err
	}
	if spec.Ref == "" {
		var lastErr error
		for _, candidate := range []string{"main", "master"} {
			spec.Ref = candidate
			content, ref, err := fetchRemoteFile(spec)
			if err == nil {
				return content, ref, nil
			}
			lastErr = err
		}
		return nil, "", fmt.Errorf("could not resolve main or master for %s/%s: %w", spec.Host, spec.RepoPath, lastErr)
	}
	return fetchRemoteFile(spec)
}

func parseRemoteImport(path string) (remoteImportSpec, error) {
	path, ref := splitImportRef(path)
	path = normalizeRemoteImportPath(path)
	segments := strings.Split(strings.Trim(path, "/"), "/")
	if len(segments) < 2 {
		return remoteImportSpec{}, fmt.Errorf("remote import must be host/repo[/path]")
	}
	host := segments[0]
	rest := segments[1:]
	filePath := "workflow.orq"
	repoParts := rest
	if isTwoSegmentRemoteHost(host) && len(rest) >= 2 {
		repoParts = rest[:2]
		if len(rest) > 2 {
			filePath = strings.Join(rest[2:], "/")
		}
	} else if fileIndex := firstOrqPathIndex(rest); fileIndex >= 0 {
		repoParts = rest[:fileIndex]
		filePath = strings.Join(rest[fileIndex:], "/")
	}
	if len(repoParts) == 0 {
		return remoteImportSpec{}, fmt.Errorf("remote import must include repository path")
	}
	if repoWithRef, repoRef, ok := strings.Cut(repoParts[len(repoParts)-1], "@"); ok {
		repoParts[len(repoParts)-1] = repoWithRef
		if ref == "" {
			ref = repoRef
		}
	}
	if ref == "" && len(repoParts) > 1 {
		repoPath, detectedFile, detectedRef, ok := splitRepoRefWithFile(repoParts, filePath)
		if ok {
			repoParts = repoPath
			filePath = detectedFile
			ref = detectedRef
		}
	}
	return remoteImportSpec{
		Host:     host,
		RepoPath: strings.Join(repoParts, "/"),
		FilePath: filePath,
		Ref:      ref,
	}, nil
}

func isTwoSegmentRemoteHost(host string) bool {
	switch host {
	case "github.com", "bitbucket.org", "codeberg.org":
		return true
	default:
		return false
	}
}

func normalizeRemoteImportPath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "https://")
	path = strings.TrimPrefix(path, "http://")
	return path
}

func firstOrqPathIndex(parts []string) int {
	for index, segment := range parts {
		if strings.HasSuffix(strings.ToLower(segment), ".orq") {
			return index
		}
	}
	return -1
}

func splitImportRef(path string) (string, string) {
	if at := strings.LastIndex(path, ".orq@"); at >= 0 {
		return path[:at+len(".orq")], path[at+len(".orq@"):]
	}
	if at := strings.LastIndex(path, "@"); at >= 0 {
		ref := path[at+1:]
		if ref != "" && !strings.Contains(ref, "/") {
			return path[:at], ref
		}
	}
	return path, ""
}

func splitRepoRefWithFile(repoParts []string, defaultFile string) ([]string, string, string, bool) {
	for index, part := range repoParts {
		name, ref, ok := strings.Cut(part, "@")
		if !ok || name == "" || ref == "" {
			continue
		}
		out := append([]string{}, repoParts[:index]...)
		out = append(out, name)
		fileParts := repoParts[index+1:]
		filePath := defaultFile
		if len(fileParts) > 0 {
			fileParts = append(fileParts, defaultFile)
			filePath = strings.Join(fileParts, "/")
		}
		return out, filePath, ref, true
	}
	return nil, "", "", false
}

func fetchRemoteFile(spec remoteImportSpec) ([]byte, string, error) {
	cache, err := remoteCacheDir(spec)
	if err != nil {
		return nil, "", err
	}
	remoteURL := "https://" + spec.Host + "/" + spec.RepoPath + ".git"
	if _, err := os.Stat(filepath.Join(cache, "HEAD")); err != nil {
		if err := os.MkdirAll(filepath.Dir(cache), 0o755); err != nil {
			return nil, "", err
		}
		if err := gitRun("", "init", "--bare", cache); err != nil {
			return nil, "", err
		}
	}
	if err := gitRun(cache, "fetch", "--depth=1", remoteURL, spec.Ref); err != nil {
		return nil, "", fmt.Errorf("fetch %s@%s: %w", remoteURL, spec.Ref, err)
	}
	content, err := gitOutput(cache, "show", "FETCH_HEAD:"+spec.FilePath)
	if err != nil {
		return nil, "", fmt.Errorf("read %s from %s@%s: %w", spec.FilePath, remoteURL, spec.Ref, err)
	}
	commit, err := gitOutput(cache, "rev-parse", "FETCH_HEAD")
	if err != nil {
		return nil, "", err
	}
	ref := spec.Host + "/" + spec.RepoPath + "@" + commit + "/" + spec.FilePath
	return []byte(content), ref, nil
}

func remoteCacheDir(spec remoteImportSpec) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(spec.Host + "/" + spec.RepoPath))
	return filepath.Join(base, "orqflow", "imports", hex.EncodeToString(sum[:])), nil
}

func gitRun(dir string, args ...string) error {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = os.Environ()
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w\n%s", strings.Join(args, " "), err, string(out))
	}
	return nil
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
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

func mergeImported(doc *Document, alias string, imported *Document) {
	for _, item := range imported.Aliases {
		item.Name = qualify(alias, item.Name)
		item.TargetType = qualifyTypeRef(alias, imported, item.TargetType)
		doc.Aliases = append(doc.Aliases, item)
	}
	for _, item := range imported.Structs {
		item.Name = qualify(alias, item.Name)
		for idx := range item.Fields {
			item.Fields[idx].Type = qualifyTypeRef(alias, imported, item.Fields[idx].Type)
		}
		for idx := range item.Relations {
			item.Relations[idx].Target = qualifyTypeRef(alias, imported, item.Relations[idx].Target)
			item.Relations[idx].RemoteType = qualify(alias, item.Relations[idx].RemoteType)
		}
		doc.Structs = append(doc.Structs, item)
	}
	for _, item := range imported.Enums {
		item.Name = qualify(alias, item.Name)
		doc.Enums = append(doc.Enums, item)
	}
	for _, item := range imported.Receivers {
		item.Name = qualify(alias, item.Name)
		item.Accepts = qualifyName(alias, imported, item.Accepts)
		item.Returns = qualifyName(alias, imported, item.Returns)
		if item.Backend == "" {
			item.Backend = DefaultBackend(imported)
		}
		doc.Receivers = append(doc.Receivers, item)
	}
	for _, item := range imported.Cubes {
		item.Name = qualify(alias, item.Name)
		item.Input = qualifyName(alias, imported, item.Input)
		item.Output = qualifyName(alias, imported, item.Output)
		if item.Backend == "" {
			item.Backend = DefaultBackend(imported)
		}
		doc.Cubes = append(doc.Cubes, item)
	}
	for _, item := range imported.Flows {
		item.Name = qualify(alias, item.Name)
		item.Receiver = qualifyName(alias, imported, item.Receiver)
		for idx := range item.Steps {
			item.Steps[idx].Cube = qualifyName(alias, imported, item.Steps[idx].Cube)
			item.Steps[idx].Receiver = qualifyName(alias, imported, item.Steps[idx].Receiver)
		}
		doc.Flows = append(doc.Flows, item)
	}
}

func qualifyTypeRef(alias string, doc *Document, ref TypeRef) TypeRef {
	ref.Name = qualifyName(alias, doc, ref.Name)
	return ref
}

func qualifyName(alias string, doc *Document, name string) string {
	if name == "" || isScalarType(name) {
		return name
	}
	if _, _, ok := SplitQualifiedName(name); ok {
		return name
	}
	if hasLocalSymbol(doc, name) {
		return qualify(alias, name)
	}
	return name
}

func hasLocalSymbol(doc *Document, name string) bool {
	for _, item := range doc.Aliases {
		if item.Name == name {
			return true
		}
	}
	for _, item := range doc.Structs {
		if item.Name == name {
			return true
		}
	}
	for _, item := range doc.Enums {
		if item.Name == name {
			return true
		}
	}
	for _, item := range doc.Receivers {
		if item.Name == name {
			return true
		}
	}
	for _, item := range doc.Cubes {
		if item.Name == name {
			return true
		}
	}
	for _, item := range doc.Flows {
		if item.Name == name {
			return true
		}
	}
	return false
}

func qualify(alias, name string) string {
	if name == "" {
		return ""
	}
	if _, _, ok := SplitQualifiedName(name); ok {
		return name
	}
	return alias + "." + name
}
