package e2e

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/drexx-technologies/kwik/internal/app"
	"github.com/drexx-technologies/kwik/internal/testutil/fakenpm"
)

// TestRealNodeResolvesTransitiveDependencies proves the layout works with
// Node itself: nested conflicting versions, transitive requires and .bin.
func TestRealNodeResolvesTransitiveDependencies(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	e := setup(t)
	e.srv.Publish(fakenpm.Pkg{Name: "wa", Version: "1.0.0", Deps: map[string]string{"c": "^1.0.0"},
		Files: map[string]string{"index.js": "module.exports = 'wa uses c ' + require('c');\n"}})
	e.srv.Publish(fakenpm.Pkg{Name: "wb", Version: "1.0.0", Deps: map[string]string{"c": "^2.0.0"},
		Files: map[string]string{"index.js": "module.exports = 'wb uses c ' + require('c');\n"}})
	e.srv.Publish(fakenpm.Pkg{Name: "cli", Version: "1.0.0", Deps: map[string]string{"c": "^1.0.0"},
		Files: map[string]string{"bin.js": "#!/usr/bin/env node\nconsole.log('cli ran with ' + require('c'));\n"},
		Bin:   map[string]string{"cli": "bin.js"}})
	e.writePkg(`{"name":"demo","dependencies":{"wa":"^1.0.0","wb":"^1.0.0","cli":"^1.0.0"}}`)
	if _, err := e.app().Install(context.Background(), e.proj, app.InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "-e", "console.log(require('wa')); console.log(require('wb'))")
	cmd.Dir = e.proj
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node failed: %v\n%s", err, out)
	}
	if got := string(out); !strings.Contains(got, `wa uses c c@1.5.0`) || !strings.Contains(got, `wb uses c c@2.1.0`) {
		t.Fatalf("wrong transitive resolution:\n%s", got)
	}
	run := exec.Command(node, e.proj+"/node_modules/.bin/cli")
	run.Dir = e.proj
	if out, err := run.CombinedOutput(); err != nil || !strings.Contains(string(out), "cli ran with c@1.5.0") {
		t.Fatalf("bin failed: %v\n%s", err, out)
	}
}
