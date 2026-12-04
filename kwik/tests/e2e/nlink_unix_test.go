//go:build !windows

package e2e

import (
	"os"
	"syscall"
)

func nlink(fi os.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return uint64(st.Nlink), true
}
