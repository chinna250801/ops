package api

import (
	"encoding/json"
	"net/http"

	"github.com/ops/runtime/internal/types"
)

func (s *Server) handleDeploy(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	var req struct {
		Image   string `json:"image"`
		Version string `json:"version"`
		Env     string `json:"env"`
		Config  json.RawMessage `json:"config"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Image == "" {
		writeError(w, http.StatusBadRequest, "image is required")
		return
	}
	if req.Env == "" {
		req.Env = "production"
	}
	env, err := s.store.GetEnvironment(r.Context(), req.Env)
	if err != nil {
		writeError(w, http.StatusBadRequest, "environment not found: "+req.Env)
		return
	}
	op, err := s.deployer.Deploy(r.Context(), app, env, req.Image, req.Version, req.Config)
	if err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusAccepted, op)
}

func (s *Server) handleListDeployments(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	deploys, err := s.store.ListDeployments(r.Context(), app.ID)
	if err != nil {
		writeServerError(w, err)
		return
	}
	if deploys == nil {
		deploys = []*types.Deployment{}
	}
	respond(w, http.StatusOK, deploys)
}

func (s *Server) handleGetDeployment(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	d, err := s.store.GetDeployment(r.Context(), id)
	if err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusOK, d)
}

func (s *Server) handleRollback(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	deployment, err := s.store.GetDeployment(r.Context(), id)
	if err != nil {
		writeServerError(w, err)
		return
	}
	op, err := s.deployer.Rollback(r.Context(), deployment)
	if err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusAccepted, op)
}

func (s *Server) handleRestart(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	envName := r.URL.Query().Get("env")
	if envName == "" {
		envName = "production"
	}
	env, err := s.store.GetEnvironment(r.Context(), envName)
	if err != nil {
		writeError(w, http.StatusBadRequest, "environment not found: "+envName)
		return
	}
	op, err := s.deployer.Restart(r.Context(), app, env)
	if err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusAccepted, op)
}
