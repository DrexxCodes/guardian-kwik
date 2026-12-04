package hashing

import (
	"strings"
	"testing"
)

func TestBytesKnownVector(t *testing.T) {
	// SHA-256 of "abc"
	want := "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if got := Bytes([]byte("abc")); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}

func TestWriterMatchesBytes(t *testing.T) {
	w := NewWriter()
	w.Write([]byte("ab"))
	w.Write([]byte("c"))
	if w.Sum() != Bytes([]byte("abc")) || w.Size() != 3 {
		t.Fatalf("writer mismatch: %s %d", w.Sum(), w.Size())
	}
}

func TestReader(t *testing.T) {
	h, n, err := Reader(strings.NewReader("abc"))
	if err != nil || n != 3 || h != Bytes([]byte("abc")) {
		t.Fatalf("got %s %d %v", h, n, err)
	}
}

func TestValidate(t *testing.T) {
	good := Bytes([]byte("x"))
	if err := Validate(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", "abc", "sha256:", "sha256:zz", good + "0", strings.ToUpper(good), "md5:" + good[7:]} {
		if err := Validate(bad); err == nil {
			t.Errorf("expected %q to be invalid", bad)
		}
	}
}
