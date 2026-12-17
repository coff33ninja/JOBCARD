# KUSANAGI remote browser deployment

Last verified: 2026-12-17. This document describes the deployed JobCard instance, not a generic production recipe.

## Public address and sign-in

- Application URL: https://ideagazm.dpdns.org/
- Expected first screen: Cloudflare Access, showing **Log in to JobCard**. This is intentional. The JobCard interface appears only after Access authentication succeeds.
- Authentication method: Cloudflare Access one-time PIN sent by email.
- Allowed identity: coff33ninja69@gmail.com
- Enter that exact email on the Access page, request the PIN, retrieve the message from that mailbox, enter the PIN, and continue. The browser should then return to the JobCard home page.
- JobCard does not currently have its own username/password or in-app login screen. Cloudflare Access is the authentication boundary for this public hostname.

If the first screen is the Cloudflare Access login form, the public hostname is resolving and the Access application is intercepting the request as intended. It is not evidence that the authenticated JobCard page has loaded. If the app does not appear after completing the PIN flow, record the browser URL and visible error and investigate the Access session/policy before changing the tunnel.

## Cloudflare configuration

- Cloudflare account ID: `84797fb3e58067a6d497056415c2a49a`
- Access application: `JobCard`
- Access application ID: `777891e3-0afc-49e8-b400-13571b2f3ebd`
- Application type: `self_hosted`
- Protected hostname: `ideagazm.dpdns.org`
- Access policy: `Allow coff33ninja69@gmail.com`
- Policy ID: `e2413309-02b0-4f8c-a86b-eaa7e683d43c`
- Policy decision: `allow`
- Policy include rule: exact email `coff33ninja69@gmail.com`
- Identity provider: Cloudflare Access One-time PIN (`onetimepin`), enabled
- Access application setting: automatic redirect to the configured identity provider enabled
- Tunnel ID: `22b45725-35d2-4836-b38d-7b1b8d290779`
- Tunnel ingress: `ideagazm.dpdns.org` -> `http://localhost:8080`; fallback -> HTTP 404

Cloudflare terminates public HTTPS and enforces the email allowlist at its edge. cloudflared maintains the outbound tunnel from KUSANAGI. There is no public inbound port-forward for JobCard and no TLS certificate/private key installed on the JobCard process for this deployment.

## KUSANAGI application process

- Device: KUSANAGI (Windows 11)
- Repository: `E:\SCRIPTS\Operations\JOBCARD\JOBCARD`
- Executable: `E:\SCRIPTS\Operations\JOBCARD\JOBCARD\backend\jobcard.exe`
- Listener: `127.0.0.1:8080` only
- Startup arguments: `--addr 127.0.0.1:8080 --open=false --tray=false`
- Data/config profile: current Windows user's `%APPDATA%\JobCard`
- Process observed during verification: PID 17696 (PIDs change after restart)
- Startup mechanism: `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\JobCard Server.lnk`

The Startup-folder shortcut launches the process when the interactive Windows user signs in. This is not a Windows service. JobCard will not be available after that user logs out or before the next interactive sign-in unless the process is started another way.

## Security boundary and operational rules

1. Keep JobCard bound to loopback. Do not change it to `0.0.0.0`, a LAN address, or a public interface for this tunnel deployment.
2. Keep the Cloudflare Access application and its allow policy attached to the public hostname. Do not add a DNS record, tunnel hostname, alternate hostname, or public route that reaches port 8080 without equivalent Access protection.
3. Do not treat the Access email allowlist as application-level authorization. The Go backend itself does not validate Cloudflare Access identity headers or maintain a JobCard user session. Access is the external gate in front of this specific tunnel hostname.
4. Do not expose port 8080 through the Windows firewall or router. The tunnel connects locally.
5. Review the allowlist whenever access is granted or revoked. Protect the allowed mailbox because it receives the one-time PIN.
6. Cloudflare edge TLS is distinct from the direct non-loopback Go API TLS mode described in [HTTP API network access](../security/http-api-network-access.md). Do not infer that this deployment has tested the direct bearer-token/API-only mode from this setup.

## Verification evidence (2026-12-17)

| Check | Observed result |
|---|---|
| JobCard local UI, `GET http://127.0.0.1:8080/` from KUSANAGI | HTTP 200, HTML |
| Public HTTPS request to `https://ideagazm.dpdns.org/` | HTTP 302 to Cloudflare Access login |
| Access login portal | HTTP 200 after redirect; page title `Sign in · Cloudflare Access`; page heading `Log in to JobCard` |
| DNS | Hostname resolves to Cloudflare edge addresses |
| JobCard process | Running and listening on loopback port 8080 |
| Startup shortcut | Present in current user's Startup folder |

These checks prove local application availability and public Access interception. They do **not** prove that a human has completed the email PIN flow, that the authenticated browser receives the JobCard UI, or that a second physical client has completed an end-to-end workflow. Those acceptance checks remain open.

## Backup before first live launch

Before the first launch against the configured business database, a backup was created and verified:

`%LOCALAPPDATA%\JobCard\DeploymentBackups\jobcard-pre-deploy-20261217-161243.zip`

The archive verification reported 12 entries and a valid SQLite database. The archive was not restored or modified during deployment.

## Related security documentation

- [HTTP API network access](../security/http-api-network-access.md)
- [Remote API TLS acceptance](../security/remote-api-acceptance.md)
- [Backup and recovery](../backup-and-recovery.md)
