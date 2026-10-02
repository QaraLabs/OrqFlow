package orqcontract

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestCoverageMetadataAccessors(t *testing.T) {
	if len(DSLConstructs()) == 0 || len(FlowBlockMetadata()) == 0 {
		t.Fatal("missing constructs")
	}
	for _, values := range [][]string{TaskFieldKeywords(), RetryFieldKeywords(), RouteKeywords(), LayoutFieldKeywords()} {
		_ = values
	}
	if got := LoopRouteRoles(); !reflect.DeepEqual(got, []FlowRouteRole{FlowRouteRoleRepeat, FlowRouteRoleExit}) {
		t.Fatalf("loop roles = %v", got)
	}
	if _, ok := FlowStepMetadata("not-a-step"); ok {
		t.Fatal("unexpected metadata for unknown step")
	}
	if got := FlowStepKeyword("not-a-step"); got != "not-a-step" {
		t.Fatalf("unknown keyword = %q", got)
	}
}

func TestCoverageRaceParserRoutes(t *testing.T) {
	source := `syntax = "orq/v1";
package race.coverage;
flow WaitForSignal {
  race deadline {
    on wait Approval -> approved;
    on time 5m -> expired;
  }
  end ok approved;
}`
	doc, err := ParseBytes([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Flows) != 1 || len(doc.Flows[0].Steps) != 2 {
		t.Fatalf("parsed flow: %+v", doc.Flows)
	}
	race := doc.Flows[0].Steps[0]
	if race.Kind != FlowStepKindRace || len(race.Routes) != 2 || race.Routes[0].Role != FlowRouteRoleOnWait || race.Routes[1].Role != FlowRouteRoleOnTime {
		t.Fatalf("race parsed incorrectly: %+v", race)
	}
	if _, err := parseRaceRouteLine("on wait Approval"); err == nil {
		t.Fatal("malformed wait race route accepted")
	}
	if _, err := parseRaceRouteLine("on time 5m"); err == nil {
		t.Fatal("malformed time race route accepted")
	}
	if _, err := parseRaceRouteLine("when ready -> done"); err == nil {
		t.Fatal("unsupported race route accepted")
	}
}

func TestCoverageRemoteImportClassificationAndFailures(t *testing.T) {
	for _, path := range []string{"github.com/acme/contracts/shared.orq", "git.internal/acme/repo.orq"} {
		if !IsRemoteImportPath(path) {
			t.Errorf("expected remote path %q", path)
		}
	}
	for _, path := range []string{"", ".", "./shared.orq", "/tmp/shared.orq", "local.orq", "github.com"} {
		if IsRemoteImportPath(path) {
			t.Errorf("expected local path %q", path)
		}
	}
	for _, input := range []string{"host", "host/", "https://host/", "host/repo.orq@"} {
		if _, err := parseRemoteImport(input); err == nil {
			t.Errorf("parseRemoteImport(%q) should fail", input)
		}
	}
	if _, _, err := ResolveBytes("root.orq", []byte("syntax = \"orq/v1\";\npackage p;\nimport \"missing.orq\" m;\n")); err == nil {
		t.Fatal("missing local import should fail")
	}
	path := "cycle.orq"
	content := []byte("syntax = \"orq/v1\";\npackage p;\nimport \"cycle.orq\" c;\n")
	if _, _, err := resolveContent(path, content, map[string]bool{}); err == nil {
		t.Fatal("self import should fail as a cycle")
	}
}

func TestCoverageRouteValidators(t *testing.T) {
	checks := []struct {
		name string
		f    func() error
		bad  bool
	}{
		{"exclusive-missing-default", func() error {
			return validateExclusiveRoutes("f", FlowStep{Name: "g", Routes: []FlowRoute{{Target: "x", Condition: "ready"}}})
		}, true},
		{"exclusive-valid", func() error {
			return validateExclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x", Condition: "ready"}, {Target: "y", IsDefault: true}}})
		}, false},
		{"exclusive-condition-required", func() error {
			return validateExclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x"}, {Target: "y", IsDefault: true}}})
		}, true},
		{"exclusive-multiple-default", func() error {
			return validateExclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x", IsDefault: true}, {Target: "y", IsDefault: true}}})
		}, true},
		{"join-empty", func() error { return validateJoinRoutes("f", FlowStep{JoinMode: "all"}) }, true},
		{"join-mode", func() error {
			return validateJoinRoutes("f", FlowStep{JoinMode: "wrong", Routes: []FlowRoute{{Target: "x"}}})
		}, true},
		{"join-quorum", func() error {
			return validateJoinRoutes("f", FlowStep{JoinMode: "quorum", JoinQuorum: 2, Routes: []FlowRoute{{Target: "x"}}})
		}, true},
		{"join-valid", func() error {
			return validateJoinRoutes("f", FlowStep{JoinMode: "any", Routes: []FlowRoute{{Target: "x"}}})
		}, false},
		{"join-all", func() error {
			return validateJoinRoutes("f", FlowStep{JoinMode: "all", Routes: []FlowRoute{{Target: "x"}}})
		}, false},
		{"join-any", func() error {
			return validateJoinRoutes("f", FlowStep{JoinMode: "any", Routes: []FlowRoute{{Target: "x"}}})
		}, false},
		{"race-small", func() error {
			return validateRaceRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleOnTime, Delay: "1s"}}}, nil)
		}, true},
		{"race-receiver", func() error {
			return validateRaceRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleOnWait, Source: "missing"}, {Role: FlowRouteRoleOnTime, Delay: "1s"}}}, nil)
		}, true},
		{"race-duration", func() error {
			return validateRaceRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleOnWait, Source: "R"}, {Role: FlowRouteRoleOnTime, Delay: "bad"}}}, map[string]Receiver{"R": {Name: "R"}})
		}, true},
		{"race-valid", func() error {
			return validateRaceRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleOnWait, Source: "R"}, {Role: FlowRouteRoleOnTime, Delay: "1s"}}}, map[string]Receiver{"R": {Name: "R"}})
		}, false},
		{"loop-role", func() error { return validateLoopRoutes("f", FlowStep{Routes: []FlowRoute{{Role: "wrong"}}}) }, true},
		{"loop-valid", func() error {
			return validateLoopRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleRepeat, Condition: "again"}, {Role: FlowRouteRoleExit, IsDefault: true}}})
		}, false},
		{"parallel-small", func() error { return validateParallelRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x"}}}) }, true},
		{"parallel-valid", func() error {
			return validateParallelRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x"}, {Target: "y"}}})
		}, false},
		{"parallel-duplicate", func() error {
			return validateParallelRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x"}, {Target: "x"}}})
		}, true},
		{"parallel-role", func() error {
			return validateParallelRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x"}, {Target: "y", Role: FlowRouteRoleJoin}}})
		}, true},
		{"parallel-conditioned", func() error {
			return validateParallelRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x"}, {Target: "y", Condition: "yes"}}})
		}, true},
		{"inclusive-valid", func() error {
			return validateInclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x", Condition: "yes"}, {Target: "y", IsDefault: true}}})
		}, false},
		{"inclusive-duplicate", func() error {
			return validateInclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x", Condition: "yes"}, {Target: "x", IsDefault: true}}})
		}, true},
		{"inclusive-role", func() error {
			return validateInclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x", Condition: "yes", Role: FlowRouteRoleJoin}, {Target: "y", IsDefault: true}}})
		}, true},
		{"inclusive-no-condition", func() error {
			return validateInclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x"}, {Target: "y", IsDefault: true}}})
		}, true},
		{"inclusive-default-condition", func() error {
			return validateInclusiveRoutes("f", FlowStep{Routes: []FlowRoute{{Target: "x", Condition: "yes"}, {Target: "y", IsDefault: true, Condition: "bad"}}})
		}, true},
		{"repeat-valid", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "expired", Routes: []FlowRoute{{Role: FlowRouteRoleAgain, Condition: "again", Delay: "1s"}, {Role: FlowRouteRoleExit, IsDefault: true}}})
		}, false},
		{"repeat-invalid-role", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "expired", Routes: []FlowRoute{{Role: "wrong"}}})
		}, true},
		{"repeat-no-next", func() error { return validateRepeatRoutes("f", FlowStep{Timeout: "1m"}) }, true},
		{"repeat-invalid-timeout", func() error { return validateRepeatRoutes("f", FlowStep{Timeout: "bad", Next: "x"}) }, true},
		{"repeat-again-no-condition", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "x", Routes: []FlowRoute{{Role: FlowRouteRoleAgain, Delay: "1s"}}})
		}, true},
		{"repeat-again-no-delay", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "x", Routes: []FlowRoute{{Role: FlowRouteRoleAgain, Condition: "yes"}}})
		}, true},
		{"repeat-again-invalid-delay", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "x", Routes: []FlowRoute{{Role: FlowRouteRoleAgain, Condition: "yes", Delay: "bad"}}})
		}, true},
		{"repeat-exit-no-condition", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "x", Routes: []FlowRoute{{Role: FlowRouteRoleExit}, {Role: FlowRouteRoleAgain, Condition: "yes", Delay: "1s"}}})
		}, true},
		{"repeat-no-again", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "x", Routes: []FlowRoute{{Role: FlowRouteRoleExit, IsDefault: true}}})
		}, true},
		{"repeat-no-exit", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "x", Routes: []FlowRoute{{Role: FlowRouteRoleAgain, Condition: "yes", Delay: "1s"}}})
		}, true},
		{"repeat-multiple-default", func() error {
			return validateRepeatRoutes("f", FlowStep{Timeout: "1m", Next: "x", Routes: []FlowRoute{{Role: FlowRouteRoleAgain, Condition: "yes", Delay: "1s"}, {Role: FlowRouteRoleExit, IsDefault: true}, {Role: FlowRouteRoleExit, IsDefault: true}}})
		}, true},
	}
	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			err := check.f()
			if (err != nil) != check.bad {
				t.Fatalf("err = %v, bad want %v", err, check.bad)
			}
		})
	}
}

