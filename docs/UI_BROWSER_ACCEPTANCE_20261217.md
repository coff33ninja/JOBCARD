# UI browser acceptance: 17 December 2026

## Test isolation

All create/update actions in this acceptance used a fresh isolated DataDir and client directory under:

%LOCALAPPDATA%\JobCard\Builds\catalogue-visual-acceptance-20261217

The configured live client database was not used for these actions.

## Viewport matrix

Headless Edge checked the following widths and heights:

| Viewport | Catalogue admin | Service picker | Document editor | Inventory | Suppliers/Couriers | Contracts | Register |
|---|---:|---:|---:|---:|---:|---:|---:|
| 390 x 844 | Pass | Pass | Pass | Pass | Pass | Pass | Pass* |
| 768 x 1024 | Pass | Pass | Pass | Pass | Pass | Pass | Pass* |
| 1024 x 900 | Pass | Pass | Pass | Pass | Pass | Pass | Pass* |
| 1440 x 1100 | Pass | Pass | Pass | Pass | Pass | Pass | Pass* |

*The Register table intentionally uses an overflow-x-auto wrapper on narrow viewports. The document itself does not overflow the viewport.

The 768px viewport exposed a real navigation overflow: the full desktop tab bar was being displayed at the medium breakpoint. The desktop navigation and New Document action now begin at the XL breakpoint; the hamburger menu remains available below it. Tablet menu actions for creating invoices, quotations and job cards were verified. The 1280px and 1440px desktop navigation fits without page overflow.

## Catalogue workflows

- Created a category through the actual Catalogue admin UI.
- Created a fixed-price service under that category through the actual UI.
- Verified the new service in the API and the service-usage event ledger.
- Added a priced catalogue service to a quotation and invoice through ServicePicker; the resulting documents contained the selected service line.
- Added a custom-quote service to a job card; the resulting job card contained the expected work item/scope entry.
- ServicePicker and Catalogue create forms were measured at all four viewport sizes without page-level horizontal overflow.

## Other screens measured

Inventory, Suppliers/Couriers, Contracts, Register and DocumentEditor were opened in the same isolated application and measured at all four viewport sizes. No page-level horizontal overflow was found. The Register table's horizontal scroll is deliberate and contained within its table wrapper.

## Remaining acceptance

- Dashboard, Clients, Approvals and Settings still need the same viewport and interaction walkthrough.
- Keyboard navigation, focus visibility, contrast and accessible status announcements remain open.
- Full destructive-action, empty-state and interrupted-editing walkthrough remains open.
- Payment-proof and contract-document Save file links render, and API download bytes are covered by tests. Automated Edge canceled the final browser file-save click; confirm it in a normal interactive browser.
