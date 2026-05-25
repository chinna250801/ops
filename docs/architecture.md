# Architecture

## Overview

ops is a single-binary operational runtime that manages application containers, networking, secrets, and deployment workflows. It runs as a daemon (`opsd`) with a CLI client (`opctl`) for interaction.

## High-Level Architecture

```
┌──────────────────────────────────────────────────────────────┐
│                        opsd daemon                            │
│                                                               │
│  ┌──────────────────────────────────────────────────────┐    │
│  │                   HTTP API (:8080)                    │    │
│  │    ┌──────┐  ┌──────────┐  ┌────────┐  ┌────────┐   │    │
│  │    │ Apps │  │Services  │  │Deploys │  │Secrets │   │    │
│  │    └──┬───┘  └────┬─────┘  └───┬────┘  └───┬────┘   │    │
│  └───────┼───────────┼────────────┼───────────┼─────────┘    │
│          │           │            │           │              │
│  ┌───────┼───────────┼────────────┼───────────┼─────────┐    │
│  │       ▼           ▼            ▼           ▼         │    │
│  │                 Deployment Engine                     │    │
│  │  ┌──────────┐  ┌──────────┐  ┌──────────────────┐   │    │
│  │  │ Deploy   │  │ Rollback │  │    Restart       │   │    │
│  │  └────┬─────┘  └────┬─────┘  └───────┬──────────┘   │    │
│  │       │             │                │              │    │
│  │       ▼             ▼                ▼              │    │
│  │  ┌──────────────────────────────────────────────┐   │    │
│  │  │         executeDeploy pipeline                │   │    │
│  │  │  pull → stop old → create → start →          │   │    │
│  │  │  health check → route → promote              │   │    │
│  │  └──────────────────────────────────────────────┘   │    │
│  └─────────────────────────────────────────────────────┘    │
│                                                               │
│  ┌──────────┐  ┌──────────────────┐  ┌──────────────────┐    │
│  │  SQLite  │  │ Docker Runtime   │  │  Caddy Ingress   │    │
│  │  Store   │  │ (containerd/Dkr) │  │  (reverse proxy) │    │
│  └────┬─────┘  └────────┬─────────┘  └────────┬─────────┘    │
│       │                 │                     │              │
└───────┼─────────────────┼─────────────────────┼──────────────┘
        │                 │                     │
   ~/.ops/ops.db     Docker daemon         localhost:2019
```

## Core Components

### API Server (`internal/api/`)
HTTP server using Go 1.22+ standard library routing. Handles all CRUD operations and triggers async deployment workflows. Returns JSON responses with proper HTTP status codes.

### State Store (`internal/state/`)
SQLite-backed persistent storage using `modernc.org/sqlite` (pure Go, no CGO). WAL mode for concurrent access. Stores all runtime objects: apps, environments, services, deployments, secrets, operations, and policies.

Schema:
```
apps
  id, name, description, created_at, updated_at

environments
  id, name, created_at

services
  id, app_id, name, port, protocol, internal, domain

deployments
  id, app_id, environment_id, image, version, status,
  config, container_id, rollback_from_id, created_at,
  started_at, completed_at

secrets
  id, app_id, environment_id, name, encrypted_value

operations
  id, type, resource_type, resource_id, status,
  params, log, created_at, completed_at
```

### Deployment Engine (`internal/deploy/`)
Orchestrates async deployment workflows. Each deploy/rollback/restart creates an Operation and executes asynchronously:

```
Deployment Pipeline:
  1. Pull image          → docker pull
  2. Stop old container  → docker stop + docker rm (frees ports)
  3. Create container    → docker create with port mappings, env vars, secrets
  4. Start container     → docker start
  5. Health check        → HTTP GET /health (configurable)
  6. Configure ingress   → Caddy API route add
  7. Mark active         → SQLite status update
```

### Container Runtime (`internal/runtime/`)
Abstraction layer over container engines. Currently implements Docker SDK. Interface supports: PullImage, CreateContainer, StartContainer, StopContainer, RemoveContainer, ContainerLogs, ContainerState.

### Ingress Controller (`internal/ingress/`)
Manages Caddy reverse proxy configuration via Caddy's admin API (localhost:2019). Adds/removes routes when services are created or deployments change.

### Secret Manager (`internal/secret/`)
AES-256-GCM encryption for secrets at rest. Auto-generates encryption key on first run. Secrets are decrypted on-demand and injected as environment variables into containers.

### Health Checker (`internal/health/`)
HTTP health check client. Performs configurable health checks against deployed containers (configurable path, interval, timeout, retries).

### Log Collector (`internal/log/`)
Streams container logs via Docker API. Demuxes stdout/stderr. Supports tail mode (recent N lines) and follow mode (continuous streaming).

## Data Flow

### Deploy Flow

```
opctl deploy myapp --image nginx

1. CLI → POST /api/v1/apps/myapp/deploy  {image: "nginx", env: "production"}
2. API  → creates Deployment record (status: pending)
3. API  → creates Operation record (status: pending)
4. API  → returns 202 Accepted with operation ID
5. API  → goroutine: executeDeploy()
   a. Update operation → running
   b. Update deployment → building
   c. docker pull nginx
   d. Update deployment → deploying
   e. Resolve secrets for app+env
   f. Get services for app
   g. Stop old container if exists
   h. docker create container with ports, env, secrets
   i. docker start container
   j. Health check (HTTP GET /health)
   k. Configure Caddy route
   l. Update deployment → active
   m. Update operation → succeeded
```

### Rollback Flow

```
opctl deploy rollback <deployment-id>

1. CLI → POST /api/v1/deployments/{id}/rollback
2. API  → finds target deployment
3. API  → creates new Deployment with same image/version
4. API  → creates Operation (type: rollback)
5. API  → executeDeploy() with old image
   (same pipeline as deploy)
```

## Port Management

- Service port = container port
- When deploying, the old container is stopped and removed BEFORE creating the new one
- This frees the host port for the new container
- Protocol mapping: http/https/grpc → tcp (Docker only supports tcp/udp/sctp)

## State Lifecycle

```
App ──has──> Services
  │
  ├──has──> Deployments ──belongs to──> Environment
  │            │
  │            └──rolls back to──> Deployment (previous)
  │
  ├──has──> Secrets ──belongs to──> Environment
  │
  └──has──> Operations
```

## Security Architecture

- API listens on localhost only (not exposed externally)
- Secrets encrypted with AES-256-GCM (key auto-generated at ~/.ops/secret.key)
- No authentication for API (local UNIX socket security model)
- SQLite file permissions set to 0750
- Caddyfile permissions set to 0600
- Container runtime communicates with local Docker daemon

## Runtime Dependencies

| Component | Required | Notes |
|-----------|----------|-------|
| Docker daemon | Yes | Container execution |
| Caddy | No (recommended) | HTTP reverse proxy |
| SQLite | Built-in | State storage |

## File Layout

```
~/.ops/
  ops.db          SQLite database
  secret.key      AES-256-GCM encryption key
  caddy/
    Caddyfile     Caddy configuration
```

## Binary Size & Resource Usage

- opsd binary: ~15MB
- opctl binary: ~10MB
- Runtime memory: ~30-50MB RSS (idle)
- SQLite database: typically <1MB for small teams
