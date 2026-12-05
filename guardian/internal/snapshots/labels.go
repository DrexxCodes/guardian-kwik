package snapshots

import (
	"strings"

	"github.com/drexx-technologies/guardian/internal/domain"
)

// VersionLabel builds the version name for a channel: prime is the plain
// version ("1.0.7"), the others add a suffix ("1.0.7-beta"). A base that
// already ends in the suffix is left alone.
func VersionLabel(base string, ch domain.Channel) string {
	if ch == "" || ch == domain.ChannelPrime {
		return base
	}
	suffix := "-" + string(ch)
	if strings.HasSuffix(strings.ToLower(base), suffix) {
		return base
	}
	return base + suffix
}

// Suffix returns the n-th duplicate suffix: 1 is "a", 26 is "z", 27 is "aa",
// 28 is "ab" and so on (bijective base 26), so it never runs out.
func Suffix(n int) string {
	var b []byte
	for n > 0 {
		n--
		b = append([]byte{byte('a' + n%26)}, b...)
		n /= 26
	}
	return string(b)
}

// NextFreeVersion returns the first of label-a, label-b, label-c... for
// which taken reports false.
func NextFreeVersion(label string, taken func(string) bool) string {
	for n := 1; ; n++ {
		if cand := label + "-" + Suffix(n); !taken(cand) {
			return cand
		}
	}
}