func TestCoverageParserPrimitiveEdges(t *testing.T) {
	for _, line := range []string{"again when ready after 3s -> retry", "exit when done -> finish", "exit default -> done"} {
		if _, err := parseRepeatRouteLine(line); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
	for _, line := range []string{"again when ready -> retry", "again when ready after 3s", "exit when done", "exit default -> ", "continue"} {
		if _, err := parseRepeatRouteLine(line); err == nil {
			t.Errorf("%q should fail", line)
		}
	}
	for _, line := range []string{"-> target", "-> ", "target", "-> target note x"} {
		if _, err := parseArrowRoute(line); (err != nil) == (line == "-> target") {
			t.Errorf("parseArrowRoute(%q) err %v", line, err)
		}
	}
	for _, line := range []string{"target", "source -> target"} {
		if _, _, err := parseFlowTarget(line); err != nil {
			t.Errorf("%q: %v", line, err)
		}
	}
	for _, line := range []string{"source color red", "source -> ", "source -> target note text"} {
		if _, _, err := parseFlowTarget(line); err == nil {
			t.Errorf("%q should fail", line)
		}
	}
	for _, input := range []string{"name", "name[]", "[] name", "name @required"} {
		_ = parseTypeRef(input)
	}
	if _, err := parseAssignment("syntax \"x\"", "syntax"); err == nil {
		t.Fatal("missing equals should fail")
	}
	if _, _, err := parseOption("option go"); err == nil {
		t.Fatal("missing option assignment should fail")
	}
	for _, input := range []string{"import path alias", `import "" alias`, `import "path"`, `import "path" bad alias`} {
		if _, err := parseImport(input); err == nil {
			t.Errorf("%q should fail", input)
		}
	}
	for _, input := range []string{"type Name = string;", "flow Name {", "flow {", "mystery Name {", "flow Name {"} {
		_, _, _ = parseBlockHeader(input)
	}
	_, _, _ = parseDeprecatedLine("@other;")
	_, _, _ = parseDeprecatedLine("@deprecated;")
}

func TestCoverageCompatibilityChangeMatrix(t *testing.T) {
	old := &Document{
		Syntax: "v1", Package: "old", Options: map[string]string{"go_package": "old"},
		Aliases:   []Alias{{Name: "A", TargetType: TypeRef{Name: "string", Repeated: true}}},
		Structs:   []Struct{{Kind: StructType, Name: "S", Fields: []Field{{Name: "f", Tag: 1, Type: TypeRef{Name: "int", Repeated: true}}}}},
		Enums:     []Enum{{Name: "E", Values: []EnumValue{{Name: "A", Value: 1}, {Name: "B", Value: 2}}}},
		Receivers: []Receiver{{Name: "R", Accepts: "A", Returns: "B"}}, Cubes: []Cube{{Name: "C", Input: "A", Output: "B"}},
		Tasks: []Task{{Name: "T", Input: "A", Output: "B"}}, Flows: []Flow{{Name: "F", Receiver: "R", Steps: []FlowStep{{Name: "s", Kind: FlowStepKindService, Cube: "C", Receiver: "R"}}}},
	}
	next := &Document{
		Syntax: "v2", Package: "new", Options: map[string]string{"go_package": "new"},
		Aliases:   []Alias{{Name: "A", TargetType: TypeRef{Name: "int"}}},
		Structs:   []Struct{{Kind: StructType, Name: "S", Fields: []Field{{Name: "renamed", Tag: 1, Type: TypeRef{Name: "string"}}, {Name: "invalid", Tag: -1}}}},
		Enums:     []Enum{{Name: "E", Values: []EnumValue{{Name: "A", Value: 3}, {Name: "C", Value: 2}}}},
		Receivers: []Receiver{{Name: "R", Accepts: "X", Returns: "Y"}}, Cubes: []Cube{{Name: "C", Input: "X", Output: "Y"}},
		Tasks: []Task{{Name: "T", Input: "X", Output: "Y"}}, Flows: []Flow{{Name: "F", Receiver: "X", Steps: []FlowStep{{Name: "s", Kind: FlowStepKindEnd, Cube: "other", Receiver: "other"}}}},
	}
	err := CheckCompatibility(old, next)
	compatErr, ok := err.(*CompatibilityError)
	if !ok || len(compatErr.Violations) < 10 {
		t.Fatalf("expected detailed compatibility issues, got %#v", err)
	}
	if got := (&CompatibilityError{}).Error(); got != "contract is not backward compatible" {
		t.Fatalf("empty error string: %q", got)
	}
	if got := (&CompatibilityError{Violations: []string{"one", "two"}}).Error(); !strings.Contains(got, "- one\n- two") {
		t.Fatalf("joined error string: %q", got)
	}
}

func TestCoverageImportQualificationAndRemoteRefs(t *testing.T) {
	doc := &Document{
		Aliases: []Alias{{Name: "Alias"}}, Structs: []Struct{{Name: "Struct"}}, Enums: []Enum{{Name: "Enum"}},
		Receivers: []Receiver{{Name: "Receiver"}}, Cubes: []Cube{{Name: "Cube"}}, Flows: []Flow{{Name: "Flow"}},
	}
	for _, name := range []string{"Alias", "Struct", "Enum", "Receiver", "Cube", "Flow"} {
		if !hasLocalSymbol(doc, name) {
			t.Errorf("missing local symbol %s", name)
		}
		if got := qualifyName("imp", doc, name); got != "imp."+name {
			t.Errorf("qualified name = %q", got)
		}
	}
	for _, name := range []string{"", "string", "known.Type", "Unknown"} {
		_ = qualifyName("imp", doc, name)
	}
	mergeImported(doc, "ns", &Document{
		Aliases: []Alias{{Name: "Alias2", TargetType: TypeRef{Name: "Struct"}}},
		Structs: []Struct{{Name: "Struct"}, {Name: "Struct2", Fields: []Field{{Name: "f", Type: TypeRef{Name: "Struct"}}}}},
		Enums:   []Enum{{Name: "Enum2"}}, Receivers: []Receiver{{Name: "Receiver2", Accepts: "Struct", Returns: "Missing"}},
		Cubes: []Cube{{Name: "Cube2", Input: "Struct", Output: "string"}},
		Flows: []Flow{{Name: "Flow2", Receiver: "Receiver2", Steps: []FlowStep{{Cube: "Cube2", Receiver: "Receiver2"}}}},
	})
	if len(doc.Aliases) != 2 || doc.Aliases[1].TargetType.Name != "ns.Struct" || doc.Structs[2].Fields[0].Type.Name != "ns.Struct" || doc.Receivers[1].Returns != "Missing" {
		t.Fatalf("import merging did not qualify as expected: %+v", doc)
	}
	for _, input := range []string{"https://github.com/acme/project/contracts/main.orq@v1", "github.com/acme/project@v2/contracts/shared.orq", "git.internal/team/project@v3", "git.internal/team/project/contracts/shared.orq", "bitbucket.org/team/project/shared.orq", "host/team/repo.orq@main"} {
		if _, err := parseRemoteImport(input); err != nil {
			t.Errorf("parseRemoteImport(%q): %v", input, err)
		}
	}
	if _, ok := findGitRoot(t.TempDir()); ok {
		t.Fatal("temporary directory unexpectedly has git root")
	}
}

func TestCoverageValidateFlowsAcceptsAllSupportedStepKinds(t *testing.T) {
	doc := &Document{
		Receivers: []Receiver{{Name: "R", Accepts: "Input"}},
		Cubes:     []Cube{{Name: "C", Input: "Input", Output: "Output"}},
		Tasks:     []Task{{Name: "T", Input: "Input"}},
		Flows: []Flow{{Name: "F", Steps: []FlowStep{
			{Name: "start", Kind: FlowStepKindStart, Receiver: "R"},
			{Name: "call", Kind: FlowStepKindService, Cube: "C", Routes: []FlowRoute{{Role: "error", Source: "Oops", Target: "fail"}, {Role: "fail", Target: "fail"}}},
			{Name: "set", Kind: FlowStepKindSet, Next: "task", Set: []SetValue{{Path: "copy", SourcePath: "Input.id"}, {Path: "literal", Value: true}}},
			{Name: "task", Kind: FlowStepKindTask, Task: "T"},
			{Name: "wait_message", Kind: FlowStepKindWait, Receiver: "R", Timeout: "1s"},
			{Name: "wait_timer", Kind: FlowStepKindWait, Duration: "2s"},
			{Name: "receive", Kind: FlowStepKindReceive, Receiver: "R"},
			{Name: "exclusive", Kind: FlowStepKindExclusiveGateway, Routes: []FlowRoute{{Target: "task", Condition: "ready"}, {Target: "end", IsDefault: true}}},
			{Name: "loop", Kind: FlowStepKindLoopGateway, Routes: []FlowRoute{{Role: FlowRouteRoleRepeat, Target: "start", Condition: "again"}, {Role: FlowRouteRoleExit, Target: "end", IsDefault: true}}},
			{Name: "parallel", Kind: FlowStepKindParallelGateway, Routes: []FlowRoute{{Target: "left"}, {Target: "right"}}},
			{Name: "inclusive", Kind: FlowStepKindInclusiveGateway, Routes: []FlowRoute{{Target: "left", Condition: "left"}, {Target: "right", IsDefault: true}}},
			{Name: "choose", Kind: FlowStepKindChoose, Routes: []FlowRoute{{Target: "left", Condition: "yes"}, {Target: "right", IsDefault: true}}},
			{Name: "fork", Kind: FlowStepKindFork, Routes: []FlowRoute{{Target: "left"}, {Target: "right"}}},
			{Name: "join", Kind: FlowStepKindJoin, JoinMode: "quorum", JoinQuorum: 1, Routes: []FlowRoute{{Target: "left"}, {Target: "right"}}},
			{Name: "race", Kind: FlowStepKindRace, Routes: []FlowRoute{{Role: FlowRouteRoleOnWait, Source: "R"}, {Role: FlowRouteRoleOnTime, Delay: "3s"}}},
			{Name: "repeat", Kind: FlowStepKindRepeat, Timeout: "1m", Next: "timeout", Routes: []FlowRoute{{Role: FlowRouteRoleAgain, Condition: "again", Delay: "1s"}, {Role: FlowRouteRoleExit, IsDefault: true}}},
			{Name: "timer", Kind: FlowStepKindTimer, Duration: "1s"},
			{Name: "kill", Kind: FlowStepKindKill},
			{Name: "finish", Kind: FlowStepKindFinish},
			{Name: "end", Kind: FlowStepKindEnd, Status: "ok"},
		}, Scopes: []FlowScope{{Name: "work", Blocks: []string{"task"}, Interrupts: []FlowRoute{{Target: "end", Condition: "cancel"}}}}}},
	}
	if err := validateFlows(doc, nil); err != nil {
		t.Fatalf("valid flows rejected: %v", err)
	}
}

func TestCoverageRemoteFetchThroughFakeGit(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	cache := filepath.Join(root, "cache")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	git := `#!/bin/sh
case "$1" in
  init) [ "${FAKE_GIT_FAIL_INIT:-}" = "1" ] && exit 1; mkdir -p "$3"; printf ref > "$3/HEAD" ;;
  fetch) [ "${FAKE_GIT_FAIL_FETCH:-}" = "1" ] && exit 1; [ "${FAKE_GIT_FAIL_MAIN:-}" = "$4" ] && exit 1 ;;
  show) [ "${FAKE_GIT_FAIL_SHOW:-}" = "1" ] && exit 1; printf '%s' "$FAKE_GIT_CONTENT" ;;
  rev-parse) [ "${FAKE_GIT_FAIL_REV:-}" = "1" ] && exit 1; printf deadbeef ;;
esac
exit 0
`
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(git), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("FAKE_GIT_CONTENT", "syntax = \"orq/v1\";\npackage remote;\n")
	content, ref, err := fetchRemoteImport("github.com/acme/repo.orq@v1")
	if err != nil || len(content) == 0 || !strings.Contains(ref, "deadbeef/workflow.orq") {
		t.Fatalf("explicit remote ref: %q %q %v", content, ref, err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "resolve-cache"))
	resolved, files, err := resolveImport(root, Import{Path: "github.com/acme/another.orq@v1", Alias: "remote"}, map[string]bool{})
	if err != nil || resolved == nil || len(files) != 1 {
		t.Fatalf("remote resolve import: %+v %v %v", resolved, files, err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "fallback-cache"))
	t.Setenv("FAKE_GIT_FAIL_MAIN", "main")
	if _, ref, err := fetchRemoteImport("github.com/acme/repo.orq"); err != nil || !strings.Contains(ref, "deadbeef") {
		t.Fatalf("main/master fallback: %q %v", ref, err)
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "fail-cache"))
	t.Setenv("FAKE_GIT_FAIL_FETCH", "1")
	if _, _, err := fetchRemoteImport("github.com/acme/repo.orq@v1"); err == nil {
		t.Fatal("fetch error was ignored")
	}
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "fallback-fail-cache"))
	if _, _, err := fetchRemoteImport("github.com/acme/repo.orq"); err == nil || !strings.Contains(err.Error(), "could not resolve main or master") {
		t.Fatalf("fallback failures: %v", err)
	}
	t.Setenv("FAKE_GIT_FAIL_FETCH", "")
	t.Setenv("FAKE_GIT_FAIL_INIT", "1")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "init-fail-cache"))
	if _, _, err := fetchRemoteImport("github.com/acme/repo.orq@v1"); err == nil {
		t.Fatal("git init error was ignored")
	}
	t.Setenv("FAKE_GIT_FAIL_INIT", "")
	t.Setenv("FAKE_GIT_FAIL_FETCH", "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "show-cache"))
	t.Setenv("FAKE_GIT_FAIL_SHOW", "1")
	if _, _, err := fetchRemoteImport("github.com/acme/repo.orq@v1"); err == nil {
		t.Fatal("show error was ignored")
	}
	t.Setenv("FAKE_GIT_FAIL_SHOW", "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "rev-cache"))
	t.Setenv("FAKE_GIT_FAIL_REV", "1")
	if _, _, err := fetchRemoteImport("github.com/acme/repo.orq@v1"); err == nil {
		t.Fatal("rev-parse error was ignored")
	}
	t.Setenv("FAKE_GIT_FAIL_REV", "")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "nested-cache"))
	t.Setenv("FAKE_GIT_CONTENT", "syntax = \"orq/v1\";\npackage remote;\nimport \"inner.orq\" inner;\n")
	t.Setenv("FAKE_GIT_CONTENT", "not a contract")
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "parse-cache"))
	t.Setenv("XDG_CACHE_HOME", ".")
	if _, err := remoteCacheDir(remoteImportSpec{Host: "host", RepoPath: "repo"}); err == nil {
		t.Fatal("relative cache home accepted")
	}
}

