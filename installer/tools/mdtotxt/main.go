// Command mdtotxt converts the small Markdown subset used by INSTALL.md
// files into plain ASCII text (CRLF line endings) that the Inno Setup
// wizard can display in a text box.
//
// Usage: mdtotxt <input.md> <output.txt>
package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
)

var (
	linkRE   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	boldRE   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	codeRE   = regexp.MustCompile("`([^`]+)`")
	tableSep = regexp.MustCompile(`^\|?[\s:|-]+\|?$`)
)

// Convert renders markdown as plain text with LF line endings.
func Convert(md string) string {
	var out []string
	inFence := false
	for _, raw := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		line := strings.TrimRight(raw, " \t")
		if strings.HasPrefix(line, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			out = append(out, "    "+line)
			continue
		}
		switch {
		case strings.HasPrefix(line, "# "):
			t := strings.ToUpper(inline(line[2:]))
			out = append(out, t, strings.Repeat("=", len(t)), "")
			continue
		case strings.HasPrefix(line, "## "):
			t := inline(line[3:])
			out = append(out, "", t, strings.Repeat("-", len(t)))
			continue
		case strings.HasPrefix(line, "### "):
			out = append(out, "", inline(line[4:])+":")
			continue
		case strings.HasPrefix(line, "|"):
			if tableSep.MatchString(line) {
				continue
			}
			cells := strings.Split(strings.Trim(line, "|"), "|")
			for i := range cells {
				cells[i] = inline(strings.TrimSpace(cells[i]))
			}
			out = append(out, "  * "+strings.Join(cells, "  -  "))
			continue
		}
		out = append(out, inline(line))
	}
	return ascii(strings.Join(collapse(out), "\n")) + "\n"
}

func inline(s string) string {
	s = linkRE.ReplaceAllString(s, "$1 ($2)")
	s = boldRE.ReplaceAllString(s, "$1")
	return codeRE.ReplaceAllString(s, "$1")
}

// collapse removes runs of blank lines.
func collapse(lines []string) []string {
	var out []string
	blank := false
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			if blank || len(out) == 0 {
				continue
			}
			blank = true
		} else {
			blank = false
		}
		out = append(out, l)
	}
	return out
}

func ascii(s string) string {
	r := strings.NewReplacer("‘", "'", "’", "'", "“", `"`, "”", `"`, "…", "...", "–", "-", "—", ",")
	s = r.Replace(s)
	var b strings.Builder
	for _, c := range s {
		if c == '\n' || (c >= 32 && c < 127) {
			b.WriteRune(c)
		} else {
			b.WriteRune('?')
		}
	}
	return b.String()
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: mdtotxt <input.md> <output.txt>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	text := strings.ReplaceAll(Convert(string(data)), "\n", "\r\n")
	if err := os.WriteFile(os.Args[2], []byte(text), 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
