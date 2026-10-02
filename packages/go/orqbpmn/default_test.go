package orqbpmn

import (
	"encoding/xml"
	"os"
	"testing"

	"github.com/QaraLabs/OrqFlow/packages/go/orqgraph"
)

func TestImportCamundaImplicitDefaultDoesNotPreemptCondition(t *testing.T) {
	source := []byte(`<definitions><process id="p" isExecutable="true"><startEvent id="s"/><exclusiveGateway id="g"/><endEvent id="fallback"/><endEvent id="matched"/><sequenceFlow id="start" sourceRef="s" targetRef="g"/><sequenceFlow id="first" sourceRef="g" targetRef="fallback"/><sequenceFlow id="second" sourceRef="g" targetRef="matched"><conditionExpression>${approved == true}</conditionExpression></sequenceFlow></process></definitions>`)
	result, err := Import(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := orqgraph.Validate(result.Definition); err != nil {
		t.Fatal(err)
	}
	outs := result.Definition.BlockMap()["g"].Outgoing
	if len(outs) != 2 || outs[0].ID != "first" || !outs[0].IsDefault || outs[0].Condition != "" || outs[1].Condition != "approved == true" {
		t.Fatalf("wrong Camunda default semantics: %+v", outs)
	}
}

func TestImportRejectsAmbiguousImplicitDefaults(t *testing.T) {
	for _, attribute := range []string{"", ` default="first"`} {
		result, err := Import([]byte(`<definitions><process id="p" isExecutable="true"><startEvent id="s"/><exclusiveGateway id="g"` + attribute + `/><endEvent id="a"/><endEvent id="b"/><sequenceFlow id="start" sourceRef="s" targetRef="g"/><sequenceFlow id="first" sourceRef="g" targetRef="a"/><sequenceFlow id="second" sourceRef="g" targetRef="b"/></process></definitions>`))
		if err == nil || !hasDiagnostic(result.Report.Diagnostics, "ambiguous_gateway_default") {
			t.Fatalf("ambiguous default accepted: %+v %v", result, err)
		}
	}
}

func TestSyntheticReferencesRemainDeployableXML(t *testing.T) {
	for _, path := range []string{"../../../examples/bpmn/process_a.bpmn", "../../../examples/bpmn/process_b.bpmn"} {
		t.Run(path, func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			root := new(element)
			if err := xml.Unmarshal(raw, root); err != nil {
				t.Fatal(err)
			}
			ids := map[string]bool{}
			all(root, func(e *element) {
				if id := e.attr("id"); id != "" {
					if ids[id] {
						t.Errorf("duplicate id %s", id)
					}
					ids[id] = true
				}
			})
			all(root, func(e *element) {
				for _, name := range []string{"sourceRef", "targetRef", "attachedToRef", "bpmnElement", "default", "errorRef", "messageRef"} {
					if ref := e.attr(name); ref != "" && !ids[ref] {
						t.Errorf("unresolved %s=%s", name, ref)
					}
				}
				if (e.XMLName.Local == "incoming" || e.XMLName.Local == "outgoing") && !ids[e.Text] {
					t.Errorf("unresolved flow reference %s", e.Text)
				}
			})
		})
	}
}
