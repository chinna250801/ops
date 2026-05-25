# Apps

An **app** is the top-level primitive in the ops runtime. Every deployable application is represented as an app. Apps group together services, deployments, secrets, and operations.

## Concepts

- An app has a unique name
- An app can be deployed to multiple environments
- An app can have multiple services (port exposures)
- Deleting an app removes all associated resources (cascading delete)

## Commands

### Create an app

```bash
opctl app create myapp
```

Output:
```
Created app: myapp (18b2d1bed5d9c750)
```

An app with the same name cannot be created twice — the runtime returns a conflict error.

### List all apps

```bash
opctl app list
```

Output:
```
NAME     ID                CREATED
myapp    18b2d1bed5d9c750  2026-05-25T13:21:24Z
webapp   18b2d1c257809fc8  2026-05-25T13:22:00Z
```

### Inspect an app

```bash
opctl app inspect myapp
```

Output:
```json
{
  "id": "18b2d1bed5d9c750",
  "name": "myapp",
  "description": "",
  "created_at": "2026-05-25T13:21:24Z",
  "updated_at": "2026-05-25T13:21:24Z"
}
```

### Update an app description

```bash
# Via API directly
curl -X PUT http://localhost:8080/api/v1/apps/myapp \
  -H 'Content-Type: application/json' \
  -d '{"description": "My production web application"}'
```

### Delete an app

```bash
opctl app destroy myapp
```

This deletes the app and all associated:
- Services
- Deployments (history is removed)
- Secrets
- Operations

## API Reference

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/api/v1/apps` | List all apps |
| `POST` | `/api/v1/apps` | Create an app |
| `GET` | `/api/v1/apps/{name}` | Get app details |
| `PUT` | `/api/v1/apps/{name}` | Update app |
| `DELETE` | `/api/v1/apps/{name}` | Delete an app |

### Create Request

```json
{
  "name": "myapp",
  "description": "Optional description"
}
```

### Response Codes

| Code | Meaning |
|------|---------|
| `201` | Created successfully |
| `409` | App with this name already exists |
| `400` | Invalid input (name required) |
| `404` | App not found |

## Flow Diagram

```
User                    API Server                  SQLite
  |                         |                         |
  |--create app------------>|                         |
  |                         |--INSERT INTO apps------>|
  |                         |<--OK--------------------|
  |<--201 Created-----------|                         |
  |                         |                         |
  |--list apps------------->|                         |
  |                         |--SELECT * FROM apps---->|
  |                         |<--rows------------------|
  |<--200 OK (JSON array)---|                         |
  |                         |                         |
  |--delete app------------>|                         |
  |                         |--DELETE FROM apps------>|
  |                         |  (CASCADE deletes       |
  |                         |   services, deployments,|
  |                         |   secrets, operations)  |
  |                         |<--OK--------------------|
  |<--204 No Content--------|                         |
```

## Notes

- App names are case-sensitive and must be unique
- Names should be short, lowercase, and hyphenated (e.g., `my-web-app`)
- Deleting an app is irreversible
- Active deployments are stopped when an app is deleted
