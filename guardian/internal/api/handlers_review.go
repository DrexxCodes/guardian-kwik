package api

import (
	"net/http"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/snapshots"
	"github.com/drexx-technologies/guardian/pkg/models"
)

func (s *Server) submitSnapshot(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	var req models.SubmitRequest
	if err := readJSON(w, r, &req, maxManifestBody); err != nil {
		return err
	}
	sub, err := s.d.Snapshots.Submit(r.Context(), actor, r.PathValue("id"), snapshots.SubmitRequest{
		ArchiveHash: req.ArchiveHash, MachineID: req.MachineID, Message: req.Message,
		ProposedVersion: req.Version, Manifest: req.Manifest,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, toSubmission(sub))
	return nil
}

func (s *Server) listSubmissions(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	list, err := s.d.Snapshots.ListSubmissions(r.Context(), actor, r.PathValue("id"), r.URL.Query().Get("all") != "")
	if err != nil {
		return err
	}
	out := models.SubmissionListResponse{Submissions: make([]models.SubmissionResponse, 0, len(list))}
	for _, sub := range list {
		out.Submissions = append(out.Submissions, toSubmission(sub))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) getSubmission(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	sub, err := s.d.Snapshots.GetSubmission(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toSubmission(sub))
	return nil
}

func (s *Server) dismissSubmission(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	sub, err := s.d.Snapshots.DismissSubmission(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toSubmission(sub))
	return nil
}

func (s *Server) listBumped(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	list, err := s.d.Snapshots.ListBumped(r.Context(), actor, r.PathValue("id"), r.URL.Query().Get("all") != "")
	if err != nil {
		return err
	}
	out := models.BumpedListResponse{Bumped: make([]models.BumpedResponse, 0, len(list))}
	for _, b := range list {
		out.Bumped = append(out.Bumped, toBumped(b))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) restoreBumped(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	var req models.RestoreBumpedRequest
	if err := readJSON(w, r, &req, maxSmallBody); err != nil {
		return err
	}
	snap, b, err := s.d.Snapshots.RestoreBumped(r.Context(), actor, r.PathValue("id"), r.PathValue("ref"), req.Version)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, models.RestoreBumpedResponse{Snapshot: toSnapshot(snap), Bumped: toBumped(b)})
	return nil
}
