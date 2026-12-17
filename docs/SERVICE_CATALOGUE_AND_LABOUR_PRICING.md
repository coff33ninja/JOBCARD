# Service Catalogue & Labour Pricing

Status: partially implemented. The 67-entry catalogue, document picker, usage ranking and quick picks are implemented. Catalogue administration/edit/archive UI and visual acceptance remain open.
Data: [`seed/service-catalogue.json`](../seed/service-catalogue.json) — 67 services, transcribed from the published pricing page
Related: [PROCUREMENT_SUPPLIERS_AND_COURIERS.md](PROCUREMENT_SUPPLIERS_AND_COURIERS.md)

Scope: a selectable price list for labour and services, how a selected service fills a job card, quotation, or invoice, and how the catalogue is imported and versioned.

---

## 1. What this replaces

Today every labour line is typed from memory. `R450` on `INV-2026-001`, `R250` on `INV-2026-005`, and `R1,300` on Lizel's battery all came from a human. That produces three problems:

1. Inconsistent prices for the same work.
2. No record of which service was actually sold, so you cannot answer "what do I charge for this?" or "what do I do most often?".
3. The published price list and the invoices drift apart.

The catalogue fixes all three by making the price list a table, and by copying the service text and price onto the document at the moment it is selected.

---

## 2. Three axes, not one

The published page mixes three different things in its labels. Model them separately or the data will be wrong.

| Axis | Values | Example |
|---|---|---|
| **Category** | remote, onsite, workshop, business, managed, networking | "Business IT Services" |
| **Delivery mode** | remote, onsite, workshop, hybrid | "Onsite or Remote" |
| **Price basis** | fixed, from, custom, per_unit | "From R450" |

A service in the *Business* category can be delivered remotely (`BIZ-09`), onsite (`ONS-12` is *Onsite* category), or either (`BIZ-01`). The card label "Onsite Visit" is a delivery mode, not a category.

Counts after transcription:

| Category | Services |
|---|---:|
| Remote IT Support | 13 |
| Onsite IT Support | 12 |
| Computer Repairs & Drop-off | 12 |
| Business IT Services | 11 |
| Managed IT (MSP) | 11 |
| Networking & Infrastructure | 8 |
| **Total** | **67** |

Price basis: 20 fixed, 31 from, 15 custom, 1 per-unit. Quote-gated: 30.

---

## 3. Data model

### 3.1 `service_categories`

A lookup table rather than a `CHECK`, because you will add categories.

```sql
CREATE TABLE IF NOT EXISTS service_categories(
  key        TEXT PRIMARY KEY,
  label      TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0
);
```

### 3.2 `services`

```sql
CREATE TABLE IF NOT EXISTS services(
  id              TEXT PRIMARY KEY,
  code            TEXT NOT NULL UNIQUE,          -- REM-01, ONS-04, WS-12
  name            TEXT NOT NULL,
  category        TEXT NOT NULL REFERENCES service_categories(key),
  delivery_mode   TEXT NOT NULL CHECK(delivery_mode IN
                    ('remote','onsite','workshop','hybrid')),
  price_basis     TEXT NOT NULL CHECK(price_basis IN
                    ('fixed','from','custom','per_unit')),
  price_cents     INTEGER CHECK(price_cents IS NULL OR price_cents >= 0),
  price_unit      TEXT NOT NULL DEFAULT 'service' CHECK(price_unit IN
                    ('service','hour','device_month','visit','pc')),
  duration_text   TEXT NOT NULL DEFAULT '',
  description     TEXT NOT NULL DEFAULT '',
  outcome         TEXT NOT NULL DEFAULT '',
  exclusions      TEXT NOT NULL DEFAULT '',
  notes           TEXT NOT NULL DEFAULT '',
  quote_required  INTEGER NOT NULL DEFAULT 0 CHECK(quote_required IN (0,1)),
  booking_action  TEXT NOT NULL DEFAULT 'book' CHECK(booking_action IN ('book','quote')),
  sort_order      INTEGER NOT NULL DEFAULT 0,
  active          INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL,
  CHECK (
    (price_basis = 'custom' AND price_cents IS NULL) OR
    (price_basis <> 'custom' AND price_cents IS NOT NULL)
  )
);
CREATE INDEX IF NOT EXISTS idx_services_category ON services(category, sort_order);
CREATE INDEX IF NOT EXISTS idx_services_active ON services(active, name);
```

