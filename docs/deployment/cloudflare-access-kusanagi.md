# KUSANAGI remote browser deployment

Latest verification: 2026-12-19. This document describes the deployed JobCard instance, not a generic production recipe. The 2026-12-19 current-process section below supersedes historical v44/v48 references; the dated 2026-12-18 recovery section remains the source for the Cloudflare routing repair.

## Current process and test-data profile (2026-12-19)

The current KUSANAGI process and Startup shortcut were checked directly on 2026-12-19:

- Active executable: %LOCALAPPDATA%\JobCard-Experiments\jobcard-v49.exe.
- Active process: PID 35116, interactive Windows Session 1.
- Listener: 127.0.0.1:8080; local /api/v1/capabilities returned HTTP 200.
- Startup shortcut: %APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\JobCard Server.lnk, targeting the same v49 executable and preserving the experimental Data, Clients and Templates directories.
- Effective arguments include --open=false --tray=false --trusted-hosts ideagazm.dpdns.org.
- Data profile: %LOCALAPPDATA%\JobCard-Experiments. This is a synthetic QA dataset containing disposable test records, not an empty profile and not production business data.
- Production profile remains separate at %APPDATA%\JobCard; production business folders under G:\My Drive\BUSINESS were not opened or modified during this work.
- Anonymous HTTPS to the public hostname returned the expected HTTP 302 Cloudflare Access login redirect.
- EGO Browser v49 acceptance on 2026-12-19 verified Client Directory create/edit/archive/restore, client and contract search/filter behavior, and the 390px New Client modal keyboard loop. This is focused browser acceptance, not full screen-reader or second-physical-client sign-off.
- v50, v51, v52 and v53 were temporary build/test candidates under C:\Temp; none replaced the running v49 executable or Startup shortcut.
- No Cloudflare Tunnel ingress, tunnel ID, DNS record, Access application or Access policy was changed during these tests.

The 2026-12-18 tunnel repair remains in force: Cloudflare Access authenticates the hostname, cloudflared forwards to loopback, and JobCard accepts only the exact trusted public hostname. Preserve this setup unless a separately evidenced routing defect requires a change.

## Public address and sign-in

- Application URL: https://ideagazm.dpdns.org/
- Expected first screen: Cloudflare Access, showing **Log in to JobCard**. The JobCard interface appears after Access authentication succeeds.
- Authentication: Cloudflare Access email one-time PIN.
- Allowed identity: `coff33ninja69@gmail.com`
- JobCard has no separate in-app username/password or browser session. Cloudflare Access is the external authentication boundary for this hostname.

## Cloudflare configuration

- Cloudflare account ID: `84797fb3e58067a6d497056415c2a49a`
- Access application: `JobCard` (`self_hosted`)
- Access application ID: `777891e3-0afc-49e8-b400-13571b2f3ebd`
- Protected hostname: `ideagazm.dpdns.org`
- Access policy: `Allow coff33ninja69@gmail.com`
- Policy ID: `e2413309-02b0-4f8c-a86b-eaa7e683d43c`
- Policy decision: `allow`, exact email include rule
- Identity provider: Cloudflare Access One-time PIN (`onetimepin`)
- Automatic redirect to identity provider: enabled
- Tunnel ID: `22b45725-35d2-4836-b38d-7b1b8d290779`
- Remote-managed tunnel ingress: `ideagazm.dpdns.org` -> `http://127.0.0.1:8080`; fallback -> `http_status:404`
- Tunnel configuration version after correction: 21
- Tunnel status at verification: healthy, four active connections

Cloudflare terminates public HTTPS and enforces the email allowlist at its edge. cloudflared maintains the outbound tunnel from KUSANAGI. No public inbound port-forward or origin TLS certificate is used. The tunnel targets IPv4 loopback explicitly because JobCard listens on `127.0.0.1`, while Windows resolves `localhost` to IPv6 `::1` first.

## KUSANAGI application process

- Device: KUSANAGI (Windows 11)
- Repository: `E:\SCRIPTS\Operations\JOBCARD\JOBCARD`
- Executable: `E:\SCRIPTS\Operations\JOBCARD\JOBCARD\backend\jobcard.exe`
- Listener: `127.0.0.1:8080` only
- Original 2026-12-17 startup arguments: `--addr 127.0.0.1:8080 --open=false --tray=false --trusted-hosts ideagazm.dpdns.org` (historical; see the 2026-12-18 process command below for the current experimental profile)
- Current data/config profile: `%LOCALAPPDATA%\JobCard-Experiments` (details and full arguments in the 2026-12-18 current deployment section below)
- Startup mechanism: `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\JobCard Server.lnk`
- Previous executable backup: `%LOCALAPPDATA%\JobCard\DeploymentBackups\jobcard-before-proxyfix-20261217.exe`

