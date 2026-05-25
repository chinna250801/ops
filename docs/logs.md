# Logs

The runtime streams container logs from the Docker daemon to your terminal. Logs include both stdout and stderr from your application.

## Commands

### Stream logs (follow mode)

```bash
opctl logs myapp
```

This streams logs continuously, similar to `docker logs -f`. Press `Ctrl+C` to stop.

### Tail mode (recent lines)

```bash
opctl logs myapp --tail
```

This shows the last 10 lines from the container and then exits.

### Logs for a specific environment

```bash
# Via API
curl http://localhost:8080/api/v1/apps/myapp/logs?env=staging
```

## How it works

```
User                     opsd                          Docker
  |                        |                              |
  |--GET /logs------------>|                              |
  |                        |--get latest active           |
  |                        |  deployment for app          |
  |                        |                              |
  |                        |--get container ID from       |
  |                        |  deployment                  |
  |                        |                              |
  |                        |--docker logs -f <container>->|
  |                        |<--stdout/stderr stream-------|
  |                        |                              |
  |<--HTTP streaming-------|                              |
  |   (text/plain)         |                              |
  |                        |                              |
  |  line 1                |                              |
  |  line 2                |                              |
  |  ...                   |                              |
```

## Log format

Logs are streamed as plain text over HTTP. The response `Content-Type` is set to `text/plain`. Each line represents one log entry from the container (stdout or stderr merged into a single stream).

Example nginx logs:
```
2026/05/25 13:24:13 [notice] 1#1: using the "epoll" event method
2026/05/25 13:24:13 [notice] 1#1: nginx/1.31.1
2026/05/25 13:24:13 [notice] 1#1: built by gcc 14.2.0 (Debian 14.2.0-19)
2026/05/25 13:24:13 [notice] 1#1: OS: Linux 6.8.0-100-generic
2026/05/25 13:24:13 [notice] 1#1: start worker processes
2026/05/25 13:24:13 [notice] 1#1: start worker process 29
2026/05/25 13:24:13 [notice] 1#1: start worker process 30
```

## Limitations

- Logs are streamed from the currently active deployment's container
- If no deployment is active, an error is returned
- Historical logs from previous deployments are not available (use Docker directly for those)
- Log retention is determined by Docker's container log configuration

## API Reference

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/v1/apps/{name}/logs` | Stream container logs |

### Parameters

| Query Param | Default | Description |
|-------------|---------|-------------|
| `env` | `production` | Target environment |
| `tail` | `false` | Show last 10 lines (instead of following) |

### Response

Content-Type: `text/plain`

The response is a streaming HTTP response. Each line is a log entry from the container.
