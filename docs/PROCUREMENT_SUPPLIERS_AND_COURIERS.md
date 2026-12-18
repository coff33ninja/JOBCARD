# Procurement, Suppliers & Couriers ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â Design and Capability Gaps

Status: partially implemented. Migrations v21-v37 provide supplier/courier master data, purchase orders, partial/complete receiving, multi-parcel shipment tracking, selectable value/quantity/weight/equal landed-cost allocation, supplier invoices, append-only supplier payments and payment reversals, append-only supplier credit notes, private invoice documents/payment proofs, immutable supplier invoice-line reconciliation, immutable supplier payment batches with multi-invoice allocations, append-only stock adjustments, supplier returns with reserved stock and credit-note reconciliation, customer stock reservations with expiry and conversion to invoice allocation, optional serial/warranty lifecycle tracking, and courier-tracked supplier-return dispatches with private proof files. Supplier, courier, courier-service, purchase, shipment, parcel, invoice, payment, batch, reversal, credit-note, reconciliation, stock-adjustment, supplier-return, courier-dispatch/proof, stock-reservation and serial/warranty APIs are implemented with audit coverage. Purchases includes order editing, receiving, courier tracking, invoice/payment management and the supplier return lifecycle. Inventory supports stock write-offs, physical count corrections, customer reservations, conversion/release, serial capture, warranty/repair events and immutable unit history. Complete browser acceptance remains open.
Companion: [CONTRACTS_AND_PAYMENT_PROOFS.md](CONTRACTS_AND_PAYMENT_PROOFS.md)
Labour pricing: [SERVICE_CATALOGUE_AND_LABOUR_PRICING.md](SERVICE_CATALOGUE_AND_LABOUR_PRICING.md)

Scope: supplier and courier records, purchase and delivery costs, landed cost per part, and a prioritised list of capabilities the app does not have yet.

---

## 1. What exists today

| Table | Columns that matter here | Limitation |
|---|---|---|
| `suppliers` | Contact details, VAT number, account reference, payment terms, lead time, notes, archive timestamps | Master-data UI/API, invoice/payment ledger, private attachments, reversals, credit notes, immutable line-level invoice reconciliation and multi-invoice payment batches are implemented in migrations v25-v30 |
| `couriers` | Name, phone, email, account reference, tracking URL, notes, archive timestamps | Master-data UI/API and purchase shipment records exist; automatic carrier event polling/webhooks are not integrated |
| `courier_services` | Pricing model, base/per-kg/per-km/minimum/free-over/fuel surcharge/zone | Actual freight is entered per shipment and allocated by value; rate-card estimates do not yet calculate the booked charge |
| `purchases` / `purchase_lines` | Supplier, PO reference, dates, lifecycle, ordered/received quantities, unit cost and markup | Draft/order/cancel, receiving, shipment, supplier invoice, individual payment and combined-remittance workflows are implemented |
| `supplier_payment_batches` / `supplier_payment_allocations` | Supplier remittance date, total, method/reference, child payments, target invoices and allocated cents | Immutable batch and allocations; each child remains a normal per-invoice payment with its own proof and reversal history |
| `stock_intakes` | `source`, `supplier` text snapshot, nullable `supplier_id`, `couriered`, `courier_cost_cents`, `created_at` | Legacy names backfilled and new purchases linked; one courier charge for the whole intake |
| `stock_items` | `description`, `quantity_received`, `unit_cost_cents`, `markup_percent` 8ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Â¦ÃƒÂ¢Ã¢â€šÂ¬Ã…â€œ10, `courier_allocated_cents` | Optional serial tracking is enabled per intake; reorder level/category remain future fields; supplier is inherited from intake |
| `stock_serials` | Stock item, globally unique serial number, stock/allocation status, warranty dates/terms/status | Migration v36; one row per serialized unit, linked to allocations and supplier returns |
| `stock_serial_events` | Serial, stock/warranty state transition, note, optional related serial, idempotency fingerprint | Migration v36 append-only unit, warranty, repair and replacement history |
| `stock_return_serials` | Supplier return and exact serial units | Migration v36; immutable mapping preserves which physical units were sent back |
| `stock_allocations` | `item_id`, `client_id`, `quantity`, `courier_cost_cents`, `invoice_id`, nullable `reservation_id` | Migration v35 links a converted client reservation to its resulting allocation; v36 links exact serial units through their serial records |
| `stock_adjustments` | Stock item, adjustment kind, signed quantity delta, before/after quantities, reason, idempotency fingerprint and timestamp | Append-only migration v33 ledger; blocks write-offs below active allocations, supplier-return reservations and customer reservations |
| `stock_reservations` | Stock item, client, optional job card, quantity, reason, optional expiry, status, idempotency fingerprint | Migration v35; reserved quantity is unavailable to all other allocations and supplier returns; convert/release/expire are guarded |
| `stock_reservation_events` | Reservation, from/to status, note and timestamp | Migration v35 append-only status and expiry history |
| `stock_returns` | Stock item, supplier, optional supplier invoice, quantity, estimated credit, reason, lifecycle status, idempotency fingerprint | Migration v34; requested/approved quantities reserve stock, dispatch removes on-hand quantity, rejection restores stock |
| `stock_return_events` / `stock_return_credit_links` | Append-only status events and one-to-one supplier credit-note reconciliation | Migration v34; status transitions and supplier/credit-note relationships are database-guarded |
| `stock_return_dispatches` | Courier/service, waybill, booked/collected/expected/delivered timestamps, dispatch status and idempotency fingerprint | Migration v37; one courier dispatch per approved supplier return; collection is the stock-dispatch boundary |
| `stock_return_dispatch_events` | Append-only courier status transitions and notes | Migration v37; immutable event trail for booking, collection, transit, delivery, exception and cancellation |
| `stock_return_dispatch_proofs` | Private handover/receipt file metadata, relative path, MIME, size and SHA-256 | Migration v37; immutable, deduplicated, verified on download and included in attachment diagnostics |
| `stock_invoice_links` | `client_id` PK, `invoice_id` | One open draft per client |

Relevant code:

- `backend/internal/core/stock.go` ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â `ensureStockTables`, `CreateStockIntake`, `allocateCourierCost`, `stockInvoiceLines`
- `backend/internal/api/server.go` ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â `/stock` routes
- `src/views/InventoryView.tsx` ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â intake form and inventory table

Consequences of the current model:

