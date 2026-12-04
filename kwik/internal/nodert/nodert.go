// Package nodert manages Node.js runtimes under ~/.kwik/runtimes.
//
// Runtimes are downloaded from the official distribution (default
// https://nodejs.org/dist), verified against the published SHASUMS256.txt,
// and unpacked with the same hardened rules Kwik uses for packages.
package nodert

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/semver"
)

// Manager installs and finds Node runtimes.
type Manager struct {
	Root    string // e.g. ~/.kwik/runtimes
	DistURL string
	HTTP    *http.Client
	GOOS    string
	GOARCH  string
}

// New returns a Manager for the current platform.
func New(root, distURL string) *Manager {
	return &Manager{Root: root, DistURL: strings.TrimRight(distURL, "/"),
		HTTP: &http.Client{Timeout: 15 * time.Minute}, GOOS: runtime.GOOS, GOARCH: runtime.GOARCH}
}

var versionRE = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func (m *Manager) dir(version string) string { return filepath.Join(m.Root, "node", version) }

// BinDir is the directory to put on PATH for a version (holds node).
func (m *Manager) BinDir(version string) string {
	if m.GOOS == "windows" {
		return m.dir(version)
	}
	return filepath.Join(m.dir(version), "bin")
}

// Installed lists installed versions, lowest first.
func (m *Manager) Installed() ([]string, error) {
	ents, err := os.ReadDir(filepath.Join(m.Root, "node"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() || !versionRE.MatchString(e.Name()) {
			continue
		}
		if _, err := os.Stat(m.nodeBinary(e.Name())); err == nil {
			out = append(out, e.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return cmpVersion(out[i], out[j]) < 0 })
	return out, nil
}

func (m *Manager) nodeBinary(version string) string {
	if m.GOOS == "windows" {
		return filepath.Join(m.dir(version), "node.exe")
	}
	return filepath.Join(m.dir(version), "bin", "node")
}

func cmpVersion(a, b string) int {
	va, _ := semver.Parse(a)
	vb, _ := semver.Parse(b)
	return va.Compare(vb)
}

// Find returns the highest installed version matching spec ("22", "22.11",
// "22.11.0", ">=20"). It never touches the network.
func (m *Manager) Find(spec string) (string, bool) {
	spec = strings.TrimPrefix(strings.TrimSpace(spec), "v")
	rng, err := semver.ParseRange(spec)
	if err != nil {
		return "", false
	}
	have, _ := m.Installed()
	return semver.MaxSatisfying(have, rng)
}

type indexEntry struct {
	Version string          `json:"version"`
	LTS     json.RawMessage `json:"lts"`
	Files   []string        `json:"files"`
}

func (e indexEntry) isLTS() bool {
	s := strings.TrimSpace(string(e.LTS))
	return s != "" && s != "false" && s != "null"
}

// platformKeys returns the index "files" key and archive suffix for this platform.
func (m *Manager) platform() (indexKey, name, ext string, err error) {
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[m.GOARCH]
	if arch == "" {
		return "", "", "", kerr.Wrap(kerr.ErrInvalidInput, "unsupported CPU %q", m.GOARCH)
	}
	switch m.GOOS {
	case "linux":
		return "linux-" + arch, "linux-" + arch, ".tar.gz", nil
	case "darwin":
		return "osx-" + arch + "-tar", "darwin-" + arch, ".tar.gz", nil
	case "windows":
		return "win-" + arch + "-zip", "win-" + arch, ".zip", nil
	}
	return "", "", "", kerr.Wrap(kerr.ErrInvalidInput, "unsupported OS %q", m.GOOS)
}

// Resolve maps spec ("lts", "latest", "22", "22.11.0", ">=20 <23") to a
// concrete version that has a build for this platform.
func (m *Manager) Resolve(ctx context.Context, spec string) (string, error) {
	key, _, _, err := m.platform()
	if err != nil {
		return "", err
	}
	var index []indexEntry
	if err := m.getJSON(ctx, m.DistURL+"/index.json", &index); err != nil {
		return "", err
	}
	spec = strings.TrimPrefix(strings.TrimSpace(spec), "v")
	lower := strings.ToLower(spec)
	var rng semver.Range
	rangeOK := false
	if lower != "" && lower != "lts" && lower != "latest" {
		if rng, err = semver.ParseRange(spec); err != nil {
			return "", kerr.Wrap(kerr.ErrInvalidInput, "%q is not a Node version, range, \"lts\" or \"latest\"", spec)
		}
		rangeOK = true
	}
	var cands []string
	for _, e := range index {
		v := strings.TrimPrefix(e.Version, "v")
		if !versionRE.MatchString(v) || !has(e.Files, key) {
			continue
		}
		if lower == "lts" && !e.isLTS() {
			continue
		}
		if rangeOK {
			sv, _ := semver.Parse(v)
			if !rng.Satisfies(sv) {
				continue
			}
		}
		cands = append(cands, v)
	}
	if len(cands) == 0 {
		return "", kerr.Wrap(kerr.ErrVersionNotFound, "no Node.js release matches %q for this platform", spec)
	}
	sort.Slice(cands, func(i, j int) bool { return cmpVersion(cands[i], cands[j]) < 0 })
	return cands[len(cands)-1], nil
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// Install makes sure a runtime matching spec is installed. It returns the
// concrete version and whether a download happened.
func (m *Manager) Install(ctx context.Context, spec string) (string, bool, error) {
	version, err := m.Resolve(ctx, spec)
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(m.nodeBinary(version)); err == nil {
		return version, false, nil
	}
	_, name, ext, err := m.platform()
	if err != nil {
		return "", false, err
	}
	base := fmt.Sprintf("node-v%s-%s", version, name)
	file := base + ext

	sums, err := m.getText(ctx, fmt.Sprintf("%s/v%s/SHASUMS256.txt", m.DistURL, version))
	if err != nil {
		return "", false, err
	}
	want := ""
	for _, line := range strings.Split(sums, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == file {
			want = f[0]
		}
	}
	if len(want) != 64 {
		return "", false, kerr.Wrap(kerr.ErrIntegrityMismatch, "no checksum published for %s", file)
	}

	if err := os.MkdirAll(filepath.Join(m.Root, ".tmp"), 0o755); err != nil {
		return "", false, err
	}
	archive, err := os.CreateTemp(filepath.Join(m.Root, ".tmp"), "dl-*")
	if err != nil {
		return "", false, err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	body, err := m.get(ctx, fmt.Sprintf("%s/v%s/%s", m.DistURL, version, file))
	if err != nil {
		return "", false, err
	}
	defer body.Close()
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(archive, h), io.LimitReader(body, 1<<30)); err != nil {
		return "", false, kerr.Wrap(kerr.ErrRegistryUnavailable, "download of %s failed: %v", file, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return "", false, kerr.Wrap(kerr.ErrIntegrityMismatch, "%s checksum is %s, expected %s", file, got, want)
	}

	stage, err := os.MkdirTemp(filepath.Join(m.Root, ".tmp"), "node-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(stage)
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return "", false, err
	}
	if ext == ".zip" {
		st, _ := archive.Stat()
		err = extractZip(archive, st.Size(), stage)
	} else {
		err = extractTarGz(archive, stage)
	}
	if err != nil {
		return "", false, err
	}
	if _, err := os.Stat(filepath.Join(stage, relNodeBinary(m.GOOS))); err != nil {
		return "", false, kerr.Wrap(kerr.ErrUnsafeArchive, "%s does not contain a node binary", file)
	}
	dest := m.dir(version)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", false, err
	}
	_ = os.RemoveAll(dest)
	if err := os.Rename(stage, dest); err != nil {
		return "", false, err
	}
	return version, true, nil
}

func relNodeBinary(goos string) string {
	if goos == "windows" {
		return "node.exe"
	}
	return filepath.Join("bin", "node")
}

// Remove deletes an installed runtime.
func (m *Manager) Remove(version string) error {
	if !versionRE.MatchString(version) {
		return kerr.Wrap(kerr.ErrInvalidInput, "%q is not an exact Node version", version)
	}
	if _, err := os.Stat(m.dir(version)); err != nil {
		return kerr.Wrap(kerr.ErrRuntimeNotInstalled, "node %s", version)
	}
	return os.RemoveAll(m.dir(version))
}

func (m *Manager) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "kwik/0.1")
	resp, err := m.HTTP.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, kerr.Wrap(kerr.ErrCancelled, "%v", ctx.Err())
		}
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "%v", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, kerr.Wrap(kerr.ErrVersionNotFound, "%s", url)
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, kerr.Wrap(kerr.ErrRegistryUnavailable, "%s returned %s", url, resp.Status)
	}
	return resp.Body, nil
}

func (m *Manager) getText(ctx context.Context, url string) (string, error) {
	b, err := m.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer b.Close()
	data, err := io.ReadAll(io.LimitReader(b, 8<<20))
	return string(data), err
}

func (m *Manager) getJSON(ctx context.Context, url string, v any) error {
	b, err := m.get(ctx, url)
	if err != nil {
		return err
	}
	defer b.Close()
	if err := json.NewDecoder(io.LimitReader(b, 64<<20)).Decode(v); err != nil {
		return kerr.Wrap(kerr.ErrRegistryUnavailable, "bad response from %s: %v", url, err)
	}
	return nil
}
