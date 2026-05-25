package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/ops/runtime/internal/deploy"
	"github.com/ops/runtime/internal/health"
	ingresspkg "github.com/ops/runtime/internal/ingress"
	runtimelog "github.com/ops/runtime/internal/log"
	"github.com/ops/runtime/internal/runtime"
	"github.com/ops/runtime/internal/secret"
	"github.com/ops/runtime/internal/state"
	"github.com/ops/runtime/internal/types"
)

type Server struct {
	store         *state.Store
	deployer      *deploy.Deployer
	runtime       runtime.Runtime
	ingress       ingresspkg.Ingress
	logCollector  *runtimelog.Collector
	secretManager *secret.Manager
	healthChecker *health.Checker
	addr          string
	mux           *http.ServeMux
	ctx           context.Context
	cancel        context.CancelFunc
}

func New(store *state.Store, rt runtime.Runtime, ing ingresspkg.Ingress, sec *secret.Manager, hc *health.Checker, lc *runtimelog.Collector, addr string) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{
		store:         store,
		runtime:       rt,
		ingress:       ing,
		secretManager: sec,
		healthChecker: hc,
		logCollector:  lc,
		addr:          addr,
		mux:           http.NewServeMux(),
		ctx:           ctx,
		cancel:        cancel,
	}
	s.deployer = deploy.New(store, rt, ing, hc, sec, lc, ctx)
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	s.mux.HandleFunc("GET /api/v1/apps", s.handleListApps)
	s.mux.HandleFunc("POST /api/v1/apps", s.handleCreateApp)
	s.mux.HandleFunc("GET /api/v1/apps/{name}", s.handleGetApp)
	s.mux.HandleFunc("PUT /api/v1/apps/{name}", s.handleUpdateApp)
	s.mux.HandleFunc("DELETE /api/v1/apps/{name}", s.handleDeleteApp)

	s.mux.HandleFunc("GET /api/v1/apps/{name}/services", s.handleListServices)
	s.mux.HandleFunc("POST /api/v1/apps/{name}/services", s.handleCreateService)
	s.mux.HandleFunc("DELETE /api/v1/apps/{name}/services/{id}", s.handleDeleteService)

	s.mux.HandleFunc("GET /api/v1/apps/{name}/deployments", s.handleListDeployments)
	s.mux.HandleFunc("POST /api/v1/apps/{name}/deploy", s.handleDeploy)
	s.mux.HandleFunc("POST /api/v1/apps/{name}/restart", s.handleRestart)

	s.mux.HandleFunc("GET /api/v1/deployments/{id}", s.handleGetDeployment)
	s.mux.HandleFunc("POST /api/v1/deployments/{id}/rollback", s.handleRollback)

	s.mux.HandleFunc("GET /api/v1/apps/{name}/secrets", s.handleListSecrets)
	s.mux.HandleFunc("POST /api/v1/apps/{name}/secrets", s.handleCreateSecret)
	s.mux.HandleFunc("DELETE /api/v1/apps/{name}/secrets/{key}", s.handleDeleteSecret)

	s.mux.HandleFunc("GET /api/v1/environments", s.handleListEnvironments)
	s.mux.HandleFunc("POST /api/v1/environments", s.handleCreateEnvironment)

	s.mux.HandleFunc("GET /api/v1/apps/{name}/operations", s.handleListOperations)
	s.mux.HandleFunc("GET /api/v1/operations/{id}", s.handleGetOperation)

	s.mux.HandleFunc("GET /api/v1/apps/{name}/logs", s.handleLogs)
}

func (s *Server) Handler() http.Handler {
	return s.withMiddleware(s.mux)
}

func (s *Server) Start() error {
	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	httpServer := &http.Server{
		Addr:              s.addr,
		Handler:           s.withMiddleware(s.mux),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
	}

	go func() {
		log.Printf("opsd listening on %s", s.addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-sigCtx.Done()
	log.Println("shutting down...")
	s.cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()
	return httpServer.Shutdown(shutdownCtx)
}

func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %s %v", r.Method, r.URL.Path, r.RemoteAddr, time.Since(start))
	})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeServerError(w http.ResponseWriter, err error) {
	switch e := err.(type) {
	case *types.Error:
		switch e.Code {
		case "NOT_FOUND":
			writeError(w, http.StatusNotFound, e.Message)
		case "ALREADY_EXISTS":
			writeError(w, http.StatusConflict, e.Message)
		case "INVALID_INPUT":
			writeError(w, http.StatusBadRequest, e.Message)
		default:
			writeError(w, http.StatusInternalServerError, e.Message)
		}
	default:
		log.Printf("unexpected error: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
	}
}

func readJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(v)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func respond(w http.ResponseWriter, status int, v interface{}) {
	data, err := json.Marshal(v)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "marshal error")
		return
	}
	w.WriteHeader(status)
	w.Write(data)
}