1. Purchases link to a shared supplier master record and retain the original supplier-name snapshot. Migration v25 adds supplier invoice and append-only payment records. Migration v26 adds private supplier invoice documents and payment proofs with MIME sniffing, SHA-256 integrity, deduplication, backup coverage and diagnostics. Migration v27 adds append-only full/partial payment reversals with idempotency and net-balance recalculation. Migration v28 adds append-only credit notes with separate subtotal/VAT, invoice-balance limits, idempotency, supplier-level unique references and net settlement recalculation. Migration v29 adds immutable invoice-line reconciliation with exact header subtotal/VAT matching, cumulative PO quantity limits, purchase-price variance and invoiced-before-receipt flags. Migration v30 adds one remittance header with immutable allocations across multiple invoices; each allocation is a normal child payment, so existing reversals remain per invoice. Batch, child payments, allocations and audit commit atomically. Migration v33 adds immutable stock write-offs and physical stock-count corrections, effective on-hand calculations, idempotent adjustment APIs and database guards against reducing inventory below already allocated quantities. Migration v34 adds supplier returns with idempotent creation, reserved quantities, dispatch/acceptance/rejection lifecycle, append-only status events, stock quantity integration, and one-to-one linking of an existing supplier credit note after acceptance.
2. One courier charge covers the whole intake. If half the order is collected and half is delivered, or two couriers are used, the cost cannot be represented.
3. Freight was originally split pro-rata by item value. Migration v31 now supports value, quantity, weight and equal-per-line allocation, with the selected basis and per-item weights retained in the immutable shipment allocation ledger. Manual allocation is not implemented.
4. Courier is always **absorbed into the item price**. There is no way to pass courier to the client as a separate line, which is what happened on `INV-2026-001` (the R75 courier sits as its own line, outside stock).
5. Markup is restricted to 8, 9, or 10 percent by a `CHECK` constraint. A pass-through part at cost, or an accessory at 25%, cannot be recorded.
6. Purchase orders, supplier invoice/payment status, invoice documents, payment proofs, payment reversals, supplier credit notes, invoice-line reconciliation, multi-invoice remittance batches, multiple parcels per receipt, append-only stock adjustments, supplier returns, courier dispatches/proofs, client stock reservations and serial/warranty history are now recorded. Supplier returns reserve quantities, reduce on-hand stock only when courier collection is recorded, retain waybill/status/proof history, and restore returned goods on supplier rejection. Credit notes remain linked through the existing supplier invoice ledger. Client reservations expire/release or convert to allocation; serialized units retain their own allocation and warranty history.
7. Damaged, lost and internally consumed stock can be written off, and physical stock counts can correct on-hand quantity. Supplier returns can be requested, approved, dispatched, accepted or rejected. Pending returns reserve available quantity; dispatch reduces on-hand quantity; rejection restores stock. Return history is append-only and an existing matching supplier credit note can be linked after acceptance. Database guards protect both client allocations and pending supplier-return reservations.
8. Optional serial tracking now identifies the exact SSD, battery or other serialized unit and retains its allocation, warranty and repair history. Non-serialized consumables remain quantity-tracked.

---

## 2. Implemented master data and planned procurement entities

All new tables are additive. `stock_intakes` and its rows are kept; new columns are nullable so the existing live database migrates in place.

### 2.1 `suppliers`

```sql
CREATE TABLE IF NOT EXISTS suppliers(
  id             TEXT PRIMARY KEY,
  name           TEXT NOT NULL,
  contact_person TEXT NOT NULL DEFAULT '',
  phone          TEXT NOT NULL DEFAULT '',
  email          TEXT NOT NULL DEFAULT '',
  website        TEXT NOT NULL DEFAULT '',
  account_number TEXT NOT NULL DEFAULT '',
  vat_number     TEXT NOT NULL DEFAULT '',
  address        TEXT NOT NULL DEFAULT '',
  payment_terms_days INTEGER NOT NULL DEFAULT 0,
  lead_time_days INTEGER NOT NULL DEFAULT 0,
  notes          TEXT NOT NULL DEFAULT '',
  archived_at    TEXT,
  created_at     TEXT NOT NULL,
  updated_at     TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_suppliers_name ON suppliers(lower(name));
```

Notes:

- `archived_at` mirrors `clients`, so a supplier is archived rather than deleted once purchases reference it.
- `payment_terms_days` drives "due" dates on supplier invoices.
- Do **not** add a bank-details column without deciding how it is protected. Supplier banking details are a fraud target.

### 2.2 `couriers` and `courier_services`

A courier is the company; a service is one priced option from that company.

```sql
CREATE TABLE IF NOT EXISTS couriers(
  id             TEXT PRIMARY KEY,
  name           TEXT NOT NULL,
  phone          TEXT NOT NULL DEFAULT '',
  email          TEXT NOT NULL DEFAULT '',
  account_number TEXT NOT NULL DEFAULT '',
  tracking_url   TEXT NOT NULL DEFAULT '',
  notes          TEXT NOT NULL DEFAULT '',
  archived_at    TEXT,
  created_at     TEXT NOT NULL,
  updated_at     TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS courier_services(
  id              TEXT PRIMARY KEY,
  courier_id      TEXT NOT NULL REFERENCES couriers(id) ON DELETE CASCADE,
  name            TEXT NOT NULL,              -- "Overnight", "Pudo locker", "Local run"
  pricing_model   TEXT NOT NULL CHECK(pricing_model IN
                    ('flat','per_kg','per_km','zone','percent_value','manual')),
  base_cents      INTEGER NOT NULL DEFAULT 0,
  per_kg_cents    INTEGER NOT NULL DEFAULT 0,
  per_km_cents    INTEGER NOT NULL DEFAULT 0,
  minimum_cents   INTEGER NOT NULL DEFAULT 0,
  free_over_cents INTEGER,                    -- null = no threshold
  fuel_surcharge_percent REAL NOT NULL DEFAULT 0,
  zone            TEXT NOT NULL DEFAULT '',
  notes           TEXT NOT NULL DEFAULT '',
  archived_at     TEXT,
  created_at      TEXT NOT NULL,
  updated_at      TEXT NOT NULL
);
```

`pricing_model` is a calculator hint only. The actual cost is always stored on the shipment, because real invoices differ from the rate card. The service record exists so the intake form can prefill a sensible number.

### 2.3 Purchases

Two options:

- **A. Extend `stock_intakes`** with `supplier_id`, `order_date`, `supplier_invoice_number`, `paid_at`.
- **B. New `purchases` table** that owns lines, shipments and costs, with `stock_intakes` left alone.

Recommendation: **B**, then treat `stock_intakes` as the posting record that `purchases` creates. This keeps the existing allocation code untouched and gives room for multi-line, multi-shipment orders.

