package orqbpmn

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestImportSyntheticFixtures(t *testing.T) {
	cases := []struct {
		file                                                                    string
		executable, flows, starts, ends, services, receives                     int
		gateways                                                                map[orqgraph.BlockKind]int
		conditions, defaults, scopes, interrupts, inputMappings, outputMappings int
	}{
		{"../../../examples/bpmn/process_a.bpmn", 264, 347, 9, 10, 90, 11, map[orqgraph.BlockKind]int{orqgraph.BlockKindExclusiveGateway: 63, orqgraph.BlockKindInclusiveGateway: 19, orqgraph.BlockKindParallelGateway: 28}, 100, 44, 13, 9, 3, 5},
		{"../../../examples/bpmn/process_b.bpmn", 113, 134, 4, 12, 30, 4, map[orqgraph.BlockKind]int{orqgraph.BlockKindExclusiveGateway: 29, orqgraph.BlockKindInclusiveGateway: 2, orqgraph.BlockKindParallelGateway: 16}, 34, 18, 3, 4, 0, 0},
	}
	for _, tc := range cases {
		t.Run(strings.TrimSuffix(strings.TrimPrefix(tc.file, "../../../examples/bpmn/"), ".bpmn"), func(t *testing.T) {
			data, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Import(data)
			if err != nil {
				t.Fatalf("Import() error = %v", err)
			}
			if len(got.Report.Diagnostics) != 0 {
				t.Fatalf("unexpected diagnostics: %#v", got.Report.Diagnostics)
			}
			if got.Report.ExecutableElements != tc.executable || got.Report.Flows != tc.flows || len(got.Report.MappedIDs) != tc.executable+tc.flows {
				t.Fatalf("incorrect accounted counts: %#v", got.Report)
			}
			if got.Definition.SchemaVersion != orqgraph.SchemaVersion || got.Definition.Semantics != orqgraph.SemanticsBPMN {
				t.Fatalf("graph schema not marked BPMN: %#v", got.Definition)
			}
			if err := orqgraph.Validate(got.Definition); err != nil {
				t.Fatalf("imported graph is invalid: %v", err)
			}
			counts := map[orqgraph.BlockKind]int{}
			var starts, ends, services, receives, conditions, defaults, ins, outs int
			for _, b := range got.Definition.Blocks {
				counts[b.Kind]++
				if b.Kind == orqgraph.BlockKindStart {
					starts++
				}
				if b.SourceKind == "endEvent" {
					ends++
					if b.EndStatus == "" {
						t.Errorf("end %q has no end status", b.ID)
					}
				}
				if b.Kind == orqgraph.BlockKindService {
					services++
					if b.Topic == "" {
						t.Errorf("service %q has no topic", b.ID)
					}
				}
				if b.Kind == orqgraph.BlockKindReceive {
					receives++
					if b.Topic == "" {
						t.Errorf("receive %q has no topic", b.ID)
					}
				}
				if b.Position != nil && (b.Position.Width <= 0 || b.Position.Height <= 0) {
					t.Errorf("invalid DI bounds on %q", b.ID)
				}
				ins += len(b.InputMappings)
				outs += len(b.OutputMappings)
				for _, edge := range b.Outgoing {
					if edge.Condition != "" {
						conditions++
					}
					if edge.IsDefault {
						defaults++
					}
					if edge.ID == "" {
						t.Error("flow ID was dropped")
					}
				}
			}
			if starts != tc.starts || ends != tc.ends || services != tc.services || receives != tc.receives {
				t.Fatalf("node counts start/end/service/receive = %d/%d/%d/%d", starts, ends, services, receives)
			}
			for kind, want := range tc.gateways {
				if counts[kind] != want {
					t.Errorf("gateway %q count = %d, want %d", kind, counts[kind], want)
				}
			}
			if conditions != tc.conditions || defaults != tc.defaults {
				t.Fatalf("routing conditions/defaults = %d/%d, want %d/%d", conditions, defaults, tc.conditions, tc.defaults)
			}
			if len(got.Definition.Scopes) != tc.scopes || ins != tc.inputMappings || outs != tc.outputMappings {
				t.Fatalf("scopes/mappings = %d/%d/%d, want %d/%d/%d", len(got.Definition.Scopes), ins, outs, tc.scopes, tc.inputMappings, tc.outputMappings)
			}
			interrupts := 0
			for _, s := range got.Definition.Scopes {
				for _, i := range s.Interrupts {
					interrupts++
					if i.Target == "" {
						t.Error("scope interrupt has no target")
					}
				}
			}
			if interrupts != tc.interrupts {
				t.Fatalf("interrupts = %d, want %d", interrupts, tc.interrupts)
			}
			wantWorkflowID := "reference_a"
			if strings.HasSuffix(tc.file, "process_b.bpmn") {
				wantWorkflowID = "reference_b"
			}
			if got.Definition.Name != wantWorkflowID {
				t.Fatalf("workflow ID = %q, want neutral fixture ID %q", got.Definition.Name, wantWorkflowID)
			}
			prefix := "process_a_id_"
			if wantWorkflowID == "reference_b" {
				prefix = "process_b_id_"
			}
			for _, id := range got.Report.MappedIDs {
				if !strings.HasPrefix(id, prefix) {
					t.Fatalf("non-neutral ID prefix in import report: %q", id)
				}
			}
			again, err := Import(data)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, again) {
				t.Fatal("import is not repeatable")
			}
			encoded, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			var roundTrip Result
			if err := json.Unmarshal(encoded, &roundTrip); err != nil || !reflect.DeepEqual(got, &roundTrip) {
				t.Fatalf("result JSON round trip failed: %v", err)
			}
		})
	}
}

