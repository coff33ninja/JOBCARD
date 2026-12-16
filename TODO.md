# JOBCARD Production Readiness Roadmap

This is the working delivery checklist for taking JOBCARD from active development to dependable software for real client records and day-to-day business operations.

**Working rule:** a feature is not complete because its code exists or its unit tests pass. Completion requires verified behaviour, failure-path coverage, documentation, and a clean upgrade/recovery story where relevant.

## Stage 1: Security and data integrity

- [x] Stop MCP write audit entries from persisting raw tool arguments or raw error messages.
- [x] Add regression tests proving client contact details, addresses, notes, and validation payloads are not written to MCP audit details.
- [ ] Implement a trustworthy app-mediated approval boundary for high-impact MCP actions. Approval must be tied to the exact action, target and consequential values, not a free-form boolean supplied by the model.
- [x] Contain the unsafe MCP confirmation gap: approval-gated MCP operations now fail closed with HUMAN_APPROVAL_REQUIRED, and regression tests verify confirm=true cannot issue, delete, allocate stock or record payments. This is a temporary safety control, not the final approval workflow.
- [ ] Review every MCP write tool and classify risk: reversible, sensitive, financial, externally consequential, or destructive.
- [ ] Verify audit coverage and audit failure behaviour for both HTTP API and MCP writes.
- [ ] Verify document relationship integrity: linked job cards, quotations, invoices, clients, revisions, and stock allocations must not cross-link incorrectly.
- [ ] Review SQLite constraints, transaction boundaries, concurrent writes, and crash consistency.
- [ ] Test a complete backup and restore, including SQLite WAL state, attachments/exports, configuration, and interrupted backup scenarios.
- [ ] Add an automated backup/retention strategy with integrity verification and clear restore instructions.
- [ ] Review Windows and Unix filesystem permissions for database, backups, client folders, exports, and secrets.
- [ ] Review API authentication, token provisioning, network binding, CORS, and secret exposure in built frontend assets.

## Stage 2: Business workflow completeness

- [ ] Walk through client creation, duplicate detection, editing, archiving, and restoration.
- [ ] Walk through job-card intake, diagnostics, authorization, work completion, and document export.
- [ ] Walk through quotation creation, revision history, acceptance, expiry, decline, and conversion to invoice.
- [ ] Walk through invoice issue, payment recording, partial payment, overpayment rejection, cancellation, and outstanding balances.
- [ ] Verify numbering is unique, permanent, sequential where intended, and safe under concurrent issuance.
- [ ] Verify stock purchase/on-hand intake, supplier details, courier allocation, markup, reservation/allocation, invoice charging, and reversal/error cases.
- [ ] Finish and verify the service catalogue selection experience across quotation, invoice, and job-card workflows.
- [ ] Verify contracts and payment-proof workflows against the design documents; do not present proposals as implemented features.
- [ ] Verify supplier and courier workflows against the design documents; do not present proposals as implemented features.
- [ ] Define and test edge cases for tax, rounding, discounts, deposits, refunds/adjustments, and date boundaries.

## Stage 3: User experience and accessibility

- [ ] Perform an end-to-end UI walkthrough at desktop, tablet, and narrow/mobile widths.
- [ ] Ensure every visible control has a real action, useful validation, loading state, and failure feedback.
- [ ] Check keyboard navigation, focus handling, labels, contrast, and accessible status announcements.
- [ ] Make client/document context explicit throughout navigation to prevent accidental cross-client work.
- [ ] Review empty states, search/filter behaviour, destructive-action messaging, and recovery from interrupted editing.
- [ ] Review document templates and generated DOCX/PDF output visually with realistic sample data.

## Stage 4: Engineering and production reliability

- [ ] Introduce explicit, ordered, versioned database migrations with upgrade tests from representative older databases.
- [ ] Add integration tests against the real Go API and SQLite rather than relying only on frontend mocks.
- [ ] Add tests for concurrent requests, duplicate submissions, interrupted writes, and idempotency where appropriate.
- [ ] Improve structured logging and diagnostics while ensuring logs never expose client PII, payment details, or secrets.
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
- Last published baseline: 5025a2f
- Current focus: Stage 1, design and implement the real app-mediated MCP approval workflow. The MCP safety block is temporary and must remain until that workflow is tested.
- Do not mark a checklist item complete without test evidence or a documented manual verification result.
