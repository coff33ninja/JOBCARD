# Remote API TLS acceptance test

## Scope

This is an end-to-end startup and HTTP acceptance check for the non-loopback, API-only listener. It supplements unit tests for the network configuration guard; it does not replace production certificate validation or a test from a second physical machine.

## KUSANAGI test environment

- Listener: 0.0.0.0:18443
- Mode: --api-only
- TLS: temporary, locally generated self-signed certificate
- Authentication: temporary bearer token supplied on the command line
- Storage: isolated temporary data, client and template directories
- Client: Windows curl.exe

The server was launched from the Go application using go run ./cmd/jobcard. No existing JobCard business database or client files were used.

## Observed results

| Request | Expected | Observed |
| --- | ---: | ---: |
| HTTPS connection and TLS handshake | TLS succeeds | Passed |
| GET /api/v1/settings without Authorization | 401 | 401 |
| GET /api/v1/settings with the correct bearer token | 200 | 200 |
| GET / in API-only mode | No browser UI; 404 | 404 |

The self-signed certificate was accepted with curl.exe -k solely to exercise the TLS server and request flow. This bypasses certificate trust validation and must not be copied into production client configuration.

## Remaining acceptance work

- Test with a certificate issued by the intended production CA and normal certificate validation enabled.
- Test from a second physical machine over the intended network path.
- Confirm firewall, DNS, certificate hostname and renewal configuration.
- Review secure token provisioning and storage; avoid putting long-lived secrets in shell history or process command lines.
- Keep direct, unauthenticated remote browser UI disabled. A browser UI may be reached through a separately authenticated gateway only while the Go listener remains loopback-bound; see the Cloudflare Access deployment record.

## Separate Cloudflare Access browser deployment

The direct non-loopback API-only test above is not the same deployment as the KUSANAGI browser instance. The latter keeps JobCard on 127.0.0.1:8080 and uses Cloudflare Tunnel plus Cloudflare Access as an external identity gate. Its configuration and evidence are documented in [Cloudflare Access KUSANAGI deployment](../deployment/cloudflare-access-kusanagi.md). This does not add an application login/session system or validate the direct API bearer-token mode.
