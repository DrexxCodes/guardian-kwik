package app

import (
	"archive/zip"
	"context"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/drexx-technologies/guardian/internal/config"
	"github.com/drexx-technologies/guardian/internal/domain"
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
	Channel        string // alpha, beta, rc or prime; empty = prime. Creator only.
	Message        string // note stored with the version, or shown to the creator
	Force          bool   // replace an existing version of the same name (it is kept as bumped). Creator only.
	Approve        string // pending contribution (number or id) this push accepts. Creator only.
	IncludeSecrets bool
}

// PushResult describes a push. A creator's push creates Snapshot (a version);
// a contributor's push creates Submission (waiting for the creator).
type PushResult struct {
	Project         string                     `json:"project"`
	Role            string                     `json:"role"`
	Snapshot        models.SnapshotResponse    `json:"snapshot"`
	Submission      *models.SubmissionResponse `json:"submission,omitempty"`
	Approved        *models.SubmissionResponse `json:"approved,omitempty"`
	UploadedObjects int                        `json:"uploaded_objects"`
	SkippedObjects  int                        `json:"skipped_objects"`
	ArchiveUploaded bool                       `json:"archive_uploaded"`
	AlreadyPushed   bool                       `json:"already_pushed"`
}

// Push snapshots the project, uploads missing objects and the archive, and
// registers the snapshot. Objects are streamed from the immutable local
// archive so they always match the manifest even if files change meanwhile.
//
// What registering means depends on the caller's role. The project creator
// publishes a version (optionally on a channel, optionally replacing a taken
// name with --force, optionally approving a contribution). A contributor's
// push becomes a pending submission for the creator.
func (a *App) Push(ctx context.Context, dir string, opt PushOptions, rep Reporter) (*PushResult, error) {
	root, pc, err := a.Project(dir)
	if err != nil {
		return nil, err
	}
	ch, ok := domain.ParseChannel(opt.Channel)
	if !ok {
		return nil, gerr.Wrap(gerr.ErrInvalidInput, "unknown channel %q (use alpha, beta, rc or prime)", opt.Channel)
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
	contributor := proj.Role == string(domain.RoleContributor)
	res := &PushResult{Project: proj.Slug, Role: proj.Role}
	if contributor {
		if opt.Channel != "" || opt.Force || opt.Approve != "" {
			return nil, gerr.Wrap(gerr.ErrInvalidInput, "only the creator of %q can use --alpha, --beta, --rc, --prime, --force or --approve. "+
				"You are a contributor, so your push is sent to the creator for review (add -m \"what changed\")", proj.Slug)
		}
	}

	existing, err := conn.Client.ListSnapshots(ctx, proj.ID)
	if err != nil {
		return nil, err
	}
	taken := make(map[string]models.SnapshotResponse, len(existing))
	for _, sn := range existing {
		taken[sn.Version] = sn
	}
	label := ""
	if !contributor {
		base := opt.Version
		if base == "" {
			base = a.Now().UTC().Format("2006.01.02-1504")
		}
		label = snapshots.VersionLabel(base, ch)
		if err := snapshots.ValidateVersion(label); err != nil {
			return nil, err
		}
	}
	// Identical content never makes a new version: with no explicit version
	// it matches any version; with one it matches that version.
	for _, sn := range existing {
		if sn.ManifestHash != local.ManifestHash {
			continue
		}
		if opt.Version == "" || contributor || sn.Version == label {
			res.Snapshot, res.AlreadyPushed = sn, true
			return res, nil
		}
	}

	var approving *models.SubmissionResponse
	if opt.Approve != "" {
		sub, err := a.findSubmission(ctx, conn.Client, proj.ID, opt.Approve)
		if err != nil {
			return nil, err
		}
		if sub.Status != "pending" {
			return nil, gerr.Wrap(gerr.ErrSubmissionClosed, "contribution #%d is already %s", sub.Seq, sub.Status)
		}
		approving = &sub
	}
	if !contributor {
		if _, isTaken := taken[label]; isTaken && !opt.Force {
			free := snapshots.NextFreeVersion(label, func(v string) bool { _, t := taken[v]; return t })
			rep.Stage("A version like this already exists on the gdrn server, gdrn will make this version " + free + ".\n" +
				"Hint: if you wanted to completely eviscerate the current version use the --force flag.")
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

	machine := config.LoadMachineID(a.Home, conn.URL)
	if contributor {
		rep.Stage("Submitting for review...")
		sub, err := conn.Client.SubmitSnapshot(ctx, proj.ID, models.SubmitRequest{
			Version: opt.Version, ArchiveHash: local.ArchiveHash, Manifest: local.Manifest,
			MachineID: machine, Message: opt.Message,
		})
		if err != nil {
			return nil, err
		}
		res.Submission = &sub
		return res, nil
	}
	rep.Stage("Registering snapshot...")
	req := models.CreateSnapshotRequest{
		Version: label, Channel: string(ch), Message: opt.Message, ArchiveHash: local.ArchiveHash,
		Manifest: local.Manifest, MachineID: machine, Force: opt.Force,
	}
	if approving != nil {
		req.Approves = approving.ID
	}
	snap, err := conn.Client.CreateSnapshot(ctx, proj.ID, req)
	if err != nil {
		return nil, err
	}
	res.Snapshot = snap
	if approving != nil {
		if done, err := conn.Client.GetSubmission(ctx, approving.ID); err == nil {
			res.Approved = &done
		}
	}
	return res, nil
}

// FindSubmission resolves a contribution by its list number ("3", "#3") or id.
func (a *App) FindSubmission(ctx context.Context, c protocol.Client, projectID, ref string) (models.SubmissionResponse, error) {
	return a.findSubmission(ctx, c, projectID, ref)
}

func (a *App) findSubmission(ctx context.Context, c protocol.Client, projectID, ref string) (models.SubmissionResponse, error) {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "sub_") {
		return c.GetSubmission(ctx, ref)
	}
	n, err := strconv.Atoi(strings.TrimPrefix(ref, "#"))
	if err != nil || n < 1 {
		return models.SubmissionResponse{}, gerr.Wrap(gerr.ErrInvalidInput, "%q is not a contribution number (see `gdrn pending`)", ref)
	}
	list, err := c.ListSubmissions(ctx, projectID, true)
	if err != nil {
		return models.SubmissionResponse{}, err
	}
	for _, sub := range list {
		if sub.Seq == n {
			return sub, nil
		}
	}
	return models.SubmissionResponse{}, gerr.Wrap(gerr.ErrSubmissionNotFound, "no contribution number %d", n)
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