The Startup-folder shortcut launches JobCard when the interactive Windows user signs in. It is not a Windows service. JobCard is unavailable after that user logs out unless started another way.

## Reverse-proxy host protection and the incident fix

The first public deployment was blocked by JobCard's DNS-rebinding guard: with a loopback listener, it accepted only `localhost`, `127.0.0.1`, and `::1` as HTTP Host values. Cloudflare Access successfully presented the login page, but after authentication the tunnel forwarded the public Host header and JobCard returned `403 FORBIDDEN_HOST`. Browser writes would also have failed the same-origin Origin check.

The fix is an explicit exact-host allowlist, not a disabled guard and not trust in arbitrary forwarded headers:

- The Go backend supports `--trusted-hosts`, a comma-separated list of exact hostnames accepted on a loopback listener.
- KUSANAGI allows only `ideagazm.dpdns.org`.
- Requests for other Host values remain rejected.
- Browser Origin is accepted only when its hostname matches the allowed Host; unrelated cross-site Origins remain rejected.
- The option is refused for non-loopback listeners.
- The app remains bound to `127.0.0.1`; Cloudflare Access remains in front of the public hostname.

Do not use a wildcard here. Do not remove the allowlist or bind JobCard to a LAN/public interface to work around proxy routing.

## Security boundary and operational rules

1. Keep JobCard bound to loopback. Do not change it to `0.0.0.0`, a LAN address, or a public interface for this tunnel deployment.
2. Keep Cloudflare Access and its allow policy attached to the public hostname. Do not create an alternate unprotected hostname or route.
3. Do not treat the Access email allowlist as application-level authorization. The Go backend does not validate Access identity headers or create a JobCard user session; Access is the external gate in front of this tunnel hostname.
4. Do not expose port 8080 through the Windows firewall or router.
5. Protect the allowed mailbox because it receives the one-time PIN.
6. Cloudflare edge TLS is distinct from direct non-loopback Go API TLS mode in [HTTP API network access](../security/http-api-network-access.md).

## Verification evidence (2026-12-17)

| Check | Observed result |
|---|---|
| JobCard local UI | HTTP 200 |
| Local API settings endpoint | HTTP 200 |
| Local listener | `127.0.0.1:8080`, owned by JobCard |
| Public Host header on local origin, UI request | HTTP 200 after allowlist fix |
| Public Host + matching HTTPS Origin on local API | Passed host/origin guard; request reached handler validation (HTTP 400 for intentionally incomplete test payload) |
| Untrusted Host | HTTP 403 |
| Public HTTPS without Access session | HTTP 302 to Cloudflare Access |
| Access login page after redirect | HTTP 200, heading `Log in to JobCard` |
| Tunnel | healthy, four active connections |
| Tunnel ingress | IPv4 loopback `http://127.0.0.1:8080` |
| Startup shortcut | Updated with exact trusted-host flag |

At the time of this 2026-12-17 check, the authenticated dashboard had not yet been validated. This status was superseded by the authenticated public UI and dashboard API verification recorded in the 2026-12-18 recovery section below. The second-physical-client end-to-end business workflow remains a separate acceptance test and is not claimed complete.

## Backup before first live launch

Before the first launch against the configured business database, a backup was created and verified:

`%LOCALAPPDATA%\JobCard\DeploymentBackups\jobcard-pre-deploy-20261217-161243.zip`

The archive verification reported 12 entries and a valid SQLite database. The current proxy fix did not alter the live database. The previous executable was retained separately before replacement.

## Related security documentation

- [HTTP API network access](../security/http-api-network-access.md)
- [Remote API TLS acceptance](../security/remote-api-acceptance.md)
- [Backup and recovery](../backup-and-recovery.md)

## Public DNS and unauthenticated edge check (2026-12-18)

