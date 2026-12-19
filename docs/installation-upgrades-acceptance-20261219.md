# Windows packaging, upgrade and rollback acceptance (2026-12-19)

## Distribution model

JobCard currently ships as a portable Windows GUI executable that embeds the frontend and runs the local Go/SQLite service. There is no MSI, MSIX or third-party installer project in the repository yet. The acceptance below covers the portable EXE build and its remembered-folder configuration, not an installer wizard or Windows Add/Remove Programs integration.

The build scripts now support a non-destructive output path:

- PowerShell: scripts/build.ps1 -OutputPath C:\Temp\JobCard.exe
- Command Prompt: scripts/build.bat C:\Temp\JobCard.exe

Both scripts run the desktop Vite build, ensure the go:embed marker exists, and compile the Windows GUI subsystem binary with -trimpath. The backend/go.mod toolchain directive selects Go 1.27.5.

## First-run and GUI/tray packaging

- A clean synthetic APPDATA/LOCALAPPDATA profile was used with separate Data, Clients and Templates folders.
- The v53 candidate initialized SQLite, created the four default Word template files, served the embedded frontend and API, and passed its integrity scan with zero findings.
- The packaged GUI candidate built through scripts/build.ps1 was launched as the logged-in user in Windows Session 1 with the tray enabled and a separate loopback port.
- The tray-enabled GUI process served HTTP 200 from /api/v1/capabilities, wrote its isolated application log and created four default templates. It was stopped after the smoke test.
- scripts/build.bat was also exercised with an explicit output path and successfully produced the same portable GUI distribution shape.
- Existing Go tests cover remembered settings, moving the database to an empty data directory, preserving data on destination conflicts, rebasing paths, and retaining custom client/template paths. Existing KUSANAGI Windows ACL inspection is documented in docs/security/filesystem-permissions.md; arbitrary future custom paths still require their own ACL review.

## v49 to v53 in-place upgrade and rollback

The source was the synthetic KUSANAGI profile only. No production database, client files, or Cloudflare resources were used.

1. v49 created a verified 22-entry backup archive (2,561,836 bytes) containing the configured Data, Clients and Templates roots.
2. v53 independently verified the archive and restored it to C:\Temp\jobcard-v53-upgrade-restored.
3. Both source and restored databases passed SQLite integrity checks. A content-level comparison of all 64 tables found no row differences.
4. All 12 client files had identical SHA-256 hashes after restore. All four Word templates had identical hashes.
5. Key source counts were 3 clients, 11 documents, 1 payment, 3 contracts, 2 stock items and 1 supplier invoice. The settings table was included in the all-table content comparison.
6. v53 and then v49 were started sequentially against the restored profile. Both returned HTTP 200 for capabilities, clients, documents and contracts, and both reported zero integrity findings. Their client/document/contract response sizes were identical.
7. A separate in-place binary replacement test copied v49 into an isolated install directory, ran it against a remembered config.json, replaced only the executable with v53, and ran it again. The config.json SHA-256 remained unchanged and the API response sizes matched. The v49 binary was then copied back as a rollback and the same APIs returned HTTP 200 again.

This verifies the current portable-executable upgrade/rollback path where the candidate does not introduce a database migration. It does not establish that arbitrary future schema migrations are backward-compatible. Any release that changes schema must declare its rollback policy, preserve a verified pre-upgrade backup, and test the previous binary against the migrated database or require restore-before-rollback.

## Remaining release limits

- A fresh physical Windows installation or clean VM has not been tested. The first-run test used isolated profiles on the existing supported KUSANAGI Windows 11 host.
- No MSI/MSIX installer exists yet; installer wizard, uninstall, shortcuts, repair and Add/Remove Programs acceptance are therefore open.
- Native tray menus were not manually clicked through in this pass. The packaged tray-enabled process launched in the interactive session and served its API; data-directory move behavior has unit coverage but still needs human tray-menu acceptance.
- Windows ACL evidence applies to the inspected paths and date in docs/security/filesystem-permissions.md. Cloud-provider sharing permissions and future custom destinations remain separate checks.
- The configured v49 executable and Startup shortcut were not replaced. All candidates and restored profiles remained under C:\Temp.

## Build and archive fingerprints

- Portable GUI candidate built by scripts/build.ps1: C:\Temp\jobcard-release-gui.exe, 27,488,768 bytes, SHA-256 B0BD8144CCB05102CFA83779B130A9DE6A6301AA523B09BA4F9C7874A218E4CE.
- The Command Prompt wrapper produced C:\Temp\jobcard-release-bat.exe, also 27,488,768 bytes.
- v49 pre-upgrade archive: C:\Temp\jobcard-v49-upgrade-acceptance.zip, 2,561,836 bytes, SHA-256 20887CA87805CB976761F9A1B1C1603DF26F74A54F01ABC3E7D8F3F4B9003DCB.
