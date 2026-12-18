# UI browser acceptance: 18 December 2026

## Environment and safety boundary

- Browser: Microsoft Edge headless through the local DevTools protocol.
- Application: isolated Windows preview executable built from migration v39.
- Preview listener: loopback only, port 18100.
- Data, client files and configuration: fresh disposable directories under `C:\Temp\jobcard-ui-acceptance-v39e`.
- Seed: repository synthetic `seed/seed.json`.
- No configured JobCard database, client directory, production tunnel, live `jobcard.exe --mcp`, or port 8080 was used.

## Navigation and responsive layout

The browser navigated each of the nine primary screens at 1440x1100 and again at 768x1024: Dashboard, Register, Clients, Inventory, Catalogue, Suppliers, Contracts, Approvals and Settings. No page-level horizontal overflow was found. Settings was also checked at 1024x900. The mobile navigation opened at 390x844, exposed all nine navigation entries and successfully navigated to Inventory without page-level horizontal overflow. Earlier narrow-width client checks also passed. The Register table retains its intentional internal horizontal scroll region.

The audit found and corrected:
- Register document search, client/status filters and the two issue-date inputs now expose accessible names.
- Client search now has an explicit accessible name.
- Settings business identity, bank details, VAT and terms controls now use associated label/ID pairs.
- Register document rows were mouse-only. They now expose named link semantics, keyboard focus and Enter activation. A browser keyboard test focused a draft row and Enter opened the corresponding document detail route.
- Client document-history entries were mouse-only clickable divs. They are now real, focusable buttons with a visible focus outline and constrained text layout.
- Document editor controls now have associated labels or explicit accessible names, including client/reference/scope, quotation deposit/turnaround, line item values and discounts, intake/work/diagnostic rows, sign-off fields, and terms/notes.
- Editor validation errors now use `role="alert"` so they can be announced by assistive technology.
- Client, payment, confirmation and service-picker dialogs now share modal keyboard handling: initial focus, contained Tab/Shift+Tab navigation, Escape-to-close when not busy, and focus restoration to the opener. Each dialog has an accessible role, modal state and title; form controls have associated names.

## Modal focus and keyboard acceptance

Headless Edge verified the four dialog types against the isolated preview:
- Client modal: initial focus landed on the required client-name field; Tab and Shift+Tab wrapped at both ends; Escape closed the dialog and restored focus to the New Client button.
- Service picker: initial focus landed on the service search field; Escape closed the dialog and restored focus to Browse Service Catalogue.
- Confirmation: the Issue Document prompt exposed `role="alertdialog"`, initially focused Cancel, wrapped keyboard focus, and Escape restored focus to Issue without changing the draft's status.
- Payment: the Record Payment dialog exposed `role="dialog"`, initially focused the payment-date field, had no unnamed inputs/selects, and Escape restored focus to Record Payment.

No browser runtime exceptions were observed during these checks.

## Quotation editor workflow

Using only the isolated seeded preview:
1. Opened a new quotation from the New Document menu.
2. Confirmed all visible editor fields had accessible names.
3. Entered a R100.00 line, a 10% line discount and a 10% document discount.
4. Verified the live calculation: R10.00 line discount, R90.00 after line discount, R9.00 document discount, R81.00 final total.
5. Attempted to save with a R90.00 required deposit. Save was blocked and the visible `role="alert"` announced: “Deposit must be between zero and the document total”.
6. Changed the required deposit to R80.00 and saved successfully.
7. The resulting draft preview displayed the 10% line discount, 10% document discount, R81.00 final quotation total and R80.00 required deposit.
8. The resulting detail view was checked at 390px with no page-level horizontal overflow.

The earlier quotation test harness initially selected the old line-discount accessible name after changing the line description; the corrected test selected the updated dynamic name and verified the calculation above. The first synthetic draft from that harness remains only in the disposable preview database.

## Remaining acceptance

This is a headless browser and DOM/keyboard acceptance pass, not a human visual sign-off. Still outstanding:
- Full manual create/edit/issue/payment and job-card completion flows.
- Contrast ratios and live status-announcement review across all screens.
- Destructive-action confirmations, empty-state and interrupted-edit recovery walkthrough.
- Visual review of generated DOCX/PDF output using realistic business data.
- Confirming the final file-save interaction in a normal interactive browser; headless Edge previously cancelled the download click even though the link rendered and API bytes were correct.
- Installed desktop/WebView and second-physical-client Cloudflare Access acceptance remain separate.

## Build and verification

- Frontend TypeScript lint: passed.
- Frontend tests: 100/100 passed.
- Desktop frontend build: passed.
- Go tests and `go vet`: unchanged from the v39 backend implementation and passed in the v39 validation run.
- Latest modal/accessibility preview executable: `C:\Temp\jobcard-preview-modal-a11y.exe`.
- SHA-256: `2F7060088D48BBB1F709F4FB4CD231E4CDF16E2CE9558FB451326665A01094C9`.
- Size: 19,625,984 bytes.
- Earlier migration-v39-only preview: `C:\Temp\jobcard-preview-v39.exe`, SHA-256 `1CDA506F0DB7ED23D96B91F3FA057AFC444CA53F5E24B2147C3F10FABA1F9E49`.


## Contrast follow-up: muted text

A source-level contrast improvement was applied after the browser pass. All 86 occurrences of Tailwind `text-slate-400` across 17 frontend source files were raised to `text-slate-500`, covering muted labels, metadata, empty-state copy and secondary descriptions. This improves the foreground contrast against the light surfaces used by these components. TypeScript lint, all 100 frontend tests, desktop frontend build and `git diff --check` passed after the change. This is a palette-level remediation, not a claim of a complete WCAG contrast audit: contextual foreground/background pairs, non-text contrast, focus indicators and live screen-reader announcements still require measured/browser or assistive-technology verification.

