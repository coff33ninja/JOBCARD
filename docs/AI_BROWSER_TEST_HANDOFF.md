# JobCard Full Browser Acceptance Test Handoff

**Project:** JobCard\
**Repository:** `E:\SCRIPTS\Operations\JOBCARD\JOBCARD`\
**Target machine:** KUSANAGI\
**Browser automation:** Ego Browser MCP (use the installed browser tools
available to this VS Code AI session)\
**Test owner:** VS Code AI\
**Engineering owner:** ChatGPT / project maintainer\
**Protocol:** File-based handoff. Do not rely on this chat being open
while tests run.

## 1. Mission

Perform a thorough, evidence-based, end-to-end browser acceptance test
of the JobCard application as it exists in this checkout. Explore the
actual running application, not just source code or mocked screenshots.
Use Ego Browser to navigate, click, type, submit forms, inspect visible
results, and capture evidence.

The goal is to discover real user-facing defects, workflow gaps,
confusing behaviour, broken navigation, validation problems, data
persistence issues, and security or reliability concerns before the
application is used with paying clients.

**This is a testing assignment, not an implementation assignment.** Do
not modify application source, change schemas, update dependencies,
alter production data, or commit/push anything. Report findings first.
The engineering owner will triage and implement fixes, then request
targeted retesting through this same document protocol.

Do not stop after the first bug. Continue through the test plan unless a
safety issue or environment failure makes further testing unsafe.

## 2. Read before testing

1.  Read the repository `README` and the relevant files under `docs/`.
2.  Read `TODO.md` if present.
3.  Inspect `package.json`, backend CLI help, configuration examples,
    and test scripts to understand the supported startup and test-data
    options.
4.  Read the existing backup/recovery, database integrity, security, and
    API documentation.
5.  Inspect the actual navigation and available screens in the running
    app. Do not assume that this list is exhaustive.
6.  Inspect which Ego Browser MCP tools are available in this VS Code
    session and use those tools for browser interaction. Do not invent
    tool names or claim browser actions that were not performed. If Ego
    Browser is unavailable, record that as a blocking environment issue
    and stop browser-specific claims. You may still perform non-browser
    static review, clearly labelled as such.

## 3. Safety rules (mandatory)

-   **Never point this test run at the real client database or real
    client folders.**
-   Use a dedicated isolated test profile with a temporary SQLite
    database and temporary client/template/export directories. Confirm
    the effective paths before launching the app.
-   Use synthetic names, addresses, phone numbers, email addresses, job
    descriptions, stock items, and document data only. Use obviously
    fictional values such as `TEST-CLIENT-001`.
-   Do not open, copy, upload, expose, or alter actual customer records.
-   Do not send real emails, SMS messages, payment requests, invoices to
    external recipients, or other external communications.
-   Do not connect to a live payment gateway, bank, accounting service,
    or production integration.
-   Do not run destructive actions against the real installation. Any
    archive, delete, restore, cancellation, payment, stock adjustment,
    or document-issue tests must be performed only in the isolated test
    profile.
-   Do not test real money movement. Use test records and mock/test mode
    only where the application explicitly supports it.
-   Do not weaken security controls, disable antivirus/firewall, change
    Cloudflare/DNS, or expose the test server to the LAN or internet.
-   Bind the test server to loopback only (`127.0.0.1`) unless the
    repository's documented test setup requires otherwise.
-   Do not print secrets, bearer tokens, private keys, customer data, or
    environment variable values into the report or screenshots. Redact
    them.
-   Do not run migrations or integrity scans against the live database.
    If the app unexpectedly starts with real data paths, stop it
    immediately and report the configuration mistake.
-   Do not delete the existing verified backup or any user data.
-   If a test could have irreversible external effects, mark it **NOT
    TESTED: safety boundary** and explain why.

## 4. Establish a clean test environment

First inspect the project's documented test/development startup
procedure. Prefer the documented mechanism for setting a separate data
root and isolated configuration.