A read-only check from KUSANAGI resolved `ideagazm.dpdns.org` to Cloudflare anycast IPv4 addresses `104.21.84.240` and `172.67.198.229`, plus Cloudflare IPv6 addresses `2606:4700:3036::ac43:c6e5` and `2606:4700:3036::6815:54f0`. The parent `dpdns.org` delegation resolves to DigitalPlat nameservers (`ns1` through `ns4.digitalplat.org`). TCP/443 was reachable. An unauthenticated HTTPS HEAD request returned HTTP 302 with a Cloudflare Access challenge and redirected to the configured `dragohnlab.cloudflareaccess.com` login host. No authenticated session was attempted and no DNS, tunnel, Access policy or origin setting was changed.

This establishes current public DNS resolution, TLS reachability and anonymous Access enforcement from KUSANAGI. It does not establish a successful user sign-in, second-device browser workflow, mailbox delivery/recovery, or ownership/control of the DigitalPlat DNS zone. The second-device acceptance remains required.


---

# Current deployment state and recovery runbook (2026-12-18)

This section is the latest source of truth for the deployment. Earlier sections preserve the original 2026-12-17 setup and its initial verification. Where an earlier statement conflicts with this section, this 2026-12-18 state supersedes it.

## Current public status

<https://ideagazm.dpdns.org/> is serving the JobCard application after Cloudflare Access authentication. The authenticated browser verified the page, frontend JavaScript/CSS, dashboard API, and all three metadata endpoints. The public dashboard API request `GET /api/v1/dashboard?year=2026` returned HTTP 200 and empty experimental data. The unauthenticated public request is expected to redirect to Cloudflare Access; that redirect is not an application outage.

| Layer | Current verified state |
|---|---|
| Cloudflare Access | Enabled for the exact public hostname; email one-time PIN policy retained |
| DNS | Apex CNAME now targets the existing healthy `ideagazm` tunnel |
| Tunnel | Existing tunnel healthy; four active connections at repair verification |
| Tunnel ingress | Unchanged: `ideagazm.dpdns.org` → `http://127.0.0.1:8080`, then HTTP 404 fallback |
| JobCard listener | Loopback only, `127.0.0.1:8080` |
| JobCard trusted host | Exact `ideagazm.dpdns.org` allowlist |
| Worker | `security-txt`; metadata paths remain routed to it, broad homepage route removed |
| Public app | Authenticated UI and dashboard API returned HTTP 200 |
| Data profile | Empty experimental profile, not production data |

## Exact Cloudflare repair record

- Cloudflare account ID: `84797fb3e58067a6d497056415c2a49a`
- Zone ID: `af06a5ffeedb5a2548ccdef808229887`
- Worker: `security-txt`
- Access application: `JobCard`, ID `777891e3-0afc-49e8-b400-13571b2f3ebd`
- Access policy ID: `e2413309-02b0-4f8c-a86b-eaa7e683d43c`
- Tunnel ID: `22b45725-35d2-4836-b38d-7b1b8d290779`
- Apex CNAME record ID: `2525b7ffb42e31f0213833ff9dc0c340`
- Worker broad route removed: `ideagazm.dpdns.org/*`, route ID `cf8f942cddd14738927ada6416d6fa34`
- Correct CNAME target: `22b45725-35d2-4836-b38d-7b1b8d290779.cfargotunnel.com` (proxied, automatic TTL)
- Previous incorrect CNAME target: `5c39dc3a-0c97-4e81-9b9c-6ff271e53ded.cfargotunnel.com`; this UUID did not correspond to a tunnel in the account.
- Tunnel config version observed: 21. It was read and verified, not edited.

The broad Worker route intercepted the homepage before the request reached the tunnel. Removing only that broad route restored normal origin routing. The specific Worker routes for `/robots.txt`, `/llm.txt`, and `/.well-known/security.txt` were retained and returned HTTP 200 after the repair. The Worker source was not redeployed. Its unmatched-request fallback code is not a reason to attach it to the whole hostname; inspect the Worker source before any future code deployment.

## Current KUSANAGI process and data isolation

The JobCard process is started with the experimental profile. Since 2026-12-19 the Startup shortcut targets the rebuilt executable at %LOCALAPPDATA%\JobCard-Experiments\jobcard-v44.exe. The effective command-line shape is:

```powershell
& "$env:LOCALAPPDATA\JobCard-Experiments\jobcard-v44.exe" --addr 127.0.0.1:8080 `
  --data-dir "$env:LOCALAPPDATA\JobCard-Experiments\Data" `
  --clients-dir "$env:LOCALAPPDATA\JobCard-Experiments\Clients" `
  --templates-dir "$env:LOCALAPPDATA\JobCard-Experiments\Templates" `
  --open=false --tray=false --trusted-hosts ideagazm.dpdns.org
```

