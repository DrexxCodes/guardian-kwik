package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/drexx-technologies/guardian/pkg/gerr"
)

func TestProjectRoundTripAndFindRoot(t *testing.T) {
	root := t.TempDir()
	want := Project{Name: "conexa", ID: "prj_123", Server: "http://guardian.local:8787", Ref: "conexa"}
	if err := SaveProject(root, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadProject(root)
	if err != nil || got != want {
		t.Fatalf("got %+v err %v", got, err)
	}
	sub := filepath.Join(root, "a", "b")
	os.MkdirAll(sub, 0o755)
	found, err := FindRoot(sub)
	if err != nil || found != root {
		t.Fatalf("FindRoot: %q %v", found, err)
	}
	if _, err := FindRoot(t.TempDir()); !errors.Is(err, gerr.ErrNotInitialized) {
		t.Fatalf("want ErrNotInitialized, got %v", err)
	}
}

func TestProjectConfigNeverContainsSecrets(t *testing.T) {
	root := t.TempDir()
	SaveProject(root, Project{Name: "x", Server: "http://s:1"})
	for _, f := range []string{"config.yaml", "project.yaml"} {
		b, _ := os.ReadFile(filepath.Join(root, StateDir, f))
		if strings.Contains(strings.ToLower(string(b)), "token") || strings.Contains(strings.ToLower(string(b)), "password") {
			t.Errorf("%s contains secret-like keys", f)
		}
	}
}

func TestGlobalRoundTrip(t *testing.T) {
	home := t.TempDir()
	g, _ := LoadGlobal(home)
	if !g.TLSVerify || g.Server != "" {
		t.Fatalf("defaults wrong: %+v", g)
	}
	SaveGlobal(home, Global{Server: "https://g.example.local", TLSVerify: false})
	g, err := LoadGlobal(home)
	if err != nil || g.Server != "https://g.example.local" || g.TLSVerify {
		t.Fatalf("got %+v %v", g, err)
	}
}

func TestCredentialsArePrivate(t *testing.T) {
	home := t.TempDir()
	srv := "http://guardian.local:8787"
	if _, err := LoadCredentials(home, srv); !errors.Is(err, gerr.ErrAuthenticationRequired) {
		t.Fatalf("want auth required, got %v", err)
	}
	err := SaveCredentials(home, srv, Credentials{Token: "gdt_secret", Username: "jerry", ExpiresAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	got, err := LoadCredentials(home, srv)
	if err != nil || got.Token != "gdt_secret" {
		t.Fatalf("got %+v %v", got, err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(credPath(home, srv))
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("credentials mode = %v, want 0600", fi.Mode().Perm())
		}
		di, _ := os.Stat(filepath.Dir(credPath(home, srv)))
		if di.Mode().Perm() != 0o700 {
			t.Fatalf("credentials dir mode = %v, want 0700", di.Mode().Perm())
		}
	}
	DeleteCredentials(home, srv)
	if _, err := LoadCredentials(home, srv); err == nil {
		t.Fatal("credentials should be gone")
	}
}

func TestMachineID(t *testing.T) {
	home := t.TempDir()
	if LoadMachineID(home, "http://s") != "" {
		t.Fatal("expected empty")
	}
	SaveMachineID(home, "http://s", "mch_1")
	if LoadMachineID(home, "http://s") != "mch_1" {
		t.Fatal("machine id not persisted")
	}
}
