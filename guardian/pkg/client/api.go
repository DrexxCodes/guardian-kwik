package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/drexx-technologies/guardian/pkg/gerr"
	"github.com/drexx-technologies/guardian/pkg/models"
)

// Health implements protocol.Client.
func (c *HTTPClient) Health(ctx context.Context) (models.HealthResponse, error) {
	var out models.HealthResponse
	return out, c.doJSON(ctx, http.MethodGet, "/v1/health", nil, &out)
}

// Login implements protocol.Client.
func (c *HTTPClient) Login(ctx context.Context, req models.LoginRequest) (models.LoginResponse, error) {
	var out models.LoginResponse
	return out, c.doJSON(ctx, http.MethodPost, "/v1/auth/login", req, &out)
}

// Logout implements protocol.Client.
func (c *HTTPClient) Logout(ctx context.Context) error {
	return c.doJSON(ctx, http.MethodPost, "/v1/auth/logout", nil, nil)
}

// Me implements protocol.Client.
func (c *HTTPClient) Me(ctx context.Context) (models.UserResponse, error) {
	var out models.UserResponse
	return out, c.doJSON(ctx, http.MethodGet, "/v1/auth/me", nil, &out)
}

// CreateProject implements protocol.Client.
func (c *HTTPClient) CreateProject(ctx context.Context, name string) (models.ProjectResponse, error) {
	var out models.ProjectResponse
	return out, c.doJSON(ctx, http.MethodPost, "/v1/projects", models.CreateProjectRequest{Name: name}, &out)
}

// ListProjects implements protocol.Client.
func (c *HTTPClient) ListProjects(ctx context.Context) ([]models.ProjectResponse, error) {
	var out models.ProjectListResponse
	err := c.doJSON(ctx, http.MethodGet, "/v1/projects", nil, &out)
	return out.Projects, err
}

// GetProject implements protocol.Client.
func (c *HTTPClient) GetProject(ctx context.Context, ref string) (models.ProjectResponse, error) {
	var out models.ProjectResponse
	return out, c.doJSON(ctx, http.MethodGet, "/v1/projects/"+esc(ref), nil, &out)
}

// DeleteProject implements protocol.Client.
func (c *HTTPClient) DeleteProject(ctx context.Context, ref string) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/projects/"+esc(ref), nil, nil)
}

// CreateSnapshot implements protocol.Client.
func (c *HTTPClient) CreateSnapshot(ctx context.Context, project string, req models.CreateSnapshotRequest) (models.SnapshotResponse, error) {
	var out models.SnapshotResponse
	return out, c.doJSON(ctx, http.MethodPost, "/v1/projects/"+esc(project)+"/snapshots", req, &out)
}

// SubmitSnapshot implements protocol.Client.
func (c *HTTPClient) SubmitSnapshot(ctx context.Context, project string, req models.SubmitRequest) (models.SubmissionResponse, error) {
	var out models.SubmissionResponse
	return out, c.doJSON(ctx, http.MethodPost, "/v1/projects/"+esc(project)+"/submissions", req, &out)
}

// ListSubmissions implements protocol.Client.
func (c *HTTPClient) ListSubmissions(ctx context.Context, project string, all bool) ([]models.SubmissionResponse, error) {
	path := "/v1/projects/" + esc(project) + "/submissions"
	if all {
		path += "?all=1"
	}
	var out models.SubmissionListResponse
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out.Submissions, err
}

// GetSubmission implements protocol.Client.
func (c *HTTPClient) GetSubmission(ctx context.Context, id string) (models.SubmissionResponse, error) {
	var out models.SubmissionResponse
	return out, c.doJSON(ctx, http.MethodGet, "/v1/submissions/"+esc(id), nil, &out)
}

// DismissSubmission implements protocol.Client.
func (c *HTTPClient) DismissSubmission(ctx context.Context, id string) (models.SubmissionResponse, error) {
	var out models.SubmissionResponse
	return out, c.doJSON(ctx, http.MethodPost, "/v1/submissions/"+esc(id)+"/dismiss", nil, &out)
}

// ListBumped implements protocol.Client.
func (c *HTTPClient) ListBumped(ctx context.Context, project string, all bool) ([]models.BumpedResponse, error) {
	path := "/v1/projects/" + esc(project) + "/bumped"
	if all {
		path += "?all=1"
	}
	var out models.BumpedListResponse
	err := c.doJSON(ctx, http.MethodGet, path, nil, &out)
	return out.Bumped, err
}

