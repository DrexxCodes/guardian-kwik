// Package node reads and writes the files a normal Node project already has:
// package.json (canonical, edited in place with key order preserved) and
// package-lock.json (read only, used as an install source).
package node

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/drexx-technologies/kwik/internal/kerr"
)

// PackageJSON preserves the original key order and untouched values.
type PackageJSON struct {
	keys   []string
	raw    map[string]json.RawMessage
	indent string

	Name                 string
	Version              string
	Dependencies         map[string]string
	DevDependencies      map[string]string
	OptionalDependencies map[string]string
	Scripts              map[string]string
}

// FileName is the manifest name.
const FileName = "package.json"

// Parse reads package.json bytes.
func Parse(data []byte) (*PackageJSON, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "package.json must be a JSON object")
	}
	p := &PackageJSON{raw: map[string]json.RawMessage{}, indent: detectIndent(data)}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return nil, kerr.Wrap(kerr.ErrInvalidInput, "package.json: %v", err)
		}
		key, _ := kt.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, kerr.Wrap(kerr.ErrInvalidInput, "package.json: %v", err)
		}
		if _, dup := p.raw[key]; !dup {
			p.keys = append(p.keys, key)
		}
		p.raw[key] = v
	}
	if _, err := dec.Token(); err != nil && !errors.Is(err, io.EOF) {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "package.json: %v", err)
	}
	_ = json.Unmarshal(p.raw["name"], &p.Name)
	_ = json.Unmarshal(p.raw["version"], &p.Version)
	p.Dependencies = decodeMap(p.raw["dependencies"])
	p.DevDependencies = decodeMap(p.raw["devDependencies"])
	p.OptionalDependencies = decodeMap(p.raw["optionalDependencies"])
	p.Scripts = decodeMap(p.raw["scripts"])
	return p, nil
}

func decodeMap(raw json.RawMessage) map[string]string {
	m := map[string]string{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m)
	}
	return m
}

// New returns a fresh package.json for kwik init.
func New(name string) *PackageJSON {
	p := &PackageJSON{raw: map[string]json.RawMessage{}, indent: "  ",
		Dependencies: map[string]string{}, DevDependencies: map[string]string{}, OptionalDependencies: map[string]string{}}
	p.setRaw("name", name)
	p.setRaw("version", "1.0.0")
	p.setRaw("private", true)
	p.Name, p.Version = name, "1.0.0"
	return p
}

func (p *PackageJSON) setRaw(key string, v any) {
	b, _ := json.Marshal(v)
	if _, ok := p.raw[key]; !ok {
		p.keys = append(p.keys, key)
	}
	p.raw[key] = b
}

// Read loads dir/package.json; kerr.ErrNoProject if missing.
func Read(dir string) (*PackageJSON, error) {
	data, err := os.ReadFile(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, kerr.Wrap(kerr.ErrNoProject, "in %s", dir)
	}
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

// AllDependencies merges runtime, dev and optional dependencies the way an
// install sees them. Optional entries win over duplicates.
func (p *PackageJSON) AllDependencies() (all map[string]string, optional map[string]bool) {
	all, optional = map[string]string{}, map[string]bool{}
	for k, v := range p.Dependencies {
		all[k] = v
	}
	for k, v := range p.DevDependencies {
		all[k] = v
	}
	for k, v := range p.OptionalDependencies {
		all[k] = v
		optional[k] = true
	}
	return all, optional
}

// SetDependency records name@spec in dependencies or devDependencies and
// removes it from the other group so a package lives in exactly one.
func (p *PackageJSON) SetDependency(name, spec string, dev bool) {
	if dev {
		p.DevDependencies[name] = spec
		delete(p.Dependencies, name)
	} else {
		p.Dependencies[name] = spec
		delete(p.DevDependencies, name)
	}
}

// RemoveDependency deletes name from every dependency group and reports
// whether it was present.
func (p *PackageJSON) RemoveDependency(name string) bool {
	found := false
	for _, m := range []map[string]string{p.Dependencies, p.DevDependencies, p.OptionalDependencies} {
		if _, ok := m[name]; ok {
			delete(m, name)
			found = true
		}
	}
	return found
}

// Marshal renders package.json with the original key order. Dependency
// groups are written sorted by name; every other value is kept as read.
func (p *PackageJSON) Marshal() ([]byte, error) {
	groups := map[string]map[string]string{
		"dependencies":         p.Dependencies,
		"devDependencies":      p.DevDependencies,
		"optionalDependencies": p.OptionalDependencies,
	}
	keys := append([]string(nil), p.keys...)
	for _, g := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		if len(groups[g]) > 0 && !contains(keys, g) {
			keys = append(keys, g)
		}
	}
	var buf bytes.Buffer
	buf.WriteString("{\n")
	first := true
	for _, k := range keys {
		var val []byte
		if m, isGroup := groups[k]; isGroup {
			if len(m) == 0 {
				if _, had := p.raw[k]; !had {
					continue
				}
			}
			val = marshalSorted(m, p.indent)
		} else {
			var ind bytes.Buffer
			if err := json.Indent(&ind, p.raw[k], p.indent[:0], p.indent); err != nil {
				return nil, err
			}
			val = bytes.ReplaceAll(ind.Bytes(), []byte("\n"), []byte("\n"+p.indent))
		}
		if !first {
			buf.WriteString(",\n")
		}
		first = false
		kb, _ := json.Marshal(k)
		buf.WriteString(p.indent)
		buf.Write(kb)
		buf.WriteString(": ")
		buf.Write(val)
	}
	buf.WriteString("\n}\n")
	return buf.Bytes(), nil
}

func marshalSorted(m map[string]string, indent string) []byte {
	if len(m) == 0 {
		return []byte("{}")
	}
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Strings(names)
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, n := range names {
		nb, _ := json.Marshal(n)
		vb, _ := json.Marshal(m[n])
		b.WriteString(indent + indent)
		b.Write(nb)
		b.WriteString(": ")
		b.Write(vb)
		if i < len(names)-1 {
			b.WriteString(",")
		}
		b.WriteString("\n")
	}
	b.WriteString(indent + "}")
	return b.Bytes()
}

// Write saves dir/package.json atomically.
func Write(dir string, p *PackageJSON) error {
	data, err := p.Marshal()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, FileName)
	tmp := path + ".kwik-tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func detectIndent(data []byte) string {
	lines := bytes.Split(data, []byte("\n"))
	for _, l := range lines[min(1, len(lines)):] {
		n := 0
		for n < len(l) && (l[n] == ' ' || l[n] == '\t') {
			n++
		}
		if n > 0 && n < len(l) {
			return string(l[:n])
		}
	}
	return "  "
}
