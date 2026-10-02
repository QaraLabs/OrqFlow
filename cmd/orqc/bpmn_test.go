package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

const simpleBPMN = `<?xml version="1.0"?>
<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL" xmlns:camunda="http://camunda.org/schema/1.0/bpmn" targetNamespace="https://example.org">
<process id="Demo" isExecutable="true">
<startEvent id="start"/><serviceTask id="work" camunda:type="external" camunda:topic="demo-work"/><endEvent id="end"/>
<sequenceFlow id="first" sourceRef="start" targetRef="work"/><sequenceFlow id="last" sourceRef="work" targetRef="end"/>
</process></definitions>`

func TestImportCheckAndGenerateGraph(t *testing.T) {
	dir := t.TempDir()
	input, output, report := filepath.Join(dir, "demo.bpmn"), filepath.Join(dir, "demo.orq.json"), filepath.Join(dir, "report.json")
	if err := os.WriteFile(input, []byte(simpleBPMN), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout bytes.Buffer
	if err := run([]string{"import-bpmn", input, output, "--report", report}, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	graph, err := orqgraph.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if graph.Name != "Demo" || len(graph.Blocks) != 3 || graph.BlockMap()["work"].Topic != "demo-work" {
		t.Fatalf("wrong imported graph: %+v", graph)
	}
	if _, err := os.Stat(report); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{input, output} {
		if err := run([]string{"check", source}, &stdout, &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := run([]string{"generate", output, filepath.Join(dir, "gen"), "--package", "demo"}, &stdout, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "gen", "demo", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no generated package: %v %v", files, err)
	}
}

func TestImportDoesNotOverwriteInputOrWriteUnsupportedGraph(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "demo.bpmn")
	if err := os.WriteFile(input, []byte(simpleBPMN), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"import-bpmn", input, input}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted input overwrite")
	}
	if err := run([]string{"import-bpmn", input, "one.json", "--out", "two.json"}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted conflicting output flags")
	}
	unsupported := strings.Replace(simpleBPMN, `<serviceTask id="work" camunda:type="external" camunda:topic="demo-work"/>`, `<scriptTask id="work" scriptFormat="javascript"><script>sideEffect()</script></scriptTask>`, 1)
	if err := os.WriteFile(input, []byte(unsupported), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "invalid.orq.json")
	if err := run([]string{"import-bpmn", input, output}, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
		t.Fatal("accepted unsupported execution")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("unsupported import wrote executable output: %v", err)
	}
}
