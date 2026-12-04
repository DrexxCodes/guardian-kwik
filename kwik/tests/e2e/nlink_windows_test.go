//go:build windows

package e2e

import "os"

func nlink(os.FileInfo) (uint64, bool) { return 0, false }
