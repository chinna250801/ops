package api

import (
	"net/http"

	"github.com/ops/runtime/internal/types"
)

func (s *Server) handleCreateEnvironment(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	env := &types.Environment{Name: req.Name}
	if err := s.store.CreateEnvironment(r.Context(), env); err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusCreated, env)
}

func (s *Server) handleListEnvironments(w http.ResponseWriter, r *http.Request) {
	envs, err := s.store.ListEnvironments(r.Context())
	if err != nil {
		writeServerError(w, err)
		return
	}
	if envs == nil {
		envs = []*types.Environment{}
	}
	respond(w, http.StatusOK, envs)
}
