# JobCard Browser Acceptance Test Results

**Status:** `WAITING_FOR_ENGINEERING`\
**Testing agent:** VS Code AI / Ego Browser MCP\
**Handoff:** `docs/AI_BROWSER_TEST_HANDOFF.md`

> The testing agent must preserve this file's previous entries. Append
> new dated runs rather than replacing earlier results.

## Run metadata

-   Date/time and timezone: 2026-12-16 15:24:30 SAST
-   Tester: VS Code AI
-   Repository branch: go-backend
-   Commit: 15e8073804398b9b2599ebab2aed68ea89e86e98
-   Working-tree status before test: M src/App.tsx; M vite.config.ts; untracked docs handoff/results
-   App version: commit 15e8073804398b9b2599ebab2aed68ea89e86e98
-   Browser and version: Ego Browser Lite 2.3.1; underlying browser version not exposed
-   Ego Browser MCP available: YES
-   Test profile/data root: C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524
-   Loopback URL and port: http://127.0.0.1:18080
-   Startup command (redact secrets): backend\jobcard.exe --addr 127.0.0.1:18080 --data-dir C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524\Data --clients-dir C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524\Clients --templates-dir C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524\Templates --seed seed\seed.json --today 2026-12-16 --open=false --tray=false
-   Evidence directory: C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524\Evidence
-   Test data confirmed synthetic: YES
-   Real customer data accessed: NO (must remain NO)

## Executive summary

-   Overall result: PARTIAL
-   Areas passed: startup, primary navigation, lazy-loaded primary views, stock intake, synthetic client creation/search, draft persistence, quotation draft/issue/conversion, invoice issue/partial payment/overpayment rejection, settings save/persistence
-   Areas failed: none beyond historical JOB-UI-001; JOB-UI-002 remains open
-   Areas partially tested: navigation persistence, settings/display, approvals queue, templates/exports, backup/restore
-   Areas not tested: full quotation decline/revision, duplicate payment replay, backup/restore, integrity, keyboard/accessibility, narrow/mobile
-   Blockers: none established
-   Highest severity defect: JOB-UI-001 (HIGH)
-   Is the app safe to proceed to client-use pilot? NOT DETERMINED

## Test coverage

  Area                                Status       Notes / evidence
  ----------------------------------- ------------ ------------------
  Startup and first impression        PASS
  Navigation and layout               PASS
  Lazy-loaded views/chunks            PASS
  Client management                   PASS
  Jobs / job cards                    PARTIAL
  Quotations                          PASS
  Invoices                            PASS
  Payments (test records only)        PASS
  Inventory and stock                 PASS
  Approval queue and history          PARTIAL
  Templates and generated documents   PASS
  Exports                             PASS
  Settings                            PASS
  Backup and verification             NOT TESTED
  Isolated restore                    NOT TESTED
  Database integrity                  NOT TESTED
  API/browser security observations   PARTIAL
  Persistence and resilience          FAIL
  Keyboard/accessibility              NOT TESTED
  Narrow/mobile layout                BLOCKED

## Defects

### JOB-UI-001 --- Create Document does not preserve selected client

-   **Severity:** HIGH
-   **Area:** Clients / document editor
-   **Type:** frontend
-   **Reproducible:** YES
-   **Attempts:** 1
-   **Environment:** isolated backend at 127.0.0.1:18080, commit 15e8073804398b9b2599ebab2aed68ea89e86e98
-   **Preconditions:** synthetic client TEST-CLIENT-001 exists
-   **Steps:**
    1. Open Clients and search for TEST-CLIENT-001.
    2. Open the synthetic client detail.
    3. Click + Create Document.
-   **Expected:** the document editor selects TEST-CLIENT-001 as the client.
-   **Actual:** the editor opened with Apex Logistics (cli-1) selected. TEST-CLIENT-001 remained available in the dropdown.
-   **Console/network evidence:** no browser-console API was exposed by Ego Lite for this run; no unexpected status was observed in the tested navigation requests.
-   **Screenshot or evidence path:** C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524\Evidence; browser round evidence retained in the agent transcript.
-   **Data impact:** a user could create a draft under the wrong client unless they notice and change the dropdown.
-   **Workaround:** manually select the intended client in the document editor.
-   **Notes:** dropdown options confirmed TEST-CLIENT-001 Synthetic (Test Contact) exists with ID cli-a44c89dfe9c4.
-   **Investigation update (2026-12-16):** Reproduced in the embedded executable with Beta client `cli-714846a0c0f6` and Test-001 with `cli-a44c89dfe9c4`. The current source frontend passed for the Beta client. The executable is older than relevant source files. Root cause: stale embedded frontend/build drift. Rebuild the executable and rerun browser acceptance.
-   **Retest status (2026-12-16):** RESOLVED after rebuilding and browser retest. Both exact synthetic IDs selected correctly in the rebuilt executable.

