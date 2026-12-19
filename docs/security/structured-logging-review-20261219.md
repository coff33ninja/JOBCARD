# Structured logging and diagnostics review (2026-12-19)

## Changes

- Standardized application, API, core, export, backup and MCP log messages on key/value event records with a stable event name.
- Replaced raw OS/SQLite/renderer/MCP error strings in startup, maintenance, server and tray logs with the error type only. User-facing tray/startup messages now give a safe next step and point to jobcard.log without echoing paths or low-level error text.
- Removed data/client/template directory paths and arbitrary import/seed file paths from routine startup logs. Server startup records only listener address, TLS/loopback state and frontend URL.
- Export-template warnings now record document type and placeholder count, not arbitrary placeholder text or template path.
- Enforced restrictive 0600 permissions on the application log file after opening it, including when an existing log file is reused.
- Added TestLogFailureDoesNotWriteErrorDetails with a synthetic email, bank reference and private path to verify that error details do not enter logs.
- The API boundary remains covered by TestWriteErrDoesNotLogOrReturnInternalErrorDetails. Backup status persists only fixed, operator-safe messages.

## Validation

- Focused Go tests for command, core and API packages passed.
- Full go test ./..., go vet ./... and govulncheck ./... passed with Go 1.27.5; vulnerability scan reported no findings.
- Static scan of non-test backend log calls found only event/key-value records. No raw error string logging remains in the reviewed backend log call sites.
- git diff --check passed.

## Limits

This is a local application log privacy and event-format review, not a centralized telemetry/observability implementation. Logs remain local to the user's application profile. No log upload, remote telemetry, customer data export or Cloudflare configuration was introduced.

## Patched executable smoke test

The patched Go 1.27.5 desktop build was compiled to a temporary candidate, not deployed over the running v49 server:

- Candidate: C:\Temp\jobcard-v51.exe
- Size: 27,667,456 bytes.
- SHA-256: 062147548861B909C24E0ADE47E1802A0C1AA3D6F854399F020C2F0FE1DD4F35.
- Started an isolated server on 127.0.0.1:18151 with temporary Data/Clients/Templates directories.
- GET /api/v1/capabilities returned HTTP 200; PDF capability was true.
- GET /api/v1/clients returned HTTP 200 with an empty list.
- The candidate integrity scan returned zero findings.
- The isolated server was stopped after the smoke test. The configured v49 listener and Cloudflare Tunnel were not changed.

## Final candidate after CLI compatibility review

- Candidate: C:\Temp\jobcard-v52.exe (27,667,456 bytes).
- SHA-256: 61C6EB281366D9A2543199566463C6C7C9D800ED359D9CD645D4FA593CEA3531.
- The candidate was started with isolated APPDATA, LOCALAPPDATA, Data, Clients and Templates folders on 127.0.0.1:18152.
- Capabilities and client-list endpoints both returned HTTP 200; the empty client list was `[]`.
- The database integrity scan returned zero findings.
- The isolated application log contained only the expected event/key-value records for default template creation, embedded frontend extraction, server startup and frontend serving. No data/client/template paths or customer content appeared.
- The isolated server was stopped. The running v49 experimental profile and Cloudflare Tunnel remain unchanged.
