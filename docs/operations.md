# Operations

An **operation** is an async workflow that tracks the progress of a runtime action. Every deploy, rollback, and restart creates an operation that you can inspect to check status and see logs.

## Operation Types

| Type | Triggered by | Description |
|------|-------------|-------------|
| `deploy` | `opctl deploy` | Deploy a new version |
| `rollback` | `opctl deploy rollback` | Rollback to a previous version |
| `restart` | `opctl restart` | Restart current version |
| `promote` | (future) | Promote between environments |
| `stop` | (future) | Stop an application |

## Operation Status Lifecycle

```
    ┌──────────┐
    │ pending  │  ← Operation created, not yet started
    └────┬─────┘
         │
    ┌────▼─────┐
    │ running  │  ← Workflow in progress
    └────┬─────┘
         │
    ┌────┴────────┐
    │             │
 ┌──▼───┐   ┌───▼───┐
 │succeeded│  │ failed│
 └────────┘   └───────┘
```

## Commands

### List operations for an app

```bash
opctl operation list myapp
```

Output:
```
ID                TYPE      STATUS     CREATED
18b2d1c5dde9c5d8  rollback  succeeded  2026-05-25T13:24:10Z
18b2d1c2578083e0  deploy    succeeded  2026-05-25T13:23:55Z
18b2d1bed6e81a70  deploy    succeeded  2026-05-25T13:23:40Z
```

Operations are listed in reverse chronological order (newest first).

### Inspect an operation

```bash
opctl operation inspect <operation-id>
```

Output:
```json
{
  "id": "18b2d1c2578083e0",
  "type": "deploy",
  "resource_type": "app",
  "resource_id": "18b2d1bed5d9c750",
  "status": "succeeded",
  "params": {
    "image": "nginx:alpine",
    "version": "v2",
    "env": "production"
  },
  "log": "Deployment 18b2d1c2 of myapp (production) completed successfully\nContainer: 9cf9ff2d7c54\nImage: nginx:alpine",
  "created_at": "2026-05-25T13:23:55Z",
  "completed_at": "2026-05-25T13:24:10Z"
}
```

The `log` field contains a human-readable summary of what happened during the operation.

### Wait for operation completion

```bash
# Deploy and wait (script-friendly)
opctl deploy myapp --image nginx:latest --version v1

# Poll for completion
while true; do
  STATUS=$(opctl operation list myapp | grep "deploy" | head -1 | awk '{print $3}')
  if [ "$STATUS" = "succeeded" ] || [ "$STATUS" = "failed" ]; then
    echo "Operation $STATUS"
    break
  fi
  sleep 2
done
```

## Failed operations

When an operation fails, the `log` field contains the error message:

```json
{
  "status": "failed",
  "log": "Deployment 18b2d162 failed: pull image: pull image nginx:latest: ..."
}
```

Common failure reasons:
| Failure | Likely cause |
|---------|-------------|
| `pull image` | Image not found, Docker daemon not running, no internet |
| `create container` | Port already allocated, invalid image |
| `start container` | Docker daemon issue, resource limits exceeded |
| `health check` | Application not listening on expected port/path |

## Operation vs Deployment

| Aspect | Operation | Deployment |
|--------|-----------|------------|
| Purpose | Track workflow progress | Record release state |
| Duration | Short-lived (minutes) | Long-lived (days/weeks) |
| Status | pending → running → succeeded/failed | pending → building → deploying → active/rolled_back/failed |
| Created for | Every action | Every version change |
| Contains | Workflow log, params | Image, version, container ID |

## API Reference

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/v1/apps/{name}/operations` | List operations for app |
| `GET` | `/api/v1/operations/{id}` | Get operation details |

## Flow diagram for a failed deployment

```
User                     opsd                         Docker
  |                        |                             |
  |--deploy---------------->|                             |
  |                         |--CREATE operation (pending)|
  |                         |--CREATE deployment (pending)
  |<--202 Accepted----------|                             |
  |                         |                             |
  |                         |--UPDATE operation (running) |
  |                         |--UPDATE deployment (building)
  |                         |--docker pull nginx:bad----->|
  |                         |<--ERROR: not found----------|
  |                         |                             |
  |                         |--UPDATE deployment (failed) |
  |                         |--UPDATE operation (failed)  |
  |                         |  log: "pull image: not found"
  |                         |                             |
  |--inspect operation----->|                             |
  |<--failed + error log----|                             |
```
