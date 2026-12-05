package api

import (
	"net/http"

	"github.com/drexx-technologies/guardian/internal/domain"
	"github.com/drexx-technologies/guardian/internal/version"
	"github.com/drexx-technologies/guardian/pkg/models"
)

const maxSmallBody = 1 << 20

func (s *Server) health(w http.ResponseWriter, _ *http.Request) error {
	writeJSON(w, http.StatusOK, models.HealthResponse{Status: "ok", Version: s.d.Version, APIVersion: version.API})
	return nil
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	var req models.LoginRequest
	if err := readJSON(w, r, &req, maxSmallBody); err != nil {
		return err
	}
	token, user, expires, err := s.d.Auth.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, models.LoginResponse{Token: token, ExpiresAt: expires, User: toUser(user)})
	return nil
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	if err := s.d.Auth.Logout(r.Context(), actor, bearerToken(r)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, actor domain.User) error {
	writeJSON(w, http.StatusOK, toUser(actor))
	return nil
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	ps, err := s.d.Projects.List(r.Context(), actor)
	if err != nil {
		return err
	}
	out := models.ProjectListResponse{Projects: make([]models.ProjectResponse, 0, len(ps))}
	for _, p := range ps {
		out.Projects = append(out.Projects, s.toProject(actor, p))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	var req models.CreateProjectRequest
	if err := readJSON(w, r, &req, maxSmallBody); err != nil {
		return err
	}
	p, err := s.d.Projects.Create(r.Context(), actor, req.Name)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, s.toProject(actor, p))
	return nil
}

func (s *Server) getProject(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	p, err := s.d.Projects.Get(r.Context(), actor, r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.toProject(actor, p))
	return nil
}

func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	if err := s.d.Projects.Delete(r.Context(), actor, r.PathValue("id")); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listMachines(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	ms, err := s.d.Machines.List(r.Context(), actor)
	if err != nil {
		return err
	}
	out := models.MachineListResponse{Machines: make([]models.MachineResponse, 0, len(ms))}
	for _, m := range ms {
		out.Machines = append(out.Machines, toMachine(m))
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) registerMachine(w http.ResponseWriter, r *http.Request, actor domain.User) error {
	var req models.RegisterMachineRequest
	if err := readJSON(w, r, &req, maxSmallBody); err != nil {
		return err
	}
	m, err := s.d.Machines.Register(r.Context(), actor, domain.Machine{
		Name: req.Name, Hostname: req.Hostname, Platform: req.Platform,
		Architecture: req.Architecture, GuardianVersion: req.GuardianVersion,
	})
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, toMachine(m))
	return nil
}