## Interrupted document editing recovery

The document editor now writes a local recovery snapshot while editing a new or existing document. On reopening the same editor context, an available snapshot is presented with explicit **Restore edits** and **Discard recovery** actions. The snapshot includes document type, client, reference/scope, linked IDs, work/intake/diagnostic items, authorization, line items, deposit, discounts, terms, exclusions, turnaround and notes. It is keyed separately for a new draft and each existing document. Successful save, quotation revision and issue clear the recovery copy. Discard removes the copy and suppresses autosaving for the remainder of that editor session, preventing an immediately recreated recovery prompt. Storage quota/private-mode errors and malformed JSON are handled without blocking editing. The server remains authoritative; recovery is a browser-local convenience copy and is not a substitute for saving. TypeScript lint, all 100 frontend tests, desktop frontend build and `git diff --check` passed. Automated component testing and a real browser crash/reopen walkthrough remain outstanding.

## Native-dialog replacement follow-up

The frontend TSX source no longer contains calls to `window.confirm`, `window.prompt` or `window.alert`. Inventory, client archive, contract cancellation, catalogue service/category actions, supplier/courier/rate-card archive actions, purchase-order lifecycle, purchase-line removal and parcel delivery/status changes now use the shared accessible confirmation dialog. Category rename, supplier credit-note entry, supplier-payment reversal and supplier-invoice voiding now use the shared accessible multi-field prompt form. Both dialog patterns use the shared focus-management utility for initial focus, keyboard containment, Escape handling and focus restoration. The multi-field form uses native required-field validation and retains domain-level amount, length and balance validation in the action handlers.

Verification on 2026-12-18:
- `rg -n 'window\.(confirm|alert|prompt)' src --glob '*.tsx'`: no matches.
- TypeScript lint: passed.
- Frontend tests: 100/100 passed.
- Desktop frontend build: passed.
- `git diff --check`: passed.

This source and automated-test evidence does not replace a real browser walkthrough of every confirmation and financial form, including cancellation paths and assistive-technology announcements.

## Additional isolated Edge UI acceptance (2026-12-18)

A separate Vite/Edge run used the default in-memory MockApi, not the configured database or Cloudflare endpoint. It was served only on loopback port 18091 and controlled through a temporary headless Edge profile.

Verified:
- Catalogue at 390px, 768px and 1440px; Purchases at 390px. Document/body widths did not exceed the viewport. No page-level horizontal overflow was found.
- Catalogue category management displayed all six seeded categories and the 60 service entries. A no-data supplier screen and the Purchases no-orders/no-returns empty states displayed explanatory messages rather than blank panels.
- Supplier creation succeeded. Archive opened the accessible alert dialog; Cancel closed it without changing the supplier; confirming Archive updated the record to archived and exposed Restore.
- Category rename opened the accessible labelled form with focus on the input. Escape cancelled without changing the category. A rename succeeded and was then reverted to the original label.
- A draft invoice was created from the editor with an existing seeded client, reference, scope and a R1,800 line. Save Draft opened its detail view; Issue required a confirmation and then assigned permanent sequence INV-2026-009.
- Invoice payment validation rejected R2,000 against a R1,800 balance with a visible role=alert. A R500 partial payment and R1,300 final payment settled the invoice.
- A R600 refund against the original R500 payment was rejected. A R200 partial refund succeeded, recorded the reason in refund history, and correctly restored R200 to the invoice balance.
- Procurement: created a synthetic supplier and PO-2026-001 for two 1 TB NVMe SSDs at R900 each; placed the order through its confirmation dialog; received both units; recorded supplier invoice SUP-INV-001 for R1,800 plus R270 VAT; reconciled two billed units to the PO, showing R0.00 unit-cost variance.

This pass did not cover supplier payment allocation/reversal, credit notes, invoice void, courier dispatch, file attachment upload/download, or the full customer job-card lifecycle. Those remain open in Stage 2/3. All data was in MockApi memory. The temporary Vite and Edge processes were stopped; ports 18091 and 19222 have no remaining listeners. Port 8080 was not listening and was not changed. No live database, Cloudflare setting, DNS record or tunnel configuration was modified.

### Job-card lifecycle UI acceptance

A second isolated Edge/MockApi pass completed a full job-card lifecycle using a seeded client. The editor saved a draft containing a laptop reference, service scope, intake equipment/condition, work-log entry, diagnostic section/status/details and technician/client sign-off. The detail view preserved every entered value. Issuing the draft assigned JC-2026-006 and moved it to Open; Start Work moved it to In Progress; Mark Work Completed moved it to Completed; Close Job Card moved it to Closed and exposed Reopen. The temporary browser remained on the in-memory MockApi and was terminated afterward. No configured database or port 8080 was involved.

### Word export smoke with realistic sample data

Using the actual Microsoft Word conversion path, temporary synthetic invoice, quotation and job-card DOCX files were rendered to PDF. All three Word conversions succeeded and produced valid PDF signatures. The invoice and quotation rendered to two pages each; the job card rendered to one page. Extracted PDF text contained the sample business/client identity, document references, service/work rows, line totals, tax, payment terms and sign-off details. The invoice's financial breakdown began on page 2 as designed. This is a Word conversion and content/pagination smoke test only: a reliable page-image capture was not available in the headless environment, so visual typography, clipping, spacing and page-break quality remain unverified. Temporary files are outside the repository and contain synthetic data only.


### Additional isolated Windows executable payment UI acceptance (2026-12-18)

