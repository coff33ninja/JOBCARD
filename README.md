# JobCard

JobCard is a single-user operations app for a South African sole-proprietor IT repair business. It manages clients, job cards, quotations, invoices and payments, stock, suppliers, couriers, purchasing, contracts, exports, and backups. It is designed to run locally on one machine and can use either:

- an in-memory mock API for UI development and demos, or
- a native Go backend with SQLite persistence for real use. The Windows desktop EXE embeds the frontend and connects it to this backend.

The app uses ZAR, keeps money in integer cents, and keeps business logic isolated in tested pure domain functions so formatting and totals remain consistent.

Frontend tooling requires Bun 1.5.0 or newer. The committed bun.lock is authoritative: use bun install --frozen-lockfile, bun audit, and bun run for package scripts.

---

## Quick start

### Option 1: run the UI with the built-in mock API

```bash
bun install --frozen-lockfile
bun run dev
```

This starts Vite on port 3000 and uses `MockApi`, which loads `seed/seed.json` into memory. The mock resets on page reload and is intended for local development.

### Option 2: run the real backend

1. Build the embedded desktop frontend and Go backend:

   ```powershell
   .\scripts\build.ps1 -OutputPath .\backend\jobcard.exe
   ```

   This uses the frozen Bun lockfile, builds the desktop Vite bundle, and embeds it in the Windows executable.

2. Start the API with seeded sample data for development:

   ```bash
   .\jobcard.exe --seed ..\seed\seed.json
   ```

3. In another terminal, run the frontend against the backend:

   ```bash
   cd ..
   set VITE_API=http
   set VITE_API_URL=http://127.0.0.1:8080
   bun run dev
   ```

   On Linux/macOS use `export` instead of `set`.

4. Remote API access is an advanced, API-only mode. It requires a bearer token and TLS certificate/key; the browser UI is deliberately disabled because build-time frontend tokens are visible to browser users:

       set JOBCARD_TOKEN=YOUR-STRONG-TOKEN
       JobCard.exe --addr 192.168.1.20:8443 --api-only --tls-cert "C:\certs\jobcard.pem" --tls-key "C:\certs\jobcard-key.pem"

   Do not set VITE_API_TOKEN for remote access. Build-time frontend variables are public to anyone who can load the UI.

---

## Architecture and design rules

- Server-authoritative business records: normal client, document, inventory, procurement and contract records flow through the `ApiClient` interface in [`src/api/client.ts`](src/api/client.ts). The editor keeps a local recovery snapshot for unsaved drafts; the user can restore or discard it, and it is cleared after a successful save, revision or issue.
- Strict integer-cent money model: values are stored and calculated as cents to avoid floating-point rounding errors.
- Server-authoritative numbering: document numbers such as `INV-YYYY-NNN`, `QUO-YYYY-NNN`, and `JC-YYYY-NNN` are assigned by the backend when a document is issued and never changed after that.
- Pure domain logic: totals, tax, status derivation, overdue calculations, stamps, and export capability decisions live under [`src/domain/`](src/domain/).
- Externalized seed data: only [`seed/seed.json`](seed/seed.json) contains demo business data.

---

## Available scripts

```bash
bun run dev        # Vite dev server on port 3000
bun run build      # production bundle to dist/
bun run build:desktop # frontend bundle embedded by the Go desktop EXE
bun test          # unit + contract + API docs tests
bun run test:ci    # same as bun test but exits non-zero on failure
bun run typecheck # TypeScript compiler check
bun run lint      # TypeScript validation
```

---

## Local development workflow

### Mock mode

By default JobCard uses `MockApi` and reads from `seed/seed.json` in memory. This is the fastest way to work on the UI without needing the Go service.

### Backend mode

When `VITE_API=http`, the frontend routes requests through `HttpApi`, which validates responses with `zod` and throws structured API errors when something is wrong. The contract suite in [`src/api/apiContract.test.ts`](src/api/apiContract.test.ts) is designed to work against both the mock and the real backend.

