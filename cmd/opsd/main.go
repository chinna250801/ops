package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"github.com/ops/runtime/internal/api"
	"github.com/ops/runtime/internal/health"
	"github.com/ops/runtime/internal/ingress"
	runtimelog "github.com/ops/runtime/internal/log"
	"github.com/ops/runtime/internal/runtime"
	"github.com/ops/runtime/internal/secret"
	"github.com/ops/runtime/internal/state"
)

func main() {
	var (
		addr    = flag.String("addr", ":8080", "API server address")
		dataDir = flag.String("data", "", "data directory (default: ~/.ops)")
		dbPath  = flag.String("db", "", "database path (default: <data>/ops.db)")
		keyFile = flag.String("key", "", "secret key file (default: <data>/secret.key)")
	)
	flag.Parse()

	if *dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatalf("home dir: %v", err)
		}
		*dataDir = filepath.Join(home, ".ops")
	}

	if err := os.MkdirAll(*dataDir, 0750); err != nil {
		log.Fatalf("create data dir: %v", err)
	}

	if *dbPath == "" {
		*dbPath = filepath.Join(*dataDir, "ops.db")
	}
	if *keyFile == "" {
		*keyFile = filepath.Join(*dataDir, "secret.key")
	}

	log.Printf("opsd starting (data: %s)", *dataDir)

	store, err := state.New(*dbPath)
	if err != nil {
		log.Fatalf("state: %v", err)
	}
	defer store.Close()

	rt, err := runtime.NewDockerFromEnv()
	if err != nil {
		log.Fatalf("runtime: %v", err)
	}

	ing := ingress.NewCaddy(filepath.Join(*dataDir, "caddy"))

	secretMgr, err := secret.NewManager(store, *keyFile)
	if err != nil {
		log.Fatalf("secret manager: %v", err)
	}

	healthChecker := health.NewChecker()
	logCollector := runtimelog.NewCollector(rt)

	if err := ingress.EnsureCaddyRunning(filepath.Join(*dataDir, "caddy")); err != nil {
		log.Printf("caddy warning: %v (ingress will be unavailable)", err)
	}

	srv := api.New(store, rt, ing, secretMgr, healthChecker, logCollector, *addr)
	if err := srv.Start(); err != nil {
		log.Fatalf("server: %v", err)
	}
}
