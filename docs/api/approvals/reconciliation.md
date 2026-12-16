# POST /approvals/{id}/reconciliation

Record an operator-reviewed reconciliation outcome for an interrupted approval in `executing` state.

## ApiClient method
`reconcileActionApproval`

## MCP tool
`application-only` — this endpoint is not executable by MCP callers.

## Request
Path parameter:
- `id` (string, required): opaque approval request ID.

JSON body:
- `outcome` (string, required): `confirmed_executed` or `confirmed_not_executed`.
- `explanation` (string, required): operator inspection finding, 1–1000 characters.

## Response
- Status: `200 OK`
- Type: `ActionApproval`
- The original approval status remains `executing`; reconciliation is exposed in the `reconciliation` field.

## Errors
| Status | Code | Condition |
|---|---|---|
| 400 | `VALIDATION_FAILED` | Invalid outcome or missing/oversized explanation |
| 409 | `APPROVAL_NOT_RECONCILABLE` | Request is not exactly in `executing` state |
| 409 | `APPROVAL_ALREADY_RECONCILED` | The request has already been reconciled |
| 401 | `UNAUTHORIZED` | Configured bearer token is missing or invalid |
| 403 | `FORBIDDEN_ORIGIN` | Browser request originated from a disallowed site |

## Rules and side effects
- Reconciliation records a human inspection outcome only; it never executes or retries the original action.
- It changes no business document, payment, stock, draft or approval status.
- Only `executing` requests can be reconciled; pending, approved, rejected, expired, executed and failed requests are rejected.
- The reconciliation is append-only and persisted separately from the immutable approval payload and target snapshot.
- Reconciliation survives app restart and appears in approval history.

## Example
`POST /api/v1/approvals/apr-{opaque-id}/reconciliation`

```json
{
  "outcome": "confirmed_executed",
  "explanation": "The invoice and audit history confirm the approved payment committed before the process interrupted."
}
```

## Used by
JobCard > Approvals > interrupted request reconciliation.
