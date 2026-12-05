package snapshots

import (
	"testing"

	"github.com/drexx-technologies/guardian/internal/domain"
)

func TestSuffixNeverRunsOut(t *testing.T) {
	cases := map[int]string{1: "a", 2: "b", 26: "z", 27: "aa", 28: "ab", 52: "az", 53: "ba", 702: "zz", 703: "aaa"}
	for n, want := range cases {
		if got := Suffix(n); got != want {
			t.Errorf("Suffix(%d) = %q, want %q", n, got, want)
		}
	}
	seen := map[string]bool{}
	for n := 1; n <= 5000; n++ {
		s := Suffix(n)
		if seen[s] {
			t.Fatalf("Suffix(%d) = %q repeats", n, s)
		}
		seen[s] = true
	}
}

func TestVersionLabel(t *testing.T) {
	cases := []struct {
		base string
		ch   domain.Channel
		want string
	}{
		{"1.0.7", "", "1.0.7"},
		{"1.0.7", domain.ChannelPrime, "1.0.7"},
		{"1.0.7", domain.ChannelAlpha, "1.0.7-alpha"},
		{"1.0.7", domain.ChannelBeta, "1.0.7-beta"},
		{"1.0.7", domain.ChannelRC, "1.0.7-rc"},
		{"1.0.7-beta", domain.ChannelBeta, "1.0.7-beta"},        // not doubled
		{"1.0.7-BETA", domain.ChannelBeta, "1.0.7-BETA"},        // case-insensitive
		{"1.0.7-beta", domain.ChannelAlpha, "1.0.7-beta-alpha"}, // different channel is appended
	}
	for _, c := range cases {
		if got := VersionLabel(c.base, c.ch); got != c.want {
			t.Errorf("VersionLabel(%q, %q) = %q, want %q", c.base, c.ch, got, c.want)
		}
		if err := ValidateVersion(VersionLabel(c.base, c.ch)); err != nil {
			t.Errorf("label %q should be valid: %v", VersionLabel(c.base, c.ch), err)
		}
	}
}

func TestNextFreeVersion(t *testing.T) {
	taken := map[string]bool{"1.0.0": true, "1.0.0-a": true, "1.0.0-b": true, "1.0.0-d": true}
	if got := NextFreeVersion("1.0.0", func(v string) bool { return taken[v] }); got != "1.0.0-c" {
		t.Fatalf("got %s, want the first gap, 1.0.0-c", got)
	}
}

func TestParseChannel(t *testing.T) {
	for in, want := range map[string]domain.Channel{"": domain.ChannelPrime, "PRIME": domain.ChannelPrime, "Alpha": domain.ChannelAlpha, " beta ": domain.ChannelBeta, "RC": domain.ChannelRC} {
		if got, ok := domain.ParseChannel(in); !ok || got != want {
			t.Errorf("ParseChannel(%q) = %q, %v", in, got, ok)
		}
	}
	if _, ok := domain.ParseChannel("stable"); ok {
		t.Error("stable is not a channel (prime is the stable one)")
	}
}
