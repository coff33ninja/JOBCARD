# PUT /services/categories/{key}

Update a category label and sort order. The category key is immutable.

## Request

JSON: label, sortOrder.

## Response

200 OK with the updated category.

## Errors

- 400 VALIDATION_FAILED for an invalid key or label.
- 404 NOT_FOUND when the category does not exist.

## Rules

The update and audit event commit in one transaction.