Before launching: - Record the current Git branch and working-tree
status. - Do not stage, unstage, reset, checkout, stash, or commit
anything. - Preserve all pre-existing user modifications, including
staged changes. - Record the app version/commit if available. - Create a
unique test data root under a temporary directory, not under the live
user's AppData profile. - Confirm the database, client files, templates,
exports, and logs resolve inside that temporary root. - Use a dedicated
loopback port that is confirmed free. - Record the exact command used to
launch the test instance, with secrets redacted.

If the application does not support isolated paths safely, do not
improvise by copying or editing the live database. Stop and report the
blocker.

## 5. Test approach

Use this order:

### A. Startup and first impression

-   Launch the isolated application using the documented method.
-   Confirm the UI loads without blank screens, fatal errors, or
    unexpected redirects.
-   Check the browser console and failed network requests.
-   Check initial loading, empty states, first-run/default settings, and
    error messages.
-   Refresh the page and verify the application recovers correctly.
-   Open the app in a second tab and verify expected behaviour.
-   Verify the app does not accidentally expose desktop-only or API-only
    routes in the browser.

### B. Navigation and layout

-   Visit every visible navigation item and every accessible sub-view.
-   Check active navigation state, breadcrumbs, back navigation,
    modal/dialog open and close behaviour, and direct page refresh.
-   Check common desktop viewport and a narrow/mobile viewport.
-   Look for clipped controls, horizontal overflow, unreadable labels,
    overlapping dialogs, inaccessible buttons, and content hidden below
    the fold.
-   Verify loading, empty, success, and failure states where they can be
    safely triggered.

### C. Client management

Using synthetic clients: - Create a client with valid data. - Edit it
and verify saved values persist after navigation and refresh. - Search,
filter, sort, and open client details if available. - Test required
fields, invalid formats, whitespace-only values, long values, duplicate
identifiers, and boundary lengths. - Test cancel/back behaviour to
ensure unsaved edits are not silently saved. - Test archive/delete only
in the isolated profile and verify confirmation and recovery
behaviour. - Verify related jobs/documents remain correctly associated
with the client.

### D. Jobs / job cards

-   Create a job for a synthetic client.
-   Exercise all available job states and status transitions.
-   Add/edit notes, work descriptions, dates, labour, parts, and
    assignments where supported.
-   Verify required-field validation and date/number boundaries.
-   Confirm client association and generated job/document numbers.
-   Test duplicate submissions, rapid double-clicks, refresh after save,
    and navigation away with unsaved changes.
-   Verify a job cannot be linked to an invalid or unrelated record.
-   Confirm job history and status are consistent across screens.

### E. Quotations

-   Create a quotation for a synthetic client and job where the workflow
    permits.
-   Add, edit, remove, and reorder line items if supported.
-   Check quantity, unit price, discount, tax/VAT, totals, rounding, and
    zero/negative/large values.
-   Verify quotation numbering, status changes, revision behaviour, and
    client ownership.
-   Test conversion to the next supported document type only through the
    normal UI and only in the isolated profile.
-   Check that invalid or cross-client links are rejected.
-   Test approval-required actions: ensure the UI communicates that
    approval is pending and does not execute the action prematurely.

### F. Invoices and payments

-   Create an invoice using synthetic data.
-   Verify line items, totals, tax, due dates, document links, and
    invoice status.
-   Test payment recording only against test records and only if it does
    not contact an external payment provider.
-   Verify partial/full payment calculations, overpayment rejection or
    handling, duplicate payment prevention, and payment history.
-   Confirm invoices cannot be linked to invalid document types or
    another client's records.
-   Test issue/cancel/archive flows only in the isolated profile.
-   Never initiate a real transaction or external collection.

### G. Inventory and stock

-   Create synthetic stock items if supported.
-   Test stock intake, allocation, adjustments, quantities, units,
    prices, and low/zero stock states.
-   Check negative quantities, excessive values, duplicate SKUs, missing
    fields, and concurrent/double submission behaviour.