func TestImportReportsUnsupportedExecutableFeatures(t *testing.T) {
	cases := []struct{ name, xml, code string }{
		{"not executable", `<definitions><process id="p" isExecutable="false"><startEvent id="s"/></process></definitions>`, "non_executable_process"},
		{"unsupported attribute", `<definitions><process id="p" isExecutable="true"><startEvent id="s" custom="x"/></process></definitions>`, "unsupported_attribute"},
		{"unsupported extension", `<definitions xmlns:c="http://camunda.org/schema/1.0/bpmn"><process id="p" isExecutable="true"><startEvent id="s"><extensionElements><c:formData/></extensionElements></startEvent></process></definitions>`, "unsupported_extension"},
		{"expression language", `<definitions><process id="p" isExecutable="true"><startEvent id="s"/><endEvent id="e"/><sequenceFlow id="f" sourceRef="s" targetRef="e"><conditionExpression language="other">x</conditionExpression></sequenceFlow></process></definitions>`, "unsupported_expression_language"},
		{"unsupported catch event", `<definitions><process id="p" isExecutable="true"><intermediateCatchEvent id="e"><signalEventDefinition/></intermediateCatchEvent></process></definitions>`, "unsupported_catch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Import([]byte(tc.xml))
			if err == nil {
				t.Fatal("Import() error = nil, want unsupported diagnostic")
			}
			if got == nil {
				t.Fatal("Import() result = nil, want partial report")
			}
			if !hasDiagnostic(got.Report.Diagnostics, tc.code) {
				t.Fatalf("missing %q diagnostic: %#v", tc.code, got.Report.Diagnostics)
			}
		})
	}
}

func TestImportRejectsMalformedOrAmbiguousDefinitions(t *testing.T) {
	for _, data := range [][]byte{[]byte(`<definitions>`), []byte(`<definitions/>`), []byte(`<notDefinitions/>`), []byte(`<definitions><process id="a"/><process id="b"/></definitions>`)} {
		if got, err := Import(data); err == nil || got != nil {
			t.Errorf("Import(%q) = (%v, %v), want (nil, error)", data, got, err)
		}
	}
}

