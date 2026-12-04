package node

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/drexx-technologies/kwik/internal/kerr"
	"github.com/drexx-technologies/kwik/internal/lockfile"
)

// PackageLockFile is npm's lockfile name.
const PackageLockFile = "package-lock.json"

// ReadPackageLock reads dir/package-lock.json (lockfileVersion 2 or 3) and
// converts it to Kwik lock entries keyed like kwik.lock. It returns
// (nil, nil) if the file is absent or in an older format that has no
// "packages" map. Links, workspaces and non-registry sources are skipped.
func ReadPackageLock(dir string) (map[string]lockfile.Entry, error) {
	data, err := os.ReadFile(filepath.Join(dir, PackageLockFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc struct {
		Packages map[string]struct {
			Version              string            `json:"version"`
			Resolved             string            `json:"resolved"`
			Integrity            string            `json:"integrity"`
			Link                 bool              `json:"link"`
			Dependencies         map[string]string `json:"dependencies"`
			OptionalDependencies map[string]string `json:"optionalDependencies"`
		} `json:"packages"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, kerr.Wrap(kerr.ErrInvalidInput, "package-lock.json is not valid: %v", err)
	}
	if len(doc.Packages) == 0 {
		return nil, nil
	}
	out := map[string]lockfile.Entry{}
	for k, e := range doc.Packages {
		if k == "" || e.Link || e.Version == "" || !strings.HasPrefix(k, "node_modules/") {
			continue
		}
		if e.Resolved != "" && !strings.HasPrefix(e.Resolved, "http") {
			continue
		}
		out[strings.TrimPrefix(k, "node_modules/")] = lockfile.Entry{
			Version: e.Version, Integrity: e.Integrity, Resolved: e.Resolved, Source: "package-lock",
			Dependencies: e.Dependencies, OptionalDependencies: e.OptionalDependencies,
		}
	}
	return out, nil
}
