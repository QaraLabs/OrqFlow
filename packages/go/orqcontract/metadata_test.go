package orqcontract

import "testing"

func TestDSLMetadataCoversKeywordsAndFlowKinds(t *testing.T) {
	keywords := stringSet(DSLKeywords())
	for _, keyword := range []string{
		KeywordReceiver,
		KeywordCube,
		KeywordFlow,
		KeywordBackends,
		KeywordStep,
		KeywordBackend,
		KeywordOnError,
		KeywordDefault,
		KeywordBlock,
	} {
		if _, ok := keywords[keyword]; !ok {
			t.Fatalf("DSLKeywords is missing %q", keyword)
		}
	}
	if _, ok := keywords["uses"]; ok {
		t.Fatal("DSLKeywords should not include removed keyword uses")
	}

	for _, kind := range BuiltInFlowStepKinds() {
		if !IsBuiltInFlowStepKind(kind) {
			t.Fatalf("flow step kind %s is built in but not recognized", kind)
		}
		metadata, ok := FlowStepMetadata(kind)
		if !ok {
			t.Fatalf("flow step kind %s has no metadata", kind)
		}
		if metadata.VisualLabel == "" || metadata.VisualIcon == "" || metadata.LSPSymbolKind == 0 || metadata.DocsExample == "" {
			t.Fatalf("flow step kind %s has incomplete metadata: %+v", kind, metadata)
		}
	}
}

func TestMetadataAccessorsReturnCopies(t *testing.T) {
	constructs := TopLevelBlockMetadata()
	if len(constructs) == 0 {
		t.Fatalf("expected top-level metadata with allowed fields, got %+v", constructs)
	}
	fieldIndex := -1
	for index, construct := range constructs {
		if len(construct.AllowedFields) > 0 {
			fieldIndex = index
			break
		}
	}
	if fieldIndex < 0 {
		t.Fatalf("expected at least one top-level metadata item with allowed fields, got %+v", constructs)
	}
	constructs[fieldIndex].AllowedFields[0] = "mutated"
	if TopLevelBlockMetadata()[fieldIndex].AllowedFields[0] == "mutated" {
		t.Fatal("top-level metadata accessor leaked mutable allowed fields")
	}

	keywords := DSLKeywords()
	keywords[0] = "mutated"
	if DSLKeywords()[0] == "mutated" {
		t.Fatal("DSLKeywords leaked mutable keyword slice")
	}
}

func TestParserKeywordScopesComeFromMetadata(t *testing.T) {
	if !sameStringSet(FlowFieldKeywords(), []string{KeywordReceive, KeywordStep, KeywordTask, KeywordTimer, KeywordKill, KeywordFinish, KeywordExclusive, KeywordIf, KeywordLoop, KeywordParallel, KeywordInclusive, KeywordReturns}) {
		t.Fatalf("unexpected flow field keywords: %+v", FlowFieldKeywords())
	}
	if FlowStepKeyword(FlowStepKindService) != KeywordStep {
		t.Fatalf("service step keyword = %q, want %q", FlowStepKeyword(FlowStepKindService), KeywordStep)
	}
	if !sameStringSet(LoopRouteKeywords(), []string{KeywordRepeat, KeywordExit}) {
		t.Fatalf("unexpected loop route keywords: %+v", LoopRouteKeywords())
	}
}

func stringSet(values []string) map[string]struct{} {
	set := make(map[string]struct{}, len(values))
	for _, value := range values {
		set[value] = struct{}{}
	}
	return set
}

func sameStringSet(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	leftSet := stringSet(left)
	for _, value := range right {
		if _, ok := leftSet[value]; !ok {
			return false
		}
	}
	return true
}
