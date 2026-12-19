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

This is focused procurement-control accessibility evidence, not a full accessibility sign-off. Full screen-reader announcement review, non-text contrast, remaining popovers/editor controls and broader keyboard traversal remain open. Job-card, quotation and invoice DOCX/PDF visual acceptance is now complete; normal interactive OS Save As confirmation remains open in TODO.md.


## Desktop viewport and extended keyboard traversal

The same authenticated Purchases page was also checked at a desktop viewport of 1309x818. The document and body widths were 1295px, with no horizontal overflow. At 390x844, both document and body widths were exactly 390px. The purchase-line table retains its own horizontal scroll region (292px client width and 560px content width), so the page itself does not overflow.

A 28-step Tab traversal reached purchase actions, supplier reference, expected date, notes, Save details, line edit/remove controls, add-line controls and navigation. Focus returned to the document body between the purchase content and navigation, then continued through the remaining controls; no focus trap was observed. The page was restored to its default 807x640 viewport afterward.

This supplements the first-20-tab-stop audit above. Full screen-reader announcement review and application-wide keyboard acceptance remain open.


## Closed job-card DOCX/PDF visual review

The current v44 public UI was used to search the Register for the closed synthetic job card JC-2026-001 and open its detail view. EGO Browser's actual download event was awaited and the downloaded DOCX was saved to C:\Temp\JOBCARD-E2E-20261219\JC-2026-001.docx; the download reported no failure.

- DOCX: 2,776 bytes; SHA-256 86D963F579AF1E55EA04862A056240E9759A573FE81DFDA84837E66A635E73D2.
- Package validation: ZIP CRC passed; all five package entries were present; document XML parsed; 27 non-empty paragraphs and 137 words.
- Content checks passed for job number/client, intake inventory, work log, technical diagnostic report, authorization/sign-off, the “No linked documents.” fallback and “No additional notes recorded.” fallback.
- Microsoft Word 16.0 opened the DOCX read-only and reported one page. A rendered Word-window screenshot is preserved at C:\Temp\JOBCARD-E2E-20261219\JC-2026-001-word-review.png (1616 × 884).
- Word exported the same document to PDF: 196,493 bytes; SHA-256 B0C35671D5B8E6FA1D2ACD86FB6C6A0E399D54F219B52138014475740DE4A6A8. The PDF header is %PDF-1.7, the file ends with %%EOF, and its page tree contains exactly one /Page object. The rendered PDF import screenshot is C:\Temp\JOBCARD-E2E-20261219\JC-2026-001-pdf-review.png.
- Visual review found the section hierarchy, separators, bullets, sign-off and empty-section fallbacks visible on one page, with no clipped or overlapping content.

Word's PDF-to-document import reports two pages because its reflowed editable representation adds a trailing page; the exported PDF itself has one page object. This is not treated as a two-page PDF. The native operating-system Save As confirmation dialog remains untested: EGO's browser download event and explicit saveAs path were verified instead. Quotation and invoice export visual samples were subsequently completed in the v47 acceptance section below.


## 2026-12-19 v47 quotation conversion and export acceptance

### Runtime and deployment

- Experimental executable: `%LOCALAPPDATA%\JobCard-Experiments\jobcard-v47.exe`
- Size: 19,673,088 bytes.
- SHA-256: `21E7AC592A367AB2F5C3F15E8D953EAC04DC8DC54AF1C541BCCA677BEECBA1F4`.
- Active process: PID 37740, interactive Session 1, owner `KUSANAGI\coff3`, listening on `127.0.0.1:8080`.
- Startup shortcut: `%APPDATA%\Microsoft\Windows\Start Menu\Programs\Startup\JobCard Server.lnk` targets v47 and retains the existing arguments for the experimental Data, Clients and Templates paths, loopback binding and trusted host.
- Rollback executable: `C:\Temp\jobcard-v46-pre-v47.exe`, SHA-256 `8A64998C7847D9303678E3320BFB47108706F4F3D9EFBCBB6071A1134FB0F5CC`.
- Template backup: `C:\Temp\jobcard-pre-v45-templates-20261219.zip`, SHA-256 `E220E56943AA4422CA0E426B22A87BADFC8EEE26EF993699F943F9134DA88EF3`.
- The existing Cloudflare Tunnel and ingress were not changed. The production profile was not opened or modified.
- The test profile currently uses clearly synthetic JobCard QA Test Desk / Example Bank settings. Manual backup destination remains `C:\Temp\JobCard-UI-Backup-Acceptance-20261219`; automatic scheduling remains disabled.
- The v47 application integrity scan reported zero findings. SQLite `integrity_check` returned `ok`; `foreign_key_check` returned no rows.
- Word COM-backed PDF generation was verified with the application running in the interactive user session. Keep the export-capable application in Session 1; a non-interactive Session 0 launch does not provide the required interactive Word automation context.

