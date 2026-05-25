# Environments

An **environment** is a logical deployment target. Environments allow you to deploy different versions of your application to different contexts without resource conflicts.

## Default Environments

Three environments are created automatically when the runtime starts for the first time:

| Environment | ID | Purpose |
|-------------|----|---------|
| `production` | `env_prod` | Live user-facing deployments |
| `staging` | `env_staging` | Pre-production testing |
| `development` | `env_dev` | Development and testing |

## Commands

### Create an environment

```bash
opctl env create review-123
```

### List environments

```bash
opctl env list
```

Output:
```
development
production
review-123
staging
```

## How environments affect deployments

Each environment maintains its own deployment history:

```bash
# Deploy to staging
opctl deploy myapp --image nginx:staging --version staging-v1 --env staging

# Deploy to production
opctl deploy myapp --image nginx:prod --version v1 --env production
```

This creates separate deployment records:

```
App: myapp
  Environment: production
    [active] v1 (nginx:prod)
    [rolled_back] v0 (nginx:v0)

  Environment: staging
    [active] staging-v1 (nginx:staging)

  Environment: development
    (no deployments yet)
```

## How environments interact with secrets

Secrets are scoped to environments. The same secret name can have different values in different environments:

```bash
opctl secret set myapp DB_PASSWORD=dev_password --env development
opctl secret set myapp DB_PASSWORD=staging_password --env staging
opctl secret set myapp DB_PASSWORD=prod_password --env production
```

During deployment, only secrets matching the target environment are injected into the container.

## Flow

```
User                          opsd                         SQLite
  |                             |                             |
  |--create env staging------->|                             |
  |                             |--INSERT environments------->|
  |                             |<--OK------------------------|
  |<--created-------------------|                             |
  |                             |                             |
  |--deploy to staging-------->|                             |
  |                             |--SELECT environment-------->|
  |                             |<--staging env row-----------|
  |                             |--CREATE deployment--------->
  |                             |  (linked to staging env)   |
  |                             |--select secrets for        |
  |                             |  app + staging env         |
  |                             |--deploy container          |
  |<--202 Accepted--------------|                             |
```

## API Reference

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/v1/environments` | List all environments |
| `POST` | `/api/v1/environments` | Create an environment |

### Create Environment Request

```json
{
  "name": "review-123"
}
```

## Notes

- Environment names should be lowercase and hyphenated
- Environments cannot be deleted via CLI yet (use the API directly)
- Deleting an environment does not affect running deployments
- Default environments (production, staging, development) are created on first run and cannot be recreated
