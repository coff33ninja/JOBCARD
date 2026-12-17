# HTTP API network access

The default JobCard server binds to 127.0.0.1. Keep that default for normal desktop use.

Non-loopback listeners are restricted to API-only mode because the current browser UI has no login/session system. A VITE_API_TOKEN value is compiled into the frontend JavaScript and is therefore visible to anyone who can load that UI; it must not be treated as a secret for remote access.

To expose the API to trusted network clients, all of the following are required:

- Bind to the intended network address with --addr.
- Set a strong bearer token with --token or JOBCARD_TOKEN.
- Supply both --tls-cert and --tls-key.
- Enable --api-only, which disables static UI serving, browser launch and tray UI.

Example:

    JobCard.exe --addr 192.168.1.20:8443 --api-only --token "YOUR-STRONG-TOKEN" --tls-cert "C:\certs\jobcard.pem" --tls-key "C:\certs\jobcard-key.pem"

Every API request must send Authorization: Bearer YOUR-STRONG-TOKEN. The client must validate the TLS certificate. Do not disable certificate validation.

A safer alternative for browser access is to keep JobCard bound to localhost and place a properly configured TLS reverse proxy with its own authentication in front of it. Do not forward the unauthenticated loopback server directly to an untrusted network.

## Deployed browser gateway example

KUSANAGI currently uses the loopback-plus-authenticated-gateway pattern: Cloudflare Tunnel forwards to the loopback listener and Cloudflare Access enforces an email one-time-PIN allowlist before requests reach JobCard. See [the deployment record](../deployment/cloudflare-access-kusanagi.md). The backend does not independently authenticate Cloudflare identities; keep the Access policy and tunnel hostname aligned and do not create an unprotected alternate route.
