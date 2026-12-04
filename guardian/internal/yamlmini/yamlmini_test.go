package yamlmini

import "testing"

func TestParseNestedAndScalars(t *testing.T) {
	m, err := Parse([]byte(`# project
name: conexa
guardian:
  server: http://192.168.1.20:8787   # static address
  project: "my: project"
tls:
  verify: false
quoted: 'single'
`))
	if err != nil {
		t.Fatal(err)
	}
	checks := map[string]string{
		String(m, "name"):                "conexa",
		String(m, "guardian", "server"):  "http://192.168.1.20:8787",
		String(m, "guardian", "project"): "my: project",
		String(m, "quoted"):              "single",
	}
	for got, want := range checks {
		if got != want {
			t.Errorf("got %q want %q", got, want)
		}
	}
	if Bool(m, true, "tls", "verify") {
		t.Error("tls.verify should be false")
	}
	if !Bool(m, true, "tls", "missing") {
		t.Error("default should apply")
	}
	if String(m, "nope", "deeper") != "" {
		t.Error("missing path should be empty")
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	if _, err := Parse([]byte("just text")); err == nil {
		t.Fatal("expected error")
	}
	if _, err := Parse([]byte("a:\n\tb: 1")); err == nil {
		t.Fatal("tabs must be rejected")
	}
}

func TestQuoteRoundTrip(t *testing.T) {
	for _, s := range []string{"plain", "http://host:8787", "has: colon", " padded ", "with # hash", `quo"te`, ""} {
		m, err := Parse([]byte("k: " + Quote(s) + "\n"))
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		if got := String(m, "k"); got != s {
			t.Errorf("round trip %q -> %q", s, got)
		}
	}
}