The Windows desktop build uses Vite only at build time. `bun run build:desktop` loads `.env.desktop` to select `HttpApi`, writes the static bundle to `backend/cmd/jobcard/dist`, and the Go build embeds that bundle in `backend/jobcard.exe`. At runtime, the EXE serves both the UI and `/api/v1` on the same origin; no Vite process or separate frontend port is used.

To verify the live API contract:

```bash
set VITE_API_URL=http://127.0.0.1:8080
bun test
```

---

## API documentation

The API contract and endpoint docs live under [`docs/api/`](docs/api/):

- Index and glossary: [`docs/api/README.md`](docs/api/README.md)
- Machine-readable endpoint list: [`src/api/endpoints.ts`](src/api/endpoints.ts)
- Sync test: [`docs/api/docs.test.ts`](docs/api/docs.test.ts)

These files are intended to stay aligned with the backend contract.

---

## Go backend (`backend/`)

The Go project is a single binary that exposes the JobCard HTTP API under `/api/v1` and stores data in SQLite. The module pins Go toolchain `go1.27.5` in backend/go.mod; use that patched toolchain for builds and security scans. On Windows, build the tray version from the repository root with either script:

```powershell
.\scripts\build.ps1
# Build a candidate without overwriting backend\jobcard.exe:
.\scripts\build.ps1 -OutputPath C:\Temp\JobCard.exe
# Or from Command Prompt:
scripts\build.bat
scripts\build.bat C:\Temp\JobCard.exe
```

### Common startup examples

```bash
# development: seed sample data into an empty database
.\backend\jobcard.exe --seed .\seed\seed.json

# double-click this single-exe tray app to launch JobCard
.\scripts\build.ps1
.\backend\jobcard.exe
```

For real use, select **Move data to folder...** from the tray and choose an empty folder such as `G:\My Drive\BUSINESS\JobCard`. Use **Choose client files folder...** if client exports should live elsewhere.

The Windows build script embeds the frontend and marks the EXE as a GUI application, so it starts in the system tray without opening a terminal. The tray menu can open the web UI, open or change the data/client/templates folders, or exit JobCard. Changing the data folder moves the current data only when the destination is empty; it never merges or overwrites, and the app restarts to use the new location. Selecting a different client-files or templates folder switches to that folder without moving the old contents. The selected folders are saved in `%APPDATA%\JobCardLauncher\config.json`, and logs are written to `%APPDATA%\JobCardLauncher\jobcard.log`.

### Backend flags

| Flag | Default | Purpose |
|---|---|---|
| --addr | 127.0.0.1:8080 | Non-loopback listeners require API-only mode, a bearer token, and TLS. |
| `--data-dir` | Remembered folder; initially `%APPDATA%\JobCard` | Advanced override. In desktop use, choose/move the data folder from the tray. |
| `--clients-dir` | Remembered folder; initially `<data-dir>\Clients` | Advanced override. In desktop use, choose the client files folder from the tray. |
| `--templates-dir` | Remembered folder; initially `<data-dir>\Templates` | Advanced override. In desktop use, choose the editable templates folder from the tray. |
| `--seed` | none | Loads `seed/seed.json` into an empty database. Development only. |
| `--today` | system date | Fixed date for deterministic testing. |
| `--static` | embedded UI | Development override for serving a UI directory from disk. |
| --token | none | Requires a valid bearer token on every API request when set; mandatory for non-loopback access. |
| --tls-cert / --tls-key | none | TLS certificate and private key PEM files. Both are required for non-loopback access. |
| --api-only | off | Disables browser UI, browser launch and tray. Required for non-loopback API access until browser login/session support exists. |
| --trusted-hosts | none | Exact comma-separated hostnames accepted on a loopback listener behind a trusted reverse proxy. Use only when the proxy is independently authenticated; other hosts and origins remain blocked. |
| `--mcp` | off | Runs the MCP server over stdio instead of the HTTP API; uses the remembered folders unless overridden. |
| `--tray` | on for Windows builds | Advanced override for tray mode. |
| `--open` | on | Opens the web UI at startup; the tray menu can open it again later. |

The tray replaces everyday folder switches with remembered settings. Security-sensitive network flags include addr, token, tls-cert, tls-key, and api-only. Seed, today, and mcp remain command-line-only development/integration modes.

