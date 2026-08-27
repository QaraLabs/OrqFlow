package runtime

import (
	"testing"
	"time"
)

func TestResolveDurationSupportsContextAndISO8601(t *testing.T) {
	duration, err := resolveDuration("${retry.duration}", map[string]any{"retry": map[string]any{"duration": "P1DT2H3M4S"}})
	if err != nil {
		t.Fatal(err)
	}
	want := 26*time.Hour + 3*time.Minute + 4*time.Second
	if duration != want {
		t.Fatalf("got %s, want %s", duration, want)
	}
}

func TestResolveDurationSupportsBPMNTimerForms(t *testing.T) {
	for raw, want := range map[string]time.Duration{"PT1H": time.Hour, "P10D": 10 * 24 * time.Hour} {
		got, err := resolveDuration(raw, nil)
		if err != nil {
			t.Fatalf("resolveDuration(%q): %v", raw, err)
		}
		if got != want {
			t.Fatalf("resolveDuration(%q)=%s, want %s", raw, got, want)
		}
	}
}
