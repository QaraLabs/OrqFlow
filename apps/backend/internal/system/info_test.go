package system

import (
	"runtime"
	"strings"
	"testing"
)

func TestCurrentInfo(t *testing.T) {
	info := Current()
	if info.Product != "OrqFlow" || info.Version != "dev" || info.GoVersion != runtime.Version() {
		t.Fatalf("unexpected system info: %+v", info)
	}
	if want := runtime.GOOS + "/" + runtime.GOARCH; info.Platform != want || !strings.Contains(info.Platform, "/") {
		t.Fatalf("unexpected platform %q", info.Platform)
	}
}