```sql
-- Target design excerpt. Migrations v22-v25 implement purchase lines, receipts, shipments, supplier invoices and supplier payments.\nCREATE TABLE IF NOT EXISTS purchases(
  id                     TEXT PRIMARY KEY,
  supplier_id            TEXT REFERENCES suppliers(id),
  reference              TEXT NOT NULL DEFAULT '',   -- your order reference
  supplier_invoice_number TEXT NOT NULL DEFAULT '',
  order_date             TEXT NOT NULL,
  expected_date          TEXT,
  received_date          TEXT,
  status                 TEXT NOT NULL CHECK(status IN
                           ('draft','ordered','partially_received','received','cancelled')),
  currency               TEXT NOT NULL DEFAULT 'ZAR',
  exchange_rate          REAL NOT NULL DEFAULT 1,
  notes                  TEXT NOT NULL DEFAULT '',
  paid_at                TEXT,
  paid_method            TEXT NOT NULL DEFAULT 'EFT',
  payment_reference      TEXT NOT NULL DEFAULT '',
  created_at             TEXT NOT NULL,
  updated_at             TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_purchases_supplier ON purchases(supplier_id, order_date);

CREATE TABLE IF NOT EXISTS purchase_lines(
  id               TEXT PRIMARY KEY,
  purchase_id      TEXT NOT NULL REFERENCES purchases(id) ON DELETE CASCADE,
  description      TEXT NOT NULL,
  quantity_ordered INTEGER NOT NULL CHECK(quantity_ordered > 0),
  quantity_received INTEGER NOT NULL DEFAULT 0 CHECK(quantity_received >= 0),
  unit_cost_cents  INTEGER NOT NULL CHECK(unit_cost_cents >= 0),
  markup_percent   INTEGER NOT NULL DEFAULT 10 CHECK(markup_percent BETWEEN 0 AND 100),
  stock_item_id    TEXT REFERENCES stock_items(id),
  notes            TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_purchase_lines_purchase ON purchase_lines(purchase_id);
```

`purchase_lines.stock_item_id` links a received line to the inventory row it produced. `quantity_received < quantity_ordered` supports backorders.

Note: `stock_items.markup_percent` currently rejects anything outside 8ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Â¦ÃƒÂ¢Ã¢â€šÂ¬Ã…â€œ10. Relaxing that needs a table rebuild in SQLite because the `CHECK` is part of the table definition. Do it once, with a copy-and-rename migration, and keep 10 as the default.

### 2.4 Shipments

One purchase can arrive in several deliveries, by different couriers, at different costs.

```sql
CREATE TABLE IF NOT EXISTS shipments(
  id                TEXT PRIMARY KEY,
  purchase_id       TEXT NOT NULL REFERENCES purchases(id) ON DELETE CASCADE,
  courier_id        TEXT REFERENCES couriers(id),
  courier_service_id TEXT REFERENCES courier_services(id),
  direction         TEXT NOT NULL DEFAULT 'inbound'
                      CHECK(direction IN ('inbound','outbound','return')),
  client_id         TEXT REFERENCES clients(id),      -- outbound to a client
  waybill_number    TEXT NOT NULL DEFAULT '',
  dispatched_at     TEXT,
  delivered_at      TEXT,
  status            TEXT NOT NULL DEFAULT 'pending'
                      CHECK(status IN ('pending','in_transit','delivered','failed','returned')),
  cost_cents        INTEGER NOT NULL DEFAULT 0 CHECK(cost_cents >= 0),
  charge_to_client  INTEGER NOT NULL DEFAULT 0 CHECK(charge_to_client IN (0,1)),
  client_charge_cents INTEGER NOT NULL DEFAULT 0,
  allocation_basis  TEXT NOT NULL DEFAULT 'value'
                      CHECK(allocation_basis IN ('value','weight','quantity','equal','manual')),
  notes             TEXT NOT NULL DEFAULT '',
  created_at        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_shipments_purchase ON shipments(purchase_id);
CREATE INDEX IF NOT EXISTS idx_shipments_client ON shipments(client_id);
```

`shipment_lines` says which purchase lines and quantities travelled in that shipment. When empty, the shipment covers the whole purchase.

```sql
CREATE TABLE IF NOT EXISTS shipment_lines(
  shipment_id     TEXT NOT NULL REFERENCES shipments(id) ON DELETE CASCADE,
  purchase_line_id TEXT NOT NULL REFERENCES purchase_lines(id) ON DELETE CASCADE,
  quantity        INTEGER NOT NULL CHECK(quantity > 0),
  weight_grams    INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(shipment_id, purchase_line_id)
);
```

`weight_grams` is what makes weight-based allocation possible. Without it, `allocation_basis = 'weight'` must be rejected.

### 2.5 Other landed-cost components

Freight is not the only add-on. Imports, card fees and handling belong here.

```sql
CREATE TABLE IF NOT EXISTS purchase_costs(
  id            TEXT PRIMARY KEY,
  purchase_id   TEXT NOT NULL REFERENCES purchases(id) ON DELETE CASCADE,
  shipment_id   TEXT REFERENCES shipments(id) ON DELETE CASCADE,
  kind          TEXT NOT NULL CHECK(kind IN
                  ('freight','customs','handling','card_fee','insurance','other')),
  description   TEXT NOT NULL DEFAULT '',
  amount_cents  INTEGER NOT NULL CHECK(amount_cents >= 0),
  allocation_basis TEXT NOT NULL DEFAULT 'value'
                  CHECK(allocation_basis IN ('value','weight','quantity','equal','manual')),
  created_at    TEXT NOT NULL
);
```

Keep `shipments.cost_cents` as the freight convenience field and mirror it into `purchase_costs(kind='freight')`. One of the two should be authoritative; making `purchase_costs` authoritative is cleaner.

### 2.6 Stock adjustments (implemented migration v33)

The append-only `stock_adjustments` ledger stores the stock item, adjustment kind, signed quantity delta, quantity before/after, required reason, idempotency key/fingerprint and timestamp. Supported kinds are `damaged`, `lost`, `internal_use` and `stock_count`. Write-off kinds require negative deltas; physical count corrections may be positive or negative. Database guards prevent negative on-hand quantity or reductions below active client allocations, supplier-return reservations and customer reservations. Original intake quantities remain unchanged as purchase history.

Effective on-hand becomes `received + sum(adjustments) - dispatched supplier returns`. Available quantity is effective on-hand minus active client allocations, requested/approved supplier returns and active customer reservations. Reservations with an expired timestamp stop reducing available quantity and are transitioned to expired with an audit event when reservation history is loaded.

### 2.7 Serials and warranty (implemented migration v36)

Serial tracking is optional per stock-intake line. When enabled, the intake must provide exactly one unique serial number per received unit. Serial numbers are globally unique case-insensitively; warranty duration (0-120 months) and terms are optional and are captured with the receipt timestamp. Bulk consumables remain quantity-tracked without synthetic serial records.

`stock_serials` stores each physical unit and its current stock/allocation/warranty state. `stock_serial_events` is append-only and records receipt, allocation, allocation reversal, supplier-return transitions, warranty claim, repair, replacement, failure, closure and notes. Allocation assigns individual available serials; reversal restores their status and links; supplier returns reserve and transition exact serial units. Warranty status transitions are validated, event writes are idempotent, and changed-payload key reuse is rejected. Quantity-only stock adjustments are blocked for serial-tracked items so the serial register cannot drift from the stock ledger.