func TestImportFlowOrderAndNoMutation(t *testing.T) {
	source := []byte(`<definitions xmlns="http://www.omg.org/spec/BPMN/20100524/MODEL"><process id="p" isExecutable="true"><startEvent id="s"/><task id="a"/><endEvent id="z"/><sequenceFlow id="f1" sourceRef="s" targetRef="a"/><sequenceFlow id="f2" sourceRef="a" targetRef="z"/></process></definitions>`)
	before := append([]byte(nil), source...)
	got, err := Import(source)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(source, before) {
		t.Fatal("Import mutated caller's XML bytes")
	}
	if len(got.Definition.Blocks[0].Outgoing) != 1 || got.Definition.Blocks[0].Outgoing[0].ID != "f1" {
		t.Fatalf("start outgoing edge was not retained: %#v", got.Definition.Blocks[0].Outgoing)
	}
	if got.Definition.Blocks[0].Outgoing[0].To != "a" {
		t.Fatalf("flow target = %q, want task ID", got.Definition.Blocks[0].Outgoing[0].To)
	}
}

func TestImportRejectsStandardDataAssociations(t *testing.T) {
	source := `<definitions><process id="p" isExecutable="true">
<startEvent id="start"/><task id="work"><ioSpecification><dataInput id="in" name="payload"/></ioSpecification>
<dataInputAssociation><sourceRef>input</sourceRef><targetRef>in</targetRef></dataInputAssociation>
<dataOutputAssociation><sourceRef>out</sourceRef><targetRef>result</targetRef></dataOutputAssociation>
</task><endEvent id="end"/><sequenceFlow id="a" sourceRef="start" targetRef="work"/><sequenceFlow id="b" sourceRef="work" targetRef="end"/>
</process></definitions>`
	got, err := Import([]byte(source))
	if err == nil {
		t.Fatal("Import() accepted unsupported standard BPMN data associations")
	}
	if got == nil || !hasDiagnostic(got.Report.Diagnostics, "unsupported_data_association") {
		t.Fatalf("missing data-association diagnostic: %#v", got)
	}
	count := 0
	for _, issue := range got.Report.Diagnostics {
		if issue.Code == "unsupported_data_association" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("data association diagnostics = %d, want both input and output", count)
	}
}

func TestImportRejectsNestedMappingStructures(t *testing.T) {
	for _, nested := range []string{
		`<camunda:list><camunda:value>one</camunda:value></camunda:list>`,
		`<camunda:map><camunda:entry key="one">value</camunda:entry></camunda:map>`,
	} {
		source := `<definitions xmlns:camunda="http://camunda.org/schema/1.0/bpmn"><process id="p" isExecutable="true">
<startEvent id="start"/><task id="work"><extensionElements><camunda:inputOutput><camunda:inputParameter name="nested">` + nested + `</camunda:inputParameter></camunda:inputOutput></extensionElements></task>
<endEvent id="end"/><sequenceFlow id="a" sourceRef="start" targetRef="work"/><sequenceFlow id="b" sourceRef="work" targetRef="end"/>
</process></definitions>`
		got, err := Import([]byte(source))
		if err == nil {
			t.Fatalf("Import() accepted nested mapping %s", nested)
		}
		if got == nil || !hasDiagnostic(got.Report.Diagnostics, "unsupported_mapping_structure") {
			t.Fatalf("missing nested mapping diagnostic for %s: %#v", nested, got)
		}
	}
}

func TestImportPlainIntermediateThrowEventAsPassThroughTask(t *testing.T) {
	source := `<definitions><process id="p" isExecutable="true">
<startEvent id="start"/><intermediateThrowEvent id="raise"/><endEvent id="end"/>
<sequenceFlow id="a" sourceRef="start" targetRef="raise"/><sequenceFlow id="b" sourceRef="raise" targetRef="end"/>
</process></definitions>`
	got, err := Import([]byte(source))
	if err != nil {
		t.Fatalf("Import(): %v", err)
	}
	if err := orqgraph.Validate(got.Definition); err != nil {
		t.Fatalf("Validate(imported graph): %v", err)
	}
	block := got.Definition.BlockMap()["raise"]
	if block.Kind != orqgraph.BlockKindTask || block.SourceKind != "intermediateThrowEvent" || block.ThrowKind != "" {
		t.Fatalf("intermediate throw mapping was not preserved: %+v", block)
	}
}

