# DELETE /services/categories/{key}

Delete an unused service category.

## Response

200 OK with success true.

## Errors

- 404 NOT_FOUND when the category does not exist.
- 409 CATEGORY_IN_USE when one or more services reference the category.

## Rules

The category is never re-keyed or cascaded. Delete and audit are transactional.