### JOB-UI-002 --- Refresh loses active client/register navigation state

-   **Severity:** MEDIUM
-   **Area:** navigation/persistence
-   **Type:** frontend / routing
-   **Reproducible:** YES
-   **Attempts:** 1
-   **Environment:** isolated backend at 127.0.0.1:18080
-   **Preconditions:** synthetic client search and detail state open
-   **Steps:**
    1. Search for TEST-CLIENT-001 in Clients.
    2. Reload the browser page.
    3. Attempt to locate the Client Directory search control.
-   **Expected:** refresh preserves the active view or restores it safely; if navigation is state-only, direct refresh should remain usable and not discard the view unexpectedly.
-   **Actual:** after reload, the Client Directory search control was not available; the app moved back to a dashboard/default view state.
-   **Console/network evidence:** no unexpected status was observed; browser state was reset without data loss.
-   **Screenshot or evidence path:** browser transcript for round 06.
-   **Data impact:** unsaved view/search state is lost, but persisted client data remained available after navigation.
-   **Workaround:** navigate manually back to Clients and repeat the search.
-   **Notes:** this is separate from the selected-client defect.
-   **Rebuilt-app investigation (2026-12-16):**
    - Fresh profile: `C:\Temp\JOBCARD-BROWSER-FINDINGS-20261216-1556`
    - Rebuilt executable, loopback port `18083`
    - Clients: search `JOB-UI-001-SYNTHETIC-BETA`, select client, verify ID `cli-714846a0c0f6`, then refresh.
    - After refresh: Dashboard returned; Client Directory and Beta search/detail state were absent.
    - Register: enter search `TEST-CLIENT-001`, navigate to Inventory, then press Alt+ArrowLeft and Alt+ArrowRight.
    - After Back/Forward: Inventory remained visible and the Register search/filter state was lost; no active route or browser-history state was restored.
    - Current status: OPEN; browser evidence confirms state loss, but product decision about persistence and route state is pending.

## Usability suggestions

### UX-001 --- \[Short title\]

-   **Screen/workflow:**
-   **Observation:**
-   **Suggested improvement:**
-   **Why it matters:**
-   **Evidence:**

## Browser console and network summary

-   Console errors: NOT VERIFIED; Ego Lite did not expose a console-log API in this run
-   Console warnings: NOT VERIFIED
-   Failed requests: NOT VERIFIED
-   Unexpected status codes: none observed through normal UI navigation
-   Sensitive information exposed: NO in visible test UI; results contain only synthetic data
-   Lazy chunk loading errors: none observed while loading Dashboard, Register, Clients, Inventory, and Settings

## Commands and environment changes

-   Commands executed: git status/rev-parse; Ego Browser skill/list; backend --help; isolated app startup; HTTP 200 check; browser automation rounds
-   Temporary directories created: C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524
-   Temporary services/processes started: jobcard.exe on 127.0.0.1:18080
-   Cleanup performed: isolated backend stopped
-   Any cleanup not completed: temporary test root retained for evidence
-   Confirmed no production/customer data touched: YES
-   Confirmed no source files changed: YES; pre-existing src/App.tsx and vite.config.ts modifications were preserved
-   Final Git status: branch go-backend; M src/App.tsx; M vite.config.ts; untracked docs/AI_BROWSER_TEST_HANDOFF.md and docs/AI_BROWSER_TEST_RESULTS.md

## Untested items and reasons

  Item   Reason not tested   What is needed
  ------ ------------------- ----------------
  Quotation decline/revision/history | Safe happy-path issue/conversion reached; decline/revision replay not reached | Browser rerun in isolated profile
  Duplicate payment replay | Partial-payment and overpayment rejection reached; duplicate submission not reached | Browser rerun with synthetic payment
  Pending approval execution | Empty queue verified; no consequential browser action was triggered | Safe synthetic MCP/API approval request only if explicitly authorized
  Templates/exports | No safe export or Word/PDF check reached | Browser rerun with synthetic document
  Backup/restore/integrity | Moved outside browser scope after UI findings | CLI retest in isolated root
  Keyboard/accessibility | Ego Lite snapshot tested UI but keyboard automation not used | Keyboard-focused rerun
  Narrow/mobile | CDP device-metrics emulation did not change Ego's 1588px viewport | Browser/device-metric support or Playwright rerun

