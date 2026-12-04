package node

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackageJSONRoundTripPreservesOrderAndValues(t *testing.T) {
	src := "{\n    \"name\": \"x\",\n    \"scripts\": {\n        \"a\": \"b\"\n    },\n    \"custom\": [1, 2, {\"k\": null}],\n    \"dependencies\": {\n        \"z\": \"1\",\n        \"a\": \"2\"\n    },\n    \"license\": \"MIT\"\n}\n"
	p, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	p.SetDependency("m", "^3.0.0", false)
	out, err := p.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	order := []string{`"name"`, `"scripts"`, `"custom"`, `"dependencies"`, `"license"`}
	last := -1
	for _, k := range order {
		i := strings.Index(s, k)
		if i <= last {
			t.Fatalf("key %s out of order in:\n%s", k, s)
		}
		last = i
	}
	if !strings.Contains(s, "        \"a\": \"2\",\n        \"m\": \"^3.0.0\",\n        \"z\": \"1\"") {
		t.Fatalf("deps not sorted with original 4-space indent:\n%s", s)
	}
	if !strings.Contains(s, `"k": null`) {
		t.Fatalf("custom values lost:\n%s", s)
	}
	if _, err := Parse(out); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
}

func TestSetDependencyMovesBetweenGroupsAndCreatesThem(t *testing.T) {
	p := New("demo")
	p.SetDependency("x", "1.0.0", false)
	p.SetDependency("x", "1.0.0", true)
	if len(p.Dependencies) != 0 || p.DevDependencies["x"] != "1.0.0" {
		t.Fatal("package must live in exactly one group")
	}
	out, _ := p.Marshal()
	if strings.Contains(string(out), `"dependencies"`) || !strings.Contains(string(out), `"devDependencies"`) {
		t.Fatalf("groups wrong:\n%s", out)
	}
}

func TestParseRejectsNonObjects(t *testing.T) {
	for _, s := range []string{"[]", "", "nope", `"str"`} {
		if _, err := Parse([]byte(s)); err == nil {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestReadPackageLockV3(t *testing.T) {
	dir := t.TempDir()
	doc := `{"lockfileVersion":3,"packages":{
	  "":{"name":"root"},
	  "node_modules/a":{"version":"1.0.0","resolved":"https://r/a.tgz","integrity":"sha512-AAAA","dependencies":{"c":"^1"}},
	  "node_modules/a/node_modules/c":{"version":"1.2.0","resolved":"https://r/c.tgz"},
	  "node_modules/linked":{"resolved":"../linked","link":true},
	  "node_modules/gitdep":{"version":"1.0.0","resolved":"git+ssh://x/y.git"}}}`
	_ = os.WriteFile(filepath.Join(dir, PackageLockFile), []byte(doc), 0o644)
	got, err := ReadPackageLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got["a"].Version != "1.0.0" || got["a/node_modules/c"].Version != "1.2.0" || got["a"].Dependencies["c"] != "^1" {
		t.Fatalf("%+v", got)
	}
	if none, err := ReadPackageLock(t.TempDir()); err != nil || none != nil {
		t.Fatalf("absent lock: %v %v", none, err)
	}
	old := t.TempDir()
	_ = os.WriteFile(filepath.Join(old, PackageLockFile), []byte(`{"lockfileVersion":1,"dependencies":{}}`), 0o644)
	if got, err := ReadPackageLock(old); err != nil || got != nil {
		t.Fatalf("v1 lock should be ignored: %v %v", got, err)
	}
}
