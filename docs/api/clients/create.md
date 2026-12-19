# POST /clients

Create a new client profile. A required idempotency key makes uncertain network retries safe.

## ApiClient method
`createClient`

## MCP tool
`create_client`

## Request
Required header:
- `Idempotency-Key` (string, required): 8-128 ASCII letters, digits, or `._:-` characters. Reuse this key only for an identical client-creation request.

Body:
- `name` (string, required, 1-120 chars)
- `contact` (string, optional)
- `phone` (string, optional)
- `email` (string, optional)
- `address` (string, optional)
- `notes` (string, optional)

## Response
- Status: `201 Created`
- Type: `Client`
- Returns the client record with assigned `id`. Replaying the same request and key returns the original client with the same `201 Created` status.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `IDEMPOTENCY_KEY_REQUIRED` | Idempotency-Key header is missing |
| 400 | `VALIDATION_FAILED` | Missing name, invalid data format, or invalid idempotency key |
| 409 | `IDEMPOTENCY_KEY_REUSED` | The key was already used with a different client payload |
| 409 | `IDEMPOTENCY_TARGET_DELETED` | The original client no longer exists; use a new key for a new client |

## Rules and side effects
Generates a unique client ID. Creates client folder in storage when supported. The required key and normalized request fingerprint are stored atomically with the client. A matching retry returns the original client; a changed payload is rejected. The idempotency tombstone is independent of the client row so a delayed retry cannot silently recreate a deleted client.
Before saving a new client, the UI and MCP workflow check for possible matches using [POST /clients/check-duplicates](check-duplicates.md). This is warning-only: a user may continue when the record is intentionally separate.

## Example
Request: `POST /api/v1/clients`
Header: `Idempotency-Key: client-create-001`
```json
{
  "name": "Beacon Media",
  "contact": "Sarah Connor",
  "phone": "0835551234",
  "email": "accounts@beacon.co.za",
  "address": "44 Long St, Cape Town",
  "notes": "Net 30 days"
}
```

Response:
```json
{
  "id": "cli-2",
  "name": "Beacon Media",
  "contact": "Sarah Connor",
  "phone": "0835551234",
  "email": "accounts@beacon.co.za",
  "address": "44 Long St, Cape Town",
  "notes": "Net 30 days"
}
```

## Used by
Clients screen modal, Document editor inline new client modal.