### Quotation-to-invoice conversion regression

A synthetic quotation was created through the public UI/API path, issued, accepted, converted and the resulting invoice issued through the public EGO Browser UI:

- Source quotation: `QUO-2026-004`
- Resulting invoice: `INV-2026-003`
- Gross subtotal: R275.00
- Line discount: R13.75 (500 basis points)
- Document discount: R5.23 (200 basis points)
- Total discounts: R18.98
- VAT: R0.00
- Final invoice total: R256.02
- The quotation retains its R50.00 required deposit. The invoice intentionally does not copy `depositCents`, because that field is quotation-only; money received after issue is recorded as an invoice payment.
- Conversion preserves the line/document discount calculations, subtotal/tax/total, work items, intake, diagnostics, authorization, terms, exclusions, turnaround and notes.
- Database verification confirmed the quote is `converted` with `deposit_cents=5000`; the invoice is `sent`, has `deposit_cents=NULL`, `subtotal_cents=27500`, `document_discount_basis_points=200`, `document_discount_cents=523`, `discount_cents=1898`, `tax_cents=0` and `total_cents=25602`.
- The quotation creation idempotency key has exactly one ledger row.
- `INV-2026-001` and `INV-2026-002` are retained as superseded synthetic artifacts from the pre-fix conversion iterations. Do not use them as financial acceptance samples. `INV-2026-003` is the validated sample.

### Export artifacts and visual checks

All exports below were downloaded through the public JobCard UI using the existing EGO Browser TaskSpace. DOCX packages passed ZIP CRC and XML parsing. PDFs have a valid PDF header and EOF marker; page-tree counts match the expected layout.

| Document | DOCX size / SHA-256 | PDF size / SHA-256 | PDF pages |
|---|---|---|---:|
| `JC-2026-001` | 2,827 bytes / `616238F818528A399F2A37309F1018B7F77D0B4C2E0FDFD1F67A9C691567180A` | 206,933 bytes / `327DD4635BCD50D6AEAF34859BC87EBBA0C1B459A910F71B7EA223BBE0454C97` | 1 |
| `QUO-2026-002` | 3,370 bytes / `3A3955F9DC73CBD43EEDFBA1BF151C6A30F8487D4C1430EC4B7C713830435033` | 221,246 bytes / `995D9FE058C882A8AD698ABF2A00428D743A3716EDEB19B77F13058E4F0AF3BF` | 2 |
| `INV-2026-003` | 3,510 bytes / `D84D5180A62B3251DBF52927C28943411FDCB26139F6A176A1BF54CFD3DE6431` | 265,958 bytes / `D8824AF2AA42A2C18F45102FE57D07E39E5DF7056E477E5BED767E0C22860C09` | 2 |

Word 16.0 visual screenshots are retained under `C:\Temp\JOBCARD-E2E-20261219`:

- `JC-2026-001-v47-word-page-1.png`
- `QUO-2026-002-v45-word-page-1.png` and `QUO-2026-002-v45-word-page-2.png`
- `INV-2026-003-final-word-page-1.png` and `INV-2026-003-final-word-page-2.png`

The job card fits on one page. The quotation and invoice use two pages; the Payment Details block stays together on one page. No clipped or overlapping content was observed. The invoice export shows the reconciled line/document discounts, current synthetic bank details, invoice payment reference and actual outstanding balance.

