package registry

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/store"
)

// NPM talks to an npm-compatible registry over HTTPS.
//
// Registry auth tokens are intentionally not read in v0.1: only public
// packages are supported. Credentials must never live in project files.
type NPM struct {
	BaseURL string
	HTTP    *http.Client
	UA      string

	mu    sync.Mutex
	cache map[string]*packument
}

var _ Registry = (*NPM)(nil)

// NewNPM builds a client for baseURL (e.g. https://registry.npmjs.org).
func NewNPM(baseURL string) *NPM {
	return &NPM{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP:    &http.Client{Timeout: 5 * time.Minute},
		UA:      "kwik/0.1",
		cache:   map[string]*packument{},
	}
}

type packument struct {
	Tags     map[string]string
	Versions map[string]PackageMetadata
	list     []string
}

type rawVersion struct {
	Name                 string            `json:"name"`
	Version              string            `json:"version"`
	Dependencies         map[string]string `json:"dependencies"`
	OptionalDependencies map[string]string `json:"optionalDependencies"`
	OS                   json.RawMessage   `json:"os"`
	CPU                  json.RawMessage   `json:"cpu"`
	Bin                  json.RawMessage   `json:"bin"`
	Dist                 struct {
		Tarball   string `json:"tarball"`
		Integrity string `json:"integrity"`
		Shasum    string `json:"shasum"`
	} `json:"dist"`
}

// Resolve implements Registry.
func (n *NPM) Resolve(ctx context.Context, name, spec string) (PackageMetadata, error) {
	if err := CheckSpec(spec); err != nil {
		return PackageMetadata{}, err
	}
	if err := (store.Key{Ecosystem: "npm", Name: name, Version: "0.0.0"}).Validate(); err != nil {
		return PackageMetadata{}, err
	}
	pk, err := n.fetch(ctx, name)
	if err != nil {
		return PackageMetadata{}, err
	}
	v, err := SelectVersion(name, spec, pk.list, pk.Tags)
	if err != nil {
		return PackageMetadata{}, err
	}
	return pk.Versions[v], nil
}

func (n *NPM) fetch(ctx context.Context, name string) (*packument, error) {
	n.mu.Lock()
	if p, ok := n.cache[name]; ok {
		n.mu.Unlock()
		return p, nil
	}
	n.mu.Unlock()

	u := n.BaseURL + "/" + strings.Replace(name, "/", "%2F", 1)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", n.UA)
	resp, err := n.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, kerr.Wrap(kerr.ErrCancelled, "%v", ctx.Err())
		}
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "%v", err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, kerr.Wrap(kerr.ErrPackageNotFound, "%s", name)
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "registry returned %s for %s", resp.Status, name)
	case resp.StatusCode != http.StatusOK:
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "unexpected registry status %s for %s", resp.Status, name)
	}
	var doc struct {
		Tags     map[string]string     `json:"dist-tags"`
		Versions map[string]rawVersion `json:"versions"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<20)).Decode(&doc); err != nil {
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "bad registry response for %s: %v", name, err)
	}
	pk := &packument{Tags: doc.Tags, Versions: map[string]PackageMetadata{}}
	for ver, rv := range doc.Versions {
		if rv.Version != "" && rv.Version != ver {
			continue
		}
		pk.Versions[ver] = PackageMetadata{
			Name:                 name,
			Version:              ver,
			Integrity:            integrityOf(rv),
			Resolved:             rv.Dist.Tarball,
			Source:               "npm",
			Dependencies:         rv.Dependencies,
			OptionalDependencies: rv.OptionalDependencies,
			OS:                   stringList(rv.OS),
			CPU:                  stringList(rv.CPU),
			Bin:                  binMap(name, rv.Bin),
		}
		pk.list = append(pk.list, ver)
	}
	n.mu.Lock()
	n.cache[name] = pk
	n.mu.Unlock()
	return pk, nil
}

// Download implements Registry.
func (n *NPM) Download(ctx context.Context, pkg PackageMetadata) (io.ReadCloser, error) {
	if pkg.Resolved == "" {
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "no tarball URL for %s@%s", pkg.Name, pkg.Version)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, pkg.Resolved, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", n.UA)
	resp, err := n.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, kerr.Wrap(kerr.ErrCancelled, "%v", ctx.Err())
		}
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "%v", err)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "tarball for %s@%s returned %s", pkg.Name, pkg.Version, resp.Status)
	}
	return resp.Body, nil
}

func integrityOf(rv rawVersion) string {
	if rv.Dist.Integrity != "" {
		return rv.Dist.Integrity
	}
	if rv.Dist.Shasum != "" {
		if raw, err := hex.DecodeString(rv.Dist.Shasum); err == nil {
			return "sha1-" + base64.StdEncoding.EncodeToString(raw)
		}
	}
	return ""
}

func stringList(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var l []string
	if json.Unmarshal(raw, &l) == nil {
		return l
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return []string{s}
	}
	return nil
}

// binMap normalizes package.json "bin" (string or map) to name -> path.
func binMap(pkgName string, raw json.RawMessage) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil && s != "" {
		return map[string]string{path.Base(pkgName): s}
	}
	var m map[string]string
	if json.Unmarshal(raw, &m) == nil && len(m) > 0 {
		return m
	}
	return nil
}

// BinMap is exported for reading package.json files from the store.
func BinMap(pkgName string, raw json.RawMessage) map[string]string { return binMap(pkgName, raw) }