The Inventory view exposes serial intake fields, a unit register, warranty dates/terms, per-unit event history and controls for warranty/repair events. API references: `docs/api/stock/serials-list.md` and `docs/api/stock/serial-events.md`. Automated core/API/MockApi tests cover receipt, uniqueness, allocation/reversal, supplier-return lifecycle, warranty transitions, immutable history and idempotent retries.

### 2.8 Supplier returns (implemented migration v34)

The implemented schema uses `stock_returns`, `stock_return_events` and `stock_return_credit_links`. A return references a purchased stock item and supplier, optionally references the exact supplier invoice/purchase, and records quantity, estimated credit value, reason, idempotency fingerprint and lifecycle status.

Lifecycle: `requested → approved → dispatched → accepted → credited`, with cancellation before dispatch and rejection after dispatch. Requested/approved quantities reserve available stock; dispatch reduces effective on-hand stock; rejection restores the goods to inventory. Status events and credit links are append-only. A matching existing supplier credit note can be linked once the supplier accepts the return. The Purchases view exposes the lifecycle and history. Migration v37 adds courier/service, waybill, expected/delivered timestamps, immutable shipment events, private handover/receipt proofs and a rule that stock cannot leave on-hand until courier collection is recorded.

### 2.9 Supplier-return courier dispatch (implemented migration v37)

The implemented schema uses `stock_return_dispatches`, `stock_return_dispatch_events` and `stock_return_dispatch_proofs`. An approved supplier return can have one courier booking with an active courier, optional active courier service, unique waybill, expected delivery timestamp and dispatch notes. Booking leaves stock reserved. Recording courier collection atomically moves the supplier return to `dispatched`, removes the quantity from on-hand stock and transitions any linked serials. Subsequent courier events track in-transit, delivery and exception handling. A booked dispatch can be cancelled; that also cancels the approved return and releases its reservation. Supplier acceptance/rejection is a separate decision and is allowed only after delivery is confirmed.

Dispatch and receipt evidence is uploaded as private PDF/PNG/JPEG/WebP files (maximum 10 MB). Proof metadata, SHA-256 and relative storage paths are retained; file paths are not exposed to the client. Duplicate uploads are deduplicated, downloads verify file size, MIME and hash, and attachment diagnostics include return proofs. Dispatch events and proof metadata are immutable. API references: `docs/api/stock/supplier-return-dispatch-list.md`, `supplier-return-dispatch-create.md`, `supplier-return-dispatch-status.md` and `supplier-return-dispatch-proofs.md`.

### 2.10 Customer stock reservations (implemented migration v35)

The implemented schema uses `stock_reservations` and `stock_reservation_events`, with a nullable `stock_allocations.reservation_id` link. A reservation belongs to a stock item and active client, and may optionally reference a job card. It records quantity, reason, optional RFC3339 expiry, status and idempotency fingerprint.

Statuses are `reserved`, `converted`, `released` and `expired`. Active reservations reduce available-to-promise stock but do not change on-hand quantity or create an invoice. Release restores availability. Expiry automatically releases availability and appends an event when reservation history is read. Conversion creates the normal stock allocation and draft invoice line in one transaction, links the allocation to the reservation, and cannot double-allocate on retry. The Inventory view exposes reservation creation, expiry, release, conversion and event history.

Available-to-promise is effective on-hand stock minus active allocations, supplier-return reservations and customer reservations. A reservation is consumed when it is converted into an allocation.

### 2.11 Link documents to the purchase

Only if you want a job card to show "part ordered, awaiting delivery":

```sql
ALTER TABLE documents ADD COLUMN purchase_id TEXT REFERENCES purchases(id);
```

Safe in SQLite: nullable, no default rewrite.

---

## 3. Cost models and allocation

| Model | Use when | Formula |
|---|---|---|
| `flat` | One box, any contents | `cost = base_cents` |
| `per_kg` | Courier quotes by mass | `cost = base + ceil(kg) ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Â ÃƒÂ¢Ã¢â€šÂ¬Ã¢â€žÂ¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€šÃ‚Â per_kg` |
| `per_km` | Local run or own vehicle | `cost = base + km ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Â ÃƒÂ¢Ã¢â€šÂ¬Ã¢â€žÂ¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€šÃ‚Â per_km` |
| `zone` | National rate card | Look up `zone` on the service |
| `percent_value` | Insured shipment | `cost = value ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Â ÃƒÂ¢Ã¢â€šÂ¬Ã¢â€žÂ¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€šÃ‚Â rate` |
| `manual` | Invoice differs from the card | Enter the invoice amount |

Allocation of a shipment cost across lines:

| Basis | Rule | Use when |
|---|---|---|
| `value` | Pro-rata by line value | Default, current behaviour |
| `weight` | Pro-rata by `weight_grams` | Heavy cheap items |
| `quantity` | Pro-rata by units | Identical items |
| `equal` | Even split | Similar items |
| `manual` | Cents entered per line | Invoice states it |

Two additional rules that the current model cannot express:

1. **Pass-through.** `charge_to_client = 1` keeps the courier cost out of the item's landed cost and adds a separate invoice line at `client_charge_cents`, with no markup. `INV-2026-001`'s R75 is exactly this.
2. **Absorbed.** `charge_to_client = 0` rolls the cost into the item price, which is today's behaviour.

The same distinction applies to `purchase_costs(kind='card_fee')`: a 3% card fee on a supplier payment is a real cost but should not appear on a client invoice.

---

## 4. Landed cost

Per unit, before markup:

```text
landed_unit_cents =
    purchase_unit_cost_cents ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Â ÃƒÂ¢Ã¢â€šÂ¬Ã¢â€žÂ¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€šÃ‚Â exchange_rate
  + allocated_freight_cents / quantity
  + allocated_other_costs_cents / quantity
  + (import VAT or duty, if recorded)
```

Selling price stays `applyMarkup(landed_unit_cents, markup_percent)`, rounded half up, matching `stock.go`.

Worked examples using real rows:

**Tertia SSD** ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â cost R899.09, one of two lines, courier R75 charged to the client separately.

- Absorbed model: `899.09 + 75` split by value gives the SSD about R54 of freight, so landed R953 and a 10% price of R1,048. That is **not** what was invoiced.
- Pass-through model: landed R899.09 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¾Ãƒâ€šÃ‚Â¢ R989.00, and a separate R75 courier line. Total R1,064. This matches the invoice.

**Tertia HDD** ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â cost R345.45 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¾Ãƒâ€šÃ‚Â¢ R380.00 at 10%. Under the same pass-through model the R75 is not attached to either part.