A fresh headless Edge session was attached to the isolated Windows preview executable `C:\Temp\jobcard-preview-modal-a11y.exe`, served only on loopback port 18100. The executable used explicit disposable paths under `C:\Temp\JOBCARD-E2E-20261218-1745` for its database, client files and templates. The browser viewport was set to 1440x1000; the New Document menu was confirmed visible and opened with New Invoice, New Quotation and New Job Card actions. This corrected the earlier narrow-viewport test-harness false alarm.

Verified through the real HTTP-backed UI:
- Created a synthetic invoice for the existing isolated E2E client, with a R1,200 line item, and saved it as a draft.
- Issued the invoice through the confirmation dialog. The server assigned `INV-2026-009` and the detail page showed the issue date and seven-day due date.
- Recorded a R400 EFT payment with reference `E2E-MULTI-ALLOC-001`. The detail view showed R400 paid and R800 outstanding.
- Recorded a second R800 EFT payment with reference `E2E-MULTI-ALLOC-002`. The detail view showed both immutable payment entries, R1,200 total paid and R0 balance.
- Inspected the refund/reversal inline form and confirmed its date, amount ceiling and reason controls are present. No refund/reversal was committed in this pass; the financial reversal path remains NOT RUN for this executable UI session.
- Stopped the isolated preview executable and Edge debugging session. Ran the executable's read-only integrity scan against the isolated Data directory: **0 findings**.

Evidence files are in `C:\Temp\JOBCARD-E2E-20261218-1745\Evidence`, including `new-document-menu-desktop.json`, `create-multi-payment-invoice.json`, `issue-multi-payment-invoice.json`, `payment-partial-400.json`, `payment-final-800.json` and `payment-form-inspection.json`. No production database, Cloudflare setting, DNS record or tunnel configuration was used or changed. The configured application process was not stopped or reconfigured.


### Procurement reference-label clarification (2026-12-18)

Source inspection confirmed the purchase-order header's optional `supplierInvoiceNumber` field is separate from the formal supplier invoice ledger. The Purchases UI previously called both concepts “Supplier invoice”, which made an empty order-header reference look like a missing ledger invoice. The create/edit form now labels this field **Supplier reference (optional)** and the issued-order summary calls it **Order reference**, with “Not supplied” as the empty value. The separately recorded supplier invoice ledger remains displayed in its own section. The rebuilt desktop bundle and preview executable compiled successfully; headless Edge confirmed the new create-form label. The broader supplier invoice/payment-batch workflow is still open for full browser acceptance.


### Procurement remittance, reversal, credit and attachment UI acceptance (2026-12-18)

This pass used a fresh isolated Windows executable at `127.0.0.1:18100`, with its own disposable Data, Clients and Templates folders under `C:\Temp\JOBCARD-E2E-CONTINUED-20261218`. One synthetic supplier was created through the actual Suppliers UI. Two purchase orders, receipts and supplier invoices were then prepared through the isolated HTTP API so the browser could exercise cross-purchase supplier-wide payment allocation. All subsequent remittance, reversal, credit-note and attachment actions below were performed through the actual Purchases UI.

Verified:
- The Purchases UI loaded both invoices across two separate purchase orders for the same supplier, including their balances and references.
- Opened **Record combined payment**, entered one EFT remittance reference and allocated R1,000 to invoice `E2E-SUP-INV-1` and R1,500 to `E2E-SUP-INV-2`. The UI calculated R2,500.00 before posting. After posting, the remittance history displayed one R2,500 batch with both allocations; invoice 2 showed R1,500 paid and R800 outstanding before the next step.
- Opened the payment reversal form for the batched child payment and recorded a R250 partial reversal with a reason. The original R1,500 payment and R2,500 remittance remained in history; the payment showed R250 reversed and R1,250 net paid, and invoice 2 recalculated to R1,050 outstanding.
- Recorded credit note `E2E-CN-2026-001` for R130.43 subtotal plus R19.57 VAT against invoice 1's R150 outstanding balance. The invoice displayed R150 credited, R0 outstanding and the explicit **Settled with credit** state.
- Uploaded a synthetic supplier-invoice PDF and a separate synthetic payment-proof PDF through their respective Purchases UI file controls. Both metadata records appeared in the UI.
- Retrieved both private files through their authenticated local HTTP endpoints. Each returned HTTP 200, `application/pdf`, `private, no-store`, and the downloaded bytes exactly matched the stored SHA-256 and 609-byte metadata.
- At 390x844, the Purchases detail rendered with document/body width exactly 390px and no page-level horizontal overflow. Its wider table remained inside a horizontally scrollable container. At 1440px, page-level overflow was also absent.
- Stopped only the isolated preview executable and its dedicated Edge profile. The isolated database integrity scan reported **0 findings**. The configured experimental `jobcard.exe` process remained running on port 8080 and returned HTTP 200.

Evidence is under `C:\Temp\JOBCARD-E2E-CONTINUED-20261218\\Evidence`, including `seed-two-supplier-invoices.json`, `post-batch-remittance-ui.json`, `partial-payment-adjustment-ui.json`, `credit-note-full-settlement-ui.json`, `attachment-download-verification.json` and `purchases-responsive-widths.json`. Setup of the two purchase/invoice fixtures used the isolated HTTP API; the supplier creation, combined remittance, payment reversal, credit note and both uploads were browser UI actions. No production database, live Cloudflare configuration, DNS or Tunnel ingress was touched.

Automated regression verification after the UI pass: `bun run typecheck`, `bun test` (101/101), `bun run build`, `go test ./...` and `go vet ./...` all passed.


### Procurement overpayment and reasoned void UI acceptance (2026-12-18)

Continued against the same isolated Windows executable and disposable dataset after restarting only the isolated preview process and its dedicated Edge profile.

