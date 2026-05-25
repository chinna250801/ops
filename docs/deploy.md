# Deployments

A **deployment** is an immutable release operation. Each deployment represents a specific version of an application deployed to a specific environment. Deployments are the core operational primitive — every deploy, rollback, or restart creates a new deployment record.

## Concepts

- **Immutable** — once created, a deployment's image and version never change
- **Status-tracked** — deployments move through pending → building → deploying → active (or failed)
- **Environment-scoped** — each deployment belongs to exactly one environment
- **Rollback-capable** — any previous deployment can be rolled back to
- **History-preserved** — all deployments are retained for audit and rollback

## Deployment Status Lifecycle

```
         ┌──────────┐
         │ pending  │
         └────┬─────┘
              │
         ┌────▼─────┐
         │ building │  (pulling image)
         └────┬─────┘
              │
         ┌────▼─────┐
         │ deploying│  (creating + starting container)
         └────┬─────┘
              │
     ┌────────┼────────┐
     │        │        │
  ┌──▼───┐ ┌──▼───┐ ┌──▼────────┐
  │active│ │failed│ │rolled_back│
  └──────┘ └──────┘ └───────────┘
```

## Commands

### Deploy an application

```bash
opctl deploy myapp --image nginx:latest --version v1 --env production
```

Parameters:
| Flag | Default | Description |
|------|---------|-------------|
| `--image` | (required) | Container image to deploy |
| `--version` | auto (timestamp) | Version tag for the deployment |
| `--env` | `production` | Target environment |

The deploy command is asynchronous. It returns immediately with an operation ID:

```
Deploy operation: 18b2d162c19e4718 (status: pending)
Use `opctl operation inspect 18b2d162c19e4718` to check status
```

### List deployments

```bash
opctl deploy list myapp
```

Output:
```
ID                IMAGE         STATUS       ENV         CREATED
18b2d1c5dde67248  nginx:latest  active       production  2026-05-25T13:24:10Z
18b2d1c2577c9fc8  nginx:alpine  rolled_back  production  2026-05-25T13:23:55Z
18b2d1bed6e32100  nginx:latest  rolled_back  production  2026-05-25T13:23:40Z
```

The most recent active deployment is the one currently running.

### Inspect a deployment

```bash
opctl deploy inspect <deployment-id>
```

Output:
```json
{
  "id": "18b2d1c5dde67248",
  "app_name": "myapp",
  "environment_name": "production",
  "image": "nginx:latest",
  "version": "v1",
  "status": "active",
  "container_id": "9cf9ff2d7c54...",
  "created_at": "2026-05-25T13:24:10Z",
  "started_at": "2026-05-25T13:24:10Z",
  "completed_at": "2026-05-25T13:24:13Z"
}
```

### Rollback to a previous deployment

```bash
# Get the deployment ID of the version you want to roll back to
opctl deploy list myapp

# Rollback to that deployment
opctl deploy rollback <deployment-id>
```

Rollback creates a **new deployment** with the same image/version as the target, then runs the full deployment pipeline. The current active deployment is marked as `rolled_back`.

```
Before:
  [active]  v2 (nginx:alpine)
  [rolled_back] v1 (nginx:latest)

After rollback to v1:
  [active]  v3 (nginx:latest) ← new deployment
  [rolled_back] v2 (nginx:alpine)
  [rolled_back] v1 (nginx:latest)
```

### Restart an application

```bash
opctl restart myapp --env production
```

This creates a new deployment using the current active deployment's image and version, effectively restarting the application.

## Deployment Pipeline

When a deployment is triggered, the runtime executes this pipeline:

```
1. PULL IMAGE
   docker pull nginx:latest
         │
2. STOP OLD CONTAINER
   docker stop <old-container>
   docker rm <old-container>
         │
3. CREATE CONTAINER
   docker create
     --name ops-myapp-production-<id>
     --label ops.app=myapp
     --label ops.env=production
     --label ops.deployment=<id>
     -p 80:80
     -e OPS_APP=myapp
     -e OPS_ENV=production
     -e OPS_DEPLOY_ID=<id>
     -e OPS_VERSION=v1
     nginx:latest
         │
4. START CONTAINER
   docker start <container>
         │
5. HEALTH CHECK
   HTTP GET http://localhost:80/health
   (configurable path, interval, timeout, retries)
         │
6. CONFIGURE INGRESS
   Caddy: add reverse proxy route
         │
7. MARK ACTIVE
   SQLite: deployment.status = "active"
   SQLite: operation.status = "succeeded"
```

## What happens when you deploy twice

```
Initial state:
  No deployments

Deploy v1 (nginx:latest):
  → Container created and started
  → Status: active

Deploy v2 (nginx:alpine):
  → Old container (v1) stopped and removed
  → New container (v2) created and started
  → v1 marked as rolled_back
  → v2 marked as active

Deploy v3 (nginx:latest again):
  → Old container (v2) stopped and removed
  → New container (v3) created and started
  → v2 marked as rolled_back
  → v3 marked as active
```

## Port Management

When a service is configured for an app, the deployment pipeline:
1. Reads the service port (e.g., 80)
2. Maps it as a Docker port mapping (host:container = port:port)
3. Stops the old container BEFORE creating the new one
4. This ensures the host port is freed for the new container

Protocols `http`, `https`, and `grpc` are mapped to `tcp` for Docker compatibility.

## Failure Recovery

If any step in the pipeline fails:
1. The deployment status is set to `failed`
2. The operation status is set to `failed` with an error message
3. If the container was started but health check failed, it is stopped
4. The previous active deployment is NOT affected
5. You can inspect the failed deployment to see the error

```bash
opctl deploy inspect <failed-deployment-id>
opctl operation inspect <operation-id>
```

## API Reference

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/api/v1/apps/{name}/deploy` | Trigger deployment |
| `GET` | `/api/v1/apps/{name}/deployments` | List deployments |
| `GET` | `/api/v1/deployments/{id}` | Get deployment details |
| `POST` | `/api/v1/deployments/{id}/rollback` | Rollback to deployment |
| `POST` | `/api/v1/apps/{name}/restart` | Restart application |

### Deploy Request

```json
{
  "image": "nginx:latest",
  "version": "v1",
  "env": "production",
  "config": {
    "command": null,
    "env": {"EXTRA_VAR": "value"},
    "ports": [{"port": 80, "protocol": "http"}],
    "health_check": {
      "type": "http",
      "path": "/health",
      "interval": 10,
      "timeout": 5,
      "retries": 3
    },
    "resources": {
      "memory": 268435456,
      "cpu": 1
    }
  }
}
```

### Deploy Response (202 Accepted)

```json
{
  "id": "18b2d162c19e4718",
  "type": "deploy",
  "status": "pending",
  "resource_type": "app",
  "resource_id": "18b2d161dce0a918",
  "created_at": "2026-05-25T13:17:04Z"
}
```