The normal interactive OS Save As confirmation remains unverified. EGO's download event plus explicit `saveAs` successfully saved all three formats, but this bypasses the browser's native save prompt. The `window.print()` action did not produce a testable native dialog in the existing TaskSpace; no new browser profile or TaskSpace was created.


### v49 configured-session export acceptance (2026-12-19)

Used the existing EGO Browser TaskSpace "JobCard new ChatGPT TODO session" and its agent-owned Page p4. The running jobcard-v49.exe was confirmed at 127.0.0.1:8080, running as the logged-in coff3 user at limited privilege with its existing JobCard-Experiments data root. The public ideagazm.dpdns.org page redirected to Cloudflare Access login after its session expired, so the acceptance actions used loopback. No login was attempted, no Access policy or Cloudflare Tunnel setting was changed, and no authentication control was bypassed.

Synthetic invoice INV-2026-004 (E2E Refund UI 20261219) was used throughout: invoice total R1,000.00, payments received R750.00, outstanding R250.00.

- PDF UI download: clicked Download PDF on the invoice detail page. The browser emitted a completed download for INV-2026-004.pdf, saved as C:\Temp\INV-2026-004-v49-ui-retest.pdf (224,017 bytes; SHA-256 B816A8E36F60EE554F8E4066FDFCB5832794ADF8C915E9F9D5048742FC60D276). The file parses as a two-page PDF. Text extraction confirmed invoice/client identity, financial breakdown, R750.00 received, R250.00 balance, payment details and sign-off. Both pages of this actual UI download were visually inspected in Acrobat: no clipped tables, overlap or missing financial values. Screenshots: C:\Temp\INV-2026-004-v49-ui-pdf-page1-final.png and C:\Temp\INV-2026-004-v49-ui-pdf-page2.png.
- DOCX visual review: the previously downloaded INV-2026-004-v49.docx (3,376 bytes; SHA-256 545C30D7413BBC0E3BC94C5D5E452350648B4B4B5BE94511C6CC17BE48208ED4) was opened in Word 16.0. Both pages were inspected. The two-page layout keeps the invoice/client details on page 1 and the financial table, payment details and sign-off on page 2; content is readable and not clipped. Screenshots: C:\Temp\INV-2026-004-word-page-1.png and C:\Temp\INV-2026-004-word-page-2.png.
- Register XLSX UI download: navigated to the actual Register screen and clicked Export (.xlsx). The browser emitted a completed download for jobcard-register-2026-12-19.xlsx, saved as C:\Temp\JobCard-register-export-20261219.xlsx (7,480 bytes; SHA-256 3A5B0A7E124515F58CF0D7A4E39AA9E10968DE821F5338820AA48B48E204DBD8). ZIP integrity passed. The Register worksheet contains 13 rows and 13 columns with all expected headers. The INV-2026-004 row maps to the correct client/reference, dates, R1,000 total, R750 paid, R250 balance and partially_paid status.
- Remaining limitation: the browser's download event plus EGO saveAs verifies the actual application download action and saved bytes, but it bypasses the browser's native OS Save As prompt. That prompt remains unverified; no global browser download preference was changed to force it.

The PDF and DOCX visual checks and the actual UI PDF/XLSX download checks are complete. The running v49 process on port 8080 and Cloudflare Tunnel configuration were left unchanged.


### v49 responsive primary-screen sweep (2026-12-19)

Used the existing EGO Browser TaskSpace and its agent-owned Page p4 against the loopback v49 application with synthetic JobCard-Experiments data. All nine primary screens loaded at each viewport: Dashboard, Register, Clients, Inventory, Catalogue, Suppliers & Couriers, Contracts, Approvals and Settings.

| Viewport | Screens loaded | Horizontal overflow | Unnamed visible controls |
|---|---:|---:|---:|
| 390 × 844 | 9/9 | 0 | 0 |
| 768 × 1024 | 9/9 | 0 | 0 |
| 1440 × 1100 | 9/9 | 0 | 0 |

The audit measured document and body scroll widths against window.innerWidth. At 390px, document/body/main widths remained exactly 390px for all screens. At tablet and desktop widths, measured widths were equal to or below the viewport (the 15px difference on several screens is the vertical scrollbar, not horizontal overflow). Visible buttons, links, inputs, selects and textareas were checked for an accessible name using ARIA labels/references, associated labels, titles or visible link/button text; no unnamed visible controls were found at any of the three sizes.