The Startup-folder shortcut is:

`%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\JobCard Server.lnk`

This starts the server in the interactive Windows user session. It is not a Windows service. If the user logs out or the process exits, the origin can become unavailable even while the Cloudflare Tunnel reports healthy. Confirm the shortcut target and arguments before changing it.

The repository-local backend\jobcard.exe remains in use by two already-running --mcp child processes and was intentionally not overwritten while those processes held it open. The Startup shortcut now points to jobcard-v44.exe in the experimental profile. Restart the MCP hosts before retiring or replacing the repository-local binary.

Experimental directories:

- `%LOCALAPPDATA%\JobCard-Experiments\Data`
- `%LOCALAPPDATA%\JobCard-Experiments\Clients`
- `%LOCALAPPDATA%\JobCard-Experiments\Templates`

Production remains separate:

- Database: `%APPDATA%\JobCard\jobcard.sqlite`
- Clients: `G:\My Drive\BUSINESS\Clients`
- Templates: `G:\My Drive\BUSINESS\Templates`
- Verified backup: `G:\My Drive\BUSINESS\Backups\JobCard-live-20261218.zip`
- Backup verification result: passed, 63 entries; archive database integrity verified.

Do not copy production data into the experimental profile or point the public process at production as a quick test. A future production cutover requires an explicit decision, a fresh verified backup, and a documented rollback plan.

## Troubleshooting sequence for a human or AI operator

Work from the origin outward. Do not make several Cloudflare changes at once. Record the response/status at each layer before changing anything.

### 1. Check the local JobCard origin first

Run on KUSANAGI:

```powershell
Get-CimInstance Win32_Process -Filter "name = 'jobcard.exe'" |
  Select-Object ProcessId, ExecutablePath, CommandLine
Get-NetTCPConnection -LocalPort 8080 -State Listen
Invoke-WebRequest -Uri 'http://127.0.0.1:8080/' -UseBasicParsing
```

Expected: the process command line uses the intended profile, listener is `127.0.0.1:8080`, and local UI responds HTTP 200. If this fails, repair the local process/startup/profile first. Do not start a second copy on the same port. Check the configured Startup shortcut and application log before changing anything.

### 2. Check the tunnel without editing it

Read the Cloudflare tunnel list/status and inspect the current tunnel configuration. Confirm tunnel ID `22b45725-35d2-4836-b38d-7b1b8d290779` is healthy and its ingress still maps the exact hostname to `http://127.0.0.1:8080`, with the HTTP 404 catch-all after it.

The 2026-12-18 repair did not require a tunnel edit. **Do not edit, recreate, rename, or rotate the tunnel as a first response to a public failure.** A healthy tunnel only proves the connector is connected; it does not prove the JobCard process is listening.

### 3. Check apex DNS against the real tunnel UUID

Read the current apex CNAME record. Its target must be the actual existing tunnel UUID followed by `.cfargotunnel.com`, currently:

`22b45725-35d2-4836-b38d-7b1b8d290779.cfargotunnel.com`

Do not copy a stale UUID from an old note, infer the tunnel UUID from the hostname, or assume a similarly named tunnel is the correct one. First list the account's tunnels and compare the record target to the tunnel that owns the `ideagazm.dpdns.org` ingress. Keep the record proxied.

### 4. Check Cloudflare Access

An unauthenticated public request should redirect to the Cloudflare Access login flow. After the authorized user completes the email PIN challenge, the browser should return to the JobCard hostname. If the user is denied or loops at login, inspect the existing Access application hostname, allow policy, identity provider and session. Do not remove Access, broaden the policy to everyone, or create an unprotected bypass hostname to make a test pass.

### 5. Check Worker route precedence

If the public homepage shows a Worker-generated response, fallback page, or content that is not JobCard, inspect Worker routes for the zone. There must not be a broad `ideagazm.dpdns.org/*` route intercepting the homepage. The broad route with ID `cf8f942cddd14738927ada6416d6fa34` was removed on 2026-12-18.

The intended Worker metadata endpoints are:

- `/robots.txt`
- `/llm.txt`
- `/.well-known/security.txt`

Keep their existing specific route assignments. Do not delete the Worker or its metadata routes to fix the homepage. The homepage should flow through Access and the tunnel to JobCard. The Worker source was not changed or redeployed during the repair.

### 6. Check JobCard Host and Origin validation

If the request reaches JobCard but returns `403 FORBIDDEN_HOST`, inspect the running process arguments. The loopback process must include the exact hostname:

