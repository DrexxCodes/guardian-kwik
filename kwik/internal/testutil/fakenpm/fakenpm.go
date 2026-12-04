// Package fakenpm is an in-memory npm registry for tests. It serves
// packuments and tarballs over httptest so no network is needed.
package fakenpm

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
)

// Pkg describes a package version to publish.
type Pkg struct {
	Name, Version string
	Deps          map[string]string
	Optional      map[string]string
	Files         map[string]string // extra files, path -> content
	Bin           map[string]string // bin name -> file path (file must be in Files)
	OS, CPU       []string
}

type published struct {
	pkg       Pkg
	tgz       []byte
	integrity string
}

// Server is a running fake registry.
type Server struct {
	*httptest.Server
	mu       sync.Mutex
	versions map[string]map[string]*published
	tags     map[string]map[string]string

	PackumentHits atomic.Int64
	TarballHits   atomic.Int64
}

// New starts a registry; call Close when done.
func New() *Server {
	s := &Server{versions: map[string]map[string]*published{}, tags: map[string]map[string]string{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// Publish adds a version and points "latest" at the highest published so far
// if no latest tag exists yet. Use Tag to override.
func (s *Server) Publish(p Pkg) {
	tgz := Tarball(p)
	sum := sha512.Sum512(tgz)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.versions[p.Name] == nil {
		s.versions[p.Name] = map[string]*published{}
		s.tags[p.Name] = map[string]string{}
	}
	s.versions[p.Name][p.Version] = &published{p, tgz, "sha512-" + base64.StdEncoding.EncodeToString(sum[:])}
	s.tags[p.Name]["latest"] = p.Version
}

// Tag sets a dist-tag.
func (s *Server) Tag(name, tag, version string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tags[name][tag] = version
}

// ReplaceTarball swaps the bytes served for a version while keeping the
// advertised integrity, simulating a compromised or corrupted download.
func (s *Server) ReplaceTarball(name, version string, tgz []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versions[name][version].tgz = tgz
}

// Reset zeroes the hit counters.
func (s *Server) Reset() { s.PackumentHits.Store(0); s.TarballHits.Store(0) }

// Tarball builds an npm-style .tgz (everything under "package/").
func Tarball(p Pkg) []byte {
	manifest := map[string]any{"name": p.Name, "version": p.Version}
	if len(p.Deps) > 0 {
		manifest["dependencies"] = p.Deps
	}
	if len(p.Optional) > 0 {
		manifest["optionalDependencies"] = p.Optional
	}
	if len(p.Bin) > 0 {
		manifest["bin"] = p.Bin
	}
	if len(p.OS) > 0 {
		manifest["os"] = p.OS
	}
	if len(p.CPU) > 0 {
		manifest["cpu"] = p.CPU
	}
	mj, _ := json.MarshalIndent(manifest, "", "  ")
	files := map[string]string{"package.json": string(mj), "index.js": "module.exports = " + jsonString(p.Name+"@"+p.Version) + ";\n"}
	for k, v := range p.Files {
		files[k] = v
	}
	return BuildTgz(func(w *tar.Writer) {
		for name, body := range files {
			mode := int64(0o644)
			for _, b := range p.Bin {
				if b == name {
					mode = 0o755
				}
			}
			_ = w.WriteHeader(&tar.Header{Name: "package/" + name, Mode: mode, Size: int64(len(body)), Typeflag: tar.TypeReg})
			_, _ = w.Write([]byte(body))
		}
	})
}

// BuildTgz lets tests craft arbitrary (including hostile) archives.
func BuildTgz(fill func(w *tar.Writer)) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	fill(tw)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

func jsonString(s string) string { b, _ := json.Marshal(s); return string(b) }

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(r.URL.EscapedPath(), "/")
	if rest, ok := strings.CutPrefix(path, "tarballs/"); ok {
		s.tarball(w, rest)
		return
	}
	name := strings.Replace(path, "%2F", "/", 1)
	name = strings.Replace(name, "%2f", "/", 1)
	s.mu.Lock()
	vers, ok := s.versions[name]
	if !ok {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	s.PackumentHits.Add(1)
	doc := map[string]any{"name": name, "dist-tags": s.tags[name]}
	vm := map[string]any{}
	for v, pub := range vers {
		entry := map[string]any{
			"name": name, "version": v,
			"dist": map[string]any{"tarball": s.URL + "/tarballs/" + name + "/" + v + ".tgz", "integrity": pub.integrity},
		}
		if len(pub.pkg.Deps) > 0 {
			entry["dependencies"] = pub.pkg.Deps
		}
		if len(pub.pkg.Optional) > 0 {
			entry["optionalDependencies"] = pub.pkg.Optional
		}
		if len(pub.pkg.Bin) > 0 {
			entry["bin"] = pub.pkg.Bin
		}
		if len(pub.pkg.OS) > 0 {
			entry["os"] = pub.pkg.OS
		}
		if len(pub.pkg.CPU) > 0 {
			entry["cpu"] = pub.pkg.CPU
		}
		vm[v] = entry
	}
	doc["versions"] = vm
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(doc)
}

func (s *Server) tarball(w http.ResponseWriter, rest string) {
	i := strings.LastIndex(rest, "/")
	if i < 0 {
		http.NotFound(w, nil)
		return
	}
	name, ver := rest[:i], strings.TrimSuffix(rest[i+1:], ".tgz")
	s.mu.Lock()
	pub, ok := s.versions[name][ver]
	var data []byte
	if ok {
		data = pub.tgz
	}
	s.mu.Unlock()
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	s.TarballHits.Add(1)
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(data)
}