func TestCoverageRemainingSmallContractBranches(t *testing.T) {
	for _, kind := range []FlowStepKind{FlowStepKindService, FlowStepKindStart, FlowStepKindReceive, FlowStepKindSet, FlowStepKindTask, FlowStepKindTimer, FlowStepKindWait, FlowStepKindChoose, FlowStepKindFork, FlowStepKindJoin, FlowStepKindRace, FlowStepKindRepeat, FlowStepKindEnd, FlowStepKindKill} {
		_ = FlowStepKeyword(kind)
	}
	for _, status := range []string{"ok", "failure", "cancel", "bad"} {
		err := validateEndStep("f", FlowStep{Name: "end", Status: status, Next: map[bool]string{true: "value"}[status == "failure" || status == "cancel"]})
		if (status == "failure" || status == "cancel" || status == "bad") != (err != nil) {
			t.Errorf("status %q err %v", status, err)
		}
	}
	for _, step := range []FlowStep{{Name: "call", Cube: "C", Routes: []FlowRoute{{Role: "error", Target: "x"}}}, {Name: "call", Cube: "C", Routes: []FlowRoute{{Role: "error", Source: "E", Target: "x"}, {Role: "error", Source: "E", Target: "x"}}}, {Name: "call", Cube: "C", Routes: []FlowRoute{{Role: "fail", Target: ""}}}, {Name: "call", Cube: "C", Routes: []FlowRoute{{Role: "weird", Target: "x"}}}} {
		if err := validateCallRoutes("f", step); err == nil {
			t.Errorf("expected invalid call routes: %+v", step.Routes)
		}
	}
	for _, step := range []FlowStep{{}, {Name: "set", Next: "next", Set: []SetValue{{Path: "x"}, {Path: "x"}}}, {Name: "set", Next: "next", Set: []SetValue{{Path: "x", SourcePath: " bad "}}}, {Name: "set", Set: []SetValue{{Path: "x"}}}, {Next: "next", Set: []SetValue{{Path: "x"}}}} {
		if err := validateSetStep("f", step); err == nil {
			t.Errorf("expected invalid set: %+v", step)
		}
	}
	if err := validateSetStep("f", FlowStep{Name: "s", Next: "n", Set: []SetValue{{Path: "x"}}}); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{
		"task T {\n input Input;\n output Output;\n timeout = 5s;\n}",
		"enum E {\n A = 1;\n B = 2;\n}",
		"type S {\n id: string = 1;\n}",
	} {
		// Parsing in a complete document exercises applyBlock as well as its leaf parser.
		if _, err := ParseBytes([]byte("syntax = \"orq/v1\";\npackage p;\n" + source)); err != nil {
			t.Errorf("parse %q: %v", source, err)
		}
	}
}

