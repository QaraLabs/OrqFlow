package orqcontract

import "testing"

func TestValidateDurationExpressionSupportsRuntimeForms(t *testing.T) {
	for _, value := range []string{"1h", "PT1H", "P10D", "${timeouts.approval}"} {
		if err := ValidateDurationExpression(value); err != nil {
			t.Fatalf("ValidateDurationExpression(%q): %v", value, err)
		}
	}
	for _, value := range []string{"", "P10M", "${}"} {
		if err := ValidateDurationExpression(value); err == nil {
			t.Fatalf("ValidateDurationExpression(%q) unexpectedly succeeded", value)
		}
	}
}