`--trusted-hosts ideagazm.dpdns.org`

The allowlist is exact, not wildcard. Browser write requests must use the matching public Origin. Do not disable Host/Origin validation, accept arbitrary forwarded headers, use a wildcard host, or change the listener to `0.0.0.0` to bypass the error.

### 7. Verify from an authenticated browser

After sign-in, verify all of the following:

1. `https://ideagazm.dpdns.org/` displays the JobCard UI, not a Worker response.
2. Frontend JavaScript and CSS load without failed requests.
3. `GET https://ideagazm.dpdns.org/api/v1/dashboard?year=2026` returns HTTP 200 JSON.
4. `/robots.txt`, `/llm.txt`, and `/.well-known/security.txt` each return HTTP 200.
5. Dashboard content matches the intended database profile. On the current experimental profile, business counts and totals should be zero.

Do not treat an unauthenticated HTTP 302 to Cloudflare Access as an origin failure. Use an authenticated browser for UI and API acceptance.

## Symptom-to-layer guide

| Symptom | First place to investigate | Do not do this |
|---|---|---|
| Access login page / HTTP 302 | Expected unauthenticated Access gate; complete PIN sign-in | Do not disable Access |
| Access denial or login loop | Access app hostname, policy, IdP, session | Do not open the policy to everyone |
| `403 FORBIDDEN_HOST` after sign-in | JobCard `--trusted-hosts` exact hostname and Origin | Do not remove request guards |
| `502`, `503`, or `530` | Local process/listener, then tunnel health and ingress | Do not immediately recreate the tunnel |
| Worker fallback or wrong homepage | Broad Worker route precedence | Do not redeploy Worker source blindly |
| DNS/tunnel destination error | Apex CNAME versus actual tunnel UUID | Do not guess a tunnel UUID |
| UI loads but API fails | Browser network request, same-origin Host/Origin, backend logs | Do not add a frontend bearer token |
| UI/API shows unexpected business records | Process `--data-dir`, launcher arguments, DB path | Do not experiment against production data |

## Change-control rules

- Before a Cloudflare change, capture the current resource values and IDs.
- Change only the resource proven to be wrong. Prefer the smallest reversible change.
- Never edit Tunnel ingress as a shortcut for a DNS CNAME or Worker route problem.
- Never remove Cloudflare Access to diagnose origin reachability.
- Never expose port 8080 on the router/firewall or bind JobCard to a public/LAN interface for this deployment.
- After any edge change, repeat the full authenticated browser verification above and record the date and observed status codes.
- Update this runbook and ADR-0001 when topology, identity boundary, origin, or data profile changes.

## Verification evidence (2026-12-18)

| Check | Result |
|---|---|
| Authenticated public JobCard UI | Passed; page title `JobCard` |
| Frontend JavaScript and CSS | Loaded successfully |
| Dashboard API `GET /api/v1/dashboard?year=2026` | HTTP 200; empty experimental data |
| `/robots.txt` | HTTP 200 |
| `/llm.txt` | HTTP 200 |
| `/.well-known/security.txt` | HTTP 200 |
| Cloudflare Access | Still enabled; authenticated browser session required |
| Tunnel | Existing tunnel healthy; ingress unchanged |
| DNS | Apex CNAME corrected to existing tunnel UUID |
| Worker | Broad homepage route removed; metadata routes retained |
| Production backup | Verified separately; production DB not used by public test instance |

Related decision: [ADR-0001: Cloudflare Access and loopback hosting](../adr/0001-cloudflare-access-loopback-hosting.md).


## 2026-12-19 contract idempotency v40 deployment