### Running the app against the backend

```bash
VITE_API=http VITE_API_URL=http://127.0.0.1:8080 bun run dev
```

### Verification

```bash
# seed the database and test live API behavior
cd backend
.\jobcard.exe --seed ..\seed\seed.json

# in another terminal
cd ..
VITE_API_URL=http://127.0.0.1:8080 bun run test:ci

# Go unit tests
cd backend
go test ./...
```

### Export behavior

DOCX files are generated in Go. PDF output is produced by converting the DOCX with headless Microsoft Word, so `capabilities.pdf` is only true where Word is installed. Each export also saves a copy inside the client folder.

---

## Templates, MCP, and security

### Templates

Exports are filled from editable Word templates named `invoice.docx`, `quotation.docx`, and `jobcard.docx` in the configured templates directory. Missing templates are created automatically, existing files are never overwritten, and a `README.txt` next to them lists all supported placeholders such as `{{placeholder}}`.

Open a template in Word, update the layout, fonts, colours, logo, wording, and keep the placeholders in place. A table row containing `{{line.*}}` repeats for each line item; a paragraph with `{{item.text}}` repeats for each work item; and paragraphs containing `{{intake_item.*}}` or `{{diagnostic_section.text}}` repeat for intake and diagnostic details. Line items also support an optional `{{line.detail}}` description, and sign-off fields use `{{authorization.*}}`. The built-in invoice template and browser print output start the financial breakdown on page 2, after the job intake and completed-work summary. Existing templates are never overwritten; add the new placeholders to an existing custom template yourself, or delete `invoice.docx` from the configured templates folder to let the app recreate the built-in version.

### Document branding and technician sign-off

Upload a company logo and technician-signature image in **Application Settings → Client Document Branding**. PNG and JPEG files up to 256 KiB each are supported, with dimensions up to 4096 × 4096 pixels and 16 megapixels. The images are saved with local settings and included in job cards, quotations, invoices, previews, and DOCX exports. Remove an image in Settings and save to clear it. For custom Word templates, add `{{business.logo}}` and `{{authorization.technician_signature_image}}` where the images should appear.

When a document is issued, an empty technician name is filled from the Settings person field and an empty technician date is filled from the issue date. Existing technician sign-off text and date are preserved.

### MCP

`jobcard.exe --mcp` runs the MCP server for Claude Desktop. See [`docs/mcp.md`](docs/mcp.md) for the config snippet, tool list, and safety rules. Drafts are created before permanent actions, `confirm=true` is required for irreversible operations, settings are not exposed through MCP, and an audit trail is kept.

### Security

The API is intentionally local-first and secure by default:

- it only accepts localhost/127.0.0.1/::1 hosts by default when bound to loopback addresses; an explicit `--trusted-hosts` exact-host allowlist is available for authenticated reverse proxies,
- it rejects cross-site browser requests that do not originate from a trusted local origin,
- it requires JSON request bodies for write operations,
- and, when the server is exposed beyond localhost, it requires API-only mode, a bearer token, and TLS.

To listen beyond localhost, use API-only mode with a bearer token and TLS certificate/key. Every API request must include the bearer token. Do not embed a remote API token using VITE_API_TOKEN: frontend build variables are public to anyone who can load the UI. The Go application itself has no login/session flow. Remote browser access is only acceptable when an independently authenticated gateway protects the hostname while JobCard remains bound to loopback; the current KUSANAGI Cloudflare Access deployment is documented in docs/deployment/cloudflare-access-kusanagi.md. Without such a gateway, remote browser access remains disabled.

---

## Support, backup and data export

For safe diagnostics, complete backup/verification/restore instructions, and guidance on sharing exported customer documents, see [docs/support-and-data-export.md](docs/support-and-data-export.md). Treat backup archives, the SQLite database, client files, payment proofs and register spreadsheets as confidential business data.

## Assumptions and business rules encoded in the app

