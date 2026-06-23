package orqcontract

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
  start shared.ImportedReceiver -> validate;
  call validate shared.ImportedCube -> done;
  end ok done returns validate.output;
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

func TestResolveFileUsesLocalCheckoutForSameRepoRemoteImport(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	importedPath := filepath.Join(repo, "contracts", "shared.orq")
	if err := os.MkdirAll(filepath.Dir(importedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	imported := `syntax = "orq/v1";
package imported.v1;

command ImportedInput {
  id: string = 1;
}

receiver ImportedReceiver {
  accepts ImportedInput;
}
`
	if err := os.WriteFile(importedPath, []byte(imported), 0o644); err != nil {
		t.Fatal(err)
	}
	root := `syntax = "orq/v1";
package root.v1;
import "github.com/QaraLabs/OrqFlow/contracts/shared.orq" shared;

flow RootFlow {
  start shared.ImportedReceiver -> done;
  end ok done;
}
`
	rootPath := filepath.Join(repo, "workflow.orq")
	if err := os.WriteFile(rootPath, []byte(root), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init")
	runGit(t, repo, "remote", "add", "origin", "git@github.com:QaraLabs/OrqFlow.git")

	doc, files, err := ResolveFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[1].Ref != importedPath {
		t.Fatalf("expected local checkout import, got %+v", files)
	}
	if len(doc.Receivers) != 1 || doc.Receivers[0].Name != "shared.ImportedReceiver" {
		t.Fatalf("expected qualified imported receiver, got %+v", doc.Receivers)
	}
}

func TestResolveBytesUsesSourcePathForImports(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	importedPath := filepath.Join(repo, "contracts", "shared.orq")
	if err := os.MkdirAll(filepath.Dir(importedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	imported := `syntax = "orq/v1";
package imported.v1;

command ImportedInput {
  id: string = 1;
}

receiver ImportedReceiver {
  accepts ImportedInput;
}
`
	if err := os.WriteFile(importedPath, []byte(imported), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init")
	runGit(t, repo, "remote", "add", "origin", "git@github.com:QaraLabs/OrqFlow.git")

	rootPath := filepath.Join(repo, "workflow.orq")
	root := `syntax = "orq/v1";
package root.v1;
import "github.com/QaraLabs/OrqFlow/contracts/shared.orq" shared;

flow RootFlow {
  start shared.ImportedReceiver -> done;
  end ok done;
}
`

	doc, files, err := ResolveBytes(rootPath, []byte(root))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 || files[0].Ref != rootPath || files[1].Ref != importedPath {
		t.Fatalf("expected source path plus imported file, got %+v", files)
	}
	if len(doc.Receivers) != 1 || doc.Receivers[0].Name != "shared.ImportedReceiver" {
		t.Fatalf("expected qualified imported receiver, got %+v", doc.Receivers)
	}
}

func TestResolveRemoteImportFromLocalCheckoutUsesOriginPrefixAsRepoPath(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	importedPath := filepath.Join(repo, "nested", "contracts", "shared.orq")
	if err := os.MkdirAll(filepath.Dir(importedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(importedPath, []byte(`syntax = "orq/v1";`), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, repo, "init")
	runGit(t, repo, "remote", "add", "origin", "git@gitlab.example.com:group/subgroup/project.git")

	path, ok := resolveRemoteImportFromLocalCheckout(repo, "gitlab.example.com/group/subgroup/project/nested/contracts/shared.orq")
	if !ok || path != importedPath {
		t.Fatalf("resolveRemoteImportFromLocalCheckout() = %q, %v; want %q, true", path, ok, importedPath)
	}
}

func TestResolveFileMapsImportedBackendDefaults(t *testing.T) {
	dir := t.TempDir()
	imported := `syntax = "orq/v1";
package imported.v1;

backends {
  order @default;
}

cube ImportedCube {
  input CreateOrder;
  output CreateOrder;
}
`
	if err := os.WriteFile(filepath.Join(dir, "steps.orq"), []byte(imported), 0o644); err != nil {
		t.Fatal(err)
	}
	root := `syntax = "orq/v1";
package root.v1;
import "steps.orq" steps;

backends {
  orders = order, legacy_order @default;
}

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow RootFlow {
  start CreateOrderReceiver -> validate;
  call validate steps.ImportedCube -> done;
  end ok done;
}
`
	rootPath := filepath.Join(dir, "root.orq")
	if err := os.WriteFile(rootPath, []byte(root), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, _, err := ResolveFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Cubes) != 1 || doc.Cubes[0].Name != "steps.ImportedCube" || doc.Cubes[0].Backend != "order" {
		t.Fatalf("expected imported cube with source backend, got %+v", doc.Cubes)
	}
	if got := ResolveBackend(doc, doc.Cubes[0].Backend); got != "orders" {
		t.Fatalf("ResolveBackend() = %q, want orders", got)
	}
	if got := ResolveBackend(doc, "legacy_order"); got != "orders" {
		t.Fatalf("ResolveBackend(legacy_order) = %q, want orders", got)
	}
}

func TestResolveFileRequiresImportedBackendMapping(t *testing.T) {
	dir := t.TempDir()
	imported := `syntax = "orq/v1";
package imported.v1;

backends {
  order @default;
}

cube ImportedCube {
  input CreateOrder;
  output CreateOrder;
}
`
	if err := os.WriteFile(filepath.Join(dir, "steps.orq"), []byte(imported), 0o644); err != nil {
		t.Fatal(err)
	}
	root := `syntax = "orq/v1";
package root.v1;
import "steps.orq" steps;

backends {
  pricing @default;
}

command CreateOrder {
  id: string = 1;
}

receiver CreateOrderReceiver {
  accepts CreateOrder;
}

flow RootFlow {
  start CreateOrderReceiver -> validate;
  call validate steps.ImportedCube -> done;
  end ok done;
}
`
	rootPath := filepath.Join(dir, "root.orq")
	if err := os.WriteFile(rootPath, []byte(root), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, _, err := ResolveFile(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	err = Validate(doc)
	if err == nil || !strings.Contains(err.Error(), "backend order is not declared in backends") {
		t.Fatalf("Validate() error = %v, want missing imported backend mapping", err)
	}
}

func TestResolveFileQualifiesNestedLocalImports(t *testing.T) {
	dir := t.TempDir()
	shared := `syntax = "orq/v1";
package shared.v1;

entity Customer {
  id: string = 1;
}

command SharedCommand {
  customer_id: string = 1;
  relation customer: Customer by customer_id -> Customer.id;
}

receiver SharedReceiver {
  accepts SharedCommand;
}

cube SharedCube {
  input SharedCommand;
  output SharedCommand;
}
`
	if err := os.WriteFile(filepath.Join(dir, "shared.orq"), []byte(shared), 0o644); err != nil {
		t.Fatal(err)
	}
	feature := `syntax = "orq/v1";
package feature.v1;
import "shared.orq" shared;

flow SharedFlow {
  start shared.SharedReceiver -> validate;
  call validate shared.SharedCube -> done;
  end ok done;
}
`
	if err := os.WriteFile(filepath.Join(dir, "feature.orq"), []byte(feature), 0o644); err != nil {
		t.Fatal(err)
	}
	root := `syntax = "orq/v1";
package root.v1;
import "feature.orq" feature;

flow RootFlow {
  start shared.SharedReceiver -> validate;
  call validate shared.SharedCube -> done;
  end ok done;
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
	if len(files) != 3 {
		t.Fatalf("expected root plus two local imports, got %+v", files)
	}
	var foundNestedCube, foundNestedRelation bool
	for _, cube := range doc.Cubes {
		if cube.Name == "shared.SharedCube" && cube.Input == "shared.SharedCommand" && cube.Output == "shared.SharedCommand" {
			foundNestedCube = true
		}
	}
	for _, st := range doc.Structs {
		if st.Name == "shared.SharedCommand" && len(st.Relations) == 1 {
			relation := st.Relations[0]
			foundNestedRelation = relation.Target.Name == "shared.Customer" && relation.RemoteType == "shared.Customer"
		}
	}
	if !foundNestedCube {
		t.Fatalf("expected nested imported cube to be qualified, got %+v", doc.Cubes)
	}
	if !foundNestedRelation {
		t.Fatalf("expected nested imported relation to be qualified, got %+v", doc.Structs)
	}
}

func TestResolveFileRejectsLocalImportCycle(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.orq"), []byte(`syntax = "orq/v1";
package a.v1;
import "b.orq" b;
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.orq"), []byte(`syntax = "orq/v1";
package b.v1;
import "a.orq" a;
`), 0o644); err != nil {
		t.Fatal(err)
	}

	_, _, err := ResolveFile(filepath.Join(dir, "a.orq"))
	if err == nil {
		t.Fatal("expected import cycle error")
	}
	if !strings.Contains(err.Error(), "import cycle") {
		t.Fatalf("ResolveFile() error = %q, want import cycle", err)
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
			name:     "github host path",
			input:    "github.com/QaraLabs/OrqFlow/contracts/order.orq",
			host:     "github.com",
			repoPath: "QaraLabs/OrqFlow",
			filePath: "contracts/order.orq",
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
			name:     "bitbucket explicit file",
			input:    "bitbucket.org/team/project/contracts/order.orq@v1",
			host:     "bitbucket.org",
			repoPath: "team/project",
			filePath: "contracts/order.orq",
			ref:      "v1",
		},
		{
			name:     "codeberg forgejo explicit file",
			input:    "codeberg.org/team/project/contracts/order.orq",
			host:     "codeberg.org",
			repoPath: "team/project",
			filePath: "contracts/order.orq",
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

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
	}
}
