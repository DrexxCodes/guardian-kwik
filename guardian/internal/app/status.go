package app

import (
	"context"

	"github.com/drexx-technologies/guardian/pkg/models"
)

// StatusResult is the output of `gdrn status`.
type StatusResult struct {
	Project        string `json:"project"`
	Server         string `json:"server"`
	Connected      bool   `json:"connected"`
	ConnectionNote string `json:"connection_note,omitempty"`
	LatestSnapshot string `json:"latest_snapshot,omitempty"`
	LocalChanges   *int   `json:"local_changes,omitempty"`
}

// Status reports project, connection and local-change state. It degrades
// gracefully when the server is unreachable.
func (a *App) Status(ctx context.Context, dir string) (*StatusResult, error) {
	root, pc, err := a.Project(dir)
	if err != nil {
		return nil, err
	}
	res := &StatusResult{Project: pc.Name}
	conn, err := a.Anonymous(pc)
	if err != nil {
		res.ConnectionNote = err.Error()
		return res, nil
	}
	res.Server = conn.URL
	if err := a.Ping(ctx, conn); err != nil {
		res.ConnectionNote = err.Error()
		return res, nil
	}
	res.Connected = true
	authed, err := a.Connect(pc)
	if err != nil {
		res.ConnectionNote = err.Error()
		return res, nil
	}
	snap, err := authed.Client.GetSnapshot(ctx, pc.RemoteRef(), "latest")
	if err != nil {
		return res, nil
	}
	res.LatestSnapshot = snap.Version
	var m models.Manifest
	if m, err = authed.Client.GetManifest(ctx, snap.ID); err != nil {
		return res, nil
	}
	ad, mo, rm, err := LocalChanges(ctx, root, m)
	if err == nil {
		n := ad + mo + rm
		res.LocalChanges = &n
	}
	return res, nil
}
