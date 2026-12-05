//go:build !windows

package main

import "os"

// enableVT is a no-op: Unix terminals already understand ANSI colors.
func enableVT(*os.File) bool { return true }