`quote_required` is independent of `price_basis`. Several services show both a starting price and "Request a Custom Quote" (`ONS-05`, `ONS-08`, `NET-01`, `BIZ-03`). Those are `price_basis = 'from'` with `quote_required = 1`.

### 3.3 `service_price_history`

Prices will change. A quotation sent in October must not silently follow a November price change, so the line stores a snapshot (section 3.4) and the catalogue keeps an audit trail.

```sql
CREATE TABLE IF NOT EXISTS service_price_history(
  id          TEXT PRIMARY KEY,
  service_id  TEXT NOT NULL REFERENCES services(id) ON DELETE CASCADE,
  price_basis TEXT NOT NULL,
  price_cents INTEGER,
  changed_at  TEXT NOT NULL,
  note        TEXT NOT NULL DEFAULT ''
);
```

Write a row only when `price_cents` or `price_basis` actually changes during import or edit.

### 3.4 Snapshot on the document line

`documents.lines` is JSON, so this is additive and needs no migration:

```json
{
  "description": "Desktop & Laptop Onsite Troubleshooting",
  "detail": "In-person diagnosis of hardware instability, power supply issues, peripheral malfunctions, and thermal throttling.",
  "qty": 1,
  "unitPriceCents": 45000,
  "totalCents": 45000,
  "serviceId": "svc-...",
  "serviceCode": "ONS-01",
  "priceBasis": "from",
  "cataloguePriceCents": 45000
}
```

`Line` in `backend/internal/domain/domain.go` gains four optional fields. Go ignores unknown JSON on read, and the UI type is additive, so old documents keep working. Revisions already snapshot the whole document, so history is preserved for free.

Do **not** rely on a join to `services` when rendering a document. The snapshot is the source of truth for an issued document.

### 3.5 Reporting without a join table

Because the service id lives in the line JSON, "most used services" is a JSON1 query:

```sql
SELECT json_extract(value, '$.serviceCode') AS code, COUNT(*) n
FROM documents, json_each(documents.lines)
WHERE json_extract(value, '$.serviceCode') IS NOT NULL
GROUP BY code ORDER BY n DESC;
```

Only add a `document_services` table if JSON1 is unavailable in the chosen driver.

---

## 4. Pricing rules

| Basis | Store | Add to quote | Issue an invoice? |
|---|---|---|---|
| `fixed` | exact cents | line at `price_cents` | yes |
| `from` | minimum cents | line at `price_cents`, flagged "From" | only after the price is confirmed and the flag cleared |
| `custom` | null | work item only, no priced line | only after a priced line is entered manually |
| `per_unit` | rate cents | `qty × price_cents`, unit shown as "per device / month" | yes, with the unit in the description |

Rules:

1. **Indicative prices are not quotes.** Every document that contains a `from` or `custom` service gets the disclaimer in `notes` and, for quotations, in `terms`:

   > Indicative pricing. Final cost is confirmed after diagnosis and your written approval. No unapproved work is billed.

2. **Diagnostic before repair.** A diagnostic service (`WS-01`, `WS-02`) produces findings. Any additional work becomes a quotation. The client approves through the existing `authorization` signature fields before the invoice is issued. This matches the published promise and needs no new tables.

3. **Never auto-issue.** Selecting a service never issues a document and never records a payment.

4. **Editing is allowed.** The price on a line can be raised or lowered. The snapshot keeps what the catalogue said at selection time.

5. **Non-VAT.** `vatRegistered: false` in the catalogue; all prices are gross. If VAT registration happens later, the catalogue prices need a decision: keep gross and back out VAT, or reprice.

---

## 5. What gets appended to a document

When one or more services are added, the server writes:

| Document field | Source |
|---|---|
| `lines[].description` | `services.name` |
| `lines[].detail` | `services.description` |
| `lines[].unitPriceCents` | `services.price_cents` (0 for `custom`) |
| `lines[].serviceId`, `serviceCode`, `priceBasis`, `cataloguePriceCents` | snapshot |
| `work_items[].title` | `services.name` |
| `work_items[].detail` | `services.outcome` |
| `scope` | joined service names, or `name + " (+N more)"` |
| `exclusions` | appended `services.exclusions`, de-duplicated, one per line |
| `notes` | appended `services.notes` and the disclaimer when basis is `from`/`custom` |
| `turnaround` | `services.duration_text` when the document has none |