1. South African VAT status: the default `taxRate` is `0`, which represents a non-VAT vendor. The preview renders `VAT (Non-VAT Vendor): R0.00` in that case.
2. Relative seed dates: `seed/seed.json` uses values such as `today-X` and `today+X`, and the loader converts them to the current UTC date so overdue buckets remain accurate when the app loads.
3. Sequential numbering resets each year based on the issue date year.
4. Export fallback: when PDF export is unavailable, the app falls back to print mode and tells the user to select "Save as PDF".
5. Spreadsheet register export: `GET /register/export.xlsx` downloads the full document register as an Excel-compatible file.

---

## Project layout

- [`src/`](src/) — React + TypeScript frontend and business logic
- [`seed/`](seed/) — seed data for mock/development runs
- [`docs/`](docs/) — documentation and API reference files
- [`backend/`](backend/) — Go backend and SQLite persistence layer
- [`public/`](public/) — public assets and onboarding briefs

---

## Summary

If you want the fastest path:

```bash
bun install --frozen-lockfile
bun run dev
```

If you want the full local business workflow with real persistence:

```bash
cd backend
go build -o jobcard.exe ./cmd/jobcard
.\jobcard.exe --seed ..\seed\seed.json
cd ..
set VITE_API=http
set VITE_API_URL=http://127.0.0.1:8080
bun run dev
```

This gives you the UI, the real backend, SQLite storage, export templates, and the same API contract the frontend is built against.

## Current remote browser deployment (KUSANAGI, verified 2026-12-19)

**The JobCard browser UI is reachable through Cloudflare Access at [https://ideagazm.dpdns.org/](https://ideagazm.dpdns.org/).** The public UI, frontend assets and dashboard API were verified on 2026-12-18. On 2026-12-19, EGO Browser also verified the deployed v49 Client Directory create/edit/archive/restore flow, client and contract filters, and a 390px client-modal keyboard walkthrough.

The request path is: browser → Cloudflare Access (email one-time PIN) → Cloudflare Tunnel → `http://127.0.0.1:8080` on KUSANAGI → JobCard. JobCard remains bound to loopback and accepts the exact public hostname using `--trusted-hosts ideagazm.dpdns.org`. The Tunnel ingress was not changed during the 2026-12-18 repair.

The public instance uses the **synthetic JobCard-Experiments profile**, not production business records. It contains disposable QA clients, contracts and invoices created for acceptance tests; it is not an empty database. The active listener and Startup shortcut currently target `%LOCALAPPDATA%\JobCard-Experiments\jobcard-v49.exe` on `127.0.0.1:8080`. Later v50-v53 builds were temporary candidates and were not promoted. The production database remains under `%APPDATA%\JobCard`; its verified backup is `G:\My Drive\BUSINESS\Backups\JobCard-live-20261218.zip`. Do not switch the public instance to production data without a separately planned and backed-up cutover.

- Deployment and troubleshooting runbook: [docs/deployment/cloudflare-access-kusanagi.md](docs/deployment/cloudflare-access-kusanagi.md)
- Architecture decision: [ADR-0001: Cloudflare Access and loopback hosting](docs/adr/0001-cloudflare-access-loopback-hosting.md)

If the public site fails, diagnose each layer independently: local JobCard process and `127.0.0.1:8080`, tunnel health and existing ingress, apex DNS CNAME target, Cloudflare Access policy/session, and Worker route specificity. A broad `ideagazm.dpdns.org/*` Worker route previously intercepted the homepage; the broad route was removed while the specific `/robots.txt`, `/llm.txt`, and `/.well-known/security.txt` routes were retained. Do not disable Access, expose port 8080, bind JobCard to `0.0.0.0`, or edit Tunnel ingress as a shortcut. Follow the runbook before changing Cloudflare resources.


### Remote access security boundary

The current KUSANAGI deployment state, public verification, Cloudflare resource identifiers, security boundaries, recovery steps, and troubleshooting decision tree are maintained in [docs/deployment/cloudflare-access-kusanagi.md](docs/deployment/cloudflare-access-kusanagi.md). The architecture decision is recorded in [ADR-0001](docs/adr/0001-cloudflare-access-loopback-hosting.md). Direct non-loopback Go API listeners still require API-only mode, a bearer token, and TLS. Do not expose the loopback JobCard port or create an unprotected alternate hostname.