All 27 viewport screenshots were captured and reviewed in contact sheets:
- C:\Temp\JOBCARD-E2E-20261219\responsive\390-contact-sheet.png
- C:\Temp\JOBCARD-E2E-20261219\responsive\768-contact-sheet.png
- C:\Temp\JOBCARD-E2E-20261219\responsive\1440-contact-sheet.png

Individual screenshots for each screen and viewport are in the same directory. This is an agent visual/layout review of the nine primary screens. Human sign-off, document editor/detail screens, full keyboard traversal beyond the mobile navigation, screen-reader announcements and remaining per-control action/loading/failure checks remain separate acceptance work. Navigation was read-only; no business records were changed.


### v50 navigation disclosure and editor-recovery safety acceptance (2026-12-19)

The responsive/accessibility sweep found that the mobile navigation toggle and desktop New Document disclosure did not expose their expanded state. Navbar now exposes aria-expanded and aria-controls for both disclosures, keeps each controlled panel in the DOM with its hidden state, labels the primary/mobile navigation landmarks, and labels the desktop document-creation options group.

Browser acceptance against the updated source and fresh v50 executable candidate:
- At 390px, the mobile toggle starts collapsed with a hidden controlled panel. Enter opens it and updates aria-expanded=true. The panel exposes all nine navigation actions and all three create-document actions.
- Tab traverses Dashboard, Register, Clients, Inventory, Catalogue, Suppliers, Contracts, Approvals, Settings, Create Invoice, Create Quotation and Create Job Card, then continues to the dashboard year selector without a focus trap. Selecting Inventory changes the route and closes the panel.
- At 1440px, the desktop New Document disclosure exposes New Invoice, New Quotation and New Job Card. Its trigger is layered above the outside-click backdrop, so clicking the trigger again closes the panel; clicking outside also closes it.
- Escape closes both mobile and desktop disclosures, sets aria-expanded=false/hidden=true, and returns focus to the corresponding trigger. Browser acceptance verified focus inside each panel before pressing Escape.
- Added src/components/Navbar.test.ts for the rendered closed-state ARIA relationships. The targeted test passed; all 107 frontend tests passed; TypeScript typecheck passed; the desktop build transformed 1,802 modules. The full Go test suite and go vet also passed. The fresh embedded bundle was checked for the ARIA, z-index and Escape-handler code.

The mobile Create Invoice action exposed an existing local editor recovery copy from an earlier session. Restore edits and Discard recovery were deliberately not activated. Back to Register returned safely, and reopening the editor still showed the same recovery prompt. The pre-existing recovery copy was preserved for the user's decision; no draft was saved or issued.

The v49 test-data backup was created and verified, then restored to an isolated test directory. The v50 candidate executable was built at C:\Temp\JobCard-v50-UI-Test\jobcard-v50.exe (27,501,056 bytes; SHA-256 E80EF0D712C23A4239E17689054C001E54B58C2F142AA59536BDF099C29A66D3). It ran as the limited coff3 user on loopback port 3001 against the restored copy. The Register view loaded 11 documents including INV-2026-004. The isolated database reports SQLite integrity ok and zero foreign-key violations.

The temporary Vite source-test server and v50 candidate server were stopped after acceptance. The running v49 executable remains on port 8080; the v50 candidate has not been deployed. Cloudflare Tunnel configuration was not changed. Human visual sign-off, full screen-reader acceptance, broader keyboard traversal beyond the navigation disclosures, and remaining per-control action/validation/loading/failure checks remain open.

### v49 register filters and cancellation prompt UI acceptance (2026-12-19)

The live v49 Register loaded 11 synthetic documents. Read-only filter acceptance:
- Searching for ZZZ-NO-MATCH-20261219 returned 0 of 11 documents and the explicit empty state “No matching documents found”; clearing search restored all 11.
- Filtering client E2E Refund UI 20261219 returned 1 of 11 documents, INV-2026-004. Adding status Partially Paid retained that same invoice; clearing both filters restored 11 of 11.