That mapping is the "append docs where needed" part: one click fills the job card, the quotation line, the exclusions, and the turnaround, and the text is the same text that appears on the website.

For an invoice, only `lines` and `notes` are appended. Work items belong on the job card.

---

## 6. API

```text
GET  /services?category=&deliveryMode=&priceBasis=&q=&active=true
GET  /services/{id}
POST /services                      (catalogue admin)
PUT  /services/{id}
POST /services/{id}/archive
GET  /services/usage                 (implemented; returns top 8)
POST /documents/{id}/services       { "services": [{ "serviceId": "...", "qty": 1 }] }
```

`POST /documents/{id}/services` is the click-and-select endpoint. It:

- rejects issued or archived documents (`CANNOT_EDIT_ISSUED`, `DOCUMENT_ARCHIVED`);
- rejects `custom` services in an invoice draft;
- appends lines and the fields in section 5 in one transaction;
- returns the updated document, so the editor does not need a second fetch.

Error codes to add: `SERVICE_INACTIVE`, `SERVICE_PRICE_UNCONFIRMED`, `SERVICE_NOT_QUOTABLE`.

`GET /services/usage` returns code, name, count, last used. Used for the quick-pick row.

---

## 7. UI

### 7.1 Service picker

A modal opened from **Add service** in the job card editor and the quotation editor:

```text
[ Search services… ]         Category: [ All v ]  Delivery: [ All v ]

Remote IT Support (13)
  [ ] REM-01  Driver Installation & Troubleshooting       R200   30–45 mins
  [ ] REM-02  Windows Update Troubleshooting              R250   45–60 mins
  [x] REM-04  SSD Health & Storage Assessment             R150   30 mins

Onsite IT Support (12)
  [x] ONS-01  Desktop & Laptop Onsite Troubleshooting     From R450  1–2 hrs

Selected: 2 services · Indicative R600.00
                              [ Add to document ]
```

Behaviour:

- Multi-select with a running indicative total.
- `custom` rows show "Quote required" instead of a price and add no line.
- `from` rows show "From R450.00" and a small note that the final price is confirmed after diagnosis.
- Category tabs match the six published categories.
- Sorting: catalogue order, name, price low/high.
- Keyboard: type to filter, space to toggle, enter to add.

### 7.2 Quick pick

On the job card, six chips for the most-used services from `GET /services/usage`, plus "More…". Typical first set: `REM-10`, `REM-06`, `REM-01`, `WS-02`, `ONS-01`, `BIZ-10`.

### 7.3 Catalogue admin

Under Settings, a table of all 67 with inline edit for price, duration, active. Editing a price shows "This changes the catalogue price. Existing documents keep their quoted price." and writes `service_price_history`.

Archiving a service hides it from the picker. It never removes it from an issued document.

---

## 8. Import

`seed/service-catalogue.json` is the authoritative transcription. Import is an upsert by `code`:

1. Upsert categories.
2. Upsert services; `INSERT ... ON CONFLICT(code) DO UPDATE`.
3. If price or basis changed, insert one `service_price_history` row.
4. Never delete. A service missing from a newer file is set `active = 0`, not removed.

Command shape, following the existing `--seed` flag:

```text
jobcard.exe --import-services seed/service-catalogue.json
```

The import must be idempotent: running it twice produces 67 services and zero duplicate history rows.

---

## 9. The catalogue

Authoritative text, descriptions, outcomes, exclusions, and notes are in the JSON. This is the index.

### Remote IT Support (13)

| Code | Service | Price | Duration |
|---|---|---|---:|
| REM-01 | Driver Installation & Troubleshooting | R200 | 30–45 mins |
| REM-02 | Windows Update Troubleshooting | R250 | 45–60 mins |
| REM-03 | Blue-Screen & Boot Problem Diagnosis | R300 | 45–75 mins |
| REM-04 | SSD Health & Storage Assessment | R150 | 30 mins |
| REM-05 | RAM Testing & Memory Troubleshooting | R200 | 45 mins |
| REM-06 | Browser Cleanup & Configuration | R150 | 30 mins |
| REM-07 | Microsoft 365 & Office Configuration | R250 | 45–60 mins |
| REM-08 | Remote Printer Troubleshooting | R200 | 30–45 mins |
| REM-09 | Basic File Recovery Assessment | R250 | 45 mins |
| REM-10 | PC Optimization & Maintenance | R250 | 45–60 mins |
| REM-11 | Software Installation & Setup | R200 | 30–45 mins |
| REM-12 | Windows Clean Install Preparation & Guidance | From R300 | 60 mins |
| REM-13 | Remote Assistance for Business Users | From R350 | 1 hour block |

