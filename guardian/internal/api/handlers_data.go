package api

import (
	"io"
	"net/http"
	"strconv"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// maxManifestBody bounds snapshot registration requests (large manifests).
const maxManifestBody = 128 << 20

func (s *Server) listSnapshots(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	list, err := s.d.Snapshots.List(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	out := models.SnapshotListResponse{Snapshots: make([]models.SnapshotResponse, 0, len(list))}
	for _, sn := range list {
		out.Snapshots = append(out.Snapshots, toSnapshot(sn))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createSnapshot(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	var req models.CreateSnapshotRequest
	if err := readJSON(w, r, &req, maxManifestBody); err != nil {
		return err
	}
	res, err := s.d.Snapshots.Register(r.Context(), actor, r.PathValue("id"), snapshots.RegisterRequest{
		Version: req.Version, Channel: req.Channel, Message: req.Message, ArchiveHash: req.ArchiveHash,
		MachineID: req.MachineID, Manifest: req.Manifest, Force: req.Force, Approves: req.Approves,
	})
	if err != nil {
		return err
	}
	out := toSnapshot(res.Snapshot)
	out.RenamedFrom = res.RenamedFrom
	if res.Bumped != nil {
		out.BumpedRef = strconv.Itoa(res.Bumped.Seq)
	}
	writeJSON(w, http.StatusCreated, out)
	return nil
}

func (s *Server) getSnapshotByVersion(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	sn, err := s.d.Snapshots.GetByVersion(r.Context(), actor, r.PathValue("id"), r.PathValue("version"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toSnapshot(sn))
	return nil
}

func (s *Server) deleteSnapshot(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	if err := s.d.Snapshots.Delete(r.Context(), actor, r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) snapshotManifest(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	rc, err := s.d.Snapshots.Manifest(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.Copy(w, rc)
	return nil
}

func (s *Server) snapshotArchive(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	rc, size, err := s.d.Snapshots.Archive(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	_, _ = io.Copy(w, rc)
	return nil
}

func (s *Server) missingObjects(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	var req models.MissingObjectsRequest
	if err := readJSON(w, r, &req, maxManifestBody); err != nil {
		return err
	}
	missing, err := s.d.Objects.Missing(r.Context(), actor, req.Hashes)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, models.MissingObjectsResponse{Missing: missing})
	return nil
}

func (s *Server) headObject(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	ok, err := s.d.Objects.Has(r.Context(), actor, r.PathValue("hash"))
	return headResult(w, ok, err)
}

func (s *Server) headArchive(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	ok, err := s.d.Objects.HasArchive(r.Context(), actor, r.PathValue("hash"))
	return headResult(w, ok, err)
}

func headResult(w http.ResponseWriter, ok bool, err error) error {
	if err != nil {
		return err
	}
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return nil
	}
	w.WriteHeader(http.StatusOK)
	return nil
}

func (s *Server) getObject(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	rc, err := s.d.Objects.Get(r.Context(), actor, r.PathValue("hash"))
	if err != nil {
		return err
	}
	defer rc.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = io.Copy(w, rc)
	return nil
}

func (s *Server) putObject(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	r.Body = s.limitUpload(w, r)
	created, err := s.d.Objects.Put(r.Context(), actor, r.PathValue("hash"), r.Body)
	return putResult(w, created, err)
}

func (s *Server) putArchive(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	r.Body = s.limitUpload(w, r)
	created, err := s.d.Objects.PutArchive(r.Context(), actor, r.PathValue("hash"), r.Body)
	return putResult(w, created, err)
}

func (s *Server) limitUpload(w http.ResponseWriter, r *http.Request) io.ReadCloser {
	if s.d.MaxUploadBytes > 0 {
		return http.MaxBytesReader(w, r.Body, s.d.MaxUploadBytes)
	}
	return r.Body
}

func putResult(w http.ResponseWriter, created bool, err error) error {
	if err != nil {
		return err
	}
	if created {
		w.WriteHeader(http.StatusCreated)
	} else {
		w.WriteHeader(http.StatusOK)
	}
	return nil
}