Verified through the actual Purchases UI:
- Opened the supplier payment form for `E2E-SUP-INV-2`, whose outstanding balance was R1,050 after the recorded partial reversal.
- Entered R1,100 and attempted to save. The UI rejected the overpayment with an accessible `role=alert`: “Payment must be greater than zero and cannot exceed the outstanding balance.” No payment was added; paid remained R1,250 and outstanding remained R1,050.
- Created a separate unpaid synthetic invoice `E2E-SUP-INV-3` through the isolated HTTP API, then opened **Void invoice** in the Purchases UI. The accessible reason form was completed and submitted. The invoice changed to **VOIDED**, the full reason was retained and shown in the invoice detail, and the status history recorded the void event. No payment or stock posting was involved.
- Stopped the isolated preview and Edge profile again. A second isolated integrity scan reported **0 findings**. The configured experimental app remained on port 8080 and returned HTTP 200; only port 8080 remained listening among the test ports.

Evidence: `supplier-overpayment-rejected-ui.json`, `create-voidable-invoice.json`, `third-invoice-ui-loaded.json`, `void-invoice-form-open.json` and `reasoned-invoice-void-ui.json` in the same Evidence directory. The procurement acceptance item remains open for UI-level idempotent retries, narrow-width batch allocation, keyboard/assistive-technology review and complete courier shipment/delivery acceptance.


### Combined-remittance form narrow-width acceptance (2026-12-18)

A further synthetic unpaid supplier invoice was added to the isolated supplier account to expose at least two outstanding invoices in the combined-remittance form. In Edge at 390x844, the actual **Allocate one supplier remittance** panel rendered with the document/body width exactly 390px and no page-level horizontal overflow. Its two wide tables (560px and 620px) remained within horizontally scrollable containers (292px and 256px available widths respectively). Both allocation fields retained explicit accessible names identifying their invoice numbers. Cancelling the form closed it without posting a remittance or changing invoice balances. The isolated executable was stopped afterward and the database integrity scan again reported **0 findings**; configured port 8080 remained listening and returned HTTP 200.

Evidence: `batch-form-mobile-390.json` and `batch-form-mobile-cancel.json` in the isolated Evidence directory. This verifies responsive containment, not full keyboard or screen-reader acceptance.


### Combined-remittance UI retry and idempotency acceptance (2026-12-18)

A second remittance attempt exercised the actual UI retry path under a simulated network failure. The isolated supplier account had two outstanding invoices: `E2E-SUP-INV-2` and `E2E-SUP-INV-4`.

- Entered R500 and R200 allocations, then attempted to post the R700 remittance.
- The browser request was deliberately failed before it reached the local API. The UI displayed **Failed to fetch**, kept the allocation form open, and did not create a remittance.
- Clicked **Post remittance & allocations** again without changing the form. Captured request data confirmed the retry used the exact same Idempotency-Key and byte-identical JSON payload as the failed attempt.
- The retry succeeded. The UI displayed one R700 remittance with the two expected allocations; invoice 2's net paid amount became R1,750 and its outstanding balance R550.
- Replayed the exact successful POST with the same Idempotency-Key. The API returned the existing batch ID; supplier batch count remained 2 before/after replay, proving no duplicate batch or child payments were created.
- Stopped the isolated executable and Edge profile. The final integrity scan again reported **0 findings**. The configured experimental port 8080 remained listening and returned HTTP 200; ports 18100 and 9223 were not left listening.

Evidence: `batch-ui-idempotent-retry.json`. This directly verifies the combined-remittance UI retains its idempotency key after a network failure and safely retries unchanged input. Equivalent UI retry walkthroughs for individual payments, payment reversals and credit notes remain open; backend/API regression tests cover their idempotency contracts.


### Courier shipment and landed-freight UI acceptance (2026-12-18)

A synthetic courier was created in the Couriers UI with tracking template `https://tracking.example.invalid/{waybill}`. An already-received synthetic purchase/receipt was selected in Purchases; its purchase and receipt fixtures were created through the isolated HTTP API earlier in this pass.

Verified through the actual Purchases UI:
- Created the first parcel for receipt `b4c95787`, selecting the synthetic courier, waybill `E2E-WAYBILL-001`, actual freight R120.00 and value-based allocation.
- The UI confirmed the shipment was booked and generated the tracking link `https://tracking.example.invalid/E2E-WAYBILL-001`, proving the `{waybill}` template substitution.
- Confirmed the parcel's **In transit** transition. The shipment and parcel status changed, and the event appeared in immutable status history.
- Confirmed **Delivered & post freight**. The shipment and parcel changed to **DELIVERED**, the delivery event appeared in history, and the UI displayed a landed-cost allocation of R120.00 to the included stock unit.
- Verified the stock API record: original unit cost 200,000 cents, courier allocation 12,000 cents, allocation basis `value`, quantity received 1. The Inventory UI showed the item as couriered with R120.00 allocated.
- The isolated executable was stopped and its integrity scan reported **0 findings**. The configured experimental port 8080 remained listening and returned HTTP 200; test ports 18100 and 9223 were closed.

Evidence: `create-courier-ui.json`, `create-shipment-ui.json`, `shipment-created-ui.json`, `shipment-in-transit-ui.json`, `shipment-delivered-ui.json`, `stock-landed-cost-ui.json` and `stock-landed-cost-api.json`. Courier and shipment lifecycle actions were performed in the browser UI; the purchase/receipt fixture was prepared through the isolated API. This does not yet test parcel splitting, exception handling, cancellation/replacement, or courier rate-card administration in the UI.


### Multi-parcel split and independent delivery acceptance (2026-12-18)

