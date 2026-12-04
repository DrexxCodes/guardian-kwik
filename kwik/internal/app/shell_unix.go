//go:build !windows

package app

import (
	"context"
	"os/exec"
	"strings"
)

// shellCommand runs script through sh, appending args safely quoted.
func shellCommand(ctx context.Context, script string, args []string) (*exec.Cmd, error) {
	full := script
	for _, a := range args {
		full += " '" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return exec.CommandContext(ctx, "/bin/sh", "-c", full), nil
}