func TestCoverageFlowAndDeclarationParserBranches(t *testing.T) {
	for _, raw := range []string{"receive x = R", "step x", "timer x", "finish x", "kill x", "exclusive x", "if x", "loop x", "parallel x", "inclusive x", "other x"} {
		_ = isLegacyFlowKeyword(raw)
	}
	for _, raw := range []string{"start R -> next", "start R", "start -> next"} {
		_, _ = parseStartFlowStep(raw)
	}
	for _, raw := range []string{"T Input -> next", "T -> next", "T Input Extra -> next", "T Input -> ", "T Input color red"} {
		_, _ = parseTaskFlowStep(raw)
	}
	for _, raw := range []string{"wait x 1s -> next", "wait x R timeout 1h -> next", "wait x R bad -> next", "wait x", "wait x color red"} {
		_, _ = parseWaitFlowStep(raw)
	}
	callCases := []struct {
		body    []string
		wantErr bool
	}{
		{[]string{"call x C -> next"}, false},
		{[]string{"call x C {", "on_error E -> bad", "on_fail -> bad", "}"}, false},
		{[]string{"call x C {", "on_fail -> ", "}"}, true},
		{[]string{"call x C {", "on_error E bad", "}"}, true},
		{[]string{"call x C {", "unknown", "}"}, true},
		{[]string{"call x C", "on_error E -> bad"}, false},
	}
	for _, tc := range callCases {
		_, _, err := parseCallFlowStep(tc.body, 0)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseCallFlowStep(%v) err %v", tc.body, err)
		}
	}
	joinCases := []struct {
		body    []string
		wantErr bool
	}{
		{[]string{"join j wait all {", "left", "right optional", "} -> next;"}, false},
		{[]string{"join j wait quorum 2 {", "left", "right", "}"}, false},
		{[]string{"join j wait quorum {", "left", "}"}, true},
		{[]string{"join j wait quorum two {", "left", "}"}, true},
		{[]string{"join j wait all {", "left extra unsupported", "}"}, true},
		{[]string{"join j wait all {", "left"}, true},
		{[]string{"join j wait all {", "left", "} -> "}, true},
	}
	for _, tc := range joinCases {
		_, _, err := parseJoinFlowStep(tc.body, 0)
		if (err != nil) != tc.wantErr {
			t.Errorf("parseJoinFlowStep(%v) err %v", tc.body, err)
		}
	}
	for _, body := range [][]string{{"race r {", "on wait R -> done", "on time 1s -> done", "}"}, {"race r {", "bad", "}"}, {"race  {", "}"}, {"race r {", "on wait R -> done"}} {
		_, _, _ = parseRaceFlowStep(body, 0)
	}
	for _, body := range [][]string{{"input Input", "output Output", "timeout = 5s"}, {"timeout bad"}, {"unknown"}} {
		_, _ = parseTask("T", body)
	}
	for _, body := range [][]string{{"A = 1"}, {"A = 1", "@deprecated(reason=\"old\")"}, {"invalid"}, {"A = nope"}} {
		_, _ = parseEnum("E", body)
	}
	for _, body := range [][]string{{"id: string = 1"}, {"@deprecated"}, {"invalid"}, {"id: string = nope"}} {
		_, _ = parseStruct(StructType, "S", body)
	}
}

