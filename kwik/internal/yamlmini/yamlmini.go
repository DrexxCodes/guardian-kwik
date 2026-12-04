// Package yamlmini parses the small YAML subset used by Guardian config
// files: nested maps by two-space indentation, "key: value" scalars,
// comments, and quoted strings. Lists and anchors are not supported.
//
// It exists so Guardian v0.1 has no third-party dependencies. It can be
// replaced by a full YAML library behind the config package later.
package yamlmini

import (
	"fmt"
	"strconv"
	"strings"
)

// Parse reads data into nested map[string]any (values are string or map).
func Parse(data []byte) (map[string]any, error) {
	type frame struct {
		indent int
		m      map[string]any
	}
	root := map[string]any{}
	stack := []frame{{-1, root}}
	for n, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, " \r")
		trimmed := strings.TrimLeft(line, " ")
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "\t") {
			return nil, fmt.Errorf("line %d: tabs are not allowed for indentation", n+1)
		}
		indent := len(line) - len(trimmed)
		key, val, ok := splitKV(trimmed)
		if !ok || key == "" {
			return nil, fmt.Errorf("line %d: expected \"key: value\"", n+1)
		}
		for len(stack) > 1 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		parent := stack[len(stack)-1].m
		if val == "" {
			child := map[string]any{}
			parent[key] = child
			stack = append(stack, frame{indent, child})
			continue
		}
		parent[key] = unquote(val)
	}
	return root, nil
}

func splitKV(s string) (key, val string, ok bool) {
	if strings.HasSuffix(s, ":") {
		return strings.TrimSpace(strings.TrimSuffix(s, ":")), "", true
	}
	i := strings.Index(s, ": ")
	if i < 0 {
		return "", "", false
	}
	return strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+2:]), true
}

func unquote(v string) string {
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
	}
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return v[1 : len(v)-1]
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = strings.TrimSpace(v[:i])
	}
	return v
}

// String returns the scalar at path, or "" if absent.
func String(m map[string]any, path ...string) string {
	cur := m
	for i, p := range path {
		v, ok := cur[p]
		if !ok {
			return ""
		}
		if i == len(path)-1 {
			s, _ := v.(string)
			return s
		}
		next, ok := v.(map[string]any)
		if !ok {
			return ""
		}
		cur = next
	}
	return ""
}

// Bool returns the boolean at path or def when absent or unparsable.
func Bool(m map[string]any, def bool, path ...string) bool {
	s := String(m, path...)
	if s == "" {
		return def
	}
	b, err := strconv.ParseBool(s)
	if err != nil {
		return def
	}
	return b
}

// Quote renders s as a safe scalar for writing.
func Quote(s string) string {
	if s == "" || s != strings.TrimSpace(s) || strings.ContainsAny(s, "#\"'\n") || strings.Contains(s, ": ") {
		return strconv.Quote(s)
	}
	return s
}