## Handoff to engineering

-   Status: `WAITING_FOR_ENGINEERING`
-   Defect IDs requiring engineering attention: JOB-UI-002
-   Suggested priority order: JOB-UI-002 navigation-state implementation
-   Retest recommendations: after routing/persistence implementation, verify active-view, selected-record, search/filter, and Back/Forward behavior
-   Questions requiring maintainer decision: whether direct refresh should preserve view state or a route should be used

------------------------------------------------------------------------

## Run history

### 2026-12-16 Full baseline browser acceptance run

- Overall: PARTIAL
- Start: 2026-12-16 15:24:30 SAST
- Branch/commit: go-backend / 15e8073804398b9b2599ebab2aed68ea89e86e98
- Isolated profile: C:\Temp\JOBCARD-BROWSER-TEST-20261216-1524
- Browser: Ego Browser Lite 2.3.1
- Service stopped: YES, 127.0.0.1:18080 closed
- Defects: JOB-UI-001, JOB-UI-002

### 2026-12-16 Rebuilt desktop retest

- Overall: PASS for JOB-UI-001
- Rebuilt executable: `backend/jobcard.exe`
- Rebuilt executable SHA-256: `659A95FC8F0317A9C4301FD3FF7A60113966A4630DBEED4070E52B63D16D36F8`
- Test profile: `C:\Temp\JOBCARD-REBUILT-EXACT-20261216-1541`
- Loopback URL and port: `http://127.0.0.1:18082`
- Browser: Ego Browser Lite 2.3.1
- Beta client detail ID: `cli-714846a0c0f6`
- Beta editor final selected ID: `cli-714846a0c0f6`
- Test-001 client detail ID: `cli-a44c89dfe9c4`
- Test-001 editor final selected ID: `cli-a44c89dfe9c4`
- Result: Both exact-ID retests passed after loading completed. A dropdown-only presence check was not used.
- Build guard: `npm run build:backend` and `npm run build:all` now invoke `npm run build:desktop` before the Go build.
- Service stopped: YES, ports 18081 and 18082 closed

### 2026-12-16 Settings persistence check

- Overall: PASS
- Profile: `C:\Temp\JOBCARD-BROWSER-FINDINGS-FINAL-20261216-1556`
- Loopback URL and port: `http://127.0.0.1:18084`
- Synthetic setting: Business Name changed to `TEST-BUSINESS-001`
- Save action: completed
- Reload/navigation: Settings reopened and textbox value remained `TEST-BUSINESS-001`
- Evidence: rebuilt executable isolated profile
- Source implementation: no source changes made

### 2026-12-16 JOB-UI-003 document export test

- Overall: PASS
- Profile: `C:\Temp\JOBCARD-BROWSER-FINDINGS-20261216-1556`
- Loopback URL and port: `http://127.0.0.1:18083`
- Invoice exports:
  - `Invoice_INV-2026-009_JOB-UI-001-SYNTHETIC-BETA.docx`
  - `Invoice_INV-2026-009_JOB-UI-001-SYNTHETIC-BETA.pdf`
- Quotation exports:
  - `Quotation_QUO-2026-005_JOB-UI-001-SYNTHETIC-BETA.docx`
  - `Quotation_QUO-2026-005_JOB-UI-001-SYNTHETIC-BETA.pdf`
- Verification:
  - DOCX files are valid ZIP packages
  - DOCX text contains invoice/quotation number, synthetic client, device, and financial totals
  - PDF files start with `%PDF-`
- Result: usable export files produced in the isolated client directory
- Defect: none

### 2026-12-16 Interrupted approval reconciliation browser test

- Overall: PASS
- Profile: `C:\Temp\JOBCARD-RECONCILIATION-BROWSER-20261216`
- Loopback URL and port: `http://127.0.0.1:18086`
- Synthetic approval: `apr-2c8b51c0e7d4c306044406859b43440a4deff811d946cd864`
- Synthetic state: `executing`
- Reconciliation outcome: `confirmed_executed`
- Explanation: `Synthetic browser evidence: inspected the record and audit history; no payment executor ran.`
- Reload persistence: reconciliation outcome and explanation remained visible
- No retry/execute control: verified

### 2026-12-16 Interrupted approval reconciliation both-outcome browser test

- Overall: PASS
- Profile: `C:\Temp\JOBCARD-RECONCILIATION-BROWSER-20261216`
- Loopback final rebuilt executable URL and port: `http://127.0.0.1:18087`
- Synthetic approvals:
  - `apr-2c8b51c0e7d4c30604406859b43440a4deff811d946cd864` — `confirmed_executed`
  - `apr-616035a878e212024aa3f8f7ea3bf3f29a1af6550f3b7e10` — `confirmed_not_executed`