The invoice cancellation prompt was opened on unpaid synthetic invoice INV-2026-001 without submitting a cancellation:
- The dialog clearly states cancellation is permanent and the reason will be retained in audit history.
- The reason textarea is required and capped at 1,000 characters.
- Empty submission was blocked by required-field validation. Whitespace-only submission left the dialog open because the submit handler trims and rejects blank reasons.
- A valid 87-character reason passed form validation; the modal Cancel action then closed the dialog without submitting. INV-2026-001 remained Sent.
- No cancellation or audit event was created by this UI check.

No fully paid invoice exists in the current 11-document synthetic dataset, so the paid-invoice cancellation UI case was not fabricated for this pass. The existing backend paid-invoice restriction remains covered by the prior API/Go acceptance. Other destructive-action prompts across contracts, purchases and stock-return workflows remain part of the broader audit.

### v49 inventory required-field rejection (2026-12-19)

On the Inventory screen, attempted to submit a completely blank new-purchase stock intake. The browser identified Supplier or shop, Item description and Unit cost as invalid required fields (Quantity retained its default value of 1). Submission was blocked by native constraint validation: the invalid controls remained focused/identifiable, no fetch/API request was issued, and no stock record was created. This confirms the invalid-submit path does not reach the server. The browser uses native required-field feedback here rather than a custom role=alert message; this distinction remains part of the broader validation/assistive-technology review.

### v49 read-only dashboard, register and approvals action checks (2026-12-19)

Against the existing v49 loopback application and synthetic JobCard-Experiments dataset:
- Dashboard View overdue documents navigated to Document Register and applied the Overdue status filter. The synthetic dataset currently has zero overdue matches (0 of 11); the filter state and empty-state message were consistent.
- Register Reset filters cleared the Overdue status, client selection and search query, restoring all 11 synthetic documents.
- Dashboard year selection changed to 2025 and updated the displayed invoiced-year heading to INVOICED (2025).
- Approvals Refresh completed without an error or mutation; the queue correctly remained in its empty state (No pending approvals).
- A 24-Tab keyboard traversal sample was recorded for each of the nine primary screens at 1440px. Focus remained on visible elements; screens with fewer than 24 sequential targets naturally returned focus to the document body after their available controls. This is a sampling pass, not a full keyboard sign-off.

All actions above were read-only or local view/filter changes. No business records were created, edited, approved or deleted. Evidence scripts and raw EGO output are under C:\Temp (jobcard-readonly-action-smoke, jobcard-overdue-shortcut-verify, jobcard-filter-reset-year and jobcard-primary-keyboard-audit).


## 2026-12-19 reasoned customer-document cancellation acceptance

An isolated v48 executable was built from the current source and launched on 127.0.0.1:18100 with fresh Data, Clients and Templates directories under C:\Temp\JOBCARD-CANCEL-20261219. No configured profile, production database, public listener, Cloudflare Tunnel or existing v47 process was changed.

- Executable: C:\Temp\jobcard-v48.exe; 27,642,880 bytes; SHA-256 BFA02D239F11177C2F6167F84A7BAE5BE5422F6D8B1AAF3E10EA990B4EA0A0EF.
- Synthetic client: E2E Cancellation Reason 20261219.
- Synthetic invoice: INV-2026-001, document ID doc-8ebe96bd7034, issued with R125.00 outstanding.
- EGO Browser used the existing JobCard new ChatGPT TODO session TaskSpace and its existing p2 Page. The invoice detail displayed the Cancel action. Clicking it opened the accessible Cancel Document dialog with a required Reason for cancellation textarea and clear permanent-cancellation/audit-history explanation.
- Entered: Customer cancelled after reviewing the estimate. No work was started. The UI closed the dialog and refreshed the invoice detail to Cancelled; the cancel action was no longer available.
- Direct SQLite verification found exactly one document_cancelled audit row targeting doc-8ebe96bd7034. Its JSON detail records fromStatus=sent, toStatus=cancelled and the exact reason above. The document row itself is cancelled.
- API regression coverage rejects a missing reason without changing the document; injects an audit insertion failure and verifies the status rolls back to sent; then removes the trigger and verifies successful cancellation and exactly one target-linked audit event.
- Existing payment API regression continues to prove that a paid invoice cannot be cancelled, even with a reason. The MCP tool now requires the reason before creating the pending app approval and carries it unchanged into approved execution.
- Evidence: C:\Temp\ego-cancel-prompt.txt, C:\Temp\ego-cancel-submit.txt, C:\Temp\verify_cancel_audit.py, and the isolated database above.
- Validation: focused Go core/API/MCP suites passed; go vet ./..., TypeScript typecheck, 104 frontend tests, API documentation registry test and git diff --check passed. Full Go suite passed before the final MCP reason-schema change; focused core/API/MCP suites passed after that change.