func TestCoverageTopLevelContractValidatorBranches(t *testing.T) {
	base := func() *Document { return &Document{Syntax: "orq/v1", Package: "p"} }
	cases := []struct {
		name    string
		prepare func(*Document)
	}{
		{"missing-syntax", func(d *Document) { d.Syntax = "" }},
		{"unsupported-syntax", func(d *Document) { d.Syntax = "orq/v9" }},
		{"missing-package", func(d *Document) { d.Package = "" }},
		{"empty-import", func(d *Document) { d.Imports = []Import{{Alias: "x"}} }},
		{"duplicate-import", func(d *Document) { d.Imports = []Import{{Path: "a", Alias: "x"}, {Path: "b", Alias: "x"}} }},
		{"duplicate-alias", func(d *Document) { d.Aliases = []Alias{{Name: "T"}, {Name: "T"}} }},
		{"duplicate-struct", func(d *Document) { d.Structs = []Struct{{Kind: StructType, Name: "T"}, {Kind: StructType, Name: "T"}} }},
		{"empty-struct-kind", func(d *Document) { d.Structs = []Struct{{Name: "S"}} }},
		{"unsupported-struct-kind", func(d *Document) { d.Structs = []Struct{{Kind: StructKind("record"), Name: "S"}} }},
		{"duplicate-enum", func(d *Document) { d.Enums = []Enum{{Name: "T"}, {Name: "T"}} }},
		{"incomplete-field", func(d *Document) { d.Structs = []Struct{{Name: "S", Fields: []Field{{Name: ""}}}} }},
		{"unknown-field-type", func(d *Document) {
			d.Structs = []Struct{{Name: "S", Fields: []Field{{Name: "x", Type: TypeRef{Name: "Unknown"}, Tag: 1}}}}
		}},
		{"invalid-field-tag", func(d *Document) {
			d.Structs = []Struct{{Name: "S", Fields: []Field{{Name: "x", Type: TypeRef{Name: "string"}, Tag: 0}}}}
		}},
		{"duplicate-field-tag", func(d *Document) {
			d.Structs = []Struct{{Name: "S", Fields: []Field{{Name: "x", Type: TypeRef{Name: "string"}, Tag: 1}, {Name: "y", Type: TypeRef{Name: "string"}, Tag: 1}}}}
		}},
		{"duplicate-field-name", func(d *Document) {
			d.Structs = []Struct{{Name: "S", Fields: []Field{{Name: "x", Type: TypeRef{Name: "string"}, Tag: 1}, {Name: "x", Type: TypeRef{Name: "string"}, Tag: 2}}}}
		}},
		{"empty-enum", func(d *Document) { d.Enums = []Enum{{Name: "E"}} }},
		{"empty-enum-value", func(d *Document) { d.Enums = []Enum{{Name: "E", Values: []EnumValue{{Value: 1}}}} }},
		{"duplicate-enum-name", func(d *Document) {
			d.Enums = []Enum{{Name: "E", Values: []EnumValue{{Name: "A", Value: 1}, {Name: "A", Value: 2}}}}
		}},
		{"duplicate-enum-number", func(d *Document) {
			d.Enums = []Enum{{Name: "E", Values: []EnumValue{{Name: "A", Value: 1}, {Name: "B", Value: 1}}}}
		}},
		{"receiver-accepts", func(d *Document) { d.Receivers = []Receiver{{Name: "R"}} }},
		{"receiver-unknown-type", func(d *Document) { d.Receivers = []Receiver{{Name: "R", Accepts: "Unknown"}} }},
		{"receiver-return-type", func(d *Document) {
			d.Structs = []Struct{{Name: "S"}}
			d.Receivers = []Receiver{{Name: "R", Accepts: "S", Returns: "Unknown"}}
		}},
		{"cube-incomplete", func(d *Document) { d.Cubes = []Cube{{Name: "C", Input: "string"}} }},
		{"cube-type", func(d *Document) { d.Cubes = []Cube{{Name: "C", Input: "Unknown", Output: "string"}} }},
		{"cube-invalid-error", func(d *Document) {
			d.Cubes = []Cube{{Name: "C", Input: "string", Output: "string", Errors: []string{"9Bad"}}}
		}},
		{"cube-undeclared-route", func(d *Document) {
			d.Cubes = []Cube{{Name: "C", Input: "string", Output: "string", OnErrors: []ErrorRoute{{Error: "E", Target: "x"}}}}
		}},
		{"cube-empty-route-target", func(d *Document) {
			d.Cubes = []Cube{{Name: "C", Input: "string", Output: "string", Errors: []string{"E"}, OnErrors: []ErrorRoute{{Error: "E"}}}}
		}},
		{"cube-duplicate-route", func(d *Document) {
			d.Cubes = []Cube{{Name: "C", Input: "string", Output: "string", Errors: []string{"E"}, OnErrors: []ErrorRoute{{Error: "E", Target: "x"}, {Error: "E", Target: "y"}}}}
		}},
		{"cube-retry", func(d *Document) {
			d.Cubes = []Cube{{Name: "C", Input: "string", Output: "string", Retry: &RetryPolicy{MaxAttempts: 0}}}
		}},
		{"task-no-input", func(d *Document) { d.Tasks = []Task{{Name: "T"}} }},
		{"task-unknown-input", func(d *Document) { d.Tasks = []Task{{Name: "T", Input: "Unknown"}} }},
		{"task-unknown-output", func(d *Document) { d.Tasks = []Task{{Name: "T", Input: "string", Output: "Unknown"}} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := base()
			tc.prepare(d)
			if err := Validate(d); err == nil {
				t.Fatal("invalid contract accepted")
			}
		})
	}
	if err := Validate(base()); err != nil {
		t.Fatalf("empty valid contract rejected: %v", err)
	}
}