**Lizel battery** ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â R1,181.82 already includes courier. Record it as a single cost with `charge_to_client = 0` and no shipment, or as R1,106.82 plus R75 freight. Either produces R1,300.00 at 10%, but only the second records the courier as a separate cost. Prefer the second when the courier invoice exists.

**Split shipment** ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â one order, two deliveries: R120 courier for the SSD, R60 for the HDD. With `shipments` and `shipment_lines`, each part carries its real R120 or R60 instead of a value-weighted average.

---

## 5. API

Follow the existing `/api/v1` shape and the `/stock` grouping.

### Suppliers

- `GET /stock/suppliers?includeArchived=false`
- `POST /stock/suppliers`
- `PUT /stock/suppliers/{id}`
- `POST /stock/suppliers/{id}/archive`
- `POST /stock/suppliers/{id}/restore`

### Couriers

- `GET /stock/couriers`
- `POST /stock/couriers`
- `PUT /stock/couriers/{id}`
- `POST /stock/couriers/{id}/services`
- `PUT /stock/courier-services/{id}`

### Purchases

- `GET /stock/purchases?supplierId=&status=&from=&to=` (implemented)
- `POST /stock/purchases` - creates an idempotent draft purchase and its lines (implemented)
- `GET /stock/purchases/{id}` - supplier, lines and order total (implemented; receipt/shipment/cost details remain planned)
- `PUT /stock/purchases/{id}` - updates draft metadata (implemented)
- `POST /stock/purchases/{id}/status` - orders or cancels a draft, ordered or partially received purchase (implemented)
- `POST /stock/purchases/{id}/lines` - adds a draft line (implemented)
- `PUT /stock/purchases/{id}/lines/{lineId}` - edits a draft line (implemented)
- `DELETE /stock/purchases/{id}/lines/{lineId}` - removes a draft line if another line remains (implemented)
- `GET /stock/purchases/{id}/receipts` - lists immutable receipt history and stock-item references (implemented)
- `POST /stock/purchases/{id}/receive` - posts partial/complete receipts into stock with required idempotency key (implemented)
- `POST /stock/purchases/{id}/shipments` (planned)
- `POST /stock/purchases/{id}/costs` (planned)
- `POST /stock/purchases/{id}/mark-paid` (planned)
### Inventory

- `POST /stock/items/{id}/adjust` ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â `{ "quantityDelta": -1, "reason": "damaged", "note": "..." }`
- `POST /stock/items/{id}/reserve` / `DELETE /stock/reservations/{id}`
- `GET /stock/serials` - list serial-tracked units and their complete history.
- `POST /stock/serials/{id}/events` - record idempotent warranty, repair, replacement, failure, closure or note events.
- `POST /stock/returns`
- `GET /stock/return-dispatches`
- `POST /stock/returns/{id}/dispatch`
- `POST /stock/return-dispatches/{id}/status`
- `POST /stock/return-dispatches/{id}/proofs`
- `GET /stock/return-dispatch-proofs/{id}/download` ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â supplier return and credit

`POST /stock/intakes` stays. It becomes the shortcut for "simple purchase, one delivery", and internally writes a `purchases` row with one line and one shipment.

Error shape is unchanged:

```json
{ "error": { "code": "VALIDATION_FAILED", "message": "...", "fields": { "supplierId": "Required" } } }
```

New codes: `INSUFFICIENT_STOCK` already exists; add `PURCHASE_NOT_EDITABLE`, `SHIPMENT_WEIGHT_REQUIRED`, `SERIAL_ALREADY_ALLOCATED`.

---

## 6. UI

### Inventory intake

```text
Source        [ Purchased v ] [ Already on hand ]
Supplier      [ The Courier Guy... v ] (+)     Terms: 30 days
Order ref     [ PO-2026-014 ]
Supplier inv. [ INV-88213 ]                    [ ] Already paid
Date          [ 2026-11-12 ]

Items
  Description            Qty  Unit cost  Markup  Weight  Serial?
  1TB SSD                 1   R899.09    10%     120 g   [ ]
  Secondary 1TB HDD       1   R345.45    10%     380 g   [ ]

Delivery
  [x] Couriered
  Courier      [ The Courier Guy v ]  Service [ Overnight v ]
  Waybill      [ TC123456789 ]
  Cost         R [ 75.00 ]   Basis [ Value | Weight | Qty | Equal | Manual ]
  [x] Charge to client as a separate line     Client charge R [ 75.00 ]
```

Changing `Basis` recalculates the preview line "SSD landed R899.09 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¾Ãƒâ€šÃ‚Â¢ sells R989.00". The preview must match what `stockInvoiceLines` will write, or the form and the backend will disagree.

### Inventory table

Add columns for supplier, serial count, reorder level, and a status chip: `Available`, `Reserved`, `Low`, `Out`. Filters: supplier, category, low stock only.

Actions per row: Adjust, Reserve, View serials, Allocate (existing).

### New screens

- **Suppliers** ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â list with outstanding balance and last purchase date; detail with purchase history.
- **Couriers** ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â rate cards per service.
- **Purchases** ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â list with status (`ordered`, awaiting, received, unpaid); detail with timeline of shipments and costs.

Keep these as drawers inside Inventory rather than new sidebar items if you want to limit navigation. The app currently has 6 views; suppliers and couriers do not each deserve a sidebar entry.

### Job card

Show a "Parts" block: `Ordered 12 Nov ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã†â€™ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â· Courier: The Courier Guy ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã†â€™ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â· Waybill TC123456789 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã†â€™ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â· Expected 14 Nov`. This answers "where is the client's part" without opening Inventory.

---

## 7. Migration

Migrations v21-v37 are registered in the append-only schema migration ledger. Migration v22 creates purchase orders and purchase lines; v23 adds receiving and stock provenance; v24-v32 add shipment, parcel, supplier invoice/payment and landed-cost workflows; v33 adds append-only stock adjustments; v34 adds supplier returns and credit-note reconciliation; v35 adds customer stock reservations, expiry, release and atomic conversion to stock allocation; v36 adds optional serial tracking and immutable warranty/repair history; v37 adds courier dispatches, immutable status events and private dispatch/receipt proofs for supplier returns. These are additive migrations and preserve legacy intake/stock rows. The markup CHECK relaxation remains a separate planned table rebuild and must be backed up and tested before use.

---

## 8. Acceptance tests

