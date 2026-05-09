package orqcontract

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolveFileImportsLocalContract(t *testing.T) {
	dir := t.TempDir()
	imported := `syntax = "orq/v1";
package imported.v1;
option go_package = "github.com/acme/imported;importedv1";

command ImportedInput {
  id: string = 1;
}

receiver ImportedReceiver {
  accepts ImportedInput;
}

cube ImportedCube {
  input ImportedInput;
  output ImportedInput;
}
`
	if err := os.WriteFile(filepath.Join(dir, "shared.orq"), []byte(imported), 0o644); err != nil {
		t.Fatal(err)
	}
	root := `syntax = "orq/v1";
package root.v1;
option go_package = "github.com/acme/root;rootv1";
import "shared.orq" shared;

flow RootFlow {
  receive shared.ImportedReceiver;
  step validate = shared.ImportedCube;
  returns validate.output;
}
`
	rootPath := filepath.Join(dir, "root.orq")
	if err := os.WriteFile(rootPath, []byte(root), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, files, err := ResolveFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("expected root and imported file, got %+v", files)
	}
	if len(doc.Cubes) != 1 || doc.Cubes[0].Name != "shared.ImportedCube" {
		t.Fatalf("expected qualified imported cube, got %+v", doc.Cubes)
	}
}

func TestParseRemoteImportSupportsGenericGitHosts(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		host     string
		repoPath string
		filePath string
		ref      string
	}{
		{
			name:     "github explicit file",
			input:    "github.com/QaraLabs/OrqFlow/workflow.orq",
			host:     "github.com",
			repoPath: "QaraLabs/OrqFlow",
			filePath: "workflow.orq",
		},
		{
			name:     "gitlab subgroup branch",
			input:    "gitlab.com/group/subgroup/project@release/contracts/order.orq",
			host:     "gitlab.com",
			repoPath: "group/subgroup/project",
			filePath: "contracts/order.orq",
			ref:      "release",
		},
		{
			name:     "forgejo commit suffix",
			input:    "git.example.local/team/project@abc123/path/custom.orq",
			host:     "git.example.local",
			repoPath: "team/project",
			filePath: "path/custom.orq",
			ref:      "abc123",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			spec, err := parseRemoteImport(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if spec.Host != tt.host || spec.RepoPath != tt.repoPath || spec.FilePath != tt.filePath || spec.Ref != tt.ref {
				t.Fatalf("unexpected spec: %+v", spec)
			}
		})
	}
}