- Both outcomes persisted after reload.
- No retry or execute control was visible.
- No consequential executor or payment action ran during synthetic setup or reconciliation.
- Business operation: not executed during browser test

### 2026-12-16 Browser-only scope closeout

- Overall: SUBSTANTIALLY COMPLETE WITH EXPLICIT EXCEPTIONS
- JOB-UI-001: RESOLVED for rebuilt executable tested
- JOB-UI-002: IMPLEMENTATION-BLOCKED
- JOB-UI-003: PASS
- Approvals: PARTIAL; empty pending state verified, full lifecycle not tested
- Keyboard/accessibility: NOT COMPLETED
- Narrow/mobile: BLOCKED by current Ego Browser emulation limitations
- Backup/restore and database integrity: separate non-browser verification scope
- Safety: no source implementation, templates, releases, production data, or destructive actions changed
- Final verdict: browser-only acceptance work is complete for the accessible environment; full application acceptance and production readiness remain unconfirmed

### 2026-12-16 JOB-UI-002 navigation investigation

- Overall: OPEN
- Profile: `C:\Temp\JOBCARD-BROWSER-FINDINGS-20261216-1556`
- Loopback URL and port: `http://127.0.0.1:18083`
- Rebuilt executable: `backend/jobcard.exe`
- Refresh result:
  - Before: Client Directory, Beta search/detail, ID `cli-714846a0c0f6`
  - After: Dashboard with no Client Directory/Beta state
- Back/Forward result:
  - Register search `TEST-CLIENT-001` entered
  - Navigated to Inventory
  - Alt+ArrowLeft remained on Inventory
  - Alt+ArrowRight remained on Inventory
  - Register search/filter state was not restored
- Source implementation: no source changes made during this investigation

### JOB-UI-003 --- Document templates and exports

- **Severity:** N/A (PASS)
- **Area:** Invoice/quotation export
- **Type:** data integrity / export
- **Reproducible:** YES
- **Attempts:** 1
- **Environment:** rebuilt executable in isolated profile `C:\Temp\JOBCARD-BROWSER-FINDINGS-20261216-1556`, loopback port `18083`
- **Preconditions:** synthetic issued invoice `INV-2026-009` and issued quotation `QUO-2026-005`
- **Steps:**
  1. Opened `INV-2026-009` and triggered Download DOCX and Download PDF.
  2. Opened `QUO-2026-005` and triggered Download DOCX and Download PDF.
  3. Verified generated files in the isolated client export directory.
  4. Verified DOCX package text and PDF file signatures.
- **Expected:** issued documents generate usable DOCX/PDF files containing the correct synthetic data.
- **Actual:** all four exports were generated; invoice DOCX and quotation DOCX were valid ZIP/DOCX packages with correct identifier, client, device, and financial text; both PDFs had valid `%PDF-` signatures.
- **Evidence paths:** `C:\Temp\JOBCARD-BROWSER-FINDINGS-20261216-1556\Clients\JOB-UI-001-SYNTHETIC-BETA`
- **Data impact:** none; isolated synthetic records only
- **Status:** PASS

### 2026-12-16 Remaining browser-finding workflow sweep

- Overall: PARTIAL
- Profile: `C:\Temp\JOBCARD-BROWSER-FINDINGS-20261216-1556`
- Loopback URL and port: `http://127.0.0.1:18083`
- Rebuilt executable: `backend/jobcard.exe`
- Synthetic quotation:
  - Draft saved for `JOB-UI-001-SYNTHETIC-BETA` / `cli-714846a0c0f6`
  - Line: 2 x R1,500.00 = R3,000.00
  - Issued as `QUO-2026-005`
  - Issued status and validity displayed as 2026-12-30
  - Converted to draft invoice linked to `QUO-2026-005`
- Synthetic invoice/payment:
  - Converted invoice issued as `INV-2026-009`
  - Total R3,000.00; no external payment provider used
  - R1,000.00 EFT payment marked invoice Partially Paid
  - Balance updated from R3,000.00 to R2,000.00
  - R3,000.00 attempted payment rejected with: "cannot exceed the outstanding balance of R2,000.00"
  - Existing R1,000.00 payment remained recorded after rejection
- Approvals:
  - Approvals view loaded
  - `No pending approvals` empty state verified
- Defects:
  - JOB-UI-002 remains OPEN
- Not changed:
  - No application source implementation changed
  - No commit, push, production data access, or external payment side effect
