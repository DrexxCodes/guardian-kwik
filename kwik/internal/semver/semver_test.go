package semver

import "testing"

func TestRangeSatisfies(t *testing.T) {
	cases := []struct {
		rng, ver string
		want     bool
	}{
		{"^1.2.3", "1.2.3", true}, {"^1.2.3", "1.9.0", true}, {"^1.2.3", "2.0.0", false}, {"^1.2.3", "1.2.2", false},
		{"^0.2.3", "0.2.9", true}, {"^0.2.3", "0.3.0", false},
		{"^0.0.3", "0.0.3", true}, {"^0.0.3", "0.0.4", false},
		{"~1.2.3", "1.2.9", true}, {"~1.2.3", "1.3.0", false}, {"~1", "1.9.9", true}, {"~1", "2.0.0", false},
		{"1.2.3", "1.2.3", true}, {"1.2.3", "1.2.4", false}, {"=1.2.3", "1.2.3", true},
		{"1.x", "1.5.0", true}, {"1.x", "2.0.0", false}, {"1.2.x", "1.2.7", true}, {"1.2", "1.3.0", false},
		{"*", "9.9.9", true}, {"", "0.0.1", true}, {"x", "3.0.0", true},
		{">=1.2.0 <2.0.0", "1.9.9", true}, {">=1.2.0 <2.0.0", "2.0.0", false},
		{">= 1.2.0", "1.2.0", true}, {">1.2.3", "1.2.3", false}, {"<=2", "2.9.9", true}, {"<=2", "3.0.0", false},
		{">1", "1.9.9", false}, {">1", "2.0.0", true},
		{"1.2.3 - 2.3.4", "2.3.4", true}, {"1.2.3 - 2.3.4", "2.3.5", false}, {"1.2.3 - 2", "2.9.9", true},
		{"^1.0.0 || ^3.0.0", "3.4.0", true}, {"^1.0.0 || ^3.0.0", "2.0.0", false},
		{"^1.2.3", "2.0.0-alpha", false},        // prereleases excluded by default
		{"^1.2.3-beta.1", "1.2.3-beta.2", true}, // same tuple prerelease allowed
		{"^1.2.3-beta.1", "1.2.3-alpha", false},
		{"^1.2.3-beta.1", "1.5.0-beta.1", false},
	}
	for _, c := range cases {
		r, err := ParseRange(c.rng)
		if err != nil {
			t.Errorf("%q: %v", c.rng, err)
			continue
		}
		v, _ := Parse(c.ver)
		if got := r.Satisfies(v); got != c.want {
			t.Errorf("%q satisfies %s = %v, want %v", c.rng, c.ver, got, c.want)
		}
	}
}

func TestCompareOrdering(t *testing.T) {
	order := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-alpha.beta", "1.0.0-beta", "1.0.0-beta.2", "1.0.0-beta.11", "1.0.0-rc.1", "1.0.0", "1.0.1", "1.1.0", "2.0.0"}
	for i := 0; i+1 < len(order); i++ {
		a, _ := Parse(order[i])
		b, _ := Parse(order[i+1])
		if a.Compare(b) >= 0 || b.Compare(a) <= 0 {
			t.Errorf("%s should be < %s", order[i], order[i+1])
		}
	}
}

func TestMaxSatisfying(t *testing.T) {
	r, _ := ParseRange("^18.0.0")
	got, ok := MaxSatisfying([]string{"17.0.2", "18.0.0", "18.3.1", "18.10.0", "19.0.0", "18.4.0-rc.1"}, r)
	if !ok || got != "18.10.0" {
		t.Fatalf("got %q %v", got, ok)
	}
	if _, ok := MaxSatisfying([]string{"1.0.0"}, r); ok {
		t.Fatal("should not match")
	}
}

func TestParseRejectsGarbage(t *testing.T) {
	for _, s := range []string{"1.2", "a.b.c", "01.2.3", "1.2.3.4", ""} {
		if _, err := Parse(s); err == nil {
			t.Errorf("%q should be invalid", s)
		}
	}
	if !IsExact("1.2.3") || IsExact("^1.2.3") || IsExact("latest") {
		t.Fatal("IsExact wrong")
	}
	if _, err := ParseRange("^x.y"); err == nil {
		t.Fatal("bad range accepted")
	}
}