1. Create a supplier with 30-day terms; it appears in the intake dropdown and cannot be hard-deleted once a purchase references it.
2. Create a purchase with two lines and two shipments from different couriers; each line's landed cost uses only its own shipment.
3. Record a R75 courier with `charge_to_client = 1`; the item price is unaffected and the draft invoice gains one separate R75 line.
4. Receive 1 of 2 ordered units; `quantity_received = 1`, status `partially_received`, and only one `stock_items` row is created.
5. Adjust stock down by 1 for `damaged`; available quantity drops and the allocation still shows the original cost.
6. Weight allocation cannot be selected when every shipment line has zero weight.
7. Reserve 1 unit for a client or job card; another allocation cannot consume it. Release restores availability; conversion creates exactly one invoice allocation; expiry releases the hold and records an event.
8. Pass-through courier produces the same total as `INV-2026-001` (R1,894) when replayed against Tertia's costs.
9. Lizel's battery at R1,181.82 with 10% still sells at R1,300.00.
10. Existing `stock_items` rows keep their current costs, markups, and available quantities after migration.
11. A supplier return reserves 1 unit immediately, reduces on-hand stock on dispatch, and restores it if rejected. After acceptance, a matching supplier credit note can be linked exactly once and the financial credit remains in the supplier invoice ledger.
12. A customer reservation with an expiry is removed from available stock, then automatically expires and releases stock with an immutable event.
13. Converting a customer reservation creates one allocation and one draft invoice line atomically; retrying with the same key does not duplicate either.

---

## 9. Capabilities you are missing

Ordered by what I would build first for a one-person repair business. Effort is relative, not in days.

### Tier 1 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â directly reduces money leaking

| Capability | Why it matters | Effort |
|---|---|---|
| Supplier and courier records | Stops free-text drift ("Parts Shop" vs "parts shop") and gives purchase history | Low |
| Supplier invoice and payment ledger | Track unpaid/partially paid/paid state, paid amount and outstanding balance; attachments and reversals remain open | Implemented in migration v25 |
| Per-shipment courier cost and basis | Wrong freight allocation silently distorts margin per part | Medium |
| Pass-through courier | Matches how R75 was actually invoiced on 001 | Low |
| Markup outside 8ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Â¦ÃƒÂ¢Ã¢â€šÂ¬Ã…â€œ10% | Accessories, cables, and at-cost pass-through parts need other rates | Medium (table rebuild) |
| Stock adjustments | Damaged or used-for-testing parts stay "available" and get sold twice | Low |
| Low-stock threshold | Prevents quoting a part you no longer have | Low |
| Payment method plus proof | Already designed in the companion doc | Medium |
| Bank CSV import and matching | You reconcile FNB notices by hand; amount + reference matching would do most of it | Medium |
| Client statement with aging | One PDF listing invoices, payments, and 30/60/90 buckets per client | Medium |

### Tier 2 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â removes manual work and disputes

| Capability | Why it matters | Effort |
|---|---|---|
| Purchase orders and backorders | Shows "ordered, awaiting delivery" on the job card instead of in your head | Medium |
| Serial and warranty tracking | A battery or SSD warranty claim needs the exact unit and date | Medium |
| Supplier returns and credits | Recovering money on a failed part is currently invisible | Medium |
| Job profitability | Revenue minus parts, freight, and expenses per job; you have the parts cost already | Medium |
| Expense register | Fuel, tools, data, subscriptions, Google Drive; needed before profit means anything | Low |
| Travel and on-site charge | Remote vs on-site flag, km, callout fee | Low |
| Labour rate card | R450 and R250 are currently typed from memory each time | Low |
| Device check-in record | Serial, condition photos, accessories, client signature at drop-off and collection | Medium |
| Work warranty period | "30-day warranty from invoice date" on the invoice and a reminder before it lapses | Low |
| Part reservations | Stops selling a part already promised to another job | Low |
| Quote follow-up reminders | `follow_up_date` exists but nothing surfaces a due list except the panel | Low |
| Audit log viewer | `audit_log` is written already, but there is no screen | Low |

### Tier 3 ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â structural, only when volume justifies it

| Capability | Why it matters | Effort |
|---|---|---|
| Recurring contract invoicing | Avondrust's R200/month; designed, not built | High |
| VAT support | Only matters if turnover crosses the registration threshold | High |
| POPIA retention and deletion | Client data and backups; a written retention rule and a purge tool | Medium |
| Data-backup verification record | You sell backups; proof that a restore was tested is the deliverable | Medium |
| Email or WhatsApp delivery tracking | `sent_at`, `viewed_at`, resend link | Medium |
| Online payment links | SnapScan/Yoco links on invoices; reduces "please send proof" friction | High |
| Multi-currency | Only if you import directly | High |
| Parts kits and bundles | SSD + caddy + cloning as one sellable item | Medium |
| Refurb device resale | Serial, cost, warranty, and sale as one flow | High |

### Two things I would not build

- Timesheets with start/stop timers. A flat labour line matches how you actually bill.
- A client portal. Local single-user app; the client-facing artifact is the PDF.

---

## 10. Suggested build order

1. `suppliers` + `couriers` + `courier_services`, and switch the intake form to dropdowns.
2. `purchases` + `purchase_lines` API foundation is implemented in migration v22. Migration v23 adds partial/complete receipt posting into stock. Next add shipment records and landed-cost allocation, then adapt the simple intake path to create a linked purchase without changing its stock results.
3. `purchase_costs`, pass-through courier, and the markup constraint relaxation.
4. `stock_adjustments` + low-stock threshold.
5. Payment proofs and Cash/EFT markings (companion doc), because it touches the same invoice UI.
6. Bank CSV import and client statements.
7. Serials, returns, reservations, and job profitability.

Steps 1ÃƒÆ’Ã†â€™Ãƒâ€ Ã¢â‚¬â„¢ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â‚¬Å¡Ã‚Â¬Ãƒâ€¦Ã‚Â¡ÃƒÆ’Ã¢â‚¬Å¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã†â€™Ãƒâ€šÃ‚Â¢ÃƒÆ’Ã‚Â¢ÃƒÂ¢Ã¢â€šÂ¬Ã…Â¡Ãƒâ€šÃ‚Â¬ÃƒÆ’Ã¢â‚¬Â¦ÃƒÂ¢Ã¢â€šÂ¬Ã…â€œ4 do not change any issued document or existing stock row.

---

## 11. Open decisions

| Decision | Recommendation |
|---|---|
| New `purchases` table or extend `stock_intakes`? | New table; keep intakes as the simple path |
| One courier cost per intake or per shipment? | Per shipment |
| Default allocation basis | `value` for compatibility, `weight` when weights are captured |
| Pass-through courier default | Off; turn on per shipment |
| Allow 0% markup? | Yes, but only for `pass_through` lines, not parts |
| Track supplier bank details? | No, not without an explicit fraud-control decision |
| Serial tracking for every item? | Only when a serial exists; never require it |
| Stock valuation method | Weighted average of landed cost; FIFO only if you start holding real volume |
| Multi-currency | Store `exchange_rate` now, expose the UI later |
| Where do supplier invoices live? | Invoice/payment metadata is in `supplier_invoices` and `supplier_payments`; private files use `attachments/suppliers/<supplier-id>/purchases/<purchase-id>/invoices/<invoice-id>/` and `.../payments/<payment-id>/`. |


