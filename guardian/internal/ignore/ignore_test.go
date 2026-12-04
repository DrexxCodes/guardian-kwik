package ignore

import (
	"strings"
	"testing"
)

func TestMatcher(t *testing.T) {
	m, err := Parse(strings.NewReader(`
# comment
node_modules/
*.log
/build
docs/**/draft.md
!keep.log
`))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"node_modules", true, true},
		{"packages/a/node_modules", true, true},
		{"node_modules", false, false}, // dir-only rule
		{"app.log", false, true},
		{"sub/app.log", false, true},
		{"keep.log", false, false}, // negation
		{"build", true, true},
		{"src/build", true, false}, // anchored
		{"docs/a/b/draft.md", false, true},
		{"docs/draft.md", false, true},
		{"src/main.go", false, false},
	}
	for _, c := range cases {
		if got := m.Ignored(c.path, c.isDir); got != c.want {
			t.Errorf("Ignored(%q,%v)=%v want %v", c.path, c.isDir, got, c.want)
		}
	}
}

func TestDefaultRules(t *testing.T) {
	m := Default()
	for _, p := range []string{".git", ".next", "dist", "build", "node_modules"} {
		if !m.Ignored(p, true) {
			t.Errorf("%s should be ignored by default", p)
		}
	}
	if !m.Ignored(".DS_Store", false) || !m.Ignored(".env", false) {
		t.Error("defaults should ignore .DS_Store and .env")
	}
}

func TestIsSensitive(t *testing.T) {
	yes := []string{".env", ".env.local", ".env.production", "cfg/server.pem", "a/b/tls.key", "id_rsa", "id_ed25519", "credentials.json", ".netrc"}
	no := []string{".env.example", ".env.sample", "main.go", "keyboard.ts", "environment.md", "monkey.txt"}
	for _, p := range yes {
		if !IsSensitive(p) {
			t.Errorf("%s should be sensitive", p)
		}
	}
	for _, p := range no {
		if IsSensitive(p) {
			t.Errorf("%s should not be sensitive", p)
		}
	}
}
