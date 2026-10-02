package orqbpmn

import (
	"strings"
	"testing"
)

func TestImporterRejectsUnrepresentedBehavior(t *testing.T) {
	cases := []struct{ name, body, code string }{
		{"missing node id", `<startEvent/><endEvent id="e"/>`, "missing_id"},
		{"service implementation", `<serviceTask id="s" c:type="expression"/>`, "unsupported_service_implementation"},
		{"service topic", `<serviceTask id="s" c:type="external"/>`, "missing_topic"},
		{"message reference", `<receiveTask id="s" messageRef="missing"/>`, "unresolved_message"},
		{"empty subprocess", `<subProcess id="s"/>`, "missing_subprocess_start"},
		{"event subprocess", `<subProcess id="s" triggeredByEvent="true"><startEvent id="a"/></subProcess>`, "unsupported_event_subprocess"},
		{"message start", `<startEvent id="s"><messageEventDefinition/></startEvent>`, "unsupported_start_event"},
		{"call", `<callActivity id="s" calledElement="other"/>`, "unsupported_activity"},
		{"transaction", `<transaction id="s"/>`, "unsupported_activity"},
		{"event gateway", `<eventBasedGateway id="s"/>`, "unsupported_gateway"},
		{"complex gateway", `<complexGateway id="s"/>`, "unsupported_gateway"},
		{"signal end", `<endEvent id="s"><signalEventDefinition/></endEvent>`, "unsupported_throw"},
		{"signal throw", `<intermediateThrowEvent id="s"><signalEventDefinition/></intermediateThrowEvent>`, "unsupported_throw"},
		{"empty catch", `<intermediateCatchEvent id="s"/>`, "unsupported_catch"},
		{"calendar timer", `<intermediateCatchEvent id="s"><timerEventDefinition><timeDate>2026-01-01</timeDate></timerEventDefinition></intermediateCatchEvent>`, "unsupported_catch"},
		{"script condition", `<intermediateCatchEvent id="s"><conditionalEventDefinition><condition language="groovy">true</condition></conditionalEventDefinition></intermediateCatchEvent>`, "unsupported_catch"},
		{"multiple catch", `<intermediateCatchEvent id="s"><conditionalEventDefinition/><timerEventDefinition/></intermediateCatchEvent>`, "unsupported_catch"},
		{"orphan boundary", `<boundaryEvent id="s" attachedToRef="missing"><errorEventDefinition/></boundaryEvent>`, "unresolved_boundary_attachment"},
		{"empty boundary", `<task id="a"/><boundaryEvent id="s" attachedToRef="a"/>`, "unsupported_boundary"},
		{"boundary timer", `<task id="a"/><boundaryEvent id="s" attachedToRef="a"><timerEventDefinition><timeCycle>R3/PT1H</timeCycle></timerEventDefinition></boundaryEvent>`, "unsupported_boundary"},
		{"boundary condition", `<task id="a"/><boundaryEvent id="s" attachedToRef="a"><conditionalEventDefinition/></boundaryEvent>`, "unsupported_boundary"},
		{"boundary script", `<task id="a"/><boundaryEvent id="s" attachedToRef="a"><conditionalEventDefinition><condition language="groovy">true</condition></conditionalEventDefinition></boundaryEvent>`, "unsupported_boundary"},
		{"boundary signal", `<task id="a"/><boundaryEvent id="s" attachedToRef="a"><signalEventDefinition/></boundaryEvent>`, "unsupported_boundary"},
		{"boundary multiple", `<task id="a"/><boundaryEvent id="s" attachedToRef="a"><errorEventDefinition/><escalationEventDefinition/></boundaryEvent>`, "unsupported_boundary"},
		{"conditional default", `<exclusiveGateway id="s" default="f"/><endEvent id="e"/><sequenceFlow id="f" sourceRef="s" targetRef="e"><conditionExpression>true</conditionExpression></sequenceFlow>`, "condition_on_default_flow"},
		{"flow target", `<startEvent id="s"/><sequenceFlow id="f" sourceRef="s" targetRef="missing"/>`, "unresolved_flow"},
		{"flow source", `<endEvent id="e"/><sequenceFlow id="f" sourceRef="missing" targetRef="e"/>`, "unresolved_flow"},
		{"exclusive job", `<task id="s" c:exclusive="true"/>`, "unsupported_extension"},
		{"async invalid", `<task id="s" c:asyncBefore="yes"/>`, "unsupported_extension"},
		{"topic wrong activity", `<task id="s" c:topic="x"/>`, "unsupported_extension"},
		{"external wrong activity", `<task id="s" c:type="external"/>`, "unsupported_extension"},
		{"message ref wrong activity", `<task id="s" messageRef="x"/>`, "unsupported_attribute"},
		{"noninterrupting start", `<startEvent id="s" isInterrupting="false"/>`, "unsupported_attribute"},
		{"invalid cancel flag", `<task id="a"/><boundaryEvent id="s" attachedToRef="a" cancelActivity="maybe"><errorEventDefinition/></boundaryEvent>`, "unsupported_attribute"},
		{"compensation", `<task id="s" isForCompensation="true"/>`, "unsupported_attribute"},
		{"mapping name", `<task id="s"><extensionElements><c:inputOutput><c:inputParameter>value</c:inputParameter></c:inputOutput></extensionElements></task>`, "unsupported_mapping"},
		{"mapping script", `<task id="s"><extensionElements><c:inputOutput><c:inputParameter name="x"><c:script>run()</c:script></c:inputParameter></c:inputOutput></extensionElements></task>`, "unsupported_mapping_script"},
		{"mapping source nested", `<task id="s"><extensionElements><c:inputOutput><c:inputParameter name="x"><c:source><c:list/></c:source></c:inputParameter></c:inputOutput></extensionElements></task>`, "unsupported_mapping_structure"},
		{"mapping parameter kind", `<task id="s"><extensionElements><c:inputOutput><c:other name="x">1</c:other></c:inputOutput></extensionElements></task>`, "unsupported_mapping"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			r, err := Import([]byte(`<definitions xmlns:c="http://camunda.org/schema/1.0/bpmn"><process id="p" isExecutable="true">` + tt.body + `</process></definitions>`))
			if err == nil || r == nil || !hasDiagnostic(r.Report.Diagnostics, tt.code) {
				t.Fatalf("expected %s diagnostic: result=%+v err=%v", tt.code, r, err)
			}
		})
	}
}