## Stock intake supplier selection: 17 December 2026

The InventoryView stock-purchase form now loads active supplier master records and allows the operator to select an existing supplier by ID. The selected supplier's name is displayed read-only to prevent an ID/name mismatch. If no existing supplier is selected, the operator can type a new supplier name and the existing backend matching/creation behavior remains in force. Switching the intake source to stock already on hand clears the supplier selection.

The selected supplier ID is sent with the stock-intake request and persists on the resulting stock item. Browser acceptance against an isolated database selected an existing supplier, recorded a purchase, and verified the stock item retained that exact supplier ID and name. MockApi and real HttpApi contract tests cover explicit supplier-ID linking; mismatch rejection remains covered by the procurement API tests.

Purchase orders and lines were added in migration v22; receiving in v23; shipment tracking and landed-cost allocation in v24; supplier invoice and payment ledger in v25. Migrations v26-v37 add payment reversals/refunds, credit notes, invoice-line reconciliation, multi-invoice remittance, multi-parcel tracking, stock adjustments, supplier returns, customer stock reservations, serial/warranty tracking and supplier-return courier dispatch/proof records. The Procurement Purchases tab and Inventory view now integrate these workflows. Remaining enhancements include reorder levels, categories, complete supplier/courier CRUD accessibility and browser acceptance.

## Shipment tracking and landed-cost posting: 17 December 2026

Migration v24 adds:
- `purchase_shipments`, linked to a purchase and a single immutable receipt.
- `purchase_shipment_events`, an append-only status timeline.
- `purchase_shipment_cost_allocations`, an append-only per-stock-item record of landed freight.

The API supports idempotent shipment creation, shipment listing per purchase, courier/service selection, waybill and expected/shipped dates, actual charge in ZAR cents, and controlled status transitions. A receipt may have one shipment in this increment. Courier service selection is validated against the selected active courier.

The actual freight charge is posted when the shipment is marked delivered. In one transaction, JobCard updates the intake courier cost, marks it couriered, distributes the charge over the receipt's stock items by received extended cost, records the per-item allocations, appends the status event and writes the audit event. Integer-cent largest-remainder allocation is deterministic. Any database or audit failure rolls back the delivery and all cost changes.

Automated evidence covers the shipment lifecycle, event history, wrong-purchase receipt rejection, duplicate receipt shipment rejection, idempotent retries (including concurrent creation), exact cent allocation, and rollback after an injected audit failure. The backend API, frontend ApiClient/MockApi methods and Procurement Purchases tab are implemented. Tracking links open the courier URL generated from the configured waybill template. Multiple parcels per receipt remain open; alternative freight allocation bases are implemented in migration v31.

API reference: [shipments.md](api/stock/shipments.md)

## Supplier invoice and payment ledger (migration v25)

Supplier invoices are recorded against an ordered, partially received or fully received purchase. Multiple invoices may be linked to one purchase, while invoice numbers are unique per supplier (case-insensitive). Each invoice records the supplier invoice number, invoice date, due date, subtotal, tax and total in ZAR cents. The invoice total is always subtotal plus tax.

Invoice states are unpaid, partially paid, paid or voided. The API derives net cash paid from immutable payments less reversals, credited value from immutable supplier credit notes, and outstanding balance from invoice total minus both. A fully settled invoice may be settled by cash, supplier credit, or a combination; the UI identifies credit settlement explicitly. Partial payments and credits are supported. A payment or credit note cannot exceed the current outstanding invoice balance, including under concurrent requests. Payment, reversal and credit-note ledger changes recalculate invoice status and balance transactionally with their audit events. Matching idempotency-key retries return the original result; changed-payload reuse is rejected.

Supplier payments are append-only and retain date, amount, method, reference and notes. Supported methods are Cash, EFT, Card, SnapScan, Zapper and Other. Only an unpaid invoice with no payments or credit notes can be voided. A required void reason is retained on the invoice and in its immutable status history; repeating the same void reason is safe, while changing the reason conflicts.

The Procurement Purchases tab can create invoices, display totals/paid/credited/outstanding amounts, record partial or final payments, reverse payments, record supplier credit notes, show payment/credit/status history, and void eligible unpaid invoices. The due date defaults from the supplier's configured payment terms but remains editable.

API routes:
- GET /api/v1/stock/suppliers/{id}/invoices
- GET /api/v1/stock/purchases/{id}/supplier-invoices
- POST /api/v1/stock/purchases/{id}/supplier-invoices
- POST /api/v1/stock/supplier-invoices/{id}/payments
- POST /api/v1/stock/supplier-invoices/{id}/credit-notes
- POST /api/v1/stock/supplier-invoices/{invoiceId}/payments/{paymentId}/reversals
- POST /api/v1/stock/supplier-invoices/{id}/void

Not included in the original invoice/payment increment: line-level invoice reconciliation and payments allocated across multiple invoices. Payment reversals and supplier credit notes are now handled by separate append-only ledgers; original payments, credits and invoices cannot be edited or deleted to conceal history.

## Supplier invoice documents and payment proofs (migration v26)

Supplier invoice PDFs/images and individual payment proofs are stored privately beneath the data directory:
- `attachments/suppliers/<supplier-id>/purchases/<purchase-id>/invoices/<invoice-id>/`
- `attachments/suppliers/<supplier-id>/purchases/<purchase-id>/payments/<payment-id>/`

Uploads accept PDF, PNG, JPEG and WebP files up to 10 MB. The server checks the filename, extension and detected file signature, calculates SHA-256, writes to a restricted temporary file and atomically publishes the file. Duplicate uploads are deduplicated only when the existing file still passes its size/hash/MIME integrity check. Metadata is append-only and storage paths are never returned to the client.

Downloads resolve paths beneath the private attachment root, reject symlink escapes, and revalidate file size, SHA-256 and MIME before serving with private/no-store and nosniff headers. The attachment diagnostics endpoint checks supplier invoice documents and payment proofs for missing files, unsafe paths, size/hash/MIME mismatches and orphan files. Diagnostics remain read-only. Backup/restore tests cover both supplier invoice and payment-proof directory structures.



## Supplier credit notes (migration v28)

A supplier credit note is recorded against one exact supplier invoice. The record retains the supplier-issued reference, credit date, subtotal, VAT, total and reason. Credit-note references are unique per supplier without regard to letter case. Each credit note is append-only, idempotent and audited in the same transaction as its effect on the invoice balance.