- Experimental profile: %LOCALAPPDATA%\JobCard-Experiments\Data, with clients and templates in the adjacent Clients and Templates folders.
- Pre-migration backup: C:\Temp\jobcard-pre-contract-idempotency-20261219.zip; verification passed with 11 entries. SHA-256: 0553DBC3AB6096DAE6B75D7247D1919FAE56AB1EE5DAF2F122CCCB1E070FB5.
- Rebuilt executable: %LOCALAPPDATA%\JobCard-Experiments\jobcard-v40.exe, 27,598,336 bytes. SHA-256: 9B71B18722C884FCFDB9475AD03B31D36289053CE893FFFA9D064877D8B94CDE.
- The Startup shortcut target was updated to this executable; all original loopback listener, experimental data-folder and trusted-host arguments were preserved.
- The v40 database migration is recorded as contract_creation_idempotency; SQLite PRAGMA integrity_check returned ok. The application --check-integrity scan reported 0 findings, and PRAGMA foreign_key_check returned no rows.
- Local UI and API checks returned HTTP 200. The existing EGO Browser TaskSpace verified the Contracts screen locally and through the authenticated public hostname.
- UI retry acceptance deliberately dropped the first browser response after the server committed the create. The second click reused the same key (d4213fa1-b784-4796-a711-0f0178741915). Database verification found exactly one contract (contract-844449258861), one contract_created audit event and one retry-ledger row for that key.
- Authenticated POST through https://ideagazm.dpdns.org/api/v1/contracts returned 201 for the first request, 201 with the same contract ID for the identical retry, and 409 IDEMPOTENCY_KEY_REUSED when the amount changed.
- The Cloudflare POST test used key cloudflare-contract-retry-20261219-01 and produced exactly one contract (contract-80abe56f0870), one contract_created audit event and one retry-ledger row. Both E2E test contracts were confirmed to have one row in each of those three records; foreign_key_check returned no violations.
- The existing Cloudflare Tunnel and ingress were not edited. The tunnel continued forwarding ideagazm.dpdns.org to http://127.0.0.1:8080.
- The separate production profile %APPDATA%\JobCard and its G:\My Drive\BUSINESS folders were not opened or modified.


## 2026-12-19 append-operation idempotency v41 deployment

- The experimental profile was backed up through the application's backup manager before v41 was launched. Archive: C:\Users\coff3\AppData\Roaming\JobCardLauncher\Backups\jobcard-20261219-103535.593341500.zip. It contains 12 entries; ZIP CRC verification returned ok. Size: 1,391,621 bytes. SHA-256: eaf1bc8dba616ceafd54ec57e046f9ce0fc72bad906d1df04d47dca008ab4002.
- Rebuilt executable: %LOCALAPPDATA%\JobCard-Experiments\jobcard-v41-final.exe, 27,623,936 bytes. SHA-256: 246766B16C2E003748B18101CD712A37368A48CEEEEEA9AD3E50C3114D1BFB09.
- The Startup shortcut targets jobcard-v41-final.exe. Its existing arguments and working directory were preserved. The interactive origin on 127.0.0.1:8080 is running the v41 executable; the existing Cloudflare Tunnel/ingress was not edited.
- Migration 41, append_operation_idempotency, is applied to the experimental database. SQLite integrity_check returned ok and foreign_key_check returned no violations.
- Local EGO Browser purchase-line retry acceptance: purchase purchase-9c8ad6103644. The first POST committed, then the browser response was deliberately dropped. The next Save reused the exact same key. Database evidence: one Retry-safe USB-C adapter line, one append ledger record and one purchase_line_added audit event.
- Authenticated Cloudflare purchase-line acceptance: first POST 201, identical retry 201 with the same line ID purchase-line-b80423f203c8, changed quantity with the same key 409 IDEMPOTENCY_KEY_REUSED.
- Local EGO Browser service-picker acceptance: document doc-9fb3ca3be9e7. The first service-add response was deliberately dropped after commit. The second Add reused key document-services-9d1aa235-17ff-4bb2-aacd-3ed1436affb5. Database evidence: one service line, one work item, one service_usage_event and one append ledger row for the UI operation.
- Authenticated Cloudflare service-picker acceptance: first POST 200, identical retry 200 with unchanged line count, changed quantity with the same key 409 IDEMPOTENCY_KEY_REUSED.
- Combined database checks after both local and Cloudflare acceptance: the test purchase has one line for each test request, two retry records and two purchase_line_added audit events; the test quotation has two service lines, two work items, two usage events and two retry records. SQLite integrity_check returned ok.
- Contract document uploads were also changed to return the existing verified document for identical contract/kind/content retries. The existing private-path, byte-integrity and range-download protections remain in place. Authenticated Cloudflare acceptance returned 201 for the first upload and 200 with the same document ID doc-c59ac80f7ae8486f0b4072b2 for the identical retry; SQLite contains exactly one matching contract/kind/content record.
- Final validation after the contract-document deduplication and v41 append-ledger changes passed: go test -count=1 ./..., go vet ./..., bun run typecheck, bun test (104 passed, 0 failed), docs/api/docs.test.ts and git diff --check. The current rebuilt v41-final executable was built after this validation. The v41-final executable's --check-integrity scan reported zero findings; SQLite integrity_check returned ok and foreign_key_check returned no violations. The executable was rebuilt and restarted again after lifecycle retry fixes; the live listener is PID 16632 and the final binary hash above matches the running path.

