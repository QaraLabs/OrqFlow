package workflow

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/QaraLabs/OrqFlow/packages/go/orqcontract"
)

type SourceMetadata struct {
	CommitHash      string
	ShortCommitHash string
	SourceRef       string
	SourceGraphHash string
	SourceGraph     []SourceGraphFile
}

const (
	SourcePrefixLocal = "local:"
	SourcePrefixGraph = "graph:"
	SourceRefLocal    = "local"

	shortCommitLength = 8
)

func SourceMetadataForFile(path string, content []byte) SourceMetadata {
	meta := SourceMetadataForContent(content)
	meta.SourceRef = path
	meta.SourceGraph[0].Ref = path
	abs, err := filepath.Abs(path)
	if err != nil {
		return meta
	}
	root, err := gitOutput(filepath.Dir(abs), "rev-parse", "--show-toplevel")
	if err != nil {
		return meta
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return meta
	}
	if _, err := gitOutput(root, "ls-files", "--error-unmatch", rel); err != nil {
		return meta
	}
	status, err := gitOutput(root, "status", "--porcelain", "--", rel)
	if err != nil || strings.TrimSpace(status) != "" {
		meta.SourceRef = rel
		return meta
	}
	head, err := gitOutput(root, "rev-parse", "HEAD")
	if err != nil {
		return meta
	}
	meta.CommitHash = head
	meta.ShortCommitHash = ShortCommit(head)
	meta.SourceRef = rel
	return meta
}

func SourceMetadataForResolvedFiles(path string, files []orqcontract.ResolvedFile) SourceMetadata {
	if len(files) == 0 {
		return SourceMetadataForContent(nil)
	}
	meta := SourceMetadataForFile(path, files[0].Content)
	graph := make([]SourceGraphFile, 0, len(files))
	var graphSource strings.Builder
	for _, file := range files {
		hash := sha256Hex(file.Content)
		ref := file.Ref
		graph = append(graph, SourceGraphFile{Ref: ref, Hash: hash})
		graphSource.WriteString(ref)
		graphSource.WriteByte('\n')
		graphSource.WriteString(hash)
		graphSource.WriteByte('\n')
	}
	graphHash := sha256Hex([]byte(graphSource.String()))
	meta.SourceGraph = graph
	meta.SourceGraphHash = graphHash
	if len(files) > 1 {
		meta.CommitHash = SourcePrefixGraph + graphHash
		meta.ShortCommitHash = ShortCommit(meta.CommitHash)
	}
	return meta
}

func SourceMetadataForContent(content []byte) SourceMetadata {
	graphHash := sha256Hex(content)
	commitHash := SourcePrefixLocal + graphHash
	return SourceMetadata{
		CommitHash:      commitHash,
		ShortCommitHash: ShortCommit(commitHash),
		SourceRef:       SourceRefLocal,
		SourceGraphHash: graphHash,
		SourceGraph:     []SourceGraphFile{{Ref: SourceRefLocal, Hash: graphHash}},
	}
}

func sha256Hex(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// ShortCommit returns the display hash used by API and CLI metadata.
func ShortCommit(commit string) string {
	for _, prefix := range []string{SourcePrefixLocal, SourcePrefixGraph} {
		if strings.HasPrefix(commit, prefix) {
			hash := strings.TrimPrefix(commit, prefix)
			if len(hash) <= shortCommitLength {
				return commit
			}
			return prefix + hash[:shortCommitLength]
		}
	}
	if len(commit) <= shortCommitLength {
		return commit
	}
	return commit[:shortCommitLength]
}

func gitOutput(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
