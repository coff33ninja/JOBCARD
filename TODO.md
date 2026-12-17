# JOBCARD Production Readiness Roadmap

This is the working delivery checklist for taking JOBCARD from active development to dependable software for real client records and day-to-day business operations.

**Working rule:** a feature is not complete because its code exists or its unit tests pass. Completion requires verified behaviour, failure-path coverage, documentation, and a clean upgrade/recovery story where relevant.

## Stage 1: Security and data integrity

- [x] Stop MCP write audit entries from persisting raw tool arguments or raw error messages.
- [x] Add regression tests proving client contact details, addresses, notes, and validation payloads are not written to MCP audit details.
- [x] Implement app-mediated approval for consequential MCP actions: requests are persisted in SQLite, reviewed in the JobCard Approvals screen, and executed only after an explicit app decision.
- [x] Bind approval to a 192-bit random request ID, exact stored parameters, a 15-minute expiry, and a fingerprinted snapshot of the affected record. Reject execution if the target record changes after approval.
- [x] Enforce one-time atomic claiming so concurrent MCP callers cannot execute the same approval twice; record success/failure and keep interrupted requests non-replayable.
- [x] Show recent approval decisions and in-flight execution states in JobCard, with an explicit warning that `executing` requests may have committed and must never be replayed automatically.
- [x] Add a manual reconciliation outcome for interrupted requests after the user inspects the affected records and audit history. Core, API, UI, audit, migration, concurrency and isolated browser persistence evidence passed on 2026-12-16.
- [x] Review every MCP write tool and classify risk: reversible, sensitive, financial, externally consequential, or destructive. A regression test requires every Write-marked tool to appear in the risk register.
- [x] Verify audit coverage and audit failure behaviour for both HTTP API and MCP writes, including resource-ID redaction, panic recording, duplicate-check exclusion, and non-blocking audit-storage failure. Pending and approved approval expiry transitions now update state and append their audit event in one transaction, with rollback tests for audit insertion failures and a repeated concurrent-reader test proving only one expiry event is written.
- [x] Enforce same-client and type-safe links between job cards, quotations and invoices; prevent client changes that would break inbound/outbound links; revalidate before issue, conversion and replacement.
- [x] Protect stock-linked invoices from losing their allocation charges: block line replacement, client reassignment, archiving, deletion and cancellation while stock allocations remain attached.
- [x] Add a non-destructive integrity scan for SQLite foreign keys, document links, duplicate quotation conversions, payment ownership, stock invoice links, and stock allocation bounds; include CLI reporting and regression tests.
- [x] Run the integrity scan against the configured KUSANAGI installation after a verified pre-scan backup; the 2026-12-16 scan reported zero findings. Evidence is recorded in docs/database-integrity.md.
- [ ] Review older database schemas and add database-level constraints only where upgrade compatibility and legacy data permit. Migrations v2-v7 now add payment integrity/idempotency, stock intake/allocation idempotency, stock integrity, and document-relationship triggers. Migration v13 adds insert/update guards for blank client names and unsupported document types without rewriting legacy rows; the integrity scanner reports those legacy values for review. Synthetic upgrade tests verify legacy payment, intake, allocation, relationship and base-record values are not rewritten. Other tables and older legacy releases still require review.
- [ ] Complete the SQLite constraints, transaction-boundary and crash-consistency audit. WAL mode, foreign-key enforcement, 5-second busy timeout, FULL synchronous durability, and cross-process concurrent invoice numbering have regression coverage; isolated rollback tests cover document issue/number assignment, payment/invoice update, quotation conversion, replacement issuance, stock intake, stock allocation, service-catalogue price-history failure, and approval create/decision/claim/finish audit failures. A new Windows subprocess test verifies WAL recovery after abrupt process termination for both committed and uncommitted multi-table transactions (10 repeated runs passed, 2026-12-16). This is not power-loss or hardware-failure evidence. Full audit remains open; see docs/security/sqlite-crash-recovery.md.
- [x] Add a consistent SQLite snapshot backup with WAL-safe VACUUM INTO, configured data/client/template folders, SHA-256 manifest, archive verification, SQLite integrity checks, and a CLI backup/verify path. Focused tests pass.
- [x] Implement verified restore into a separate, previously nonexistent destination: staged extraction, per-file SHA-256 rechecks, SQLite integrity and foreign-key checks, path-overlap refusal, and no modification of the original installation. Unit tests cover round-trip, existing/overlapping destinations, and corrupt archives.
- [ ] Complete installed-app acceptance for scheduled backup/retention and backup status in Settings. Backend manager, API endpoints, Settings controls, persisted status, verified-archive retention, startup scheduling, one-hour failure retry, path safety checks and synthetic tests are implemented. A fresh Windows executable passed isolated API/manual-backup, independent CLI verification, restart-triggered startup backup and one-archive retention checks; visual browser walkthrough and installed desktop UI acceptance remain open. See docs/backup-and-recovery.md.
- [x] Apply owner-only Unix permissions to data/client directories, SQLite database, client exports, register spreadsheets, config directory and application logs; permission regression tests added.
- [x] Validate Windows ACLs for the configured default data/config paths and custom client/template paths on KUSANAGI. The inspected default tree is limited to the current account, Administrators and SYSTEM; custom client/template trees grant access only to the current account. Evidence and scope limitations (cloud-provider sharing was not inspected) are recorded in docs/security/filesystem-permissions.md, 2026-12-16.
- [x] Enforce localhost-first binding, Host/Origin checks, bearer-token validation, TLS for non-loopback listeners, and API-only remote mode so build-time frontend tokens cannot expose the remote API.
- [x] Run a live KUSANAGI TLS/API-only acceptance test: TLS handshake, unauthenticated 401, authenticated 200, and no browser UI at /; evidence recorded in docs/security/remote-api-acceptance.md.
- [ ] Complete production-CA certificate validation from a second physical client, review firewall/DNS/renewal, and finish secure token provisioning/storage.

