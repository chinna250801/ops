# Secrets

**Secrets** are runtime-sensitive values (API keys, database passwords, tokens) that are encrypted at rest and injected as environment variables into your containers.

## How it works

```
User                          opsd                         Disk
  |                             |                            |
  |--secret set DB_PASSWORD---->|                            |
  |                             |--generate random nonce     |
  |                             |--AES-256-GCM encrypt       |
  |                             |--store encrypted blob----->|
  |                             |                            |
  |                             |  ~/.ops/ops.db:
  |                             |  secrets table             |
  |                             |  encrypted_value = BLOB    |
  |                             |                            |
  |<--OK------------------------|                            |
  |                             |                            |
  |  ...during deploy...        |                            |
  |                             |--read + decrypt secret     |
  |                             |--inject as env var         |
  |                             |  DB_PASSWORD=supersecret   |
  |                             |  ──► container             |
```

## Security

- **Encryption**: AES-256-GCM (authenticated encryption)
- **Key management**: Auto-generated 256-bit key stored at `~/.ops/secret.key`
- **Key permissions**: `secret.key` is created with `0600` permissions (owner read/write only)
- **No plaintext storage**: Values are never stored in plaintext
- **Decryption on-demand**: Values are only decrypted when needed (during deployment)
- **In-memory only**: Decrypted values exist only in memory, never written to disk

## Commands

### Set a secret

```bash
opctl secret set myapp DB_PASSWORD=supersecret
```

This encrypts the value and stores it for the `production` environment.

To set a secret for a specific environment:

```bash
opctl secret set myapp DB_PASSWORD=supersecret --env staging
```

### List secrets for an app

```bash
opctl secret list myapp
```

Output:
```
DB_PASSWORD
API_KEY
```

Note: Secret values are never shown in listings.

### Remove a secret

```bash
opctl secret rm myapp DB_PASSWORD
```

To remove from a specific environment:

```bash
# Via API
curl -X DELETE http://localhost:8080/api/v1/apps/myapp/secrets/DB_PASSWORD?env=staging
```

## How secrets are injected

During deployment, the runtime:
1. Looks up all secrets for the app + environment
2. Decrypts each secret value
3. Adds them as environment variables to the container

Secrets are available alongside the standard runtime environment variables:

| Variable | Source | Description |
|----------|--------|-------------|
| `OPS_APP` | Runtime | Application name |
| `OPS_ENV` | Runtime | Environment name |
| `OPS_DEPLOY_ID` | Runtime | Current deployment ID |
| `OPS_VERSION` | Runtime | Deployment version |
| `DB_PASSWORD` | Secret | Your custom secret |
| `API_KEY` | Secret | Your custom secret |

## Config vs Secrets

| Aspect | Config (DeployConfig.env) | Secrets |
|--------|--------------------------|---------|
| Storage | Plaintext in SQLite | Encrypted with AES-256-GCM |
| Visibility | Visible in deployment inspect | Not shown in listings |
| Rotation | Requires new deployment | Can be updated independently |
| Best for | Non-sensitive settings | Passwords, tokens, keys |

Config vars and secrets are merged together during deployment. If a config var and secret have the same name, the config var takes precedence.

## Encryption details

- **Algorithm**: AES-256-GCM
- **Key size**: 256 bits (32 bytes)
- **Nonce size**: 12 bytes (random, generated per encryption)
- **Key derivation**: Random key generation (not derived from passphrase)
- **Key storage**: Hex-encoded in `~/.ops/secret.key`

## API Reference

| Method | Path | Description |
|--------|------|-------------|
| `POST` | `/api/v1/apps/{name}/secrets` | Create/update a secret |
| `GET` | `/api/v1/apps/{name}/secrets` | List secret names |
| `DELETE` | `/api/v1/apps/{name}/secrets/{key}` | Delete a secret |

### Create Secret Request

```json
{
  "name": "DB_PASSWORD",
  "value": "supersecret",
  "env": "production"
}
```

## Recovery

If the `secret.key` file is lost:
- Secrets cannot be decrypted
- You must delete and recreate all secrets
- Running containers will continue to work (they have the values in memory)
- New deployments will fail if they need the secrets

To back up your secrets, back up the entire `~/.ops/` directory.