A credit note cannot exceed the invoice's current outstanding balance and cannot be applied to an already settled or voided invoice. Cash paid and credited amounts remain separate. The outstanding balance is calculated as invoice total minus net cash payments (payments less reversals) minus credit notes. A fully credited invoice is settled and the Purchases UI labels it as settled with credit. If a payment is later reversed, the remaining balance is restored after credit notes; a subsequent payment can settle it again. Cash refunds must be recorded as payment reversals, not credit notes.

API route:
- POST /api/v1/stock/supplier-invoices/{id}/credit-notes

See `docs/api/stock/supplier-credit-note-create.md`.

## Supplier payment reversals (migration v27)

A supplier payment can be reversed in full or in part without editing or deleting the original payment. Each reversal records its own date, amount, reason, idempotency key and audit event. Multiple partial reversals are allowed, but their cumulative amount cannot exceed the original payment.

The invoice's paid amount is calculated as recorded payments less reversals. The outstanding balance and invoice status are recalculated transactionally, including transitions from paid back to partially paid or unpaid. A later payment can settle the restored balance. Reversal rows and original payment rows are append-only; payment proofs remain associated with the original payment. Audit failure rolls back the reversal and invoice status change.

API route:
- POST /api/v1/stock/supplier-invoices/{invoiceId}/payments/{paymentId}/reversals

The Purchases tab exposes a reasoned Reverse payment action and shows reversal history under the original payment. See `docs/api/stock/supplier-payment-reversal-create.md`.

API routes:
- GET/POST /api/v1/stock/supplier-invoices/{id}/documents
- GET /api/v1/stock/supplier-invoice-documents/{id}/file
- GET/POST /api/v1/stock/supplier-invoices/{invoiceId}/payments/{paymentId}/proofs
- GET /api/v1/stock/supplier-payment-proofs/{id}/file

## Alternative freight allocation bases and weight snapshots (migration v31)

Migration v31 adds optional item weights in grams to purchase-order lines and received stock items. Weight is captured on a draft purchase line before ordering, becomes immutable once the purchase is ordered, and is copied into the received stock row as an immutable snapshot. Existing rows retain zero weight and continue to use value-based freight allocation by default.

Freight can be allocated across the receipt by:
- **Value:** each received line's extended purchase cost.
- **Quantity:** the number of received units.
- **Weight:** per-unit grams multiplied by received quantity; every line must have a positive weight.
- **Equal:** one equal share per receipt line, regardless of quantity.

The allocation basis is selected when recording the shipment. It is immutable after shipment creation. Largest-remainder allocation distributes integer cents deterministically and guarantees the allocated total equals the courier charge. The stored allocation records retain both the original value weight (for audit/comparison) and the actual selected allocation basis/weight. Existing shipments and historical allocations remain value-based. Their original allocation weight is derived from the pre-existing immutable `weight_cents` field when the new allocation-weight column is absent/zero; no historical ledger rows are rewritten.

The direct stock-intake path also accepts an allocation basis and optional weights. Weight-based intakes reject missing or zero weights before writing any rows. Database triggers protect purchase-line and received-stock weight snapshots, prevent changing an intake basis after freight, shipment or stock allocation has been recorded, and verify that shipment allocation rows match the receipt and selected basis.

The Purchases UI exposes weight on purchase lines and the allocation-basis selector on shipment creation. The Inventory stock-purchase form exposes the same weight/basis controls for direct stock intake. API types and MockApi behaviour mirror the HTTP API.

Verification: Go core tests cover deterministic value/quantity/weight/equal allocation, missing weights, exact cent totals, immutable purchase/stock/shipment snapshots and failed-delivery rollback. Full Go/API, frontend contract, lint and build suites are recorded in the delivery checkpoint before release. Migration v31 is not applied to the configured live database by this development work.

## Multiple parcels per purchase receipt (migration v32)

Migration v32 preserves each existing purchase shipment as its immutable primary parcel, retaining its courier, service, waybill, dates, status history and historical landed-cost records. A shipment group can now contain multiple parcels, each with independent courier/service, waybill, shipped/expected/delivered dates, freight charge, allocation basis, notes, idempotency key and append-only status history.

Parcel contents reference purchase receipt lines and carry partial quantities. Database guards prevent parcel contents from being changed after creation, prevent cumulative non-cancelled parcel quantities from exceeding the received quantity, and prevent stock allocation until all quantities assigned to the stock item have landed. Cancelled parcels release their quantities for replacement parcels. Each delivered parcel posts freight only to its own contents, with deterministic largest-remainder cent allocation and immutable per-item landed-cost records. Group cancellation remains available when no parcel has delivered.

The Purchases UI supports splitting the initial parcel, adding further parcels, selecting courier services, recording waybills/dates/charges/allocation bases, independently updating parcel statuses and reviewing per-parcel events and landed-cost allocations. API reference: [shipments.md](api/stock/shipments.md), [shipment-parcel-create.md](api/stock/shipment-parcel-create.md) and [shipment-parcel-status.md](api/stock/shipment-parcel-status.md).

Verification: Go tests and vet, TypeScript lint, all 90 frontend tests and the desktop build passed. An isolated Windows HTTP smoke created a three-unit receipt, delivered one unit in the first parcel and two in the second, and verified 303 cents of freight against 303 cents allocated. The isolated integrity scan returned zero findings. Migration v32 is not applied to the configured live database.

## Serial and warranty lifecycle implementation: 18 December 2026

Migration v36 adds optional serial tracking to stock items, a globally unique serial register, immutable serial/warranty events and exact serial links for supplier returns. Intake requires one serial per received unit when tracking is enabled; warranty duration and terms are optional. Allocations assign individual serials, reversals restore the same units, supplier returns reserve and transition the selected units, and warranty events support claims, repair dispatch/return, replacement, failure, closure and notes. Serial state changes now require a matching immutable event in the same transaction; direct quantity adjustments against serial-tracked stock are rejected.

InventoryView now captures serials and warranty details at intake and displays a unit register with warranty state, expiry, event history and event controls. API references: [serials-list.md](api/stock/serials-list.md) and [serial-events.md](api/stock/serial-events.md).

Verification: `go test -count=1 ./...`, `go vet ./...`, `npm test` (94/94), `npm run lint` and `npm run build:desktop` passed. HTTP integration tests cover serial intake/list, client allocation, warranty event replay and changed-key conflict. Core tests cover allocation/reversal, supplier-return serial transitions, invalid direct state changes without an event, immutable event history and quantity-adjustment protection. An isolated Windows preview on port 18091 completed serial intake, listing, warranty event, idempotent replay and HTTP 409 changed-payload rejection. Preview executable: `C:\Temp\jobcard-preview-v36.exe`, SHA-256 `63C8BEAE3A27167DF4510EADE9EE4376B1783EFD8B74DC4A4CB90518DD12858D`. The isolated process/data were removed; no listener remained on 18091 and port 8080/configured live data were not used. Interactive browser acceptance remains open.
