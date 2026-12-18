# KUSANAGI remote browser deployment

Last verified: 2026-12-17. This document describes the deployed JobCard instance, not a generic production recipe.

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
- Startup arguments: `--addr 127.0.0.1:8080 --open=false --tray=false --trusted-hosts ideagazm.dpdns.org`
- Data/config profile: current Windows user's `%APPDATA%\JobCard`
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

The authenticated dashboard has not yet been independently validated in the user's browser after completing the email PIN flow. The second-physical-client end-to-end business workflow also remains an acceptance test. Do not describe those as complete.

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
