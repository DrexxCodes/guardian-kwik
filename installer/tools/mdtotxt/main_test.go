package main

import (
	"strings"
	"testing"
)

func TestConvert(t *testing.T) {
	md := "# Kwik\n\n**Developed by Drexx**\n\n## What it does\n\n- Fast `kwik add`\n- See [docs](https://x.y)\n\n| Part | What |\n|---|---|\n| `kwik` | The tool |\n\n```\nkwik init\n```\n\n\n\nA dash — and a quote “x” and é.\n"
	got := Convert(md)
	for _, want := range []string{"KWIK\n====", "Developed by Drexx", "What it does\n------------", "- Fast kwik add", "docs (https://x.y)", "  * Part  -  What", "  * kwik  -  The tool", "    kwik init", "A dash , and a quote \"x\" and ?."} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "|---") || strings.Contains(got, "```") || strings.Contains(got, "\n\n\n") {
		t.Errorf("markup left behind:\n%s", got)
	}
	for _, c := range got {
		if c > 126 {
			t.Fatalf("non-ASCII rune %q", c)
		}
	}
}