The reason-capture and target-linked audit acceptance is complete for the HTTP UI and MCP approval path. The isolated v48 integrity scan reported zero findings, SQLite integrity_check returned ok and foreign_key_check returned no rows. The isolated v48 listener was stopped after acceptance; configured v47 on port 8080 remained available and returned HTTP 200.


## 2026-12-19 v48 promotion to the configured experimental profile

After isolated reasoned-cancellation acceptance and a zero-finding integrity scan, v48 was promoted to the existing experimental profile.

- Deployed executable: %LOCALAPPDATA%\JobCard-Experiments\jobcard-v48.exe
- Size: 27,642,880 bytes.
- SHA-256: BFA02D239F11177C2F6167F84A7BAE5BE5422F6D8B1AAF3E10EA990B4EA0A0EF.
- The previous v47 executable was retained for rollback. A copy of the original Startup shortcut is at C:\Temp\JobCard-Server-pre-v48.lnk.
- The Startup shortcut now targets v48 and retains the exact existing arguments: loopback 127.0.0.1:8080, the JobCard-Experiments Data/Clients/Templates directories, open=false, tray=false and trusted-hosts ideagazm.dpdns.org.
- v47 was stopped by verified executable path/PID; v48 now owns port 8080 and local HTTP returns 200.
- The configured experimental database passed the v48 integrity scan with zero findings; SQLite integrity_check returned ok and foreign_key_check returned no rows.
- Anonymous HTTPS to https://ideagazm.dpdns.org/ still receives the expected Cloudflare Access 302 login challenge. The existing Cloudflare Tunnel, DNS, Access application and policy were not modified. This anonymous check does not claim a new authenticated public-browser workflow.
- The isolated 18100 test server was stopped. The production profile and production business folders were not opened or modified.


## 2026-12-19 customer invoice refund UI retry acceptance

The configured v48 experimental executable was used with the synthetic JobCard-Experiments profile. The fixture was created through the local HTTP API; refund submission and retry were actual EGO Browser UI actions in the existing TaskSpace.

- Synthetic invoice: INV-2026-004, document ID doc-959df43ae634, total R1,000.00.
- Original EFT payment: R1,000.00, payment ID pay-d58138d4b272, reference REFUND-UI-SEED.
- The invoice detail UI opened the inline Refund / reverse payment form. The form exposed refund date, amount, required reason, Record refund and Cancel actions.
- Entered a R250.00 partial refund dated 2026-12-19 with reason: Customer returned an unused component; refund approved.
- EGO wrapped the page fetch for the reversal request so the server request completed, then deliberately threw a simulated network error before the UI received the response. The UI displayed the failure alert, retained the entered amount/reason and kept the Record refund action available.
- Clicking Record refund again sent the exact same Idempotency-Key and identical JSON payload. Captured key on both attempts: payment-reversal-1797686868767-7wvdb4ra. Both payloads were identical: date 2026-12-19, amountCents 25000 and the exact reason above.
- The UI recovered to Partially Paid, showing R750.00 net received, R250.00 balance due, R250.00 refunded and one refund-history entry.
- SQLite verification found exactly one payment_reversals row for the original payment, amount 25,000 cents, with the same idempotency key and reason. Exactly one client_payment_reversed audit event targets the reversal ID and records the original payment ID, amount, date and reason. The invoice remains partially_paid.
- Evidence: C:\Temp\ego-refund-form.txt, C:\Temp\ego-refund-fail-after-commit.txt, C:\Temp\ego-refund-state.txt, C:\Temp\ego-refund-trace.txt and C:\Temp\verify_refund_ui_e2e.py.

