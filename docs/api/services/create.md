# POST /services

Create a catalogue service. The service code is normalized to uppercase and becomes an immutable identifier.

## Request

JSON fields: code, name, category, deliveryMode, priceBasis, priceCents, priceUnit, durationText, description, outcome, exclusions, notes, quoteRequired, bookingAction, sortOrder.

## Response

201 Created with the new catalogue service.

## Errors

- 400 VALIDATION_FAILED for invalid fields or unknown category.
- 409 SERVICE_CODE_EXISTS when the code is already in use.

## Rules and side effects

- Code must contain uppercase letters, numbers and hyphens after normalization.
- Custom pricing requires priceCents null; other price bases require a non-negative integer.
- Initial priced services receive a price-history row.
- Service creation and audit event commit in one transaction.