### Onsite IT Support (12)

| Code | Service | Price | Duration |
|---|---|---|---:|
| ONS-01 | Desktop & Laptop Onsite Troubleshooting | From R450 | 1–2 hours |
| ONS-02 | New Workstation Deployment & Setup | From R400 | 1–1.5 hours per PC |
| ONS-03 | Router & Wi-Fi Troubleshooting | From R450 | 1–2 hours |
| ONS-04 | Small-Office Network Configuration | Custom | 2–4 hours |
| ONS-05 | Access Point Installation & Configuration | From R500 | 2 hours |
| ONS-06 | Office Network Printer & Scanner Setup | From R400 | 1–1.5 hours |
| ONS-07 | Onsite Workstation Physical Maintenance | R300 | 45 mins per PC |
| ONS-08 | Small Business IT Assessment & Audit | From R750 | 2 hours + report |
| ONS-09 | Desk & Rack Cable Clean-up | From R350 | 1–2 hours |
| ONS-10 | Ethernet & LAN Connectivity Troubleshooting | From R400 | 1 hour |
| ONS-11 | New Employee IT Onboarding Visit | From R450 | 1.5 hours |
| ONS-12 | Business IT Consultation & Planning | R500 | 1.5 hours |

### Computer Repairs & Drop-off (12)

| Code | Service | Price | Duration |
|---|---|---|---:|
| WS-01 | Desktop Computer Hardware Diagnosis | R200 | 24–48 business hours |
| WS-02 | Laptop Hardware & Thermal Diagnosis | R250 | 24–48 business hours |
| WS-03 | SSD Upgrade & Data Migration | From R350 | Same-day / next-day |
| WS-04 | RAM Upgrade & Installation | R200 | Same-day |
| WS-05 | Clean Windows Installation & Recovery | From R450 | 24 hours |
| WS-06 | Deep Internal Cleaning & Thermal Repasting | From R350 | 1 business day |
| WS-07 | Component Replacement (PSU, GPU, Fans) | From R300 | 1 business day |
| WS-08 | Boot & Startup Troubleshooting | R300 | 24 hours |
| WS-09 | Workshop Data Recovery Assessment | From R350 | 24–48 hours |
| WS-10 | Custom PC Assembly & Cable Management | From R650 | 1–2 business days |
| WS-11 | Peripheral & External Hardware Testing | R200 | 24 hours |
| WS-12 | PC Upgrade Assessment & Roadmap | R150 | Same-day |

### Business IT Services (11)

| Code | Service | Price | Duration |
|---|---|---|---:|
| BIZ-01 | Routine Monthly PC Maintenance | R250 / device / month | — |
| BIZ-02 | IT Asset Inventory & Hardware Register | Custom | — |
| BIZ-03 | Employee Offboarding & Data Archival | From R450 | — |
| BIZ-04 | Shared Drive & Permissions Architecture | Custom | — |
| BIZ-05 | Quarterly Endpoint Security Audit | Custom | — |
| BIZ-06 | IT Infrastructure & Password Documentation | From R850 | — |
| BIZ-07 | Shared Office Printer & Scanner Support | From R350 | — |
| BIZ-08 | Office Router & Firewall Maintenance | From R500 | — |
| BIZ-09 | Software License & Subscription Audit | From R400 | — |
| BIZ-10 | Local & Cloud Backup Verification | From R450 | — |
| BIZ-11 | On-Demand Business IT Assistance | From R400 | — |

### Managed IT (11)

| Code | Service | Price | Duration |
|---|---|---|---:|
| MSP-01 | Proactive Endpoint Health Monitoring | Custom | — |
| MSP-02 | Managed Windows Patching & Updates | Custom | — |
| MSP-03 | Device Health & Lifecycle Reporting | Custom | — |
| MSP-04 | Managed Endpoint Antivirus Oversight | Custom | — |
| MSP-05 | Priority Remote Support Queue | Custom | — |
| MSP-06 | Quarterly Technology Reviews (QTR) | Custom | — |
| MSP-07 | DNS Threat Protection & Web Filtering | Custom | — |
| MSP-08 | Proactive Backup Status Monitoring | Custom | — |
| MSP-09 | Managed IT Readiness Assessment | R500 | — |
| MSP-10 | Dedicated Executive VIP Assistance | Custom | — |
| MSP-11 | Custom Service Level Agreement (SLA) | Custom | — |

