package semver

import (
	"fmt"
	"strconv"
	"strings"
)

// ParseRange parses an npm range such as "^1.2.3 || >=2 <3".
func ParseRange(s string) (Range, error) {
	var r Range
	for _, part := range strings.Split(s, "||") {
		set, err := parseSet(strings.TrimSpace(part))
		if err != nil {
			return Range{}, err
		}
		r.sets = append(r.sets, set)
	}
	return r, nil
}

func parseSet(s string) ([]comparator, error) {
	if i := strings.Index(s, " - "); i >= 0 {
		lo, hi := strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+3:])
		a, err := desugar(">=", lo)
		if err != nil {
			return nil, err
		}
		b, err := desugar("<=", hi)
		if err != nil {
			return nil, err
		}
		return append(a, b...), nil
	}
	tokens := joinOperators(strings.Fields(s))
	if len(tokens) == 0 {
		return desugar("", "*")
	}
	var out []comparator
	for _, tok := range tokens {
		op, rest := splitOp(tok)
		cs, err := desugar(op, rest)
		if err != nil {
			return nil, err
		}
		out = append(out, cs...)
	}
	return out, nil
}

// joinOperators glues "<=" "1.2.3" into "<=1.2.3".
func joinOperators(fields []string) []string {
	var out []string
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if isBareOp(f) && i+1 < len(fields) {
			out = append(out, f+fields[i+1])
			i++
			continue
		}
		out = append(out, f)
	}
	return out
}

func isBareOp(s string) bool {
	switch s {
	case ">", ">=", "<", "<=", "=", "^", "~", "~>":
		return true
	}
	return false
}

func splitOp(tok string) (string, string) {
	for _, op := range []string{">=", "<=", "~>", ">", "<", "=", "^", "~"} {
		if strings.HasPrefix(tok, op) {
			return op, strings.TrimSpace(tok[len(op):])
		}
	}
	return "", tok
}

type partial struct {
	major, minor, patch int
	nMajor, nMinor      bool // present
	nPatch              bool
	pre                 []string
}

func parsePartial(s string) (partial, error) {
	s = strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(s), "="), "v")
	if s == "" || s == "*" || strings.EqualFold(s, "x") {
		return partial{}, nil
	}
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var p partial
	if i := strings.IndexByte(s, '-'); i >= 0 {
		p.pre = strings.Split(s[i+1:], ".")
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) > 3 {
		return p, fmt.Errorf("invalid range %q", s)
	}
	nums := [3]*int{&p.major, &p.minor, &p.patch}
	flags := [3]*bool{&p.nMajor, &p.nMinor, &p.nPatch}
	wild := false
	for i, part := range parts {
		if part == "" || part == "*" || strings.EqualFold(part, "x") {
			wild = true
			continue
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || wild {
			return p, fmt.Errorf("invalid range %q", s)
		}
		*nums[i], *flags[i] = n, true
	}
	return p, nil
}

func ver(maj, min, pat int, pre ...string) Version {
	return Version{Major: maj, Minor: min, Patch: pat, Pre: pre}
}

// below returns an exclusive upper bound "<x.y.z-0".
func below(maj, min, pat int) comparator {
	return comparator{"<", ver(maj, min, pat, "0")}
}

func desugar(op, s string) ([]comparator, error) {
	p, err := parsePartial(s)
	if err != nil {
		return nil, err
	}
	low := ver(p.major, p.minor, p.patch, p.pre...)
	ge := comparator{">=", low}
	switch op {
	case "^":
		switch {
		case !p.nMajor:
			return []comparator{ge}, nil
		case p.major > 0 || !p.nMinor:
			return []comparator{ge, below(p.major+1, 0, 0)}, nil
		case p.minor > 0 || !p.nPatch:
			return []comparator{ge, below(0, p.minor+1, 0)}, nil
		}
		return []comparator{ge, below(0, 0, p.patch+1)}, nil
	case "~", "~>":
		switch {
		case !p.nMajor:
			return []comparator{ge}, nil
		case !p.nMinor:
			return []comparator{ge, below(p.major+1, 0, 0)}, nil
		}
		return []comparator{ge, below(p.major, p.minor+1, 0)}, nil
	case ">":
		switch {
		case !p.nMajor:
			return []comparator{{"<", ver(0, 0, 0)}}, nil // matches nothing
		case !p.nMinor:
			return []comparator{{">=", ver(p.major+1, 0, 0)}}, nil
		case !p.nPatch:
			return []comparator{{">=", ver(p.major, p.minor+1, 0)}}, nil
		}
		return []comparator{{">", low}}, nil
	case ">=":
		return []comparator{ge}, nil
	case "<":
		return []comparator{{"<", low}}, nil
	case "<=":
		switch {
		case !p.nMajor:
			return nil, nil
		case !p.nMinor:
			return []comparator{below(p.major+1, 0, 0)}, nil
		case !p.nPatch:
			return []comparator{below(p.major, p.minor+1, 0)}, nil
		}
		return []comparator{{"<=", low}}, nil
	}
	// exact or x-range
	switch {
	case !p.nMajor:
		return []comparator{ge}, nil
	case !p.nMinor:
		return []comparator{ge, below(p.major+1, 0, 0)}, nil
	case !p.nPatch:
		return []comparator{ge, below(p.major, p.minor+1, 0)}, nil
	}
	return []comparator{{"=", low}}, nil
}
