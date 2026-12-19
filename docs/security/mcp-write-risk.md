# MCP write-tool risk classification

This register records the current risk treatment for every MCP tool that can mutate business data, create files, or trigger a local side effect. All tools marked `Write: true` are audited by the MCP dispatcher. The dispatcher stores the tool name and a safe outcome code only, never the raw arguments or error text.

## App-approved actions

These actions create an immutable pending request. The JobCard user must inspect the request and target snapshot in **Approvals** before the MCP client can execute it. Approval is one-time, expires after 15 minutes, and is invalidated if the affected record or inventory snapshot changes.

| Tool | Risk | Reason |
|---|---|---|
| `create_stock_intake` | Inventory / financial | Adds stock quantities, supplier information, purchase costs and courier allocation. |
| `allocate_stock` | Inventory / financial | Reduces available stock and allocates cost to a client's draft invoice. |
| `issue_document` | Externally consequential | Assigns a permanent JC/QUO/INV number and locks the document. |
| `add_payment` | Financial / irreversible | Records a payment that cannot be deleted. |
| `reverse_payment` | Financial / irreversible | Records a partial or full refund against one original payment; refunds are append-only and require explicit app approval. |
| `convert_quotation` | Financial / workflow | Creates an invoice and changes the quotation's lifecycle state. |
| `update_status` to `cancelled` | Destructive / externally consequential | Cancels an issued business document. Other allowed status changes remain ordinary audited writes. |
| `update_quotation_revision` | Financial / externally consequential | Changes an issued quotation while preserving revision history. |
| `delete_draft` | Destructive | Permanently removes an unissued draft when relationship rules permit it. |
| `execute_approved_action` | Approval capability | Atomically consumes an app-approved request and executes its frozen operation once. |
| `archive_draft`, `restore_draft` | Workflow / reversible | Moves drafts between active and archived registers. |

## Ordinary audited writes

These operations remain available to MCP without a separate approval, but are marked `Write: true` and receive an audit entry.

| Tool | Risk | Treatment |
|---|---|---|
| `create_client`, `update_client` | Sensitive personal/business data | Audited; request and validation errors are not copied into audit details. |
| `archive_client`, `restore_client` | Reversible workflow | Audited; source documents remain linked. |
| `create_draft`, `update_draft` | Reversible business data | Audited; permanent numbering is not assigned until approval-gated issue. |
| `create_replacement_quotation` | Workflow / reversible draft creation | Audited; source quotation remains open until the replacement is issued. |
| `set_follow_up` | Reminder metadata | Audited. |
| `add_services` | Draft content / pricing | Audited; does not issue a document or record payment. |
| `export_document`, `export_register_spreadsheet` | File creation / data export | Audited; generated files may contain client and financial information. |
| `reveal_folder` | Sensitive local side effect | Audited; opens the client folder in Windows Explorer. |

## Read-only tools

Client/document/stock listings, duplicate checks, document retrieval, quotation revision retrieval, service catalogue retrieval, dashboard/settings/storage/capability reads and audit-log retrieval are read-only. They do not receive the write-audit flag.

## Audit behaviour

- MCP write auditing records the tool name and `succeeded` or `failed` plus a stable application error code where available.
- HTTP write auditing records a normalized route template and response status. Resource IDs and unknown path segments are never persisted.
- The duplicate-client check is a POST used only for lookup and is deliberately excluded from write auditing.
- Handler panics are recorded as status 500 without storing panic values.
- Audit persistence is best-effort and non-blocking: if the audit insert fails, the application logs a safe database error and does not pretend the audit entry exists. Business operations are not rolled back solely because the audit table could not accept an entry.

## Review triggers

Revisit this classification whenever a new MCP tool is added, an existing tool gains a side effect, or a service method changes its transaction/reversibility characteristics. Tests should verify the write flag, approval boundary where applicable, and privacy-safe audit output.


## Retry and approval request idempotency

Retry-sensitive write tools and all app-approved action requests require a stable idempotencyKey. The durable action-approval ledger replays the original approval ID/status for the same action/key/payload and rejects changed-payload reuse. The underlying payment, stock and quotation operations also receive the same key during execution, so approval retries cannot duplicate their business ledger effects.