### Networking & Infrastructure (8)

| Code | Service | Price | Duration |
|---|---|---|---:|
| NET-01 | Home & Small-Office Network Design | From R600 | 2–3 hours |
| NET-02 | Advanced Router & Gateway Configuration | From R500 | 1.5–2 hours |
| NET-03 | Secure Remote Access & Site-to-Site VPN | From R650 | 2 hours |
| NET-04 | Linux Server Administration & Troubleshooting | From R450 | Hourly blocks |
| NET-05 | Docker & Self-Hosted Application Deployment | From R650 | 2–3 hours |
| NET-06 | Network Attached Storage (NAS) Setup | From R700 | 2–4 hours |
| NET-07 | Mesh Wi-Fi Deployment & Tuning | From R450 | 1.5–2 hours |
| NET-08 | Structured Cabling Infrastructure Projects | Custom | — |

---

## 10. Data issues found in the source list

Flagged because they affect how the catalogue is stored, not because the prices are wrong.

| Issue | Effect | Handling |
|---|---|---|
| A 67-service list, but three pricing units are mixed in | A single `price_cents` is meaningless without `price_unit` | `price_unit` on every row |
| Category labels include a delivery mode ("Onsite Visit") | Filtering by category would mix dimensions | Separate `category` and `delivery_mode` |
| 15 services are custom, but several also show "From R" | A null price would lose the published floor | `price_cents` plus `quote_required` |
| 23 services have no duration (all Business, all MSP, cabling) | Scheduling cannot estimate them | `duration_text` empty; show "Estimate on assessment" |
| Prices are indicative, not quotes | Auto-issuing would create a false commitment | Snapshot plus disclaimer plus the `from`/custom issue rules |
| `BIZ-01` is per device per month | Needs a quantity and a recurring context | `price_unit = 'device_month'`; ties into the contracts doc |
| `NET-04` is hourly | Duration "hourly blocks" is not a finish time | `price_unit = 'hour'` |
| Overlapping services: `ONS-06` vs `BIZ-07`, `REM-13` vs `BIZ-11` | Possible double-charging on one visit | Keep both, flag the overlap in the picker when both are selected |
| No VAT | Gross prices, 0% tax | `vatRegistered: false` |
| `REM-09` and `WS-09` both concern recovery | Different scope: assessment vs workshop imaging | Keep separate; the exclusion text distinguishes them |

---

## 11. Migration

Additive. Order in `core.NewService`:

1. `ensureServiceCategoryTables`
2. `ensureServiceTables`
3. `ensureServicePriceHistoryTable`
4. import on `--import-services`, not on every start

No existing table is rebuilt. `Line` gains optional JSON fields, which needs no migration because lines are stored as text.

Backfill option: map the nine existing invoices to catalogue codes.

| Document | Current line | Catalogue match |
|---|---|---|
| INV-2026-001 | Labour R450 | `WS-02` is R250; closest is a generic labour line |
| INV-2026-005 | Google Drive integration R250 | `REM-07` R250 |
| INV-2026-006 | Battery labour R250 | `WS-04` is R200; labour here is not a catalogue item |
| INV-2026-007 | Performance tune-up R250 | `REM-10` R250 |
| INV-2026-008 | Storage diagnostics R400 | `REM-04` is R150; the job was broader |
| INV-2026-009 | Backup deployment R500 | `BIZ-10` From R450 |

Recommendation: **do not backfill**. Existing invoices stay as written. Backfilling would imply those jobs were sold from a catalogue that did not exist yet.

---

## 12. Acceptance tests

1. Import produces 67 services; counts match 13/12/12/11/11/8.
2. Importing twice creates no duplicate codes and no duplicate price-history rows.
3. Changing `ONS-01` from R450 to R500 writes one history row and leaves issued documents unchanged.
4. Adding `REM-01` to a quotation creates one R200 line, a work item, and fills the scope.
5. Adding `ONS-01` creates a R450 line flagged `from` and appends the disclaimer.
6. Issuing an invoice with an unconfirmed `from` line fails with `SERVICE_PRICE_UNCONFIRMED`.
7. Adding `ONS-04` (custom) creates a work item but no priced line.
8. Adding `BIZ-01` with quantity 4 totals R1,000 and shows "per device / month".
9. `WS-03`'s exclusion appears in the document's exclusions exactly once.
10. `WS-01`'s duration becomes the document turnaround.
11. Archiving a service removes it from the picker but not from an existing quotation.
12. The picker's indicative total equals the sum of the lines it creates.

