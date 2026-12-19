# UI Browser Acceptance: 2026-12-19

## v44 deployment and runtime verification

The purchase-register search and filters now have explicit accessible names in src/views/PurchasesView.tsx:

- Search: Search purchase orders by PO, supplier or invoice
- Status filter: Filter purchase status
- Supplier filter: Filter purchase supplier

The previous running executable embedded an older frontend without these names. Rebuilt and deployed the current source as:

- Executable: %LOCALAPPDATA%\JobCard-Experiments\jobcard-v44.exe
- Size: 19,672,064 bytes
- SHA-256: FB464B5FBAE97E35D935D7C345946610E3207C73B19B72D951136E2E204F2C70
- Listener: 127.0.0.1:8080
- Profile: %LOCALAPPDATA%\JobCard-Experiments
- Database: %LOCALAPPDATA%\JobCard-Experiments\Data\jobcard.sqlite

The Startup shortcut now targets v44 and retains the existing arguments for the experimental Data, Clients and Templates directories, loopback binding and trusted host. The existing Cloudflare Tunnel configuration was not changed. The previous v43 executable was copied to C:\Temp\jobcard-v43-pre-v44.exe before replacement.

The public page at https://ideagazm.dpdns.org/ was reloaded through the existing EGO Browser TaskSpace after restart. The page loaded the rebuilt frontend; GET /api/v1/stock/purchases returned HTTP 200 with two synthetic purchase records. Running jobcard-v44.exe --check-integrity against the experimental Data directory returned 0 findings.

## Procurement accessibility and responsive checks

EGO Browser 0.6.5.32 was used in the existing JobCard new ChatGPT TODO session TaskSpace. No new browser profile, TaskSpace or browser was created. The browser was not upgraded.

At a 390 × 844 CSS-pixel viewport:

| Screen | Controls inspected | Unnamed controls | Document/body width |
|---|---:|---:|---:|
| Suppliers | 32 | 0 | 390 / 390 px |
| Couriers | 27 | 0 | 390 / 390 px |
| Purchases | 26 | 0 | 390 / 390 px |

Supplier and courier search inputs are associated with visible/visually-hidden labels. Purchase search and both purchase-register filters expose explicit accessible names. The EGO semantic snapshot reported the purchase search as a named textbox and the filters as named comboboxes.

The purchase screen's first 20 keyboard Tab stops were inspected. Focus traversed the procurement tabs, Refresh and New purchase actions, supplier-return form, proof inputs/download controls, purchase search and filters, purchase-order selection and the Place order action. The viewport returned to 807 × 640 after the mobile checks.

The public purchase API was read-only during this acceptance. No records were created, edited, archived or deleted.

## Remaining work

This is focused procurement-control accessibility evidence, not a full accessibility sign-off. Full screen-reader announcement review, non-text contrast, remaining popovers/editor controls, broader keyboard traversal, DOCX visual review and normal interactive-browser file-save confirmation remain open in TODO.md.


## Desktop viewport and extended keyboard traversal

The same authenticated Purchases page was also checked at a desktop viewport of 1309x818. The document and body widths were 1295px, with no horizontal overflow. At 390x844, both document and body widths were exactly 390px. The purchase-line table retains its own horizontal scroll region (292px client width and 560px content width), so the page itself does not overflow.

A 28-step Tab traversal reached purchase actions, supplier reference, expected date, notes, Save details, line edit/remove controls, add-line controls and navigation. Focus returned to the document body between the purchase content and navigation, then continued through the remaining controls; no focus trap was observed. The page was restored to its default 807x640 viewport afterward.

This supplements the first-20-tab-stop audit above. Full screen-reader announcement review and application-wide keyboard acceptance remain open.