A synthetic two-unit purchase/receipt (`PO-2026-003`) was prepared through the isolated API. The shipment group and both parcel records were then created and advanced through the actual Purchases UI.

- Created parcel one for one of the two units: `E2E-WAYBILL-201`, freight R80.00.
- Used **Add parcel** to assign the remaining unit to parcel two: `E2E-WAYBILL-202`, freight R40.00. The UI showed two independent parcels, each containing one unit, under one receipt/shipment group.
- Advanced parcel one through in-transit to delivered while parcel two remained booked. The shipment group remained not fully delivered and only R80.00 was posted to stock at that point.
- Advanced parcel two through in-transit to delivered. The shipment group then displayed **DELIVERED**, both parcel histories retained their independent transitions, and the UI posted R120.00 total landed freight across both units.
- Verified the stock API returned quantity received 2, original unit cost 50,000 cents and courier allocation 12,000 cents. The isolated database integrity scan returned **0 findings**. The configured experimental app remained on port 8080 and returned HTTP 200; only port 8080 remained listening.

Evidence: `seed-two-parcel-purchase.json`, `create-first-parcel-ui.json`, `create-second-parcel-ui.json`, `first-parcel-delivered-ui.json` and `second-parcel-delivered-ui.json`. The purchase and receipt fixture was created through the isolated API; parcel creation, split assignment and both independent delivery transitions were browser UI actions. Parcel exception, cancellation/replacement and courier rate-card administration were not covered in this earlier pass; see the subsequent acceptance below.


### Parcel exception, cancellation/replacement and courier rate-card UI acceptance (2026-12-18)

Continued on the isolated Windows preview executable at `127.0.0.1:18100`, using the disposable Data, Clients and Templates directories under `C:\Temp\JOBCARD-E2E-CONTINUED-20261218`. All parcel and rate-card mutations below were made through the actual Purchases/Couriers UI. Purchase and receipt fixtures were synthetic and prepared through the isolated HTTP API.

Verified through the actual Purchases UI:
- For `PO-2026-004`, created `E2E-WAYBILL-401` for one of two received units, advanced it from booked to in transit, then exception, and cancelled it. Each transition appeared in parcel and shipment history. The all-cancelled group retained cancelled status and released its parcel quantity.
- For `PO-2026-005`, split two received units across `E2E-WAYBILL-501` (R80.00), `E2E-WAYBILL-502` (R30.00) and replacement `E2E-WAYBILL-503` (R35.00). Cancelled parcel 502 while parcel 501 remained active; the UI continued to offer **Add parcel**, and the released unit was successfully assigned to replacement waybill 503.
- Advanced parcel 501 through in transit, exception, resumed transit and delivery. Delivered the replacement parcel 503 independently. The API confirmed parcel 502 remained cancelled with no landed-cost allocation; delivered parcels 501 and 503 posted R80.00 + R35.00 = R115.00 across the two received units. Stock courier cost and courier allocation both equalled 11,500 cents. The aggregate shipment status remained `exception` because the cancelled parcel remains part of its immutable history; this is the observed aggregate status, not a claim that every parcel delivered.
- Created courier rate card **E2E Standard Courier** through the Couriers UI with flat pricing, R120.00 base/minimum and 5% fuel surcharge. Edited the base charge to R135.00, archived it through the confirmation dialog, and restored it through the confirmation dialog. A subsequent GET of `/api/v1/stock/couriers?includeArchived=true` returned the persisted active rate card with base 13,500 cents, minimum 12,000 cents and 5% fuel surcharge.

Evidence is in `C:\Temp\JOBCARD-E2E-CONTINUED-20261218\\Evidence`: `seed-parcel-exception-purchase.json`, `create-exception-test-parcel-ui.json`, `parcel-exception-ui.json`, `parcel-cancelled-ui.json`, `seed-parcel-replacement-purchase.json`, `create-replacement-test-first-parcel-ui.json`, `create-replacement-test-second-parcel-ui.json`, `second-parcel-cancelled-ui.json`, `create-replacement-parcel-ui.json`, `parcel-exception-resume-ui.json`, `replacement-parcel-final-api.json`, `create-courier-ratecard-ui.json`, `courier-ratecard-edit-archive-restore-ui.json` and `courier-ratecard-final-api.json`.

The isolated preview executable and Edge debugging session were stopped. The isolated integrity scan reported **0 findings**. Only configured port 8080 remained listening and returned HTTP 200; the running configured application process (PID 31808), production database, Cloudflare Access and Tunnel configuration were not changed. This completes the courier parcel exception/cancellation/replacement and courier rate-card UI portions of the Procurement browser acceptance item. Individual payment, reversal and credit-note UI retry walkthroughs and keyboard/assistive-technology acceptance remain open.


### Individual payment, reversal, credit-note retry and focused keyboard acceptance (2026-12-18)

Continued on the isolated Windows preview at `127.0.0.1:18100` using the same disposable test dataset. All retries were exercised from the Purchases UI. For each retry, CDP deliberately failed the first POST request before it reached the server, then the user-facing form was reopened and resubmitted without changing its values. Captured request headers and bodies were compared byte-for-byte.

