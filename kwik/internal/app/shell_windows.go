//go:build windows

package app

import (
	"context"
	"os/exec"
	"strings"
	"syscall"

	"github.com/drexx-technologies/kwik/internal/kerr"
)

// shellCommand runs script through cmd.exe. Arguments containing a double
// quote cannot be passed through cmd.exe safely and are rejected.
func shellCommand(ctx context.Context, script string, args []string) (*exec.Cmd, error) {
	full := script
	for _, a := range args {
		if strings.ContainsRune(a, '"') {
			return nil, kerr.Wrap(kerr.ErrInvalidInput, "arguments containing a double quote are not supported on Windows")
		}
		if a == "" || strings.ContainsAny(a, " \t&|<>^()") {
			a = `"` + a + `"`
		}
		full += " " + a
	}
	cmd := exec.CommandContext(ctx, "cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd.exe /d /s /c "` + full + `"`}
	return cmd, nil
}
