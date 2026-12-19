# JobCard MCP server

`jobcard.exe --mcp` speaks the Model Context Protocol over stdin/stdout, so Claude Desktop (or any MCP client) can work with the same database as the UI. It is a thin layer over the same code the HTTP API uses: one operation, one rule set.

## Register it in Claude Desktop

Add to `claude_desktop_config.json`. The MCP process reads the same remembered folders as the tray app from `%APPDATA%\JobCardLauncher\config.json`, so it sees the same database and templates:

```json
{
  "mcpServers": {
    "jobcard": {
      "command": "E:\\SCRIPTS\\Operations\\JOBCARD\\JOBCARD\\backend\\jobcard.exe",
      "args": ["--mcp"]
    }
  }
}
```

Restart Claude Desktop. Logs are written to `%APPDATA%\JobCardLauncher\jobcard.log`; stdout carries only JSON-RPC. The HTTP server and the MCP process can run at the same time (SQLite WAL, immediate transactions).

## Tools

Names match `mcpTool` in `src/api/endpoints.ts`. Money is always integer cents; the server computes totals.

`create_draft` accepts either an existing `clientId` or `newClient` details (`name` required; `contact`, `phone`, `email`, `address`, and `notes` optional). It creates the new client and draft in one database transaction, so an invalid draft does not leave an orphan client. The in-app editor also supports adding a client from its document form using “+ New Client”.

`create_draft` and `update_draft` support the same report fields as the editor: `intakeItems` (`label`, `value`), `diagnosticSections` (`title`, `status`, `details`), `authorization` (`technicianSignature`, `technicianDate`, `clientSignature`, `clientDate`), and the optional `lines[].detail`. When updating, send complete replacement arrays and a complete authorization object. `get_document` returns these fields, and `export_document` includes them using the built-in template or matching placeholders in a custom template.

Both draft tools also accept `lines[].discountBasisPoints` and `documentDiscountBasisPoints` from 0 to 10000 (100 = 1%). Discounts are applied to line gross amounts first, then to the remaining document subtotal, and reduce the VAT base. Discount amounts and all totals are server-calculated. See `docs/financial-discounts.md`.

Example:

```json
{
  "type": "invoice",
  "reference": "Example laptop repair",
  "idempotencyKey": "example-draft-create-001",
  "newClient": {
    "name": "Example Client",
    "phone": "000 000 0000",
    "email": "client@example.test"
  },
  "lines": [
    { "description": "Replacement part", "detail": "Example specification", "qty": 1, "unitPriceCents": 100000 }
  ]
}
```

| Tool | What it does | JobCard app approval |
|---|---|---|
| `list_clients`, `list_archived_clients`, `list_documents`, `list_archived_documents`, `get_document` | Read clients and documents | no |
| `find_duplicate_clients` | Check active and archived clients for possible duplicates | no |
| `create_client`, `update_client`, `archive_client`, `restore_client` | Create, edit, archive or restore client records | no |
| `create_draft`, `update_draft`, `add_services` | Create or edit unissued drafts and add catalogue services | no |
| `create_replacement_quotation` | Create a replacement draft from an open issued quotation | no; issuing the replacement requires approval |
| `archive_draft`, `restore_draft`, `delete_draft` | Archive, restore or permanently delete an eligible draft | **yes** |
| `update_quotation_revision` | Revise an open issued quotation while preserving its previous version | **yes** |
| `issue_document` | Assign the permanent number and lock the document | **yes** |
| `add_payment` | Record a payment against an issued invoice; payments cannot be deleted | **yes** |
| `reverse_payment` | Refund part or all of one recorded invoice payment; refund history is permanent | **yes** |
| `convert_quotation` | Create a draft invoice and mark the source quotation converted | **yes** |
| `update_status` | Accept/decline, update job-card progress, or cancel | only when cancelling |
| `set_follow_up` | Set or clear a reminder date on an issued invoice | no |
| `create_stock_intake`, `allocate_stock` | Record received stock or allocate stock to a client | **yes** |
| `list_stock_items`, `list_services`, `list_quotation_revisions` | Read inventory, service catalogue and saved quotation revisions | no |
| `export_document`, `export_register_spreadsheet` | Generate document or register files | no |
| `reveal_folder` | Open a document's client folder in Explorer | no |
| `get_dashboard`, `get_settings`, `get_storage`, `get_capabilities`, `get_audit_log` | Read-only application information | no |
| `execute_approved_action` | Consume and execute one previously approved request | **requires an existing app approval** |

## Safety design

- **App-mediated approval.** Consequential actions first create a persisted approval request containing the exact action payload and a fingerprinted snapshot of the affected record. The user reviews it in JobCard → Approvals. Only then may `execute_approved_action` consume the returned approval ID. Requests expire after 15 minutes, can be claimed once, and are rejected if the target record changes after approval. `confirm=true` or a chat message is never sufficient approval.
- **No settings access.** Business and bank details can be read but not changed over MCP (`update_settings` is deliberately not exposed). Change them in the app.
- **No permanent client deletes.** Archiving hides a client from active lists and new documents; existing documents stay linked, and `restore_client` reverses the archive.
- **Document lifecycle.** Archive keeps unissued drafts available in `list_archived_documents`; restoration returns them to the active register. Permanent draft deletion is blocked when another document or a payment references it. Issued documents cannot be deleted.
- **Quotation revisions.** `create_replacement_quotation` copies an open issued quotation into a linked draft. The source remains open until the replacement is issued; issuing it marks the source cancelled but retains it for reference. `update_quotation_revision` changes an open issued quotation in place only after explicit approval and saves the previous version, available through `list_quotation_revisions`.
- **Audit log.** Writes through MCP and POST/PUT/DELETE API operations are recorded with time, source, action and safe redacted details. Raw tool arguments and client contact/address/note values are not copied into audit details. Approval expiry transitions are audited in the same SQLite transaction as the status change. Ask for `get_audit_log` to review activity.
- **Errors are readable.** Failures come back as `{"error":{"code","message","fields"}}` so the model can correct itself.


## Retry-safe writes

Retry-sensitive MCP writes require an idempotencyKey (8-128 ASCII letters, digits, or . _ : -). If a tool response is uncertain, resend the exact same arguments with the same key. A matching request replays the original result; reusing the key with changed arguments returns IDEMPOTENCY_KEY_REUSED and does not create another business record or ledger entry.

This applies to create_client, create_draft (the key covers both the draft and nested newClient transaction), add_services, stock intake/allocation, quotation revisions, payments and reversals, and every approval-producing action. Approval requests have their own durable ledger: repeating an identical approval request returns the same approval ID and current status, even if it has already been decided or executed. A changed payload with the same key is rejected.

execute_approved_action is a one-shot state transition. If its response is uncertain, inspect the approval status and business ledger before requesting another action. A rejected or expired approval needs a new idempotencyKey for a new request. Do not reuse a key for a different operation. Detailed evidence: docs/mcp-idempotency-audit-20261219.md.
