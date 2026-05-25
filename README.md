# ops runtime

**Reliable application infrastructure without infrastructure chaos.**

An operational runtime for growing engineering teams (5–50 engineers) who need predictable deployments, unified workflows, and infrastructure that feels calm and understandable — without Kubernetes, platform engineering stacks, or dedicated SRE teams.

```
                    .--.
                   /    \
       ____        |    |        ____
      /    \       '--'       /    \
     |  app  |--deploy-->|  opsd  |--schedule-->|  container  |
      \____/    |       |  \____/    |    run    |____  ____|
                |       |               |         |    |
           |  CLI  |    |  SQLite  |     |  Docker  |
           | opctl |    |  state   |     |  engine  |
                |       |               |
           |  Caddy  |
           | ingress |
```

---

## Quickstart

Get your first app running in under 2 minutes.

### Prerequisites

- [Docker](https://docs.docker.com/engine/install/) — any Docker daemon (Colima, Docker Desktop, etc.)
- [Caddy](https://caddyserver.com/download) — for ingress/port exposure (`brew install caddy` on macOS)

### Build

```bash
git clone <repo> && cd ops
go build -o /usr/local/bin/opsd ./cmd/opsd
go build -o /usr/local/bin/opctl ./cmd/opctl
```

### Start the daemon

```bash
# Use the right Docker socket for your setup:
#   Colima:  export DOCKER_HOST=unix://$HOME/.colima/default/docker.sock
#   Docker Desktop:  (no export needed)

opsd &
```

### Deploy your first app

```bash
# Create an app (just a name — no containers yet)
opctl app create myapp

# Deploy nginx from Docker Hub
opctl deploy myapp --image nginx:alpine --version v1

# Wait ~8 seconds for the download + start, then check
opctl deploy list myapp
```

Expected output:
```
ID                IMAGE         STATUS  ENV         CREATED
18b2d3...         nginx:alpine  active  production  2026-05-25T...
```

### Expose it on a port

```bash
# Map container port 80 to a host port via Caddy
opctl service create myapp --port 80 --name web

# Your nginx is now live:
curl http://localhost:80
```

### Deploy a new version

```bash
opctl deploy myapp --image nginx:latest --version v2
```

`ops` stops the old container, starts the new one, health-checks it, then marks it active.

### Rollback a bad deploy

```bash
# Find the v1 deployment ID
opctl deploy list myapp

# Rollback to it
opctl deploy rollback <v1-deployment-id>

# Verify — the rollback should be active
opctl deploy list myapp
```

### View logs

```bash
# Last 10 lines
opctl logs myapp --tail

# Live stream (Ctrl+C to stop)
opctl logs myapp
```

---

## Deploy Your Own App

Any Docker image works — Next.js, Node, Python, Go, whatever.

```bash
# Build your image
docker build -t my-app:v1 .

# Deploy with ops
opctl app create my-app
opctl deploy my-app --image my-app:v1 --version v1

# Expose it (use your app's port, e.g. 3000 for Next.js/Node)
opctl service create my-app --port 3000 --name web

# You're live
curl http://localhost:3000
```

> **Health check note:** ops pings `localhost:<port>/health` after starting. If your app doesn't have a `/health` route, deploy without a service first, then add it:
> ```
> opctl deploy my-app --image my-app:v1 --version v1   # no service = no health check
> opctl service create my-app --port 3000 --name web    # attach ingress after
> ```

### Example: Node.js app from scratch

```bash
mkdir -p /tmp/helloapp

cat > /tmp/helloapp/server.js << 'EOF'
const http = require('http');
const port = process.env.PORT || 3000;
const version = process.env.OPS_VERSION || 'unknown';

const server = http.createServer((req, res) => {
  if (req.url === '/health') {
    res.writeHead(200);
    return res.end('ok');
  }
  res.end(`Hello from version ${version}!\n`);
});

server.listen(port, () => {
  console.log(`Server running on port ${port}`);
});
EOF

cat > /tmp/helloapp/Dockerfile << 'EOF'
FROM node:20-alpine
WORKDIR /app
COPY server.js .
EXPOSE 3000
CMD ["node", "server.js"]
EOF

docker build -t helloapp:v1 /tmp/helloapp

opctl app create helloapp
opctl deploy helloapp --image helloapp:v1 --version v1
opctl service create helloapp --port 3000 --name web

curl http://localhost:3000
# → Hello from version v1!

# Update and deploy v2
sed -i '' 's/Hello/Version 2 says hello/' /tmp/helloapp/server.js
docker build -t helloapp:v2 /tmp/helloapp
opctl deploy helloapp --image helloapp:v2 --version v2

curl http://localhost:3000
# → Version 2 says hello from version v2!
```

---

## Architecture

```
┌──────────────────────────────────────────────────────────┐
│                        opsd                              │
│  ┌────────────────────────────────────────────────────┐  │
│  │                 API Server (:8080)                   │  │
│  │  ┌────────┐ ┌──────────┐ ┌──────────┐ ┌────────┐  │  │
│  │  │  apps   │ │ services │ │ deploys  │ │secrets │  │  │
│  │  └────────┘ └──────────┘ └──────────┘ └────────┘  │  │
│  └────────────────────────────────────────────────────┘  │
│                          │                                │
│  ┌────────────────────────────────────────────────────┐  │
│  │               Deployment Engine                     │  │
│  │   deploy → pull → create → start → health check    │  │
│  │                → route → promote                    │  │
│  └────────────────────────────────────────────────────┘  │
│                          │                                │
│  ┌──────────────┐  ┌────────────────┐  ┌──────────────┐  │
│  │  SQLite DB   │  │ Docker Runtime │  │    Caddy     │  │
│  │   (state)    │  │ (containers)   │  │  (ingress)   │  │
│  └──────────────┘  └────────────────┘  └──────────────┘  │
└──────────────────────────────────────────────────────────┘
```

### Deployment flow

```
USER                  OPSD                    DOCKER                  CADDY
  |                     |                        |                       |
  |--opctl deploy------>|                        |                       |
  |                     |--create operation      |                       |
  |                     |--pull image----------->|                       |
  |                     |<--image ready----------|                       |
  |                     |--stop old container--->|                       |
  |                     |<--stopped--------------|                       |
  |                     |--create new container->|                       |
  |                     |<--container created----|                       |
  |                     |--start container------>|                       |
  |                     |<--running--------------|                       |
  |                     |--health check--------->|                       |
  |                     |<--healthy--------------|                       |
  |                     |--add route-------------------------->|
  |                     |--mark active           |                       |
  |<--operation result--|                        |                       |
```

---

## Core Concepts

Concept | Description | CLI
--------|-------------|-----
**App** | A deployable application. Groups all resources together. | `opctl app create/list/inspect/destroy`
**Deployment** | An immutable release. Records the image, version, status, and environment. | `opctl deploy [list/inspect/rollback]`
**Service** | Network exposure for an app. Maps a container port via Caddy. | `opctl service create/list/destroy`
**Environment** | Logical deployment target (production, staging, development). | `opctl env create/list`
**Secret** | Encrypted runtime values injected as environment variables (AES-256-GCM). | `opctl secret set/list/rm`
**Operation** | Async workflow tracking deploy/rollback/restart progress. | `opctl operation list/inspect`

---

## CLI Reference

```
Usage: opctl <command> [args]

Commands:
  app create <name>            Create an application
  app list                     List applications
  app inspect <name>           Show application details
  app destroy <name>           Delete an application

  deploy <app> --image <img>   Deploy an application
         --env <env>           Environment (default: production)
         --version <ver>       Version tag
  deploy list <app>            List deployments
  deploy inspect <id>          Show deployment details
  deploy rollback <id>         Rollback to a deployment

  env create <name>            Create environment
  env list                     List environments

  service create <app>         Expose a service
         --port <port>         Container port to expose
         --name <name>         Service name
         --domain <domain>     Custom domain
  service list <app>           List services
  service destroy <app> <id>   Remove a service

  secret set <app> <k>=<v>    Set a secret
  secret list <app>            List secrets
  secret rm <app> <key>        Remove a secret

  logs <app>                   Stream application logs
  logs <app> --tail            Show recent log lines and exit

  operation list <app>         List operations
  operation inspect <id>       Show operation details

  status                       Show runtime status
  version                      Show version
```

---

## Environment Variables

| Variable | Default | Description |
|---|---|---|
| `OPS_ADDR` | `localhost:8080` | Daemon API address for CLI |
| `DOCKER_HOST` | *(docker socket)* | Docker daemon address |

## Data Directory

The daemon stores everything in `~/.ops/` by default:

```
~/.ops/
  ops.db         SQLite database (all state — apps, deployments, secrets, etc.)
  secret.key     AES-256-GCM encryption key (auto-generated on first run)
  caddy/
    Caddyfile    Caddy configuration
```

Override with `opsd --data /path/to/data`.

---

## Security

- Secrets encrypted with AES-256-GCM before storage
- Encryption key auto-generated on first run (stored at `~/.ops/secret.key`)
- API listens on localhost by default (not exposed externally)
- No external service dependencies
- Minimal attack surface — single binary with embedded SQLite

---

## Design Principles

1. **Application-centric** — think in apps and deployments, not pods and CRDs.
2. **Operationally simple** — fewer decisions, strong defaults, predictable behavior.
3. **Single-node first** — works beautifully on one VM. Distributed scaling is secondary.
4. **Workflow-native** — deploy, rollback, restart, promote are first-class operations.
5. **Low cognitive load** — no Kubernetes, no service mesh, no YAML abstraction layers.

## What ops is NOT

| Not this | Because |
|---|---|
| Kubernetes replacement | Single-node by design. No cluster, no scheduler, no CRDs. |
| DevOps dashboard | No web UI. CLI-native and API-first. |
| AI assistant | No AI. Deterministic, predictable operations. |
| PaaS clone | No buildpacks, no source deploy, no autoscaling. |
| YAML abstraction layer | No config files needed. CLI flags and API calls only. |
| Internal developer portal | No catalog, scorecards, or plugin system. |
| Service mesh | No sidecars, mTLS, or traffic splitting. |

---

## License

MIT
