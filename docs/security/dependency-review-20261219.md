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

## Frontend dependency audit and remediation

The first frontend audit was blocked by Bun 1.3.14, which could not parse the repository's lockfile v2. The global Bun installation was left untouched. Bun 1.5.0 was downloaded into C:\Temp, and its official Windows archive SHA-256 was checked against the GitHub release asset digest before extraction.

The actual committed lockfile then reported two advisories:

- Vite 8.3.6 was inside the critical remote-code-execution advisory range (<8.3.7) affecting the development server.
- ws 8.22.2 was inside the high-severity unbounded pong/denial-of-service advisory range (<8.23.0).

Remediation:
- Vite updated to 8.4.4 (package range ^8.4.4).
- A package override now keeps all ws resolutions at ^8.23.0; the lockfile resolves ws 8.23.4.
- package.json pins packageManager to bun@1.5.0.
- scripts/build.ps1 now requires Bun 1.5.0 or newer, runs bun install --frozen-lockfile, and builds with bun run build:desktop. It no longer falls back to an unlocked npm install.
- Active README, AI Studio and project-brief setup instructions now use Bun.

Validation using the isolated Bun 1.5.0 binary:
- bun install --lockfile-only and bun install --frozen-lockfile passed.
- bun audit --json returned an empty advisory result after remediation.
- bun outdated vite ws reported no newer versions within the selected ranges.
- bun run typecheck passed.
- bun test passed: 106 tests, 0 failures.
- bun run build:desktop passed.
- The supported PowerShell build script ran twice from the same source and environment. Both Windows executables were 27,501,056 bytes and byte-identical: SHA-256 E8D3FB95F6CC2E99F5925BF682B1DC91E670AB4E69A6AD32381BC0A4F3F62538.

## Remaining limitations

- A pinned GitHub Actions workflow now runs the Bun/Go audits, tests and two-build hash comparison. actionlint v1.7.12 validates the workflow locally. The first GitHub-hosted Actions run passed on 2026-12-19 for commit 60418bc63dd4e9b8aeb9361497bfbb3fb2638027 (run ID 50503523582). Its single Windows job and every step succeeded, including pinned actionlint, frozen dependency install/audit, TypeScript, 106 frontend tests, API documentation tests, desktop build, Go tests/vet/govulncheck, and byte-for-byte reproducible executable builds.
- The shared API factory still includes both MockApi and HttpApi code; changing that architecture requires a separate measured decision because tests and development mode rely on MockApi.
- No production profile, Cloudflare Tunnel, DNS or Access policy was changed. The configured experimental v49 server was not replaced as part of this dependency review.

## Reproducible build artifact

The patched toolchain built the desktop frontend and Windows executable without replacing the running v49 experimental server:

- Temporary candidate: C:\Temp\jobcard-v50.exe
- Size: 27,673,600 bytes.
- SHA-256: 0525C32F288BF36493CEC0DBAB977173FEC6247BCF222135B1E7D747E5685E8F.
- Embedded Go build metadata identifies Go 1.27.5, Windows/AMD64, trimpath enabled and source revision 5b67c348bba9a60cd19d40e1ef84a046af321ccc.
- The candidate's CLI help executed successfully. The configured v49 server and Cloudflare Tunnel were left untouched.

## Reproducible build verification after dependency remediation

- Candidate A: C:\Temp\jobcard-v57-a.exe
- Candidate B: C:\Temp\jobcard-v57-b.exe
- Both: 27,501,056 bytes.
- Both SHA-256: E8D3FB95F6CC2E99F5925BF682B1DC91E670AB4E69A6AD32381BC0A4F3F62538.
- Both were produced by scripts/build.ps1 using Bun 1.5.0, frozen lockfile installation, Vite desktop bundle generation and Go 1.27.5 with the same source tree. The outputs were byte-identical.
- The configured v49 experimental server and Cloudflare Tunnel remained untouched.


The new .github/workflows/ci.yml also runs pinned actionlint v1.7.12 before the test/build pipeline. Local actionlint validation completed with exit code 0. GitHub-hosted run 50503523582 passed on commit 60418bc63dd4e9b8aeb9361497bfbb3fb2638027; all 18 pipeline steps and the job completed successfully.
