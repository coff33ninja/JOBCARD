# API error handling and information-disclosure review (2026-12-19)

## Scope

Reviewed HTTP API error serialization, core AppError construction, API handler error paths, and application log call sites. This is a focused static review plus regression-test evidence, not an external penetration test.

## Findings

- The shared API writeErr helper is the single error serialization boundary used by the handlers.
- Deliberate core.AppError values preserve the documented HTTP status, stable error code, operator-safe message and optional field validation messages.
- Any non-AppError is logged as a structured event with only its Go error type (event=api_internal_error error_type=%T) and returned as HTTP 500 / INTERNAL_ERROR / Internal server error. The underlying error string, wrapped OS/SQLite error, path, request body and stack are not returned or logged by this boundary.
- Attachment, payment-proof and supplier-file handlers wrap filesystem errors before passing them to writeErr; these become generic internal errors rather than exposing storage paths or OS diagnostics.
- The API package contains no direct err.Error() response serialization or direct JSON error response path bypassing writeErr.
- The existing TestWriteErrDoesNotLogOrReturnInternalErrorDetails regression injects a synthetic customer email and bank-reference secret and asserts neither the HTTP body nor application log contains them. It also asserts the safe event and error type are present.
- Core business errors intentionally expose safe, actionable validation/state information. Some conflict/not-found messages include internal resource IDs, document numbers, state names or monetary amounts. These are not raw internal exceptions, credentials, customer contact details or payment references.

## Decision

No API error-disclosure defect was found in this pass. The TODO review item is closed based on the shared boundary, handler scan and regression test. Structured logging coverage and local CLI/tray diagnostic UX remain a separate open task; this review does not claim full log-format standardization or a privacy penetration test.