## Stage 2: Business workflow completeness

- [ ] Walk through client creation, duplicate detection, editing, archiving, and restoration.
- [ ] Walk through job-card intake, diagnostics, authorization, work completion, and document export.
- [ ] Walk through quotation creation, revision history, acceptance, expiry, decline, and conversion to invoice.
- [ ] Complete the installed UI walkthrough for invoice issue, payment recording, partial payment, overpayment rejection, cancellation, and outstanding balances. The real HTTP API + SQLite integration test now covers issue, overpayment rejection without mutation, partial and final payments, persisted payment references/balances, and refusal to cancel a paid invoice; UI acceptance remains open.
- [ ] Verify numbering is unique, permanent, sequential where intended, and safe under concurrent issuance.
- [ ] Verify stock purchase/on-hand intake, supplier details, courier allocation, markup, reservation/allocation, invoice charging, and reversal/error cases.
- [ ] Finish and verify the service catalogue selection experience across quotation, invoice, and job-card workflows.
- [ ] Verify contracts and payment-proof workflows against the design documents; do not present proposals as implemented features.
- [ ] Verify supplier and courier workflows against the design documents; do not present proposals as implemented features.
- [ ] Define and test edge cases for tax, rounding, discounts, deposits, refunds/adjustments, and date boundaries.

## Stage 3: User experience and accessibility

- [ ] Perform an end-to-end UI walkthrough at desktop, tablet, and narrow/mobile widths.
- [ ] Ensure every visible control has a real action, useful validation, loading state, and failure feedback. Client name validation now visibly reports blank/whitespace input inline with an accessible alert; the broader control audit remains open.
- [ ] Check keyboard navigation, focus handling, labels, contrast, and accessible status announcements.
- [x] Verify the selected client is preserved when creating a new document from that client's view; the navigation callback now passes the client ID into the editor, and the rebuilt desktop executable passed exact-ID browser retests.
- [ ] Review empty states, search/filter behaviour, destructive-action messaging, and recovery from interrupted editing. This slice also corrected quotation preview stamps for sent/converted states and removed raw internal document IDs from related-document labels; the full review remains open.
- [x] Verify synthetic quotation and invoice DOCX/PDF exports structurally: generated files, DOCX package/content and PDF signatures validated on 2026-12-16.
- [ ] Review document templates and generated DOCX/PDF output visually with realistic sample data.

## Stage 4: Engineering and production reliability

- [x] Introduce an ordered, versioned SQLite migration ledger and transactional baseline migration. Tests cover idempotence, ledger validation, rollback on migration-record failure, selected legacy-column upgrades, and a synthetic fixture matching the original initial Go release schema with client/invoice/payment/settings preservation, safe new-column defaults, SQLite integrity/foreign-key checks, and reopen idempotence. Evidence: docs/security/database-migrations.md. Installed-app upgrade/rollback acceptance remains open in Stage 5.
- [x] Add representative integration tests against the real Go HTTP API and SQLite, including client archive/restore and duplicate detection, document archive/revision/replacement lifecycle, invoice issue/payment/overpayment/cancellation, stock intake/allocation, approvals, follow-up, service selection, security and audit middleware. The invoice payment API test was added in this project slice; broader business acceptance remains in Stage 2.
- [ ] Add tests for concurrent requests, duplicate submissions, interrupted writes, and idempotency where appropriate. Existing coverage includes cross-process concurrent invoice numbering, atomic concurrent approval claiming, failure-injection rollback tests, SQLite process-termination recovery, a repeated synthetic disk-full payment/invoice rollback-and-recovery test, payment idempotency across retries, concurrent requests, service restart, HTTP API and frontend contract, stock-intake and stock-allocation idempotency across retries/concurrency/restart/API/mock, and replacement-quotation plus quotation-conversion retry safety with database triggers and concurrent service tests. Client and draft creation now accept Idempotency-Key, atomically store request fingerprints and resource IDs, return the same resource for matching retries, reject changed-payload key reuse, and retain tombstones independently of resource deletion. Main UI flows generate and retain stable keys across uncertain retries. Service/API tests cover concurrent requests and restart. Issued quotation revisions now accept an Idempotency-Key and persist the original result snapshot atomically with the revision history; matching retries do not append duplicate history. Remaining write endpoints still need operation-specific idempotency review.
- [ ] Improve structured logging and diagnostics while ensuring logs never expose client PII, payment details, or secrets. API/internal, audit, MCP, export and backup-status persistence failures now record safe event names and error types rather than raw error strings; template-renderer details are removed from API errors. Full structured-logging and CLI log review remains open.
- [ ] Review error handling so internal details are retained only in safe developer diagnostics and never leaked to clients.
- [ ] Review dependency health, update policy, build reproducibility, and software supply-chain risks.
- [ ] Address frontend bundle size and lazy-load suitable routes/features.
- [ ] Reconcile README, API docs, operational docs, and feature claims with the actual implementation.

