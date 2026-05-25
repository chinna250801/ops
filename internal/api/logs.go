package api

import (
	"fmt"
	"net/http"
)

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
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
	tail := r.URL.Query().Get("tail") == "true"

	deployment, err := s.store.GetLatestDeployment(r.Context(), app.ID, env.ID)
	if err != nil {
		writeError(w, http.StatusNotFound, "no active deployment for "+appName)
		return
	}

	if deployment.ContainerID == "" {
		writeError(w, http.StatusNotFound, "no container for current deployment")
		return
	}

	w.Header().Set("Content-Type", "text/plain")
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		fmt.Fprintf(w, "streaming not supported\n")
		return
	}

	logCtx := r.Context()
	logCh, err := s.logCollector.Stream(logCtx, deployment.ContainerID, tail)
	if err != nil {
		fmt.Fprintf(w, "log error: %v\n", err)
		return
	}

	for line := range logCh {
		fmt.Fprintln(w, line)
		flusher.Flush()
	}
}
