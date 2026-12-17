# POST /services/categories

Create a service category.

## Request

JSON: key, label, sortOrder.

## Response

201 Created with the new category.

## Errors

- 400 VALIDATION_FAILED for an invalid key or blank/overlong label.
- 409 CATEGORY_EXISTS when the key already exists.

## Rules

Category keys are stable identifiers. Create and audit are transactional.