Verified:
- **Individual payment:** failed then retried a R100.00 EFT payment against `E2E-SUP-INV-2`. Both attempts used the same Idempotency-Key and identical JSON payload. The retry created one payment; replaying the successful POST returned the existing invoice and left the payment count at three.
- **Individual payment reversal:** failed then retried a R50.00 partial reversal against the R500.00 remittance child payment. Both attempts used the same Idempotency-Key and identical JSON payload. The API showed one reversal row, R50.00 reversed and R450.00 net payment; replay did not add another reversal.
- **Individual credit note:** failed then retried credit note `E2E-CN-RETRY-001`, R40.00 subtotal plus R6.00 VAT. Both attempts used the same Idempotency-Key and identical JSON payload. The API showed one R46.00 credit note, R46.00 credited and the invoice balance reduced from R540.00 to R494.00; replay did not add a second credit note.
- **Focused keyboard/responsive check:** at 390x844, document, body and viewport widths all measured 390px with no page-level horizontal overflow. Focusing **Record payment** and activating it with Enter opened the payment form. Tab traversal moved through the invoice attachment and payment actions in a stable sequence. The browser accessibility tree exposed the payment date, amount, method, reference and notes controls with their corresponding names/roles, plus named Close and Save payment buttons. This is a focused keyboard and accessibility-tree spot check, not a full screen-reader or whole-application accessibility sign-off.

Evidence in `C:\Temp\JOBCARD-E2E-CONTINUED-20261218\Evidence`: `individual-payment-ui-idempotent-retry.json`, `individual-reversal-ui-idempotent-retry.json`, `individual-credit-note-ui-idempotent-retry.json`, `purchases-keyboard-enter-390.json`, `purchases-keyboard-tab-order-390.json` and `payment-form-accessibility-tree-390.json`.

The isolated preview and Edge debugging session were stopped. The isolated database integrity scan returned **0 findings**. Only configured port 8080 remained listening and returned HTTP 200. No production database, live process configuration, Cloudflare Access or Tunnel settings were changed. Individual payment, reversal and credit-note UI retry acceptance is complete. Broader keyboard traversal and full screen-reader/assistive-technology acceptance remain open.


### Payment-form keyboard focus correction (2026-12-18)

The focused keyboard pass initially found that opening the inline supplier-payment editor left focus on the trigger button. Tab then traversed invoice attachments and existing payment-reversal controls before reaching the new form. The Purchases view now holds a ref to the amount input and focuses it when `payingInvoiceId` changes. This keeps the editor inline without introducing an inappropriate modal focus trap.

After rebuilding the desktop bundle and isolated Windows preview executable, the real-browser retest at 390x844 passed:
- Keyboard Enter on **Record payment** opened the form and moved focus directly to **Amount (R)**.
- Tab order was **Method → Reference → Notes → Close → Save payment**.
- Enter on **Close** dismissed the form without posting a payment.
- Viewport, document and body widths remained 390px throughout.
- Frontend typecheck, all 101 Bun tests, desktop Vite build, Go tests and Go vet passed. The rebuilt isolated preview executable was generated separately from the configured live process.
- Final isolated integrity scan: **0 findings**. Configured port 8080 remained on PID 31808 and returned HTTP 200; ports 18100 and 9223 were stopped.

Evidence: `C:\Temp\JOBCARD-E2E-CONTINUED-20261218\Evidence\payment-form-keyboard-tab-sequence-390.json`, `payment-form-accessibility-tree-390.json` and `purchases-keyboard-tab-order-390.json`. This is targeted keyboard/accessibility-tree acceptance. Full screen-reader and broader whole-application accessibility acceptance remain open.


### Fresh-database empty-state and no-result filter acceptance (2026-12-18)

Used a separate empty dataset at `C:\Temp\JOBCARD-E2E-EMPTY-20261218`, with its own Clients and Templates directories, preview port `18101` and Edge CDP port `9224`. This environment contained no business records.

The nine primary screens were loaded fully and checked at 1440x1000, 768x1024 and 390x844:
- Dashboard: no document activity; all financial totals and status counts were zero.
- Register: 0 of 0 documents and the no-matching-documents empty state.
- Clients: no clients found.
- Inventory: 0 stock entries/units and no stock recorded.
- Catalogue: no matching services.
- Suppliers: no suppliers found.
- Contracts: no contracts match the view.
- Approvals: no pending approvals.
- Settings: default business identity, banking, backup and document settings rendered.
- The Suppliers/Couriers subviews separately showed no couriers found and no purchase orders/returns recorded.

All nine primary screens had no page-level horizontal overflow at 768px or 390px. A Runtime exception listener recorded **zero JavaScript exceptions** during navigation. No-result search was exercised on Register, Clients, Catalogue, Suppliers and Contracts; each retained the correct empty state and did not crash. Purchase and courier empty states were also verified.

Evidence: `C:\Temp\JOBCARD-E2E-EMPTY-20261218\Evidence\empty-state-screen-width-audit.json`, `empty-state-search-filter-audit.json` and `empty-courier-purchases-states.json`.

The isolated empty-database integrity scan reported **0 findings**. Preview and Edge were stopped; only configured port 8080 remained listening (PID 31808, HTTP 200). The production database, production clients/templates, live application process and Cloudflare configuration were not touched. This completes the primary-screen empty-state and basic no-result search pass; broader filter combinations, document export visual review and human visual sign-off remain open.


### Status colour contrast and announcement spot check (2026-12-18)

Measured the built Tailwind CSS status-palette foreground/background pairs used by `StatusPill` and the Purchases workflow. Ratios were calculated from the actual compiled OKLCH values after conversion to linear sRGB using WCAG relative luminance. All six combinations exceed the 4.5:1 WCAG AA threshold for normal text:

| Status text/background pair | Contrast |
|---|---:|
| slate-700 on slate-100 | 9.44:1 |
| blue-700 on blue-50 | 6.26:1 |
| amber-800 on amber-50 | 6.88:1 |
| emerald-700 on emerald-50 | 5.09:1 |
| rose-700 on rose-50 | 5.51:1 |
| indigo-700 on indigo-50 | 7.22:1 |

