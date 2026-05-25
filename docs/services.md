# Services

A **service** defines network identity and exposure for an application. When you create a service, the runtime configures Caddy (or another reverse proxy) to route traffic to your container.

## Concepts

- A service maps to a container port
- Each service belongs to one app
- Services can be internal (no external exposure) or external (with optional custom domain)
- When a deployment runs, the service port is used as the Docker port mapping
- The runtime stops the old container before creating a new one to free the port

## Commands

### Create a service

```bash
opctl service create myapp --port 80 --name web
```

This exposes port 80 (the container port) from your app. Caddy will route traffic to `localhost:80`.

Parameters:
| Flag | Default | Description |
|------|---------|-------------|
| `--port` | (required) | Container port to expose |
| `--name` | `default` | Service name |
| `--domain` | (auto) | Custom domain for Caddy routing |

### Create a service with a custom domain

```bash
opctl service create myapp --port 3000 --name api --domain api.example.com
```

With a custom domain, Caddy will:
- Route traffic from `api.example.com` to your container's port 3000
- Automatically provision TLS certificates (via Let's Encrypt) when the domain is publicly resolvable

### List services for an app

```bash
opctl service list myapp
```

Output:
```
ID                NAME  PORT  PROTOCOL  INTERNAL
18b2d18cf20e76a0  web   80    http      false
18b2d1a2bc4949d0  api   3000  http      false
```

### Remove a service

```bash
opctl service destroy myapp <service-id>
```

This removes the Caddy route and deletes the service record.

## How services interact with deployments

```
1. Service is created for app myapp on port 80
2. When myapp is deployed:
   a. Runtime reads the service configuration
   b. Creates Docker container with port mapping: host:80 → container:80
   c. Old container is stopped first to free port 80
   d. Configures Caddy to route traffic to localhost:80
3. When myapp is deployed again (v2):
   a. Old container (port 80) stopped
   b. New container created with port 80
   c. Caddy already configured — no changes needed
```

## Protocol Handling

The protocol field accepts: `http`, `https`, `tcp`, `grpc`

When passed to Docker, `http`, `https`, and `grpc` are mapped to `tcp` because Docker only supports `tcp`, `udp`, and `sctp` as port protocols.

## Internal Services

Internal services are not exposed via Caddy. They're useful for:
- Inter-service communication within the host
- Background workers
- Databases that should not be publicly accessible

```bash
# Create an internal service (no Caddy route)
curl -X POST http://localhost:8080/api/v1/apps/myapp/services \
  -H 'Content-Type: application/json' \
  -d '{"name": "db", "port": 5432, "internal": true}'
```

## Multiple Services

An app can have multiple services:

```bash
opctl service create myapp --port 80 --name web
opctl service create myapp --port 443 --name web-ssl
opctl service create myapp --port 3000 --name api
```

Each service maps to a different port. All services are configured when a deployment runs.

## API Reference

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/v1/apps/{name}/services` | List services for app |
| `POST` | `/api/v1/apps/{name}/services` | Create a service |
| `DELETE` | `/api/v1/apps/{name}/services/{id}` | Delete a service |

### Create Service Request

```json
{
  "name": "web",
  "port": 80,
  "protocol": "http",
  "internal": false,
  "domain": ""
}
```

### Response Codes

| Code | Meaning |
|------|---------|
| `201` | Service created |
| `409` | Service with this name already exists for this app |
| `404` | App not found |