func TestImportRejectsIntermediateThrowBehaviors(t *testing.T) {
	for _, eventDefinition := range []string{
		`<error id="order-error" errorCode="ORDER_FAILED"/><errorEventDefinition errorRef="order-error"/>`,
		`<escalation id="review" escalationCode="REVIEW_REQUIRED"/><escalationEventDefinition escalationRef="review"/>`,
	} {
		source := `<definitions><process id="p" isExecutable="true"><startEvent id="start"/><intermediateThrowEvent id="raise">` + eventDefinition + `</intermediateThrowEvent><endEvent id="end"/><sequenceFlow id="a" sourceRef="start" targetRef="raise"/><sequenceFlow id="b" sourceRef="raise" targetRef="end"/></process></definitions>`
		got, err := Import([]byte(source))
		if err == nil {
			t.Fatalf("Import() accepted intermediate throw behavior %s", eventDefinition)
		}
		if got == nil || !hasDiagnostic(got.Report.Diagnostics, "unsupported_intermediate_throw") {
			t.Fatalf("missing unsupported intermediate throw diagnostic for %s: %#v", eventDefinition, got)
		}
	}
}

func TestImportRejectsNonInterruptingBoundaryEvent(t *testing.T) {
	source := `<definitions xmlns:camunda="http://camunda.org/schema/1.0/bpmn"><process id="p" isExecutable="true">
<startEvent id="start"/><serviceTask id="work" camunda:type="external" camunda:topic="work"/><endEvent id="end"/>
<boundaryEvent id="timer" attachedToRef="work" cancelActivity="false"><timerEventDefinition><timeDuration>PT5M</timeDuration></timerEventDefinition></boundaryEvent>
<task id="timeout"/><endEvent id="timeout-end"/><sequenceFlow id="a" sourceRef="start" targetRef="work"/><sequenceFlow id="b" sourceRef="work" targetRef="end"/><sequenceFlow id="c" sourceRef="timer" targetRef="timeout"/><sequenceFlow id="d" sourceRef="timeout" targetRef="timeout-end"/>
</process></definitions>`
	got, err := Import([]byte(source))
	if err == nil {
		t.Fatal("Import() accepted non-interrupting boundary event")
	}
	if got == nil || !hasDiagnostic(got.Report.Diagnostics, "unsupported_non_interrupting_boundary") {
		t.Fatalf("missing non-interrupting boundary diagnostic: %#v", got)
	}
}

func TestImportRejectsInvalidDiagramBounds(t *testing.T) {
	for _, bounds := range []string{
		`<Bounds x="bad" y="20" width="100" height="40"/>`,
		`<Bounds x="10" y="20" width="0" height="40"/>`,
		`<Bounds x="10" y="20" width="100" height="-1"/>`,
		`<Bounds x="10" y="20" width="100"/>`,
	} {
		source := `<definitions><process id="p" isExecutable="true"><startEvent id="start"/><task id="work"/><endEvent id="end"/><sequenceFlow id="a" sourceRef="start" targetRef="work"/><sequenceFlow id="b" sourceRef="work" targetRef="end"/></process><BPMNDiagram><BPMNPlane><BPMNShape bpmnElement="work">` + bounds + `</BPMNShape></BPMNPlane></BPMNDiagram></definitions>`
		got, err := Import([]byte(source))
		if err == nil {
			t.Fatalf("Import() accepted bounds %s", bounds)
		}
		if got == nil || !hasDiagnostic(got.Report.Diagnostics, "invalid_di_bounds") {
			t.Fatalf("missing invalid DI bounds diagnostic for %s: %#v", bounds, got)
		}
	}
}

func hasDiagnostic(items []Diagnostic, code string) bool {
	for _, d := range items {
		if d.Code == code {
			return true
		}
	}
	return false
}
