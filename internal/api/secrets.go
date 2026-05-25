package api

import (
	"net/http"

	"github.com/ops/runtime/internal/types"
)

func (s *Server) handleCreateSecret(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	var req struct {
		Name  string `json:"name"`
		Value string `json:"value"`
		Env   string `json:"env"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" || req.Value == "" {
		writeError(w, http.StatusBadRequest, "name and value are required")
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
	sec, err := s.secretManager.Create(r.Context(), app, env, req.Name, req.Value)
	if err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusCreated, sec)
}

func (s *Server) handleListSecrets(w http.ResponseWriter, r *http.Request) {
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
		writeError(w, http.StatusBadRequest, "environment not found")
		return
	}
	secrets, err := s.store.ListSecrets(r.Context(), app.ID, env.ID)
	if err != nil {
		writeServerError(w, err)
		return
	}
	if secrets == nil {
		secrets = []*types.Secret{}
	}
	respond(w, http.StatusOK, secrets)
}

func (s *Server) handleDeleteSecret(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	key := r.PathValue("key")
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
		writeError(w, http.StatusBadRequest, "environment not found")
		return
	}
	if err := s.store.DeleteSecret(r.Context(), app.ID, env.ID, key); err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusNoContent, nil)
}
