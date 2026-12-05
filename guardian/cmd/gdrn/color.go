package main

// colorSupported decides whether output may carry ANSI colors: only on a
// terminal, never when NO_COLOR is set to anything (https://no-color.org),
// and not on a "dumb" terminal.
func colorSupported(isTerminal bool, getenv func(string) string) bool {
	return isTerminal && getenv("NO_COLOR") == "" && getenv("TERM") != "dumb"
}
