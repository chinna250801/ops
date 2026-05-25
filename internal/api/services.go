package api

import (
	"net/http"

	"github.com/ops/runtime/internal/types"
)

func (s *Server) handleCreateService(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	var req struct {
		Name     string `json:"name"`
		Port     int    `json:"port"`
		Protocol string `json:"protocol"`
		Internal bool   `json:"internal"`
		Domain   string `json:"domain"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		req.Name = "default"
	}
	if req.Port == 0 {
		writeError(w, http.StatusBadRequest, "port is required")
		return
	}
	if req.Protocol == "" {
		req.Protocol = "http"
	}
	svc := &types.Service{
		AppID:    app.ID,
		AppName:  app.Name,
		Name:     req.Name,
		Port:     req.Port,
		Protocol: req.Protocol,
		Internal: req.Internal,
		Domain:   req.Domain,
	}
	if err := s.store.CreateService(r.Context(), svc); err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusCreated, svc)
}

func (s *Server) handleListServices(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	svcs, err := s.store.ListServices(r.Context(), app.ID)
	if err != nil {
		writeServerError(w, err)
		return
	}
	if svcs == nil {
		svcs = []*types.Service{}
	}
	respond(w, http.StatusOK, svcs)
}

func (s *Server) handleDeleteService(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	svcID := r.PathValue("id")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	if err := s.store.DeleteService(r.Context(), app.ID, svcID); err != nil {
		writeServerError(w, err)
		return
	}
	
	if ingErr := s.ingress.RemoveRoute(r.Context(), svcID); ingErr != nil {
		_ = ingErr
	}
	respond(w, http.StatusNoContent, nil)
}
