package materialize

import (
	"strings"
	"testing"
)

func TestWindowsShim(t *testing.T) {
	got := WindowsShim("@scope/tool", "bin/run.js")
	want := "node \"%~dp0\\..\\@scope\\tool\\bin\\run.js\" %*"
	if !strings.Contains(got, want) || !strings.Contains(got, shimMarker) || !strings.Contains(got, "\r\n") {
		t.Fatalf("shim:\n%q", got)
	}
}
