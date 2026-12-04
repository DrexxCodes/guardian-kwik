package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/drexx-technologies/kwik/internal/lockfile"
)

// environment is a record of what a project uses from the store.
type environment struct {
	Project  string    `json:"project"`
	Updated  time.Time `json:"updated"`
	Packages []envPkg  `json:"packages"`
}

type envPkg struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (a *App) envPath(dir string) string {
	sum := sha256.Sum256([]byte(abs(dir)))
	return filepath.Join(a.Cfg.EnvironmentsDir(), hex.EncodeToString(sum[:8])+".json")
}

func (a *App) recordEnvironment(dir string, lock *lockfile.Lock) error {
	env := environment{Project: abs(dir), Updated: time.Now().UTC()}
	seen := map[envPkg]bool{}
	for k, e := range lock.Packages {
		name := k
		if i := strings.LastIndex(k, "/node_modules/"); i >= 0 {
			name = k[i+len("/node_modules/"):]
		}
		p := envPkg{name, e.Version}
		if !seen[p] {
			seen[p] = true
			env.Packages = append(env.Packages, p)
		}
	}
	sort.Slice(env.Packages, func(i, j int) bool {
		if env.Packages[i].Name != env.Packages[j].Name {
			return env.Packages[i].Name < env.Packages[j].Name
		}
		return env.Packages[i].Version < env.Packages[j].Version
	})
	if err := os.MkdirAll(a.Cfg.EnvironmentsDir(), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	p := a.envPath(dir)
	if err := os.WriteFile(p+".tmp", data, 0o644); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// CleanOptions tune kwik clean.
type CleanOptions struct{ DryRun bool }

// CleanResult reports what was (or would be) removed.
type CleanResult struct {
	DryRun          bool     `json:"dry_run"`
	RemovedPackages []string `json:"removed_packages"`
	BytesFreed      int64    `json:"bytes_freed"`
	StaleProjects   []string `json:"stale_projects"`
	Kept            int      `json:"kept"`
}

// Clean removes store packages no known project uses. A project counts as
// known while its package.json still exists. Hard-linked node_modules
// directories keep working even if their store copy is removed.
func (a *App) Clean(ctx context.Context, opt CleanOptions) (*CleanResult, error) {
	res := &CleanResult{DryRun: opt.DryRun, RemovedPackages: []string{}, StaleProjects: []string{}}
	used := map[envPkg]bool{}
	entries, _ := os.ReadDir(a.Cfg.EnvironmentsDir())
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		p := filepath.Join(a.Cfg.EnvironmentsDir(), e.Name())
		data, err := os.ReadFile(p)
		var env environment
		if err != nil || json.Unmarshal(data, &env) != nil {
			continue
		}
		if _, err := os.Stat(filepath.Join(env.Project, "package.json")); err != nil {
			res.StaleProjects = append(res.StaleProjects, env.Project)
			if !opt.DryRun {
				_ = os.Remove(p)
			}
			continue
		}
		for _, pk := range env.Packages {
			used[pk] = true
		}
	}
	all, err := a.Store.List(ctx, "npm")
	if err != nil {
		return nil, err
	}
	for _, art := range all {
		if used[envPkg{art.Key.Name, art.Key.Version}] {
			res.Kept++
			continue
		}
		res.RemovedPackages = append(res.RemovedPackages, art.Key.String())
		res.BytesFreed += art.Meta.Size
		if !opt.DryRun {
			if err := a.Store.Remove(ctx, art.Key); err != nil {
				return nil, err
			}
		}
	}
	if !opt.DryRun {
		clearDir(filepath.Join(a.Cfg.StoreDir(), ".tmp"))
	}
	sort.Strings(res.RemovedPackages)
	sort.Strings(res.StaleProjects)
	return res, nil
}

func clearDir(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}
