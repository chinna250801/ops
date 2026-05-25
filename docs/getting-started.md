# Getting Started with ops

A beginner's guide to deploying applications with `ops`.

## What is ops?

`ops` is an operational runtime that runs your applications as Docker containers. You don't need Kubernetes or complex orchestration — just one binary, one VM, and a CLI.

## Mental Model

| ops concept | Docker equivalent | What it does |
|---|---|---|
| `app create` | — | Just a name/grouping for your app |
| `deploy` | `docker pull` + `docker create` + `docker start` | Gets your image running |
| `service` | Port mapping + reverse proxy | Makes your app reachable on a port |
| `secret` | `--env-file` | Injects config as environment variables |
| `logs` | `docker logs` | See what your app printed |
| `rollback` | Swap back to old image | Undo a bad deploy |
| `env` | — | Isolated environment (production, staging, etc.) |

## Prerequisites

- Docker (via Colima, Docker Desktop, or any Docker daemon)
- Caddy installed (`brew install caddy` on macOS)
- `opsd` and `opctl` binaries built (`go build ./cmd/opsd/ && go build ./cmd/opctl/`)

## Start the Daemon

```bash
export DOCKER_HOST=unix://$HOME/.colima/default/docker.sock
opsd &
```

## Your First App: Deploy nginx

This deploys the official nginx image — no custom code needed.

```bash
# Create the app (just a name in the database)
opctl app create myapp

# Deploy nginx from Docker Hub
opctl deploy myapp --image nginx:alpine --version v1

# Check status (wait ~8 seconds for the pull + start)
opctl deploy list myapp
```

Output should show:
```
ID                IMAGE         STATUS  ENV
18b2d3...         nginx:alpine  active  production
```

## Expose Your App on a Port

```bash
# Create a service that maps container port 80 to the host
opctl service create myapp --port 80 --name web

# Now nginx is reachable at http://localhost:80
curl http://localhost:80
```

## Deploy a New Version

```bash
# Deploy a different nginx tag
opctl deploy myapp --image nginx:latest --version v2

# The old container is stopped, the new one starts
opctl deploy list myapp
```

## Rollback a Bad Deploy

```bash
# Find the v1 deployment ID
opctl deploy list myapp
# Copy the first (oldest) ID, which is v1

# Rollback to v1
opctl deploy rollback <v1-deployment-id>

# Verify the rollback
opctl deploy list myapp
```

---

## Custom App with Your Own Dockerfile

### Step 1: Create a simple Node.js app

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
```

Note the `/health` endpoint — ops uses this to verify your app started correctly.

### Step 2: Write a Dockerfile

```bash
cat > /tmp/helloapp/Dockerfile << 'EOF'
FROM node:20-alpine
WORKDIR /app
COPY server.js .
EXPOSE 3000
CMD ["node", "server.js"]
EOF
```

### Step 3: Build the Docker image

```bash
docker build -t helloapp:v1 /tmp/helloapp
```

### Step 4: Deploy with ops

```bash
# Create the app
opctl app create helloapp

# Deploy your custom image
opctl deploy helloapp --image helloapp:v1 --version v1

# Expose the service (your app listens on port 3000)
opctl service create helloapp --port 3000 --name web

# Test it
curl http://localhost:3000
curl http://localhost:3000/health
```

### Step 5: Deploy a new version

```bash
# Change the message in server.js
sed -i '' 's/Hello from/Version 2 says hello from/' /tmp/helloapp/server.js

# Rebuild with a new tag
docker build -t helloapp:v2 /tmp/helloapp

# Deploy v2
opctl deploy helloapp --image helloapp:v2 --version v2

# Test the new version
curl http://localhost:3000
```

### Step 6: Rollback if something breaks

```bash
# Rollback to v1
opctl deploy list helloapp
opctl deploy rollback <v1-deployment-id>

# Verify
curl http://localhost:3000
```

---

## Using Environment Variables

### With secrets (encrypted at rest)

```bash
opctl secret set helloapp DB_URL=postgres://localhost:5432/mydb
opctl deploy helloapp --image helloapp:v2 --version v3
```

The `DB_URL` env var will be injected into the container. Your app can read it with `process.env.DB_URL`.

### Automatic env vars injected by ops

Every container gets these automatically:

| Variable | Example value |
|---|---|
| `OPS_APP` | helloapp |
| `OPS_ENV` | production |
| `OPS_DEPLOY_ID` | 18b2d3... |
| `OPS_VERSION` | v1 |

Your app can read `OPS_VERSION` to know which version is running.

---

## Working with Environments

```bash
# Create a staging environment
opctl env create staging

# Deploy to staging instead of production
opctl deploy helloapp --image helloapp:v2 --env staging --version v1

# List all environments
opctl env list
```

---

## Viewing Logs

```bash
# Show the last 10 lines and exit
opctl logs helloapp --tail

# Stream logs live (Ctrl+C to stop)
opctl logs helloapp
```

---

## Complete Workflow Script

```bash
#!/bin/bash
set -e

# Create app
opctl app create myworker

# Deploy a background worker
opctl deploy myworker --image alpine:latest --version v1

# Check status
opctl deploy list myworker

# View operation details
opctl operation list myworker
opctl operation inspect <operation-id>

# Check overall runtime health
opctl status

# Clean up
opctl app destroy myworker
```

---

## Common Patterns

### App without a service (background workers, batch jobs)

```bash
opctl deploy cronjob --image my-cron:latest --version v1
# No service needed — it's not exposed on any port
```

### App with multiple services

```bash
opctl app create game

# Two different ports exposed
opctl service create game --port 8080 --name web
opctl service create game --port 9000 --name api

opctl deploy game --image game-server:latest --version v1
```

### Internal service (not exposed via ingress)

```bash
# Database backend — only accessible inside the host
opctl service create myapp --port 5432 --name db --internal
```