func TestImporterRejectsIncompleteXMLAndEmptyProcess(t *testing.T) {
	for _, raw := range []string{`<definitions><process id="p"><task`, `<definitions><process id="p"></definitions>`, `<definitions><process id="p" isExecutable="true"/></definitions>`} {
		if _, err := Import([]byte(raw)); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
}

func TestImporterRetainsMappingExpressionsAndErrorCodes(t *testing.T) {
	source := `<definitions xmlns:c="http://camunda.org/schema/1.0/bpmn"><error id="err" errorCode="DECLINED"/><process id="p" isExecutable="true"><task id="work"><extensionElements><c:inputOutput><c:inputParameter name="a"><c:source>${amount}</c:source></c:inputParameter><c:inputParameter name="b">${customer}</c:inputParameter><c:outputParameter name="result">done</c:outputParameter></c:inputOutput></extensionElements></task><boundaryEvent id="boundary" attachedToRef="work"><errorEventDefinition errorRef="err"/></boundaryEvent></process></definitions>`
	r, err := Import([]byte(source))
	if err != nil {
		t.Fatal(err)
	}
	work := r.Definition.BlockMap()["work"]
	if len(work.InputMappings) != 2 || work.InputMappings[0].Expression != "amount" || work.InputMappings[1].Expression != "customer" || len(work.OutputMappings) != 1 || work.OutputMappings[0].Value != "done" {
		t.Fatalf("mapping semantics lost: %+v", work)
	}
	if len(r.Definition.Scopes) != 1 || r.Definition.Scopes[0].Interrupts[0].ErrorCode != "DECLINED" {
		t.Fatalf("error reference lost: %+v", r.Definition.Scopes)
	}
	r, err = Import([]byte(strings.ReplaceAll(source, `errorRef="err"`, `errorRef="external-code"`)))
	if err != nil {
		t.Fatal(err)
	}
	if r.Definition.Scopes[0].Interrupts[0].ErrorCode != "external-code" {
		t.Fatal("unresolved code should be retained")
	}
}

func TestImporterRejectsMalformedDiagramCoordinates(t *testing.T) {
	for _, shape := range []string{`<BPMNShape bpmnElement="s"/>`, `<BPMNShape bpmnElement="s"><Bounds x="1" y="bad" width="10" height="20"/></BPMNShape>`, `<BPMNShape bpmnElement="s"><Bounds x="1" y="2" width="bad" height="20"/></BPMNShape>`} {
		r, err := Import([]byte(`<definitions><process id="p" isExecutable="true"><startEvent id="s"/></process>` + shape + `</definitions>`))
		if err == nil || r == nil || !hasDiagnostic(r.Report.Diagnostics, "invalid_di_bounds") {
			t.Fatalf("invalid geometry accepted: %v", err)
		}
	}
}
