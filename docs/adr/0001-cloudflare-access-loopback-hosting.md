# ADR-0001: Publish the JobCard browser UI through Cloudflare Access

- **Status:** Accepted and deployed
- **Date:** 2026-12-18
- **Decision owners:** JobCard project owner
- **Scope:** KUSANAGI-hosted browser deployment at `https://ideagazm.dpdns.org/`

## Context

JobCard is a local-first Go application. Its normal browser UI is served by a process bound to `127.0.0.1:8080`; the backend does not implement browser login sessions. Direct non-loopback API exposure is intentionally restricted and requires API-only mode, a bearer token, and TLS. The browser UI must not be made public by weakening those controls or embedding a token in frontend code.

The required remote workflow is a browser UI reachable from an authenticated remote browser while the application remains loopback-only on KUSANAGI.

## Decision

Use Cloudflare Access as the external identity gate and Cloudflare Tunnel as the outbound-only transport to the loopback origin.

- Public hostname: `ideagazm.dpdns.org`.
- Access application: `JobCard`, protecting the exact hostname with the existing email one-time-PIN allow policy.
- Tunnel: `22b45725-35d2-4836-b38d-7b1b8d290779`.
- Tunnel origin: `http://127.0.0.1:8080`.
- JobCard listener: `127.0.0.1:8080` only.
- JobCard host allowlist: `--trusted-hosts ideagazm.dpdns.org`.
- The Go application remains responsible for its Host and Origin checks. The trusted-host option is an exact hostname allowlist, not a wildcard and not a trust of arbitrary forwarded headers.
- Keep the existing Cloudflare Access policy in front of the public hostname. Do not create an alternate unprotected hostname.
- Keep the Cloudflare Tunnel ingress configuration unchanged unless a separately reviewed decision explicitly requires a tunnel change.

Cloudflare Access authenticates access to the hostname. It is not a JobCard user/session system, and the Go backend does not independently validate Access identity headers. The Access-protected hostname is therefore the security boundary for this deployment.

## Routing incident and corrective action (2026-12-18)

The public hostname did not reach the intended application consistently because two Cloudflare edge mappings were wrong:

1. A broad Worker route, `ideagazm.dpdns.org/*`, intercepted the application homepage. That broad route was removed. The Worker `security-txt` remains attached only to its specific metadata endpoints (`/robots.txt`, `/llm.txt`, and `/.well-known/security.txt`).
2. The apex DNS CNAME targeted a tunnel UUID that did not exist in the account. The record was corrected to the existing healthy tunnel target `22b45725-35d2-4836-b38d-7b1b8d290779.cfargotunnel.com`.

The Cloudflare Tunnel configuration was inspected but not edited. The existing ingress already mapped the hostname to `http://127.0.0.1:8080`. The Worker source was not redeployed; correcting the route assignment stopped it from intercepting the homepage while preserving the metadata routes.

## Current deployment data safety

The public instance is intentionally running against a clean experimental profile, not the business production database:

- Experiment data: `%LOCALAPPDATA%\JobCard-Experiments\Data`
- Experiment client files: `%LOCALAPPDATA%\JobCard-Experiments\Clients`
- Experiment templates: `%LOCALAPPDATA%\JobCard-Experiments\Templates`
- Production database: `%APPDATA%\JobCard\jobcard.sqlite`
- Verified production backup: `G:\My Drive\BUSINESS\Backups\JobCard-live-20261218.zip`

Do not switch the public process to production data, copy production records into the experiment profile, or delete the backup as part of routine troubleshooting. A deliberate, separately backed-up cutover is required before live business use.

## Consequences

### Benefits

- Remote browser UI works without opening an inbound port or binding JobCard to a LAN/public interface.
- Cloudflare Access provides the external sign-in gate.
- JobCard retains its local Host/Origin protections and normal browser UI.
- Tunnel transport and application identity concerns remain separate.

### Constraints and trade-offs

- The KUSANAGI Windows user session and JobCard process must be running. The current Startup-folder shortcut is user-session startup, not a Windows service; logging out can make the origin unavailable.
- Access authentication does not create per-user roles or application-level authorization inside JobCard.
- Cloudflare DNS, Worker routes, Access policy, tunnel health, local process health, and JobCard host validation are separate failure layers and must be tested independently.
- The public experimental instance contains no production business records.

## Non-goals

- Do not expose port 8080 directly to the Internet or LAN.
- Do not bind JobCard to `0.0.0.0` for this deployment.
- Do not disable Cloudflare Access or loosen its allow policy as a troubleshooting shortcut.
- Do not add a browser-visible API bearer token.
- Do not edit the Cloudflare Tunnel ingress just to repair DNS or Worker routing.
- This ADR does not authorize moving production data to the public test instance.

## Operational verification

A deployment is considered reachable only after all of the following pass:

1. Local origin UI returns HTTP 200 at `http://127.0.0.1:8080/` on KUSANAGI.
2. Unauthenticated public access redirects to Cloudflare Access.
3. An authorized browser completes the Access email PIN challenge and loads the JobCard UI.
4. Authenticated `GET /api/v1/dashboard?year=2026` returns HTTP 200 JSON.
5. The metadata Worker endpoints return HTTP 200.
6. The UI and API show the intended database profile, and production data remains untouched.

See [KUSANAGI Cloudflare deployment and recovery runbook](../deployment/cloudflare-access-kusanagi.md) for the exact topology, current configuration identifiers, troubleshooting sequence, and evidence.