func TestCoverageFlowScopeValidatorBranches(t *testing.T) {
	base := func(scopes ...FlowScope) Flow {
		return Flow{Name: "F", Steps: []FlowStep{{Name: "inside", Kind: FlowStepKindTimer}, {Name: "outside", Kind: FlowStepKindEnd, Status: "ok"}}, Scopes: scopes}
	}
	cases := []Flow{
		base(FlowScope{Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside", Condition: "stop"}}}),
		base(FlowScope{Name: "s"}),
		base(FlowScope{Name: "s", Blocks: []string{"missing"}, Interrupts: []FlowRoute{{Target: "outside", Condition: "stop"}}}),
		base(FlowScope{Name: "s", Blocks: []string{"inside", "inside"}, Interrupts: []FlowRoute{{Target: "outside", Condition: "stop"}}}),
		base(FlowScope{Name: "s1", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside", Condition: "stop"}}}, FlowScope{Name: "s2", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside", Condition: "stop"}}}),
		base(FlowScope{Name: "s", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "missing", Condition: "stop"}}}),
		base(FlowScope{Name: "s", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "inside", Condition: "stop"}}}),
		base(FlowScope{Name: "s", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside"}}}),
		base(FlowScope{Name: "s", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside", Delay: "1s", Condition: "stop"}}}),
		base(FlowScope{Name: "s", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside", Delay: "bad"}}}),
		base(FlowScope{Name: "s", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside", Delay: "1s"}}}, FlowScope{Name: "s", Blocks: []string{"outside"}, Interrupts: []FlowRoute{{Target: "inside", Condition: "stop"}}}),
	}
	for i, flow := range cases {
		if err := validateFlowScopes(flow); err == nil {
			t.Errorf("invalid scope case %d accepted", i)
		}
	}
	if err := validateFlowScopes(base(FlowScope{Name: "s", Blocks: []string{"inside"}, Interrupts: []FlowRoute{{Target: "outside", Delay: "1s"}}})); err != nil {
		t.Fatalf("valid scope rejected: %v", err)
	}
}

func TestCoverageParserPolicySetAndScopeEdges(t *testing.T) {
	for _, input := range [][]string{
		{"retry {", "max_attempts = 3", "backoff = 1s", "}"},
		{"retry {", "max_attempts = nope", "}"},
		{"retry {", "max_attempts", "}"},
		{"retry {", "other x", "}"},
		{"retry {", "max_attempts = 1"},
	} {
		_, _, _ = parseRetryPolicy(input, 0)
	}
	for _, input := range [][]string{
		{"scope work {", "block step", "after 1s -> timeout", "when ready -> done", "}"},
		{"scope {", "}"},
		{"scope work", "}"},
		{"scope work {", "block a b", "}"},
		{"scope work {", "after 1s", "}"},
		{"scope work {", "unknown", "}"},
		{"scope work {", "block x"},
	} {
		_, _, _ = parseFlowScope(input, 0)
	}
	for _, raw := range []string{"x = true", "x = ${a.b}", "x = ${ }", " = true", "x = ", "x", "x = {"} {
		_, _ = parseSetValue(raw)
	}
	for _, input := range [][]string{{"set x {", "value = true", "}", "} -> done;"}, {"set x {", "value = true", "}"}, {"set  {", "}"}, {"set x -> target color blue {", "}"}, {"set x {", "bad", "}"}} {
		_, _, _ = parseSetFlowStep(input, 0)
	}
	for _, input := range [][]string{{"A = 3"}, {"backoff = 1s"}, {"max_attempts = 2"}} {
		_, _, _ = parseRetryPolicy(append([]string{"retry {"}, append(input, "}")...), 0)
	}
	file := filepath.Join(t.TempDir(), "valid.orq")
	if err := os.WriteFile(file, []byte("syntax = \"orq/v1\";\npackage p;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(file); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(filepath.Join(t.TempDir(), "missing.orq")); err == nil {
		t.Fatal("missing file parsed")
	}
}

func TestCoverageLocalGitImportLookupFailures(t *testing.T) {
	root := t.TempDir()
	if _, ok := localGitRemoteImportFilePath(root, "host/repo/file.orq"); ok {
		t.Fatal("directory without git origin resolved remote path")
	}
	if err := exec.Command("git", "init", root).Run(); err != nil {
		t.Fatal(err)
	}
	if _, ok := localGitRemoteImportFilePath(root, "host/repo/file.orq"); ok {
		t.Fatal("repo without origin resolved remote path")
	}
	if err := exec.Command("git", "-C", root, "remote", "add", "origin", "https://github.com/acme/project.git").Run(); err != nil {
		t.Fatal(err)
	}
	if _, ok := localGitRemoteImportFilePath(root, "github.com/elsewhere/project/file.orq"); ok {
		t.Fatal("different remote repository matched")
	}
	if rel, ok := localGitRemoteImportFilePath(root, "https://github.com/acme/project"); ok || rel != "" {
		t.Fatalf("repository root without file returned %q, %v", rel, ok)
	}
}

func TestCoverageFinalParserResolverAndValidatorBranches(t *testing.T) {
	if _, err := parseAlias("no equals"); err == nil {
		t.Fatal("invalid alias parsed")
	}
	if err := statementError("test", "", nil, "hint"); err == nil {
		t.Fatal("empty statement error missing")
	}
	if err := statementError("test", "xylophone", nil, "hint"); err == nil {
		t.Fatal("unknown statement error missing")
	}
	for _, raw := range []string{"end", "end ok", "end ok done returns", "end ok done unknown"} {
		_, _ = parseEndFlowStep(raw)
	}
	for _, body := range [][]string{{"fork group {", "-> a", "-> b", "}"}, {"fork  {", "}"}, {"fork group {", "bad", "}"}, {"fork group {", "-> a"}} {
		_, _, _ = parseRouteGatewayFlowStep(body, 0, "fork", FlowStepKindFork)
	}
	for _, body := range [][]string{{"repeat poll timeout 1m -> timeout {", "again when ready after 1s -> poll", "}"}, {"repeat poll", "}"}, {"repeat poll timeout 1m -> timeout {", "bad", "}"}, {"repeat poll timeout 1m -> timeout {", "again when ready after 1s -> poll"}} {
		_, _, _ = parseRepeatFlowStep(body, 0)
	}
	if !isIdentifier("Ångström2") || isIdentifier("2bad") || isIdentifier("bad-name") {
		t.Fatal("identifier checks unexpected")
	}
	if err := validateRaceRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleOnTime, Delay: "1s"}, {Role: "unknown"}}}, nil); err == nil {
		t.Fatal("unknown race route role accepted")
	}
	if err := validateLoopRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleRepeat, Condition: "again"}, {Role: FlowRouteRoleExit, Condition: "done"}}}); err == nil {
		t.Fatal("loop without default accepted")
	}
	if err := validateLoopRoutes("f", FlowStep{Routes: []FlowRoute{{Role: FlowRouteRoleRepeat}, {Role: FlowRouteRoleExit, IsDefault: true}}}); err == nil {
		t.Fatal("loop conditional route without condition accepted")
	}
	RewriteQualifiedReferences(nil, map[string]string{"a": "b"})
	doc := &Document{Aliases: []Alias{{Name: "T", TargetType: TypeRef{Name: "a.Type"}}}, Structs: []Struct{{Fields: []Field{{Type: TypeRef{Name: "a.Field"}}}}}, Receivers: []Receiver{{Accepts: "a.Input", Returns: "a.Output", Emits: []string{"a.Event"}}}, Cubes: []Cube{{Input: "a.Input", Output: "a.Output"}}, Flows: []Flow{{Receiver: "a.R", Returns: "a.Value", Steps: []FlowStep{{Cube: "a.C", Receiver: "a.R"}}}}}
	RewriteQualifiedReferences(doc, map[string]string{"a": "b"})
	if doc.Aliases[0].TargetType.Name != "b.Type" || doc.Flows[0].Steps[0].Cube != "b.C" {
		t.Fatalf("qualified references not rewritten: %+v", doc)
	}
	if rewriteQualifiedAlias("plain", map[string]string{"plain": "next"}) != "plain" || rewriteQualifiedAlias("a.Type", map[string]string{"a": ""}) != "a.Type" || rewriteQualifiedAlias("a.Type", map[string]string{"a": "a"}) != "a.Type" {
		t.Fatal("qualified alias no-op cases changed")
	}
	_ = normalizeRemoteRepo("git@host:group/repo.git")
	for _, body := range [][]string{{"@deprecated", "returns output"}, {"receive old"}, {"legacyStatement"}} {
		_, _ = parseFlow("F", body)
	}
	for _, body := range [][]string{{"timeout"}, {"@deprecated", "input Input"}, {"unknown"}} {
		_, _ = parseTask("T", body)
	}
	for _, input := range []string{"", "some-name", "_leading", "alreadyExported", "éclair"} {
		_ = ExportName(input)
	}
	for _, input := range []string{"", "// comment", `value = "// kept" // removed`, `value = "escaped \\" // kept"`} {
		_ = stripComment(input)
	}
	for _, input := range []string{"@required @deprecated(reason=\"old\")", "@", "name @required"} {
		_ = parseAttributes(input)
	}
}

