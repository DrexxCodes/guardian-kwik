package resolver

import (
	"context"
	"errors"
	"testing"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/registry"
	"github.com/drexx-technologies/kwik/internal/testutil/fakenpm"
)

func newReg(t *testing.T, pkgs ...fakenpm.Pkg) (*fakenpm.Server, registry.Registry) {
	t.Helper()
	s := fakenpm.New()
	t.Cleanup(s.Close)
	for _, p := range pkgs {
		s.Publish(p)
	}
	return s, registry.NewNPM(s.URL)
}

func versions(r *Result) map[string]string {
	m := map[string]string{}
	for k, e := range r.Packages {
		m[k] = e.Version
	}
	return m
}

func TestHoistAndNestOnConflict(t *testing.T) {
	_, reg := newReg(t,
		fakenpm.Pkg{Name: "a", Version: "1.0.0", Deps: map[string]string{"c": "^1.0.0"}},
		fakenpm.Pkg{Name: "b", Version: "1.0.0", Deps: map[string]string{"c": "^2.0.0"}},
		fakenpm.Pkg{Name: "c", Version: "1.5.0"}, fakenpm.Pkg{Name: "c", Version: "2.1.0"},
	)
	res, err := Resolve(context.Background(), map[string]string{"a": "^1.0.0", "b": "^1.0.0"}, nil, Options{Registry: reg})
	if err != nil {
		t.Fatal(err)
	}
	got := versions(res)
	want := map[string]string{"a": "1.0.0", "b": "1.0.0", "c": "1.5.0", "b/node_modules/c": "2.1.0"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q want %q (all: %v)", k, got[k], v, got)
		}
	}
}

func TestSharedDependencyReused(t *testing.T) {
	s, reg := newReg(t,
		fakenpm.Pkg{Name: "a", Version: "1.0.0", Deps: map[string]string{"c": "^1.0.0"}},
		fakenpm.Pkg{Name: "b", Version: "1.0.0", Deps: map[string]string{"c": ">=1.2.0"}},
		fakenpm.Pkg{Name: "c", Version: "1.3.0"},
	)
	res, err := Resolve(context.Background(), map[string]string{"a": "*", "b": "*"}, nil, Options{Registry: reg})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Packages) != 3 {
		t.Fatalf("expected one shared c, got %v", versions(res))
	}
	if s.PackumentHits.Load() != 3 {
		t.Errorf("packument fetched %d times, want 3 (cached)", s.PackumentHits.Load())
	}
}

func TestCycleTerminates(t *testing.T) {
	_, reg := newReg(t,
		fakenpm.Pkg{Name: "x", Version: "1.0.0", Deps: map[string]string{"y": "1.0.0"}},
		fakenpm.Pkg{Name: "y", Version: "1.0.0", Deps: map[string]string{"x": "1.0.0"}},
	)
	res, err := Resolve(context.Background(), map[string]string{"x": "1.0.0"}, nil, Options{Registry: reg})
	if err != nil || len(res.Packages) != 2 {
		t.Fatalf("%v %v", err, versions(res))
	}
}

func TestPriorLockWinsWithoutNetwork(t *testing.T) {
	prior := map[string]lockfile.Entry{"a": {Version: "1.2.0", Source: "npm", Resolved: "http://x/a.tgz"}}
	res, err := Resolve(context.Background(), map[string]string{"a": "^1.0.0"}, nil,
		Options{Registry: registry.Offline{}, Prior: prior})
	if err != nil || res.Packages["a"].Version != "1.2.0" {
		t.Fatalf("%v %v", err, versions(res))
	}
	// A prior that no longer satisfies must hit the (offline) registry and fail.
	_, err = Resolve(context.Background(), map[string]string{"a": "^2.0.0"}, nil,
		Options{Registry: registry.Offline{Reason: kerr.ErrLockOutOfDate}, Prior: prior})
	if !errors.Is(err, kerr.ErrLockOutOfDate) {
		t.Fatalf("want ErrLockOutOfDate, got %v", err)
	}
}