- The complete write-route classification and replay contract are documented in docs/security/api-write-idempotency-audit.md. All 83 POST/PUT/DELETE routes in server.go reconcile with zero missing or extra entries. HTTP tests cover high-risk create/append/upload/state/lifecycle operations, including client/supplier/courier/catalogue archive/restore, contract/document/purchase/shipment/parcel/reservation/return/dispatch status, supplier invoice void/reconciliation, issue/quotation conversion/replacement, approval guards and credit-note linking. Identical audited PUT updates short-circuit before duplicate audit/history rows; repeated archive/restore preserves timestamps; repeated DELETE returns not-found without a second mutation. No known duplicate-resource, duplicate-audit or duplicate-side-effect gaps remain in the current route inventory.


## 2026-12-19 v42 replacement-update retry deployment

- Rebuilt executable: %LOCALAPPDATA%\JobCard-Experiments\jobcard-v42.exe, 27,634,688 bytes.
- SHA-256: AB980E2D76B5B9BEF3FC0069C56AC4D4BA00A53851AFDEC4869D9ECFFBBC9356.
- The Startup shortcut now targets v42; its existing arguments, working directory, experimental data/clients/templates paths, trusted host and loopback listener were preserved.
- The v42 process is running as PID 14252 on 127.0.0.1:8080; local health returned HTTP 200.
- The application integrity scan reported zero findings; SQLite integrity_check returned ok, and foreign_key_check returned no rows.
- Full go test -count=1 ./..., go vet ./..., bun run typecheck, all 104 frontend tests, API documentation tests and git diff --check passed after the replacement-update changes.
- Identical normalized PUT payloads now short-circuit for contracts, suppliers, couriers, courier services, purchases, purchase lines, catalogue services and catalogue categories. Same-state supplier/courier/courier-service archive and restore operations preserve their original timestamps.
- Authenticated Cloudflare EGO Browser acceptance fetched contract-844449258861, changed its notes once, then repeated the exact same PUT. Both requests returned HTTP 200 and the same updatedAt (2026-12-19T11:26:14Z). Database verification found exactly one contract_updated audit row for that contract, proving the retry did not append a duplicate event.
- Cloudflare Tunnel and ingress configuration were not changed. The separate production profile was not opened or modified.


## 2026-12-19 procurement responsive/accessibility acceptance and current v44 process

- The v43 intermediate build created during this pass was 27,634,688 bytes, SHA-256 5E5C6882B4F22A79FF369C241C8790FA30F1BB2BDE852C2ECA593674C8CCD351; it was preserved before v44 replaced the Startup target.
- The v43 intermediate was preserved at C:\Temp\jobcard-v43-pre-v44.exe. A subsequent rebuild produced jobcard-v44.exe (19,672,064 bytes, SHA-256 FB464B5FBAE97E35D935D7C345946610E3207C73B19B72D951136E2E204F2C70). Go build metadata reports the same VCS revision 072a044378982b0fc43071debc17ffd956ce56bd as v43. The Startup shortcut and active port-8080 process point to v44 (PID 16928).
- v44 application integrity scan: 0 findings. Local HTTP health: 200. The production profile was not opened or modified.
- EGO Browser inspected the authenticated Cloudflare Purchases screen at desktop viewport 1309x818: document/body width 1295, no horizontal overflow containers.
- At 390x844, document/body width remained exactly 390. The purchase-line table uses an internal overflow-x-auto container (292px client width, 560px scroll width), avoiding page-level horizontal overflow.
- A 28-step keyboard Tab traversal reached purchase actions, supplier reference, expected date, notes, Save details, line edit/remove controls, add-line controls and navigation. No focus trap was observed.
- DOM accessibility audit found no unnamed controls on the Purchases screen. The search field now has aria-label Search purchase orders by PO, supplier or invoice; the two selects now have aria-labels Filter purchase status and Filter purchase supplier. Supplier management passed a separate 32-control accessible-name audit.
- The frontend change was typechecked, all 104 frontend tests passed, the desktop Vite build succeeded, and v44 served the labelled controls through the authenticated Cloudflare page. The full screen-reader/assistive-technology review remains open.
- Existing Cloudflare Tunnel/ingress settings were not changed. The existing EGO TaskSpace and pages were retained; the separate p2 page's local recovery prompt was left untouched.