// RestoreBumped implements protocol.Client.
func (c *HTTPClient) RestoreBumped(ctx context.Context, project, ref, version string) (models.RestoreBumpedResponse, error) {
	var out models.RestoreBumpedResponse
	return out, c.doJSON(ctx, http.MethodPost, "/v1/projects/"+esc(project)+"/bumped/"+esc(ref)+"/restore", models.RestoreBumpedRequest{Version: version}, &out)
}

// ListSnapshots implements protocol.Client.
func (c *HTTPClient) ListSnapshots(ctx context.Context, project string) ([]models.SnapshotResponse, error) {
	var out models.SnapshotListResponse
	err := c.doJSON(ctx, http.MethodGet, "/v1/projects/"+esc(project)+"/snapshots", nil, &out)
	return out.Snapshots, err
}

// GetSnapshot implements protocol.Client.
func (c *HTTPClient) GetSnapshot(ctx context.Context, project, version string) (models.SnapshotResponse, error) {
	if version == "" {
		version = "latest"
	}
	var out models.SnapshotResponse
	return out, c.doJSON(ctx, http.MethodGet, "/v1/projects/"+esc(project)+"/snapshots/"+esc(version), nil, &out)
}

// DeleteSnapshot implements protocol.Client.
func (c *HTTPClient) DeleteSnapshot(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/v1/snapshots/"+esc(id), nil, nil)
}

// GetManifest implements protocol.Client.
func (c *HTTPClient) GetManifest(ctx context.Context, id string) (models.Manifest, error) {
	var out models.Manifest
	return out, c.doJSON(ctx, http.MethodGet, "/v1/snapshots/"+esc(id)+"/manifest", nil, &out)
}

// DownloadArchive implements protocol.Client.
func (c *HTTPClient) DownloadArchive(ctx context.Context, id string) (io.ReadCloser, int64, error) {
	req, err := c.newRequest(ctx, http.MethodGet, "/v1/snapshots/"+esc(id)+"/archive", nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := c.do(req)
	if err != nil {
		return nil, 0, err
	}
	return resp.Body, resp.ContentLength, nil
}

// MissingObjects implements protocol.Client.
func (c *HTTPClient) MissingObjects(ctx context.Context, hashes []string) ([]string, error) {
	var out models.MissingObjectsResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/objects/missing", models.MissingObjectsRequest{Hashes: hashes}, &out)
	return out.Missing, err
}

// PutObject implements protocol.Client.
func (c *HTTPClient) PutObject(ctx context.Context, hash string, r io.Reader, size int64) error {
	return c.put(ctx, "/v1/objects/"+esc(hash), r, size)
}

// HasArchive implements protocol.Client.
func (c *HTTPClient) HasArchive(ctx context.Context, hash string) (bool, error) {
	req, err := c.newRequest(ctx, http.MethodHead, "/v1/archives/"+esc(hash), nil)
	if err != nil {
		return false, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return false, ctxErr
		}
		return false, gerr.Wrap(gerr.ErrServerUnreachable, "%s: %v", c.base, trimURLError(err))
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, nil
	case http.StatusNotFound:
		return false, nil
	case http.StatusUnauthorized:
		return false, gerr.ErrAuthenticationRequired
	case http.StatusForbidden:
		return false, gerr.ErrPermissionDenied
	}
	return false, fmt.Errorf("guardian server returned %s", resp.Status)
}

// PutArchive implements protocol.Client.
func (c *HTTPClient) PutArchive(ctx context.Context, hash string, r io.Reader, size int64) error {
	return c.put(ctx, "/v1/archives/"+esc(hash), r, size)
}

func (c *HTTPClient) put(ctx context.Context, path string, r io.Reader, size int64) error {
	req, err := c.newRequest(ctx, http.MethodPut, path, r)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	if size >= 0 {
		req.ContentLength = size
		req.Header.Set("Content-Length", strconv.FormatInt(size, 10))
	}
	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// RegisterMachine implements protocol.Client.
func (c *HTTPClient) RegisterMachine(ctx context.Context, req models.RegisterMachineRequest) (models.MachineResponse, error) {
	var out models.MachineResponse
	return out, c.doJSON(ctx, http.MethodPost, "/v1/machines", req, &out)
}

// ListMachines implements protocol.Client.
func (c *HTTPClient) ListMachines(ctx context.Context) ([]models.MachineResponse, error) {
	var out models.MachineListResponse
	err := c.doJSON(ctx, http.MethodGet, "/v1/machines", nil, &out)
	return out.Machines, err
}