-   Verify stock-linked invoice charges cannot be silently lost through
    edit, client change, archive, delete, or cancellation.
-   Confirm high-impact operations enter the approval workflow where
    required.
-   Verify stock balances and transaction history agree after each
    operation.

### H. Approvals

-   Inspect the pending queue and history.
-   Trigger each safe approval-gated workflow using synthetic records.
-   Verify pending actions show enough context without leaking unrelated
    client data.
-   Test approve, reject, expired approval, stale target, duplicate
    decision, and attempted replay where safely possible.
-   Verify a rejected or expired action does not execute.
-   Verify an approved action executes exactly once and history records
    the outcome.
-   Verify interrupted/failed execution is clearly represented and does
    not silently claim success.
-   Do not bypass approval gates through direct API calls.

### I. Templates, exports, and generated documents

-   Inspect available templates and document preview/output.
-   Generate test documents using synthetic records.
-   Verify formatting, page breaks, totals, client details, dates,
    numbering, and filenames.
-   Check export paths remain within the isolated test root.
-   Verify generated files open and contain the expected synthetic data.
-   Test missing/invalid template handling.
-   Do not overwrite existing user templates or export files.

### J. Settings and configuration

-   Inspect all settings screens.
-   Verify settings save, persist after restart/refresh, and validate
    invalid values.
-   Check default values and reset/cancel behaviour.
-   Confirm secrets are masked and are not echoed into the UI, logs,
    browser console, or generated reports.
-   Do not change settings that affect the user's real installation.

### K. Backup, verify, restore, and integrity

-   Use only the isolated test profile.
-   Create a backup through the supported UI/CLI path.
-   Verify the backup using the application's verifier.
-   Restore to a new, empty, separate destination only.
-   Confirm restore refuses an existing destination and does not
    overwrite the source.
-   Run integrity checks against the isolated database.
-   Verify restored synthetic records and relationships.
-   Do not restore over the active profile or any real data.

### L. API and browser security observations

-   Observe normal browser API requests and responses.
-   Check that unauthenticated or invalid operations are rejected where
    authentication is required.
-   Check that user-facing errors do not expose stack traces, SQL,
    filesystem paths, secrets, or private data.
-   Check that the browser cannot reach API-only or administrative
    functions it should not access.
-   Do not attempt destructive security exploitation, brute force,
    external scanning, or tests against non-loopback hosts.
-   Record suspicious behaviour with exact route, status, and redacted
    evidence.

### M. Persistence and resilience

-   Refresh after create/update operations.
-   Close and reopen the test app if feasible.
-   Verify records remain consistent.
-   Test duplicate clicks, back/forward navigation, interrupted
    requests, and temporary validation failures.
-   Check whether the UI gives truthful success/error feedback.
-   Record any data that appears saved but disappears after refresh.

### N. Accessibility and usability

-   Navigate key workflows using keyboard only.
-   Check visible focus, logical tab order, labels, button names, dialog
    focus handling, and Escape behaviour.
-   Check form error messages are associated with fields.
-   Note confusing terminology, unclear status labels, missing
    confirmations, and unnecessarily long workflows.
-   Do not mark subjective preferences as bugs; label them as usability
    suggestions.

## 6. Evidence and defect quality

Every defect must include: - Unique ID: `JOB-UI-001`, `JOB-UI-002`,
etc. - Severity: `BLOCKER`, `CRITICAL`, `HIGH`, `MEDIUM`, `LOW`, or
`UX`. - Area/screen. - App version/commit and test environment. -
Preconditions and synthetic record identifiers. - Exact numbered
reproduction steps. - Expected result. - Actual result. - Whether it is
reproducible and how many attempts. - Browser console error or failed
network request, if relevant. - Screenshot/evidence path relative to the
repository or test evidence folder, if available. - Data impact and
workaround, if any. - Whether it appears to be a frontend, backend, API,
data-integrity, security, or documentation issue.