func TestCoverageValidateFlowReferenceAndTypeBranches(t *testing.T) {
	base := func(steps ...FlowStep) *Document {
		return &Document{Syntax: "orq/v1", Package: "p", Receivers: []Receiver{{Name: "R", Accepts: "A"}}, Cubes: []Cube{{Name: "C", Input: "A", Output: "B"}}, Tasks: []Task{{Name: "T", Input: "A"}}, Flows: []Flow{{Name: "F", Steps: steps}}}
	}
	cases := []struct {
		name string
		doc  *Document
	}{
		{"missing-start", base()},
		{"unknown-flow-receiver", func() *Document { d := base(); d.Flows[0].Receiver = "Missing"; return d }()},
		{"unknown-start-receiver", base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "Missing"})},
		{"unknown-cube", base(FlowStep{Name: "c", Kind: FlowStepKindService, Cube: "Missing"})},
		{"cube-input-mismatch", func() *Document {
			d := base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "c", Kind: FlowStepKindService, Cube: "C"})
			d.Cubes[0].Input = "B"
			return d
		}()},
		{"unknown-task", base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "t", Kind: FlowStepKindTask, Task: "Missing"})},
		{"unknown-wait-receiver", base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "w", Kind: FlowStepKindWait, Receiver: "Missing", Timeout: "1s"})},
		{"wait-no-timeout", base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "w", Kind: FlowStepKindWait, Receiver: "R"})},
		{"wait-bad-timeout", base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "w", Kind: FlowStepKindWait, Receiver: "R", Timeout: "bad"})},
		{"wait-bad-duration", base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "w", Kind: FlowStepKindWait, Duration: "bad"})},
		{"unknown-receive", base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "r", Kind: FlowStepKindReceive, Receiver: "Missing"})},
		{"unsupported-step", base(FlowStep{Name: "s", Kind: "custom"})},
		{"multiple-starts", base(FlowStep{Name: "s1", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "s2", Kind: FlowStepKindStart, Receiver: "R"})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateFlows(tc.doc, nil); err == nil {
				t.Fatal("invalid flow accepted")
			}
		})
	}
	qualified := base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "remote.R"}, FlowStep{Name: "c", Kind: FlowStepKindService, Cube: "remote.C"}, FlowStep{Name: "t", Kind: FlowStepKindTask, Task: "remote.T"})
	if err := validateFlows(qualified, map[string]struct{}{"remote": {}}); err != nil {
		t.Fatalf("qualified imported flow rejected: %v", err)
	}
	known := base(FlowStep{Name: "s", Kind: FlowStepKindStart, Receiver: "R"}, FlowStep{Name: "w", Kind: FlowStepKindWait, Receiver: "R", Timeout: "1s"}, FlowStep{Name: "r", Kind: FlowStepKindReceive, Receiver: "R"}, FlowStep{Name: "c", Kind: FlowStepKindService, Cube: "C", Routes: []FlowRoute{{Role: "fail", Target: "done"}}}, FlowStep{Name: "end", Kind: FlowStepKindEnd, Status: "ok"})
	if err := validateFlows(known, nil); err != nil {
		t.Fatalf("known flow rejected: %v", err)
	}
}
