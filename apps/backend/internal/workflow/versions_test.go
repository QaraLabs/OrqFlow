package workflow

import "testing"

func TestParseEffectiveVersion(t *testing.T) {
	for _, item := range []struct {
		name     string
		base     string
		revision int
		want     string
		wantErr  bool
	}{
		{name: "base", base: "v1.2.3", revision: 1, want: "v1.2.3"},
		{name: "zero", base: "v1.2.3", revision: 0, want: "v1.2.3"},
		{name: "revision", base: "v1.2.3", revision: 2, want: "v1.2.3-2"},
		{name: "missing-prefix", base: "1.2.3", revision: 1, wantErr: true},
		{name: "short", base: "v1.2", revision: 1, wantErr: true},
		{name: "non-number", base: "v1.two.3", revision: 1, wantErr: true},
	} {
		t.Run(item.name, func(t *testing.T) {
			got, err := ParseEffectiveVersion(item.base, item.revision)
			if item.wantErr {
				if err == nil {
					t.Fatalf("expected error, got version %q", got)
				}
				return
			}
			if err != nil || got != item.want {
				t.Fatalf("got version=%q err=%v, want %q", got, err, item.want)
			}
		})
	}
}