The Purchases refresh action was exercised in the empty dataset and emitted **“Purchase and supplier return records refreshed.”** inside a `role="status"` region. PurchasesView also renders validation failures in a `role="alert"` region in source. A separate isolated Procurement UI run selected an existing synthetic supplier and attempted to create a purchase with an incomplete line. The page announced “Complete every purchase line with a description, quantity, unit cost and 8–10% markup.” in its role=alert region; the purchase count remained 5 before and after, proving no mutation. Non-text contrast, complete screen-reader announcements and full assistive-technology sign-off remain open.

Evidence: `C:\Temp\JOBCARD-E2E-EMPTY-20261218\Evidence\status-contrast-announcement-audit.json` and `C:\Temp\JOBCARD-E2E-CONTINUED-20261218\Evidence\purchases-runtime-error-announcement.json`.


### Browser download lifecycle and export re-test (2026-12-18)

The first real-browser export attempt exposed a lifecycle bug: the DOCX export API returned HTTP 200 and a 3,411-byte blob, but no file appeared because the object URL was revoked immediately after the anchor click. A shared `src/utils/download.ts` helper now owns all blob downloads and delays object-URL revocation for 30 seconds. ExportMenu, RegisterView, SettingsView and Purchases attachment downloads now use the helper. A unit test verifies that the URL remains live until deferred cleanup.

Rebuilt and tested the Windows preview executable:
- **DOCX:** headless Edge with downloads explicitly allowed saved `INV-2026-009.docx` (3,411 bytes). The ZIP/OOXML package expanded successfully, contained `word/document.xml`, and the invoice number and synthetic client name were present.
- **Register XLSX:** saved `jobcard-register-2026-12-18.xlsx` (8,449 bytes). The workbook and first worksheet parts expanded successfully, and the synthetic invoice number/client were present.
- ExportMenu success feedback now uses `role="status"`; the PDF failure message uses `role="alert"`. Browser retest observed the DOCX success announcement and the PDF error announcement.
- **PDF remains blocked:** `POST /api/v1/documents/{id}/export?format=pdf` returns HTTP 500 `EXPORT_FAILED: PDF conversion failed`, although `/api/v1/capabilities` currently reports `pdf: true`. A Word COM availability check has been presented for user confirmation and has not yet produced a result. Do not mark PDF export accepted until the converter/capability mismatch is resolved.
- Headless Edge download acceptance is stronger than the earlier cancelled attempt, but normal interactive-browser confirmation and visual inspection of the generated documents remain open.

Validation after the shared helper and ExportMenu announcement changes: TypeScript typecheck passed, **102 frontend tests passed**, desktop Vite build passed, Go tests and Go vet passed, and the isolated Windows preview executable rebuilt successfully. The configured live process on port 8080 was not replaced or restarted.

Evidence: `C:\Temp\JOBCARD-E2E-20261218-1745\Evidence\invoice-docx-download-retest.json`, `register-xlsx-download-retest.json`, `export-download-accessibility-retest.json`, `pdf-export-failure.json`, `DOCX-EXTRACT` and `XLSX-EXTRACT`.


### PDF export in an interactive-session isolated preview (2026-12-18)

The earlier PDF export HTTP 500 was produced by a preview executable launched from the Desktop Commander remote runner in Windows Session 0. Word COM instances created from that session could not open/save documents reliably. This was a test-harness context problem, not evidence that the configured user-session application cannot convert PDFs. Do not use Session 0 previews for Word COM/PDF acceptance.

To validate the actual converter in the same Windows session used by the configured application:
- Ran the actual Go `export.DocxToPDF` function from an isolated diagnostic executable launched through an interactive-token task in logged-in Session 1. It returned **222,470 bytes**, beginning with the valid `%PDF-` signature, exit code 0. The temporary diagnostic executable, task and output were removed after recording the result. Evidence: `C:\\Temp\\JOBCARD-E2E-20261218-1745\\Evidence\\pdf-converter-session1.json`.
- Started the isolated preview executable in Session 1 on `127.0.0.1:18102`, using only the synthetic dataset at `C:\\Temp\\JOBCARD-E2E-20261218-1745`. Edge headless/CDP connected from Session 0 and opened synthetic invoice `INV-2026-009`.
- Clicked **Download PDF** in the actual invoice detail UI. Edge completed the download as `INV-2026-009.pdf`, **222,378 bytes**, signature `%PDF-1.7`, SHA-256 `B0605C19155E84E5E2785F7E30F2DD337387BCCD916F773DF13D6B0275D812B5`. The UI displayed **Downloaded PDF successfully.** in a `role=status` region.
- The server's client-folder PDF copy matched the browser download byte-for-byte by SHA-256. PDF text extraction confirmed invoice number, synthetic client, financial total, payments, balance, payment instructions and technician sign-off. The file contains two pages.

This closes the PDF converter and browser-download functional acceptance for the isolated synthetic invoice. Visual review of the PDF layout and template content remains open, as does confirmation in a normal interactive browser. The isolated preview and Edge debugging session were stopped after this acceptance pass; ports 18102 and 9225 are closed. The isolated database integrity scan returned 0 findings. The configured application on port 8080 remained untouched and returned HTTP 200; production database, production client/template folders and Cloudflare configuration were not modified.


### Combined search/filter browser acceptance (2026-12-18)

Read-only filter combinations were exercised in the isolated Windows preview on port 18104 using the continued E2E dataset:
- Register: search INV-2026-009 + client E2E CLIENT 2026-12-18 001 + status Paid + issue-date range 2026-12-18 to 2026-12-18 returned exactly one row. Changing only the status to Overdue returned zero rows and the explicit **No matching documents found** empty state. Evidence: C:\\Temp\\JOBCARD-E2E-20261218-1745\\Evidence\\register-combined-filter-acceptance.json.
- Suppliers: searching E2E Remittance Supplier returned the matching supplier; a deliberately unmatched query displayed **No suppliers found**.
- Couriers: searching E2E Local Courier returned the matching courier; a deliberately unmatched query displayed **No couriers found**.
- Purchases: combined search PO-2026-003, status Received, and supplier E2E Remittance Supplier returned exactly the matching purchase-order row. Changing status to Draft returned zero register rows and **No purchase orders match these filters**.
- Client-directory search was not counted as passed in the continued dataset because its isolated Clients folder was empty. Contracts also had no records in this fixture, so contract-filter acceptance remains open.