Severity guidance: - **BLOCKER:** app cannot start or core use is
impossible; unsafe data loss or external side effect. - **CRITICAL:**
serious data corruption, cross-client exposure, security bypass, or
irreversible incorrect operation. - **HIGH:** major workflow broken with
no reasonable workaround. - **MEDIUM:** important feature or validation
broken, but workaround exists. - **LOW:** minor defect or edge case. -
**UX:** usability improvement, not a functional defect.

Do not invent evidence. If you cannot verify a behaviour, mark it
`NOT VERIFIED` and explain what prevented verification.

## 7. Completion criteria

A test area is not `PASS` merely because its screen opened. Exercise the
main happy path, validation/error path, persistence, and relevant
safety/approval constraints.

For every test area record one of: - `PASS` - `FAIL` - `PARTIAL` -
`NOT TESTED` - `BLOCKED`

At the end: 1. Summarize the exact areas covered and not covered. 2.
List defects by severity. 3. List usability suggestions separately. 4.
Include browser console/network findings. 5. Include evidence paths. 6.
Record all commands used and confirm no real customer data was touched.
7. Record the final Git status and confirm no source files were modified
by the test agent. 8. Update `docs/AI_BROWSER_TEST_RESULTS.md`. 9.
Update the status section below in this handoff document. 10. Stop. Do
not fix bugs, commit, or push.

## 8. File-based agent communication protocol

This repository is the shared mailbox. Use these two files:

-   `docs/AI_BROWSER_TEST_HANDOFF.md` --- instructions and requests from
    the engineering owner.
-   `docs/AI_BROWSER_TEST_RESULTS.md` --- findings and completion report
    from the browser-testing agent.

### Status values

Set the handoff status to one of: - `READY_FOR_TEST` - `TESTING` -
`WAITING_FOR_ENGINEERING` - `READY_FOR_RETEST` - `RETESTING` -
`COMPLETE` - `BLOCKED`

### Rules for the testing agent

-   At the beginning, read the entire handoff and the latest results
    file.
-   Before testing, change status to `TESTING` and add a timestamp, app
    commit, and test environment.
-   After testing, write the complete report and change status to
    `WAITING_FOR_ENGINEERING`.
-   If the environment blocks testing, set `BLOCKED` and explain exactly
    why.
-   Do not continuously poll or spin waiting for another agent. Finish
    the run and leave the status for the other agent to discover.
-   When a new engineering request appears under **Engineering requests
    / retest scope**, read it and perform only the requested retests
    unless explicitly asked for a full rerun.
-   After retesting, append a new dated section to the results file.
    Never erase earlier findings or results.

### Rules for the engineering agent

-   Read the latest results file before making changes.
-   Preserve the original test report and evidence.
-   Add explicit retest requests below, including defect IDs, expected
    fixed behaviour, and any setup required.
-   Change status to `READY_FOR_RETEST` after fixes are ready.
-   Do not claim a defect is fixed until a retest report confirms it.
-   Once all agreed defects are verified, set status to `COMPLETE`.

## 9. Current handoff state

**Status:** `WAITING_FOR_ENGINEERING`\
**Requested run:** Full baseline browser acceptance test\
**Requested by:** Engineering owner\
**Testing agent:** VS Code AI using Ego Browser MCP\
**Results file:** `docs/AI_BROWSER_TEST_RESULTS.md`

### Engineering requests / retest scope

No targeted retests have been requested yet. Perform the full baseline
run described above.

### Notes for this run

-   Preserve all pre-existing staged and unstaged user changes.
-   The current branch is expected to be `go-backend`; verify it rather
    than assuming.
-   The test agent must not commit or push.
-   The previously verified live backup is not a test fixture. Do not
    modify or delete it.
-   The application has previously passed frontend typecheck, 56 CI
    tests, web build, desktop build, and Go backend tests. Treat these
    as historical checkpoints, not proof that browser workflows pass
    today.
-   Lazy-loaded frontend chunks were not individually verified during
    the earlier runtime smoke test. Include explicit checks that all
    lazily loaded views load successfully when navigated to.
