# CLI Reference

The `opctl` command-line tool communicates with the `opsd` daemon via HTTP.

## Usage

```bash
opctl <command> [subcommand] [flags]
```

## Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `OPS_ADDR` | `localhost:8080` | Daemon API address |

## Global Flags

| Flag | Description |
|------|-------------|
| (none) | All flags are command-specific |

## Command Reference

### app

Manage applications.

```bash
opctl app create <name>             Create an application
opctl app list                      List all applications
opctl app inspect <name>            Show application details
opctl app destroy <name>            Delete an application
```

### deploy

Manage deployments.

```bash
opctl deploy <app> --image <img>   Deploy an application
       [--env <env>]               Environment (default: production)
       [--version <ver>]           Version tag

opctl deploy list <app>            List all deployments
opctl deploy inspect <id>          Show deployment details
opctl deploy rollback <id>         Rollback to a deployment
```

### env

Manage environments.

```bash
opctl env create <name>            Create an environment
opctl env list                     List all environments
```

### service

Manage services (port exposure).

```bash
opctl service create <app> --port <port>   Expose a container port
       [--name <name>]                     Service name (default: "default")
       [--domain <domain>]                 Custom domain for ingress

opctl service list <app>                   List all services
opctl service destroy <app> <id>           Remove a service
```

### secret

Manage encrypted secrets.

```bash
opctl secret set <app> <key>=<value>       Set a secret (production env)
       [--env <env>]                       Target environment

opctl secret list <app>                    List secret names
opctl secret rm <app> <key>               Remove a secret
```

### logs

Stream application logs.

```bash
opctl logs <app>                          Stream logs continuously
opctl logs <app> --tail                   Show last 10 lines and exit
```

### operation

Manage operations (async workflow tracking).

```bash
opctl operation list <app>                List all operations
opctl operation inspect <id>              Show operation details
```

### status

Check runtime health.

```bash
opctl status
```

Output:
```
Runtime: ok
```

### version

Show version.

```bash
opctl version
```

## Exit Codes

| Code | Meaning |
|------|---------|
| `0` | Success |
| `1` | General error (invalid command, API error) |

## Error Handling

When the API returns an error, the CLI displays it:

```bash
$ opctl deploy myapp --image nginx
Deploy operation: 18b2d162c19e4718 (status: pending)

$ opctl deploy list nonexistent
error: resource not found
```

## Scripting Example

```bash
#!/bin/bash
set -e

OPS_ADDR=localhost:8080

# Create app
opctl app create myapp

# Deploy
opctl deploy myapp --image nginx:latest --version v1

# Wait for completion
DEPLOY_ID=$(opctl deploy list myapp | tail -1 | awk '{print $1}')
while true; do
  STATUS=$(opctl operation list myapp | grep "deploy" | head -1 | awk '{print $3}')
  [ "$STATUS" = "succeeded" ] && break
  [ "$STATUS" = "failed" ] && echo "Deploy failed" && exit 1
  sleep 2
done

# Expose service
opctl service create myapp --port 80

echo "App is live!"
```
