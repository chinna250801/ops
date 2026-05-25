package api

import (
	"net/http"

	"github.com/ops/runtime/internal/types"
)

func (s *Server) handleCreateApp(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description,omitempty"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	app := &types.App{
		Name:        req.Name,
		Description: req.Description,
	}
	if err := s.store.CreateApp(r.Context(), app); err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusCreated, app)
}

func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	apps, err := s.store.ListApps(r.Context())
	if err != nil {
		writeServerError(w, err)
		return
	}
	if apps == nil {
		apps = []*types.App{}
	}
	respond(w, http.StatusOK, apps)
}

func (s *Server) handleGetApp(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), name)
	if err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusOK, app)
}

func (s *Server) handleUpdateApp(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), name)
	if err != nil {
		writeServerError(w, err)
		return
	}
	var req struct {
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	app.Description = req.Description
	if err := s.store.UpdateApp(r.Context(), app); err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusOK, app)
}

func (s *Server) handleDeleteApp(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if err := s.store.DeleteApp(r.Context(), name); err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusNoContent, nil)
}
