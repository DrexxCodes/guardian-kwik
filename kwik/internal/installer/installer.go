// Package installer makes sure every package in a resolved tree is present
// in the immutable store, downloading, verifying and extracting what is not.
package installer

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
	"github.com/drexx-technologies/kwik/internal/registry"
	"github.com/drexx-technologies/kwik/internal/store"
)

// Installer fills the store.
type Installer struct {
	Store    store.PackageStore
	Registry registry.Registry
	Workers  int
	// OnFetch is called after each package is downloaded (not for store hits).
	OnFetch func(name, version string)
}

// Result of EnsureAll: artifacts by lock key and how many were downloaded.
type Result struct {
	Artifacts  map[string]store.PackageArtifact
	Downloaded int
}

// EnsureAll guarantees every entry is in the store. Downloads run in a
// small worker pool; the first failure cancels the rest.
func (in *Installer) EnsureAll(ctx context.Context, pkgs map[string]lockfile.Entry) (*Result, error) {
	workers := in.Workers
	if workers <= 0 {
		workers = 4
	}
	type job struct {
		name  string
		entry lockfile.Entry
	}
	// Dedupe by name@version: the same package may sit at several paths.
	seen := map[string]bool{}
	var jobs []job
	keys := make([]string, 0, len(pkgs))
	for k := range pkgs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		e := pkgs[k]
		name := NameFromKey(k)
		id := name + "@" + e.Version
		if !seen[id] {
			seen[id] = true
			jobs = append(jobs, job{name, e})
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		mu       sync.Mutex
		firstErr error
		got      = map[string]store.PackageArtifact{}
		down     int
		wg       sync.WaitGroup
		ch       = make(chan job)
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				art, fetched, err := in.ensure(ctx, j.name, j.entry)
				mu.Lock()
				if err != nil {
					if firstErr == nil {
						firstErr = err
						cancel()
					}
				} else {
					got[j.name+"@"+j.entry.Version] = art
					if fetched {
						down++
					}
				}
				mu.Unlock()
			}
		}()
	}
feed:
	for _, j := range jobs {
		select {
		case ch <- j:
		case <-ctx.Done():
			break feed
		}
	}
	close(ch)
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}
	if err := ctx.Err(); err != nil {
		return nil, kerr.Wrap(kerr.ErrCancelled, "%v", err)
	}
	res := &Result{Artifacts: map[string]store.PackageArtifact{}, Downloaded: down}
	for k, e := range pkgs {
		res.Artifacts[k] = got[NameFromKey(k)+"@"+e.Version]
	}
	return res, nil
}

// NameFromKey returns the package name of a lock key ("a/node_modules/@s/b" -> "@s/b").
func NameFromKey(key string) string {
	const sep = "/node_modules/"
	for i := len(key) - len(sep); i >= 0; i-- {
		if key[i:i+len(sep)] == sep {
			return key[i+len(sep):]
		}
	}
	return key
}

func (in *Installer) ensure(ctx context.Context, name string, e lockfile.Entry) (store.PackageArtifact, bool, error) {
	key := store.Key{Ecosystem: "npm", Name: name, Version: e.Version}
	if err := key.Validate(); err != nil {
		return store.PackageArtifact{}, false, err
	}
	if has, _ := in.Store.Has(ctx, key); has {
		art, err := in.Store.Get(ctx, key)
		if err != nil {
			return art, false, err
		}
		if e.StoreID != "" && art.Meta.StoreID != e.StoreID {
			return art, false, kerr.Wrap(kerr.ErrIntegrityMismatch,
				"%s: store content %s differs from lockfile %s", key, art.Meta.StoreID, e.StoreID)
		}
		return art, false, nil
	}

	body, err := in.Registry.Download(ctx, registry.PackageMetadata{
		Name: name, Version: e.Version, Resolved: e.Resolved, Integrity: e.Integrity, Source: e.Source})
	if err != nil {
		return store.PackageArtifact{}, false, err
	}
	defer body.Close()
	ver, err := store.NewVerifier(e.Integrity)
	if err != nil {
		return store.PackageArtifact{}, false, err
	}
	stage, err := in.Store.Staging()
	if err != nil {
		return store.PackageArtifact{}, false, err
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.RemoveAll(stage)
		}
	}()
	tee := ver.Tee(body)
	if _, _, err := store.ExtractTarball(tee, stage, store.DefaultExtractLimits()); err != nil {
		return store.PackageArtifact{}, false, err
	}
	// Drain what the tar reader did not consume so the hash covers every byte.
	if _, err := io.Copy(io.Discard, tee); err != nil {
		return store.PackageArtifact{}, false, kerr.Wrap(kerr.ErrRegistryUnavailable, "download of %s interrupted: %v", key, err)
	}
	if err := ver.Check(); err != nil {
		return store.PackageArtifact{}, false, kerr.Wrap(kerr.ErrIntegrityMismatch, "%s: %v", key, err)
	}

	meta := readPackageMeta(stage)
	for _, rel := range meta.bin {
		if p, ok := safeInside(stage, rel); ok {
			_ = os.Chmod(p, 0o755)
		}
	}
	id, files, size, err := store.TreeID(stage)
	if err != nil {
		return store.PackageArtifact{}, false, err
	}
	if e.StoreID != "" && e.StoreID != id {
		return store.PackageArtifact{}, false, kerr.Wrap(kerr.ErrIntegrityMismatch,
			"%s: extracted content %s differs from lockfile %s", key, id, e.StoreID)
	}
	art := store.PackageArtifact{Key: key, Dir: stage, Meta: store.Meta{
		Name: name, Version: e.Version, Integrity: e.Integrity, StoreID: id, Source: e.Source, Resolved: e.Resolved,
		Dependencies: meta.deps, OptionalDependencies: meta.opt, OS: meta.os, CPU: meta.cpu, Bin: meta.bin,
		Files: files, Size: size,
	}}
	keep = true // Put consumes the staging dir (also on a lost race)
	if err := in.Store.Put(ctx, art); err != nil {
		keep = false
		return store.PackageArtifact{}, false, err
	}
	got, err := in.Store.Get(ctx, key)
	if in.OnFetch != nil {
		in.OnFetch(name, e.Version)
	}
	return got, true, err
}

type pkgMeta struct {
	deps, opt map[string]string
	os, cpu   []string
	bin       map[string]string
}

func readPackageMeta(dir string) pkgMeta {
	var m pkgMeta
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return m
	}
	var raw struct {
		Name string            `json:"name"`
		Deps map[string]string `json:"dependencies"`
		Opt  map[string]string `json:"optionalDependencies"`
		OS   json.RawMessage   `json:"os"`
		CPU  json.RawMessage   `json:"cpu"`
		Bin  json.RawMessage   `json:"bin"`
	}
	if json.Unmarshal(data, &raw) != nil {
		return m
	}
	m.deps, m.opt = raw.Deps, raw.Opt
	_ = json.Unmarshal(raw.OS, &m.os)
	_ = json.Unmarshal(raw.CPU, &m.cpu)
	m.bin = registry.BinMap(raw.Name, raw.Bin)
	return m
}

// safeInside joins rel to dir and confirms the result stays inside dir.
func safeInside(dir, rel string) (string, bool) {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	r, err := filepath.Rel(dir, p)
	if err != nil || r == ".." || (len(r) > 2 && r[:3] == ".."+string(filepath.Separator)) {
		return "", false
	}
	return p, true
}
