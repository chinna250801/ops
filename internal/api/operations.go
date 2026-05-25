package api

import (
	"net/http"

	"github.com/ops/runtime/internal/types"
)

func (s *Server) handleListOperations(w http.ResponseWriter, r *http.Request) {
	appName := r.PathValue("name")
	app, err := s.store.GetApp(r.Context(), appName)
	if err != nil {
		writeServerError(w, err)
		return
	}
	ops, err := s.store.ListOperations(r.Context(), "app", app.ID)
	if err != nil {
		writeServerError(w, err)
		return
	}
	if ops == nil {
		ops = []*types.Operation{}
	}
	respond(w, http.StatusOK, ops)
}

func (s *Server) handleGetOperation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	op, err := s.store.GetOperation(r.Context(), id)
	if err != nil {
		writeServerError(w, err)
		return
	}
	respond(w, http.StatusOK, op)
}