func TestOptionalDependencies(t *testing.T) {
	_, reg := newReg(t,
		fakenpm.Pkg{Name: "app", Version: "1.0.0", Optional: map[string]string{"native-win": "1.0.0", "native-any": "1.0.0", "ghost": "1.0.0"}},
		fakenpm.Pkg{Name: "native-win", Version: "1.0.0", OS: []string{"win32"}},
		fakenpm.Pkg{Name: "native-any", Version: "1.0.0", OS: []string{"!win32"}},
	)
	var warns []string
	res, err := Resolve(context.Background(), map[string]string{"app": "1.0.0"}, nil,
		Options{Registry: reg, OS: "linux", CPU: "x64", OnWarn: func(s string) { warns = append(warns, s) }})
	if err != nil {
		t.Fatal(err)
	}
	got := versions(res)
	if _, ok := got["native-win"]; ok {
		t.Error("platform-mismatched optional dependency installed")
	}
	if _, ok := got["ghost"]; ok {
		t.Error("missing optional dependency installed")
	}
	if got["native-any"] != "1.0.0" || len(warns) != 2 {
		t.Errorf("got %v warns %v", got, warns)
	}
}

func TestRequiredFailuresAreErrors(t *testing.T) {
	_, reg := newReg(t, fakenpm.Pkg{Name: "a", Version: "1.0.0"})
	if _, err := Resolve(context.Background(), map[string]string{"nope": "1.0.0"}, nil, Options{Registry: reg}); !errors.Is(err, kerr.ErrPackageNotFound) {
		t.Errorf("missing package: %v", err)
	}
	if _, err := Resolve(context.Background(), map[string]string{"a": "9.9.9"}, nil, Options{Registry: reg}); !errors.Is(err, kerr.ErrVersionNotFound) {
		t.Errorf("missing version: %v", err)
	}
	for _, spec := range []string{"git+https://x/y.git", "file:../x", "workspace:*", "npm:other@1", "user/repo"} {
		if _, err := Resolve(context.Background(), map[string]string{"a": spec}, nil, Options{Registry: reg}); !errors.Is(err, kerr.ErrUnsupportedSpec) {
			t.Errorf("%s: %v", spec, err)
		}
	}
}

func TestSupported(t *testing.T) {
	cases := []struct {
		list []string
		have string
		want bool
	}{
		{nil, "linux", true}, {[]string{"linux"}, "linux", true}, {[]string{"darwin"}, "linux", false},
		{[]string{"!win32"}, "linux", true}, {[]string{"!linux"}, "linux", false}, {[]string{"darwin", "linux"}, "linux", true},
	}
	for _, c := range cases {
		if got := Supported(c.list, c.have); got != c.want {
			t.Errorf("%v/%s = %v", c.list, c.have, got)
		}
	}
}

func TestDistTagsAndExactNeverSubstituted(t *testing.T) {
	s, reg := newReg(t, fakenpm.Pkg{Name: "p", Version: "1.0.0"}, fakenpm.Pkg{Name: "p", Version: "2.0.0-beta.1"}, fakenpm.Pkg{Name: "p", Version: "1.5.0"})
	s.Tag("p", "latest", "1.5.0")
	s.Tag("p", "next", "2.0.0-beta.1")
	ctx := context.Background()
	for spec, want := range map[string]string{"": "1.5.0", "latest": "1.5.0", "next": "2.0.0-beta.1", "^1.0.0": "1.5.0", "1.0.0": "1.0.0"} {
		m, err := reg.Resolve(ctx, "p", spec)
		if err != nil || m.Version != want {
			t.Errorf("%q: %v %v want %s", spec, m.Version, err, want)
		}
	}
	if _, err := reg.Resolve(ctx, "p", "1.0.1"); !errors.Is(err, kerr.ErrVersionNotFound) {
		t.Errorf("exact version substituted: %v", err)
	}
}