---

## 13. Open decisions

| Decision | Recommendation |
|---|---|
| Add a catch-all "Labour (hourly)" service for work outside the 67? | Yes, as `LAB-01`, priced at your standard hourly rate, and mark it active only if you actually use it |
| Credit the diagnostic fee against the repair? | Common practice, but a business call. If yes, the quotation needs a `less diagnostic paid` line |
| Callout fee separate from the first hour? | Not in the published list; leave out until you price it |
| Round "from" prices to the nearest R50? | Keep the published figures exactly; they are already round |
| Show indicative prices on the client PDF? | Yes for quotations, with the disclaimer; invoices carry firm prices only |
| Multi-service discount? | None; a discount line is easier to audit than a changed unit price |
| Per-device monthly service: invoice or contract? | Contract (see the contracts doc), one invoice per month |
| Store the catalogue in the DB only, or also keep the JSON? | Both: JSON is the versioned source, DB is the live price list |
| Who can edit prices? | Single-user app, so anyone with the app; still write history |

---

## Implementation status

Implemented (backend, tested):

- `POST /documents/{id}/services` with `{ "services": [{ "serviceId": "...", "qty": 1 }] }`. Returns the updated document. Quantity defaults to 1.
- Line snapshot fields `serviceId`, `serviceCode`, `priceBasis`, `cataloguePriceCents` (optional, additive).
- Section 5 mapping: quotations and job cards get lines, work items, scope (only when empty), exclusions (de-duplicated), notes and turnaround (only when empty). Invoices get lines and notes only. `custom` services add a work item and no priced line. `per_unit` lines show the unit in the description.
- The indicative-pricing disclaimer is added to `notes`, and to `terms` on quotations, once, when any `from` or `custom` service is added.
- Error codes: `CANNOT_EDIT_ISSUED`, `DOCUMENT_ARCHIVED`, `INVALID_STATE` (not a draft), `SERVICE_INACTIVE`, `SERVICE_NOT_QUOTABLE` (custom service on an invoice), `VALIDATION_FAILED` (empty selection, unknown service, quantity below 0). The request is all-or-nothing.
- Issuing an invoice that still has a line with `priceBasis: "from"` fails with `SERVICE_PRICE_UNCONFIRMED`. To confirm a price, update the draft line to `priceBasis: "fixed"` with the agreed price. Quotations can be issued with `from` prices.
- MCP tools `list_services` (slim rows) and `add_services`. `update_draft` lines accept the snapshot fields so a rewrite does not drop the flag.

Implemented on 2026-12-17: the document editor opens a service-picker modal backed by `GET /services` and `GET /services/categories`, with search across code/name/description, category and delivery-mode filters, catalogue/name/price sorting, quantity selection, fixed/from/per-unit/custom price labels, and an indicative running total. Custom services remain visible but are disabled for invoices. `POST /documents/{id}/services` is exposed through `ApiClient`; the editor creates a draft first when necessary, then adds selected services and refreshes editor state. `MockApi` uses the same domain rules and seed catalogue.

Implemented on 2026-12-17: migration v19 adds append-only `service_usage_events`. The add-services transaction records service ID, document ID, quantity and timestamp without copying client contact data. `GET /services/usage` returns the top eight by selection frequency and recency. The picker displays the five most frequently selected compatible services as quick-pick chips. Backend and MockApi tests cover usage ranking; frontend typecheck and 72 tests pass, and `go test ./...` passes.

Implemented on 2026-12-17: the Catalogue navigation screen loads active and archived services, searches entries, edits service content and pricing, displays price history, and archives/restores entries. `PUT /services/{id}` appends price history only when the price or basis actually changes and writes an audit event in the same transaction. Archive/restore actions also write audit events without deleting service, price or usage history. `GET /services/{id}/price-history` supplies the visible history table. Backend tests verify that existing document line snapshots remain unchanged after a catalogue price edit.

Still not built: adding new service entries and category administration from the UI, plus visual browser acceptance across quotation, invoice and job-card flows. The JSON catalogue import remains the supported way to add the initial catalogue set.
