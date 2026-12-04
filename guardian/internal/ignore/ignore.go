// Package ignore implements .guardianignore matching (gitignore-style subset)
// and the built-in secret guard that withholds sensitive files by default.
//
// Supported syntax: comments (#), negation (!), trailing "/" for directories,
// leading "/" or an inner "/" to anchor to the project root, and the globs
// "*", "?" and "**". Character classes ([abc]) are not supported.
package ignore

import (
	"bufio"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

// DefaultRules is written to a new project's .guardianignore and used when
// a project has none.
const DefaultRules = `# Guardian ignore rules (gitignore-style)
node_modules/
.git/
.next/
dist/
build/
.env
*.log
.DS_Store
`

type rule struct {
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

// Matcher evaluates ignore rules. The last matching rule wins.
type Matcher struct{ rules []rule }

// Default returns a Matcher for DefaultRules.
func Default() *Matcher {
	m, _ := Parse(strings.NewReader(DefaultRules))
	return m
}

// Parse reads ignore rules from r.
func Parse(r io.Reader) (*Matcher, error) {
	m := &Matcher{}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), " \t\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		rl, err := compile(line)
		if err != nil {
			return nil, gerr.Wrap(gerr.ErrInvalidInput, "bad ignore rule %q: %v", line, err)
		}
		m.rules = append(m.rules, rl)
	}
	return m, sc.Err()
}

func compile(line string) (rule, error) {
	var rl rule
	if strings.HasPrefix(line, "!") {
		rl.negate = true
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		rl.dirOnly = true
		line = strings.TrimRight(line, "/")
	}
	anchored := strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	if line == "" {
		return rl, io.ErrUnexpectedEOF
	}
	expr := globToRegex(line)
	if anchored {
		expr = "^" + expr + "$"
	} else {
		expr = "(?:^|/)" + expr + "$"
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return rl, err
	}
	rl.re = re
	return rl, nil
}

func globToRegex(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		switch c := p[i]; c {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				if i+2 < len(p) && p[i+2] == '/' {
					b.WriteString("(?:.*/)?")
					i += 2
				} else {
					b.WriteString(".*")
					i++
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return b.String()
}

// Ignored reports whether the slash-separated relative path is ignored.
func (m *Matcher) Ignored(rel string, isDir bool) bool {
	ignored := false
	for _, r := range m.rules {
		if r.dirOnly && !isDir {
			continue
		}
		if r.re.MatchString(rel) {
			ignored = !r.negate
		}
	}
	return ignored
}

// IsSensitive reports whether a file looks like it holds secrets: env files,
// private keys, SSH keys and credential files. Such files are withheld from
// snapshots unless the user explicitly overrides.
func IsSensitive(rel string) bool {
	lower := strings.ToLower(path.Base(rel))
	switch lower {
	case ".env.example", ".env.sample", ".env.template", ".env.dist":
		return false
	case ".env", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
		".netrc", ".pgpass", "credentials", "credentials.json":
		return true
	}
	if strings.HasPrefix(lower, ".env.") {
		return true
	}
	for _, suffix := range []string{".pem", ".key", ".p12", ".pfx"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	return false
}