All filter actions were read-only; no records were created, edited, archived or deleted. The Purchases split-view retained the previously selected PO-2026-005 in its detail pane while the register filter showed PO-2026-003, and still retained it when the register returned zero rows. The detail pane identifies its selected order; confirm during human visual review whether retaining an out-of-filter selection is the intended UX. Evidence: C:\\Temp\\JOBCARD-E2E-CONTINUED-20261218\\Evidence\\multi-screen-filter-acceptance.json. The isolated preview and Edge session were stopped after this test; the configured port 8080 was not used.


### Empty invoice-section fallbacks and PDF visual review (2026-12-18)

The first visual PDF review found that empty work-item and notes fields rendered as bare dashes, including a bullet followed by a dash. The renderer now uses readable fallback text:
- Empty work items: “No completed work items recorded.”
- Empty intake: “Intake: No details recorded.”
- Blank notes: “No additional notes recorded.”

Added regression test TestEmptyInvoiceSectionsUseReadableFallbacks. The test passed; full Go tests and go vet passed, and the rebuilt isolated preview executable was C:\\Temp\\jobcard-preview-pdf-fix.exe (SHA-256 7FBBBA7D0DB1B3A5C5A14C599B5A4782EA5003A4CC212C2101970ED3A9064048).

The actual invoice UI then downloaded both formats from the updated preview:
- DOCX: 3,427 bytes, SHA-256 15D3D5269FC0D3B13FA2F4A18DEEAC69EC7FF34AFF6B93A9F1A98D5E078E17A5.
- PDF: 222,638 bytes, valid %PDF-1.7 signature, SHA-256 1E02A8325FB8809264A25A8EF2523AA7D4826F2FDD20EAF53EFCBF8263501C86.

Both downloaded files matched their client-folder copies byte-for-byte. The two rendered PDF pages were visually inspected: the intake, work and notes sections now display readable text, with no placeholder dashes. The financial table, totals, payment details, diagnostics and sign-off remain legible. Screenshot and hash evidence: C:\\Temp\\JOBCARD-E2E-20261218-1745\\Evidence\\pdf-empty-fallback-visual-acceptance.json, pdf-fix-visual-page1.png and pdf-fix-visual-page2.png. DOCX visual review remains open.

### EGO Browser DOCX export inspection and empty linked-document fallback (2026-12-18)

Used the existing EGO TaskSpace and its existing local JobCard page at `http://127.0.0.1:8080`; the app was confirmed to use the isolated `JobCard-Experiments` Data, Clients and Templates directories. Opened the synthetic closed job card `JC-2026-001` and downloaded `JC-2026-001.docx` through its actual **Download DOCX** action. EGO reported a completed download with no failure; the saved DOCX was 2,751 bytes. Word opened the downloaded DOCX in the logged-in interactive session and exported a one-page PDF (196,401 bytes). PDF text extraction confirmed the client/job details, intake inventory, work log, diagnostic result and both sign-offs.

This inspection found that an empty **LINKED DOCUMENTS** section rendered a bullet followed by a bare dash. The renderer's empty `Related` fallback was explicitly `-`. Changed it to `No linked documents.` and added `TestEmptyJobCardSectionsUseReadableFallbacks`, covering empty work items, intake, linked documents and notes. The focused export tests passed, followed by the complete `go test ./...` suite and `go vet ./...`; `git diff --check` also passed.

The PDF viewer in EGO displayed a blank page when opening the local PDF file, so this run is not counted as final visual sign-off. The Word-generated PDF's extracted text corroborates the document content but does not replace visual inspection. The configured process on port 8080 was not stopped or rebuilt, and the new fallback has not yet been verified through a rebuilt interactive application. Keep the DOCX visual-review checklist open until a rebuilt isolated preview is exported and visually inspected. No production database, production client/template directory, Cloudflare configuration or live application process was changed.

Artifacts kept on E: for this inspection: `E:\Temp\JOBCARD-EGO-JC-2026-001.docx`, `E:\Temp\JOBCARD-EGO-JC-2026-001-review.pdf` and `E:\Temp\JOBCARD-EGO-JC-2026-001-review.png` (the last is the blank EGO PDF-viewer capture, not acceptance evidence).

### EGO local application navigation and Register filter acceptance (2026-12-18)

Using the existing EGO TaskSpace and the already-open local page, navigated Dashboard, Clients, Inventory, Catalogue, Suppliers, Contracts, Approvals, Settings and Register. Each route loaded and returned a non-empty semantic page snapshot; no new browser tab, profile or TaskSpace was created. The page was returned to Register after the walkthrough.

Read-only Register checks against the five isolated documents:
- Search `JC-2026-001` returned exactly 1 of 5, the closed synthetic job card.
- Keeping that search and selecting status `Closed` retained exactly the same one result.
- Replacing the search with `NO-MATCH-20261218` returned 0 of 5 and the explicit **No matching documents found** state.
- **Reset filters** restored the unfiltered 5 of 5 records.

No business record was created, edited, issued, archived or deleted during this walkthrough. The local application continued on port 8080 with the isolated `JobCard-Experiments` directories; production data and Cloudflare configuration were not touched.
