# Dependency and Go toolchain security review (2026-12-19)

## Scope

Reviewed the Go module graph and production-reachable packages with govulncheck, inspected available Go module updates, and verified the frontend production build, typecheck and tests. No dependency update was performed solely because a newer version existed.

## Findings and remediation

The initial scan used Go 1.27.4 and found four reachable standard-library vulnerability advisories:

- GO-2026-7052: net/http/httputil reverse-proxy trailer processing.
- GO-2026-7039: mime/multipart Content-Disposition header memory retention.
- GO-2026-7038: encoding/json excessive error allocation during malformed input decoding.
- GO-2026-7037: net/http and mime/multipart excessive allocations while parsing media-type parameters.

The findings were reachable through the application's HTTP server, JSON decoding and multipart attachment/proof upload handlers. These were not dismissed as theoretical.

The official Go 1.27.5 toolchain was installed side-by-side with the existing toolchain and selected explicitly for validation. The Go module graph was updated:

- golang.org/x/net v0.62.0 -> v0.64.0 (fixes the corresponding x/net advisory family).
- golang.org/x/crypto v0.58.0 -> v0.60.0.
- golang.org/x/sys v0.49.0 -> v0.50.0.
- golang.org/x/text v0.43.0 -> v0.44.0.
- Transitive golang.org/x/sync advanced to v0.25.0 through module graph resolution.

backend/go.mod now declares toolchain go1.27.5 so future builds select the patched standard library rather than silently using the previous 1.27.4 toolchain.

## Validation

Using Go 1.27.5 on KUSANAGI:

- go test ./... passed across all backend packages.
- go vet ./... passed.
- govulncheck ./... reported No vulnerabilities found.
- Frontend bun run typecheck passed.
- Frontend bun test passed: 104 tests, 0 failures.
- bun run build passed: 1,802 modules transformed; largest initial route chunk was Procurement at 121.63 kB (21.73 kB gzip), and the shared factory chunk was 305.34 kB (74.85 kB gzip).
- git diff --check passed.

## Remaining limitations

- This review does not claim a full frontend package audit. The repository's bun.lock uses lockfile version 2, which the installed Bun 1.3.14 bun pm ls --all command could not parse. Do not regenerate or rewrite the lockfile as a side effect of an audit.
- No .github/workflows CI workflow directory exists in this repository. Reproducible CI build pinning and automated vulnerability scanning remain open.
- The frontend already lazy-loads its major views. The shared API factory still includes both MockApi and HttpApi code; changing that architecture requires a separate measured decision because tests and development mode rely on MockApi.
- No production profile, Cloudflare Tunnel, DNS or Access policy was changed. The configured experimental v49 server was not replaced as part of this dependency review.

## Reproducible build artifact

The patched toolchain built the desktop frontend and Windows executable without replacing the running v49 experimental server:

- Temporary candidate: C:\Temp\jobcard-v50.exe
- Size: 27,673,600 bytes.
- SHA-256: 0525C32F288BF36493CEC0DBAB977173FEC6247BCF222135B1E7D747E5685E8F.
- Embedded Go build metadata identifies Go 1.27.5, Windows/AMD64, trimpath enabled and source revision 5b67c348bba9a60cd19d40e1ef84a046af321ccc.
- The candidate's CLI help executed successfully. The configured v49 server and Cloudflare Tunnel were left untouched.
