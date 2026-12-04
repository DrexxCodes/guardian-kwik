package app

import (
	"archive/zip"
	"context"
	"os"
	"sync"
	"sync/atomic"

	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
	"github.com/drexx-technologies/guardian/pkg/protocol"
)

const uploadWorkers = 4

// SnapshotOptions control local snapshot creation.
type SnapshotOptions struct{ IncludeSecrets bool }

// Snapshot creates a local snapshot of the project containing dir.
func (a *App) Snapshot(ctx context.Context, dir string, opt SnapshotOptions) (string, config.Project, *snapshots.LocalSnapshot, error) {
	root, pc, err := a.Project(dir)
	if err != nil {
		return "", pc, nil, err
	}
	snap, err := a.builder.Build(ctx, root, snapshots.BuildOptions{IncludeSecrets: opt.IncludeSecrets})
	return root, pc, snap, err
}

// PushOptions control a push.
type PushOptions struct {
	Version        string // empty = timestamp version
	IncludeSecrets bool
}

// PushResult describes a push.
type PushResult struct {
	Project         string                  `json:"project"`
	Snapshot        models.SnapshotResponse `json:"snapshot"`
	UploadedObjects int                     `json:"uploaded_objects"`
	SkippedObjects  int                     `json:"skipped_objects"`
	ArchiveUploaded bool                    `json:"archive_uploaded"`
	AlreadyPushed   bool                    `json:"already_pushed"`
}

// Push snapshots the project, uploads missing objects and the archive, and
// registers the snapshot. Objects are streamed from the immutable local
// archive so they always match the manifest even if files change meanwhile.
func (a *App) Push(ctx context.Context, dir string, opt PushOptions, rep Reporter) (*PushResult, error) {
	root, pc, err := a.Project(dir)
	if err != nil {
		return nil, err
	}
	conn, err := a.Connect(pc)
	if err != nil {
		return nil, err
	}
	rep.Stage("Preparing snapshot...")
	local, err := a.builder.Build(ctx, root, snapshots.BuildOptions{IncludeSecrets: opt.IncludeSecrets})
	if err != nil {
		return nil, err
	}
	proj, err := a.ensureProject(ctx, conn.Client, root, pc)
	if err != nil {
		return nil, err
	}
	res := &PushResult{Project: proj.Slug}

	if opt.Version == "" {
		existing, err := conn.Client.ListSnapshots(ctx, proj.ID)
		if err != nil {
			return nil, err
		}
		for _, s := range existing {
			if s.ManifestHash == local.ManifestHash {
				res.Snapshot, res.AlreadyPushed = s, true
				return res, nil
			}
		}
	}

	hashes := make([]string, 0, len(local.Manifest.Files))
	for _, f := range local.Manifest.Files {
		hashes = append(hashes, f.Hash)
	}
	missing, err := conn.Client.MissingObjects(ctx, hashes)
	if err != nil {
		return nil, err
	}
	res.UploadedObjects = len(missing)
	res.SkippedObjects = uniqueCount(hashes) - len(missing)
	if len(missing) > 0 {
		rep.Stage("Uploading objects...")
		if err := uploadObjects(ctx, conn.Client, local, missing, rep); err != nil {
			return nil, err
		}
	}

	has, err := conn.Client.HasArchive(ctx, local.ArchiveHash)
	if err != nil {
		return nil, err
	}
	if !has {
		rep.Stage("Uploading archive...")
		f, err := os.Open(local.ArchivePath)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		cr := &countingReader{r: f, size: local.ArchiveSize, rep: rep, name: "archive"}
		if err := conn.Client.PutArchive(ctx, local.ArchiveHash, cr, local.ArchiveSize); err != nil {
			return nil, err
		}
		res.ArchiveUploaded = true
	}

	version := opt.Version
	if version == "" {
		version = a.Now().UTC().Format("2006.01.02-1504")
	}
	rep.Stage("Registering snapshot...")
	snap, err := conn.Client.CreateSnapshot(ctx, proj.ID, models.CreateSnapshotRequest{
		Version: version, ArchiveHash: local.ArchiveHash, Manifest: local.Manifest,
		MachineID: config.LoadMachineID(a.Home, conn.URL),
	})
	if err != nil {
		return nil, err
	}
	res.Snapshot = snap
	return res, nil
}

func uniqueCount(hashes []string) int {
	seen := make(map[string]bool, len(hashes))
	for _, h := range hashes {
		seen[h] = true
	}
	return len(seen)
}

// ensureProject finds the remote project, creating it on first push, and
// records its stable id in project.yaml.
func (a *App) ensureProject(ctx context.Context, c protocol.Client, root string, pc config.Project) (models.ProjectResponse, error) {
	p, err := c.GetProject(ctx, pc.RemoteRef())
	if err != nil && !isNotFound(err) {
		return p, err
	}
	if err != nil && pc.ID != "" {
		p, err = c.GetProject(ctx, pc.Name)
	}
	if isNotFound(err) {
		if p, err = c.CreateProject(ctx, pc.Name); err != nil {
			return p, err
		}
	} else if err != nil {
		return p, err
	}
	if pc.ID != p.ID {
		pc.ID = p.ID
		if err := config.SaveProject(root, pc); err != nil {
			return p, err
		}
	}
	return p, nil
}

func isNotFound(err error) bool { return err != nil && errorsIs(err, gerr.ErrProjectNotFound) }

type uploadJob struct {
	hash string
	file *zip.File
}

func uploadObjects(ctx context.Context, c protocol.Client, local *snapshots.LocalSnapshot, missing []string, rep Reporter) error {
	zr, err := zip.OpenReader(local.ArchivePath)
	if err != nil {
		return err
	}
	defer zr.Close()
	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		byName[f.Name] = f
	}
	want := make(map[string]bool, len(missing))
	for _, h := range missing {
		want[h] = true
	}
	var jobs []uploadJob
	for _, f := range local.Manifest.Files {
		if want[f.Hash] {
			delete(want, f.Hash)
			zf, ok := byName[f.Path]
			if !ok {
				return gerr.Wrap(gerr.ErrIntegrityMismatch, "local archive is missing %s", f.Path)
			}
			jobs = append(jobs, uploadJob{hash: f.Hash, file: zf})
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var (
		wg       sync.WaitGroup
		once     sync.Once
		firstErr error
		done     atomic.Int64
	)
	ch := make(chan uploadJob)
	for i := 0; i < uploadWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range ch {
				if ctx.Err() != nil {
					continue
				}
				if err := uploadOne(ctx, c, j); err != nil {
					once.Do(func() { firstErr = err; cancel() })
					continue
				}
				rep.Progress("objects", done.Add(1), int64(len(jobs)))
			}
		}()
	}
	for _, j := range jobs {
		ch <- j
	}
	close(ch)
	wg.Wait()
	return firstErr
}

func uploadOne(ctx context.Context, c protocol.Client, j uploadJob) error {
	rc, err := j.file.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	return c.PutObject(ctx, j.hash, rc, int64(j.file.UncompressedSize64))
}
