package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/hashing"
)

func TestObjectStorePutGetDedup(t *testing.T) {
	dir := t.TempDir()
	s, err := NewFilesystemObjectStore(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	h := hashing.Bytes([]byte("hello"))

	created, err := s.Put(ctx, h, strings.NewReader("hello"))
	if err != nil || !created {
		t.Fatalf("first put: %v %v", created, err)
	}
	created, err = s.Put(ctx, h, strings.NewReader("hello"))
	if err != nil || created {
		t.Fatalf("second put should dedupe: %v %v", created, err)
	}
	rc, err := s.Get(ctx, h)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	rc.Close()
	if string(b) != "hello" {
		t.Fatalf("got %q", b)
	}
	// Sharded layout, no flat directory.
	hex := strings.TrimPrefix(h, hashing.Prefix)
	if _, err := os.Stat(filepath.Join(dir, "objects", "sha256", hex[:2], hex[2:])); err != nil {
		t.Fatalf("expected sharded layout: %v", err)
	}
}

func TestObjectStoreRejectsWrongContent(t *testing.T) {
	dir := t.TempDir()
	s, _ := NewFilesystemObjectStore(dir, 0)
	h := hashing.Bytes([]byte("hello"))
	_, err := s.Put(context.Background(), h, strings.NewReader("tampered"))
	if !errors.Is(err, gerr.ErrIntegrityMismatch) {
		t.Fatalf("want integrity mismatch, got %v", err)
	}
	if ok, _ := s.Has(context.Background(), h); ok {
		t.Fatal("bad content must not be stored")
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "temporary")); len(left) != 0 {
		t.Fatalf("temp files leaked: %v", left)
	}
}

func TestObjectStoreMissingAndInvalidHash(t *testing.T) {
	s, _ := NewFilesystemObjectStore(t.TempDir(), 0)
	_, err := s.Get(context.Background(), hashing.Bytes([]byte("nope")))
	if !errors.Is(err, gerr.ErrObjectNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
	_, err = s.Get(context.Background(), "../../etc/passwd")
	if !errors.Is(err, gerr.ErrInvalidInput) {
		t.Fatalf("path-like hash must be invalid input, got %v", err)
	}
}

func TestObjectStoreSizeLimit(t *testing.T) {
	s, _ := NewFilesystemObjectStore(t.TempDir(), 4)
	data := []byte("12345")
	_, err := s.Put(context.Background(), hashing.Bytes(data), bytes.NewReader(data))
	if !errors.Is(err, gerr.ErrPayloadTooLarge) {
		t.Fatalf("want too large, got %v", err)
	}
}

func TestObjectStoreConcurrentIdenticalWrites(t *testing.T) {
	s, _ := NewFilesystemObjectStore(t.TempDir(), 0)
	data := bytes.Repeat([]byte("x"), 1<<16)
	h := hashing.Bytes(data)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Put(context.Background(), h, bytes.NewReader(data)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	rc, err := s.Get(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	defer rc.Close()
	got, _ := io.ReadAll(rc)
	if !bytes.Equal(got, data) {
		t.Fatal("content corrupted by concurrent writes")
	}
}

func TestArtifactStore(t *testing.T) {
	s, _ := NewFilesystemArtifactStore(t.TempDir(), 0)
	ctx := context.Background()
	data := []byte("archive-bytes")
	a, err := s.Put(ctx, bytes.NewReader(data), ArtifactMetadata{})
	if err != nil || a.ID != hashing.Bytes(data) || a.Size != int64(len(data)) || !a.Created {
		t.Fatalf("put: %+v %v", a, err)
	}
	if ok, _ := s.Exists(ctx, a.ID); !ok {
		t.Fatal("should exist")
	}
	if n, _ := s.Size(ctx, a.ID); n != int64(len(data)) {
		t.Fatalf("size %d", n)
	}
	if err := s.Delete(ctx, a.ID); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Exists(ctx, a.ID); ok {
		t.Fatal("should be deleted")
	}
	_, err = s.Put(ctx, strings.NewReader("x"), ArtifactMetadata{ExpectedHash: hashing.Bytes([]byte("y"))})
	if !errors.Is(err, gerr.ErrIntegrityMismatch) {
		t.Fatalf("want mismatch, got %v", err)
	}
}