## Stage 5: Installation, upgrades, and recovery

- [ ] Test a clean installation on a fresh supported Windows environment.
- [ ] Test upgrade from the previous release while preserving database, settings, templates, and client files.
- [ ] Test rollback after a failed upgrade and confirm database compatibility expectations.
- [ ] Verify desktop packaging, data-directory selection, permissions, and first-run setup.
- [ ] Verify backup/restore from the installed application, not only from developer tooling.
- [ ] Provide clear diagnostics, support bundle guidance, and safe data export procedures.

## Stage 6: Real-world acceptance

- [ ] Build a realistic test business with multiple clients, devices, quotations, invoices, payments, stock, and archived records.
- [ ] Run complete workflows from first contact through job completion and payment.
- [ ] Exercise invalid input, network interruption, application restart, disk-full, backup failure, and restore scenarios.
- [ ] Confirm generated documents are correct, readable, consistently branded, and suitable to send to clients.
- [ ] Complete a security and privacy review before storing real client information.
- [ ] Complete a release checklist and record known limitations before first production use.

## Current delivery checkpoint

- Branch: go-backend
- Last published baseline: 067e628 (migration v14 is being validated in the current working tree).
- Current focus: Stage 1 SQLite integrity and transaction-boundary audit, plus installed backup acceptance. Interrupted approval reconciliation is implemented, independently reviewed and covered by synthetic browser evidence. Isolated rollback coverage includes payment/document, quotation/replacement, stock intake/allocation, service-catalogue import and approval claim/finish audit boundaries. A synthetic initial-release database upgrade test now verifies business-data preservation, safe defaults, foreign-key/integrity checks and reopen idempotence; migration-ledger names are validated against the immutable registry and tampered names are rejected. Migration version 2 adds payment-integrity triggers, version 3 adds payment idempotency, version 4 adds stock-intake idempotency, version 5 adds stock-allocation idempotency, and version 6 adds stock-integrity triggers, and version 7 adds document-relationship triggers; all preserve historical records. Payment, stock-intake, stock-allocation, replacement-quotation, quotation-conversion, issue-document, draft-creation and client-creation retries are protected across their applicable API/service/database boundaries; payment and stock retry paths also cover concurrent requests and service restarts. Migration v8 prevents duplicate active replacement drafts, returns the existing draft on retry, and has 50-run concurrent service coverage. Migration v9 prevents multiple invoices linked to one quotation and returns the original invoice on repeated/concurrent conversion; migration v10 stores document-creation idempotency keys/fingerprints and keeps tombstones after draft deletion; migration v11 adds the equivalent client-creation retry ledger; migration v12 stores quotation-revision request fingerprints and result snapshots so retries cannot append duplicate revision history; migration v13 adds safe base-record validation triggers and v14 rejects negative document monetary values while preserving existing legacy rows. The idempotency migrations are covered by migration, service, API and frontend contract tests, and the v13-v14 guards have direct-SQL and legacy-preservation coverage. Migration v6 now blocks new stock quantity/courier over-allocation, mismatched invoice/client links, mutation/deletion of allocation history, and deletion or reassignment of linked invoices while leaving legacy rows untouched. Migration v7 enforces job-card, quotation and revision link types/client ownership and protects referenced documents from deletion or reassignment; seed loading now applies relationships after inserting all documents. The backup manager now exposes a waitable shutdown so scheduled backup work cannot outlive application shutdown or test fixtures. Backup status persistence failures now surface through the API/status model and safe logs, with a regression test. Migration v14 adds document monetary guards for negative tax, subtotal, total and deposit values while preserving legacy rows; synthetic migration and scanner tests cover detection, rejection of new invalid writes, and valid repair. The SQLite process-crash and disk-full rollback tests each passed 10 repeated runs on Windows. Legacy constraints beyond the reviewed areas, full transaction-boundary audit, installed backup UI acceptance, and production-CA/second-client remote acceptance remain open.
- Do not mark a checklist item complete without test evidence or a documented manual verification result.
