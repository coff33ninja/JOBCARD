# MCP write idempotency audit (2026-12-19)

## Why this audit is separate

MCP tools call core services directly. They do not pass through the HTTP handlers that now require Idempotency-Key. The MCP boundary therefore needed its own schema, execution and approval-request checks.

## Direct write tools

| Tool | Retry protection |
|---|---|
| create_client | Requires idempotencyKey; client row, creation audit and client creation ledger commit atomically. |
| create_draft with existing clientId | Requires idempotencyKey; draft creation ledger replays the original document. |
| create_draft with newClient | Requires one idempotencyKey for the composite operation. The normalized fingerprint includes both draft and new-client details; client and draft are created in one transaction and the document creation ledger prevents a duplicate client or document. |
| add_services | Already required a key; the catalogue usage ledger and document line append replay together. |

## Approval request creation

Every tool that creates an app approval now requires idempotencyKey:

- issue_document
- archive_draft, restore_draft and delete_draft
- update_status (including cancellation approval)
- convert_quotation
- update_quotation_revision
- add_payment and reverse_payment
- create_stock_intake and allocate_stock

The action_approval_idempotency table is keyed by action and idempotency key. It stores a normalized request fingerprint and the approval ID in the same transaction as the approval row and audit event.

- Identical retry returns the same approval ID and its current status, whether pending, approved, rejected, expired or executed.
- Changed action/target/payload with the same key returns HTTP-independent MCP error IDEMPOTENCY_KEY_REUSED; no second approval row is created.
- A rejected or expired request needs a new key for a genuinely new approval.
- The approval payload is frozen and the target snapshot is still checked when the app user approves/executes it.

## Approved action execution

The key is explicitly restored from the frozen JSON payload into core inputs whose internal IdempotencyKey fields are excluded from JSON decoding:

- add_payment -> PaymentInput.IdempotencyKey
- create_stock_intake -> StockIntakeInput.IdempotencyKey
- allocate_stock -> AllocateStockWithIdempotency
- update_quotation_revision -> DraftInput.IdempotencyKey

reverse_payment and add_services already preserve their keys.

This closes the uncertain window between a business ledger commit and approval completion. The approval itself can only be claimed/executed once; the underlying operation also recognizes the same key if it is replayed during recovery.

## Tests

- TestCreateDraftWithClientIdempotencyIsAtomicAndReplaySafe: matching composite replay, changed client payload conflict, one client/document/ledger row, deleted-target tombstone.
- TestActionApprovalRequestIdempotencyReplaysOriginalApproval: same key returns original approval after decision; changed payload conflicts; only one approval and ledger row.
- TestMCPCreateClientAndDraftReplayWithStableKeys: direct client create and composite draft/newClient replay.
- TestMCPApprovalRequestIdempotencyReturnsSameApproval: duplicate payment approval request returns the same approval ID; changed amount conflicts.
- TestStockToolsIntakeListAndAssignInventory: stock intake and allocation keys survive approval execution; replaying the underlying operations does not duplicate quantity movements.
- TestDraftThenConfirmedIssueAndPayment: payment key survives approval execution and replay returns the same payment.
- TestMCPApprovedQuotationRevisionPreservesIdempotencyKey: revision key survives approval execution and replay does not add a second history row.
- TestToolsListMatchesRegistryAndHidesSettingsWrite: all retry-sensitive and approval-producing tool schemas require idempotencyKey.

## Operational rules

- Reuse a key only for an identical request and only when retrying an uncertain outcome.
- Do not invent a new key merely because the tool response was lost. First retry the same payload/key or inspect the approval and business ledger.
- Use a new key for a new business action after a prior request was rejected or expired.
- execute_approved_action remains a one-shot claim. Inspect approval status and the target business ledger after an uncertain execution response before asking for another approval.

The approval request ledger also has SQLite BEFORE UPDATE and BEFORE DELETE guards. The core tests verify both mutations are rejected and eight concurrent identical requests converge on one approval ID and one ledger row.

## v56 executable/schema smoke

- Candidate: C:\Temp\jobcard-v56.exe, 27,516,416 bytes.
- SHA-256: 0E1986216A0C752C6D6EA69083B1E3372147D0F7324D575DF472DDB0CA1FD341.
- Fresh isolated server started on 127.0.0.1:18160 and served HTTP 200.
- Missing HTTP Idempotency-Key returned 400; a keyed client create returned 201 and its identical retry returned 201 with the same client ID.
- Fresh SQLite schema contains action_approval_idempotency and both immutable update/delete triggers.
- PRAGMA integrity_check returned ok; foreign_key_check returned zero rows.
- The isolated server stopped and port 18160 closed. Public v49 and the Cloudflare Tunnel were not changed.