This closes the customer invoice partial-refund UI workflow and its lost-response retry acceptance. Full refund arithmetic and reversal limits remain covered by core/API/MockApi tests; the broader Stage 3 application-wide UI, keyboard and assistive-technology acceptance remains open.


## 2026-12-19 client directory and contracts filter acceptance

The configured v49 executable was exercised through the existing EGO Browser TaskSpace using the JobCard-Experiments synthetic profile.

### Client Directory

- Exact search for E2E Refund UI 20261219 returned one client and selected that same client's detail pane, showing its one linked invoice and R250.00 balance.
- The previous implementation left the previously selected client's details visible even when the filtered list contained a different client. This mismatch was reproduced and fixed: selected details are now derived from the filtered result set, and the search handler moves the selected ID to the first match or clears it when no matches remain.
- Searching for NO-SUCH-CLIENT-20261219 displayed No clients found and cleared the stale detail pane to Select a client to view details.
- Clearing search restored the active client list and the default selected client.
- View archived clients correctly showed the empty-state message No archived clients found; Show active clients restored the active directory.
- Evidence: C:\Temp\ego-client-filter-v49.txt and C:\Temp\ego-client-filter-check.txt.

### Contracts

- Exact title search for Cloudflare POST Retry 20261219 returned only that draft contract.
- Combining that search with Active status correctly showed No contracts match this view.
- Clearing the title query while keeping Active selected returned only E2E Monthly Maintenance Contract Revised.
- Resetting status to All statuses restored all three contracts.
- Evidence: C:\Temp\ego-contracts-filter-check.txt.

The specific client-directory and contracts search/filter acceptance gaps are closed. Broader all-view control, keyboard and screen-reader acceptance remains open.


## 2026-12-19 Client Directory create/edit/archive/restore controls

The configured v49 executable was exercised through EGO Browser against the JobCard-Experiments profile using one disposable client fixture.

- New Client opened a labelled modal with all contact fields named. Submitting without the required Business / Client Name produced an inline role=alert validation message and no record was created.
- Entered a unique synthetic client with contact, phone, email, address and notes. Create Client saved it once, selected it and displayed the correct empty document-history state.
- Edit opened the existing values, changed the phone and notes, and Update Client persisted the new values in the selected detail pane.
- Archive opened the shared confirmation dialog. Cancelling the first confirmation left the client active. Confirming the second archive moved the UI to Archived Clients and retained the client's contact data and history.
- Restore returned the client to Client Directory with the edited phone/notes intact.
- Create Document opened the editor with this client preselected. No document was saved; Back to Register was used, and an existing local recovery copy was left untouched.
- Fixture: client ID cli-b8b668a4e4b6, name E2E UI Control Audit Client 20261219. Evidence: C:\Temp\ego-client-blank-validation.txt, C:\Temp\ego-client-create-submit.txt, C:\Temp\ego-client-edit-submit.txt, C:\Temp\ego-client-archive-final.txt, C:\Temp\ego-client-restore-final.txt and C:\Temp\ego-client-create-document-2.txt.

These client create/edit/archive/restore and linked-document entry controls passed this focused real-browser acceptance. Full keyboard/screen-reader acceptance remains open.


## 2026-12-19 Client Directory mobile layout and modal keyboard acceptance

EGO Browser tested the v49 Client Directory at a 390x844 CSS viewport.

- innerWidth was 390px; document and body content width were 375px, with no horizontal overflow.
- The New Client dialog received initial focus on the required client-name field.
- Nine successive Tab presses moved through contact, phone, email, address, notes, Cancel, Create Client and Close, then wrapped back to client-name. Every focused element remained inside the dialog.
- Escape closed the dialog and restored focus to the New Client trigger.
- The browser viewport was restored to 1440x900 after the test.
- Evidence: C:\Temp\ego-client-modal-390-keyboard.txt and C:\Temp\ego-client-mobile-width.txt.

This is a focused Client Directory keyboard/mobile acceptance, not a screen-reader sign-off. Application-wide keyboard and assistive-technology acceptance remains open.