## 2026-12-19 v44 installed-executable backup and restore acceptance

The installed experimental executable was used for the complete backup/verify/restore sequence. The configured production profile and Cloudflare Tunnel configuration were not touched.

- Backup command: jobcard-v44.exe --backup against the experimental Data, Clients and Templates directories.
- Archive: C:\Temp\jobcard-v44-restore-acceptance-20261219.zip (1,395,384 bytes).
- SHA-256: 1EBD019498F6A934B67D7262C3C6005BF13199C8E81D778812584504DF80FAFE.
- The executable independently verified all 12 archive entries before restore.
- Restore command: jobcard-v44.exe --restore with a new, unused destination at C:\Temp\jobcard-v44-restore-acceptance-20261219. Restore verified the extracted manifest and published separate data, clients and templates directories.
- The restored database's application integrity scan returned zero findings. SQLite integrity_check returned ok and foreign_key_check returned zero violations.
- A read-only comparison found identical row counts in every table, including 41 migration-ledger entries, 159 audit rows, 1 client, 6 documents, 3 contracts, 2 purchases, 1 supplier, 1 courier and 2 stock items.
- All 5 non-database DataDir attachment files, both client files and all 4 template files matched their source SHA-256 hashes. No missing or extra files were found.

The backup archive is retained at the path above as test evidence. The temporary restored copy was used only for comparison and integrity checks; it is not an active application profile.


## 2026-12-19 Settings UI backup action acceptance

The public Settings screen was exercised through the existing EGO Browser session against the v44 experimental profile.

- The test profile's backup destination was set to C:\Temp\JobCard-UI-Backup-Acceptance-20261219, outside Data, Clients and Templates. Automatic scheduling remained disabled.
- The Settings form's native required-field validation correctly prevented saving while the synthetic profile's required business/banking fields were blank. With clearly synthetic QA values entered, Save Settings returned the success status and GET /api/v1/settings returned the saved values. The original blank business/banking values were then restored through the same Settings API; the isolated backup destination was retained.
- Create backup now completed through the Settings UI and announced "Backup created and verified successfully." GET /api/v1/backup/status returned HTTP 200, a new lastSuccessAt, retainedCount 1 and the generated archive name.
- Archive: C:\Temp\JobCard-UI-Backup-Acceptance-20261219\jobcard-20261219-115544.270827900.zip (1,395,409 bytes).
- SHA-256: 4203866D0C0741ADE1C36C8FBAF4A40507D4744A99D3CFC933ECCBB9549A63B2.
- The installed v44 executable independently verified all 12 entries in this UI-generated archive. The archive remains in the separate test backup folder.

This supplements the full CLI restore acceptance above. No production profile, production backup folder or Cloudflare Tunnel configuration was changed.


## 2026-12-19 v47 experimental runtime

- Executable: `%LOCALAPPDATA%\JobCard-Experiments\jobcard-v47.exe`
- Size: 19,673,088 bytes
- SHA-256: `21E7AC592A367AB2F5C3F15E8D953EAC04DC8DC54AF1C541BCCA677BEECBA1F4`
- Active process: PID 37740, Session 1, owner `KUSANAGI\coff3`, listener `127.0.0.1:8080`.
- Startup shortcut targets v47 and preserves the existing experimental profile arguments.
- The existing Cloudflare Tunnel/ingress configuration was not changed. `ideagazm.dpdns.org` continues to reach the loopback listener. The production profile was not opened or modified.
- The v46 rollback copy is `C:\Temp\jobcard-v46-pre-v47.exe` (SHA-256 `8A64998C7847D9303678E3320BFB47108706F4F3D9EFBCBB6071A1134FB0F5CC`).
- The pre-v45 template backup is `C:\Temp\jobcard-pre-v45-templates-20261219.zip` (SHA-256 `E220E56943AA4422CA0E426B22A87BADFC8EEE26EF993699F943F9134DA88EF3`).
- Word COM PDF generation was verified with the app running in the interactive user session. Keep the export-capable application in Session 1; a non-interactive Session 0 launch does not provide the required interactive Word automation context.
- The v47 integrity scan reported zero findings; SQLite integrity_check returned `ok` and foreign_key_check returned no rows.
- The experimental profile currently has synthetic QA business and bank settings for export testing. Manual backup destination is `C:\Temp\JobCard-UI-Backup-Acceptance-20261219`; automatic backup scheduling remains disabled.
