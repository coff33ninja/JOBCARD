package core

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

func TestMigrateDatabaseCreatesOrderedLedgerAndIsIdempotent(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateDatabase(db); err != nil {
		t.Fatalf("first migration: %v", err)
	}

	var version int
	var name string
	if err := db.QueryRow("SELECT version,name FROM schema_migrations ORDER BY version DESC LIMIT 1").Scan(&version, &name); err != nil {
		t.Fatal(err)
	}
	if version != 41 || name != "append_operation_idempotency" {
		t.Fatalf("migration ledger = version %d name %q", version, name)
	}
	var returnTables, returnTriggers int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('stock_returns','stock_return_events','stock_return_credit_links')").Scan(&returnTables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('stock_returns_validate_insert','stock_returns_validate_update','stock_return_events_validate_insert','stock_return_events_immutable_update','stock_return_events_immutable_delete','stock_return_credit_links_validate_insert','stock_return_credit_links_immutable_update','stock_return_credit_links_immutable_delete')").Scan(&returnTriggers); err != nil {
		t.Fatal(err)
	}
	if returnTables != 3 || returnTriggers != 8 {
		t.Fatalf("supplier return migration schema incomplete: tables=%d triggers=%d", returnTables, returnTriggers)
	}
	var reservationTables, reservationTriggers, reservationColumn int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('stock_reservations','stock_reservation_events')").Scan(&reservationTables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('stock_reservations_validate_insert','stock_reservations_validate_update','stock_reservation_events_validate_insert','stock_reservation_events_immutable_update','stock_reservation_events_immutable_delete')").Scan(&reservationTriggers); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('stock_allocations') WHERE name='reservation_id'").Scan(&reservationColumn); err != nil {
		t.Fatal(err)
	}
	if reservationTables != 2 || reservationTriggers != 5 || reservationColumn != 1 {
		t.Fatalf("customer reservation migration schema incomplete: tables=%d triggers=%d reservation_id=%d", reservationTables, reservationTriggers, reservationColumn)
	}
	var serialTables, serialTriggers, trackingColumn int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('stock_serials','stock_serial_events','stock_return_serials')").Scan(&serialTables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('stock_serials_validate_insert','stock_serials_validate_update','stock_serial_events_validate_insert','stock_serial_events_immutable_update','stock_serial_events_immutable_delete','stock_return_serials_validate_insert','stock_return_serials_immutable_update','stock_return_serials_immutable_delete')").Scan(&serialTriggers); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('stock_items') WHERE name='serial_tracking_enabled'").Scan(&trackingColumn); err != nil {
		t.Fatal(err)
	}
	if serialTables != 3 || serialTriggers != 8 || trackingColumn != 1 {
		t.Fatalf("serial tracking migration schema incomplete: tables=%d triggers=%d flag=%d", serialTables, serialTriggers, trackingColumn)
	}
	var dispatchTables, dispatchTriggers int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('stock_return_dispatches','stock_return_dispatch_events','stock_return_dispatch_proofs')").Scan(&dispatchTables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('stock_return_dispatches_validate_insert','stock_return_dispatches_validate_update','stock_return_dispatch_events_validate_insert','stock_return_dispatch_events_immutable_update','stock_return_dispatch_events_immutable_delete','stock_return_dispatch_proofs_validate_insert','stock_return_dispatch_proofs_immutable_update','stock_return_dispatch_proofs_immutable_delete','stock_returns_require_courier_dispatch')").Scan(&dispatchTriggers); err != nil {
		t.Fatal(err)
	}
	if dispatchTables != 3 || dispatchTriggers != 9 {
		t.Fatalf("supplier return dispatch migration schema incomplete: tables=%d triggers=%d", dispatchTables, dispatchTriggers)
	}
	var reversalTables, reversalTriggers int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='payment_reversals'").Scan(&reversalTables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('payment_reversals_validate_insert','payment_reversals_immutable_update','payment_reversals_immutable_delete','payments_validate_insert')").Scan(&reversalTriggers); err != nil {
		t.Fatal(err)
	}
	if reversalTables != 1 || reversalTriggers != 4 {
		t.Fatalf("client payment reversal migration schema incomplete: table=%d triggers=%d", reversalTables, reversalTriggers)
	}
	var discountColumns, discountTriggers int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('documents') WHERE name IN ('document_discount_basis_points','document_discount_cents','discount_cents')").Scan(&discountColumns); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('documents_discount_validate_insert','documents_discount_validate_update')").Scan(&discountTriggers); err != nil {
		t.Fatal(err)
	}
	if discountColumns != 3 || discountTriggers != 2 {
		t.Fatalf("document discount migration schema incomplete: columns=%d triggers=%d", discountColumns, discountTriggers)
	}
	var approvalTriggerSQL string
	if err := db.QueryRow("SELECT sql FROM sqlite_master WHERE type='trigger' AND name='action_approvals_validate_insert'").Scan(&approvalTriggerSQL); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(approvalTriggerSQL, "reverse_payment") {
		t.Fatal("existing approval trigger was not upgraded to allow app-approved payment refunds")
	}
	var receiptTables, intakeLink, itemLink int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('purchase_receipts','purchase_receipt_lines')").Scan(&receiptTables); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('stock_intakes') WHERE name='purchase_id'").Scan(&intakeLink); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('stock_items') WHERE name='purchase_line_id'").Scan(&itemLink); err != nil {
		t.Fatal(err)
	}
	if receiptTables != 2 || intakeLink != 1 || itemLink != 1 {
		t.Fatalf("purchase receipt schema incomplete: tables=%d intakeLink=%d itemLink=%d", receiptTables, intakeLink, itemLink)
	}
	var shipmentTables, shipmentEventTables, shipmentAllocationTables int
	for table, destination := range map[string]*int{
		"purchase_shipments":                 &shipmentTables,
		"purchase_shipment_events":           &shipmentEventTables,
		"purchase_shipment_cost_allocations": &shipmentAllocationTables,
	} {
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(destination); err != nil {
			t.Fatal(err)
		}
	}
	if shipmentTables != 1 || shipmentEventTables != 1 || shipmentAllocationTables != 1 {
		t.Fatalf("shipment schema incomplete: shipments=%d events=%d allocations=%d", shipmentTables, shipmentEventTables, shipmentAllocationTables)
	}
	var creationTable, creationIndex int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='document_creation_idempotency'").Scan(&creationTable); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_document_creation_idempotency_document_id'").Scan(&creationIndex); err != nil {
		t.Fatal(err)
	}
	if creationTable != 1 || creationIndex != 1 {
		t.Fatalf("document creation idempotency migration missing table/index: table=%d index=%d", creationTable, creationIndex)
	}
	var reversalTable, reversalForeignKeys int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='stock_allocation_reversals'").Scan(&reversalTable); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_list('stock_allocation_reversals')").Scan(&reversalForeignKeys); err != nil {
		t.Fatal(err)
	}
	if reversalTable != 1 || reversalForeignKeys != 1 {
		t.Fatalf("stock reversal ledger table/FK = %d/%d", reversalTable, reversalForeignKeys)
	}
	var creationForeignKeys int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_list('document_creation_idempotency')").Scan(&creationForeignKeys); err != nil {
		t.Fatal(err)
	}
	if creationForeignKeys != 0 {
		t.Fatalf("document creation idempotency tombstones must not be coupled to document deletion; foreign keys=%d", creationForeignKeys)
	}
	var clientCreationTable, clientCreationIndex, clientCreationForeignKeys int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='client_creation_idempotency'").Scan(&clientCreationTable); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_client_creation_idempotency_client_id'").Scan(&clientCreationIndex); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_list('client_creation_idempotency')").Scan(&clientCreationForeignKeys); err != nil {
		t.Fatal(err)
	}
	if clientCreationTable != 1 || clientCreationIndex != 1 || clientCreationForeignKeys != 0 {
		t.Fatalf("client creation idempotency migration table/index/FK = %d/%d/%d", clientCreationTable, clientCreationIndex, clientCreationForeignKeys)
	}
	var revisionTable, revisionIndex, revisionForeignKeys int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='quotation_revision_idempotency'").Scan(&revisionTable); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_quotation_revision_idempotency_document_id'").Scan(&revisionIndex); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_list('quotation_revision_idempotency')").Scan(&revisionForeignKeys); err != nil {
		t.Fatal(err)
	}
	if revisionTable != 1 || revisionIndex != 1 || revisionForeignKeys != 0 {
		t.Fatalf("quotation revision idempotency migration table/index/FK = %d/%d/%d", revisionTable, revisionIndex, revisionForeignKeys)
	}
	var contractLedgerTable, contractLedgerIndex, contractLedgerForeignKeys int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='contract_creation_idempotency'").Scan(&contractLedgerTable); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_contract_creation_idempotency_contract_id'").Scan(&contractLedgerIndex); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_list('contract_creation_idempotency')").Scan(&contractLedgerForeignKeys); err != nil {
		t.Fatal(err)
	}
	if contractLedgerTable != 1 || contractLedgerIndex != 1 || contractLedgerForeignKeys != 0 {
		t.Fatalf("contract creation idempotency table/index/FK = %d/%d/%d", contractLedgerTable, contractLedgerIndex, contractLedgerForeignKeys)
	}
	var appendLedgerTable, appendLedgerIndex, appendLedgerForeignKeys int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='append_operation_idempotency'").Scan(&appendLedgerTable); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_append_operation_idempotency_resource'").Scan(&appendLedgerIndex); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_foreign_key_list('append_operation_idempotency')").Scan(&appendLedgerForeignKeys); err != nil {
		t.Fatal(err)
	}
	if appendLedgerTable != 1 || appendLedgerIndex != 1 || appendLedgerForeignKeys != 0 {
		t.Fatalf("append operation idempotency table/index/FK = %d/%d/%d", appendLedgerTable, appendLedgerIndex, appendLedgerForeignKeys)
	}
	if _, err := db.Exec("INSERT INTO append_operation_idempotency(operation,idempotency_key,request_fingerprint,resource_id,created_at) VALUES('purchase_line_add','migration-append-key-001',?,'purchase-line-test','2026-12-19T00:00:00Z')", strings.Repeat("a", 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE append_operation_idempotency SET resource_id='tampered' WHERE idempotency_key='migration-append-key-001'"); err == nil {
		t.Fatal("append-operation ledger update was allowed")
	}
	if _, err := db.Exec("DELETE FROM append_operation_idempotency WHERE idempotency_key='migration-append-key-001'"); err == nil {
		t.Fatal("append-operation ledger delete was allowed")
	}
	if _, err := db.Exec("INSERT INTO append_operation_idempotency(operation,idempotency_key,request_fingerprint,resource_id,created_at) VALUES('purchase_line_add','','','', '')"); err == nil {
		t.Fatal("invalid append-operation ledger row was allowed")
	}

	var allocationColumns, allocationIndex int
	if err := db.QueryRow("SELECT COUNT(*) FROM pragma_table_info('stock_allocations') WHERE name IN ('idempotency_key','request_fingerprint')").Scan(&allocationColumns); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_stock_allocations_idempotency_key'").Scan(&allocationIndex); err != nil {
		t.Fatal(err)
	}
	if allocationColumns != 2 || allocationIndex != 1 {
		t.Fatalf("stock allocation idempotency migration missing columns/index: columns=%d index=%d", allocationColumns, allocationIndex)
	}
	var integrityTriggerCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name IN ('stock_intakes_validate_insert','stock_intakes_validate_update','stock_items_validate_insert','stock_items_validate_update','stock_allocations_validate_insert','stock_allocations_immutable_update','stock_allocations_immutable_delete','stock_invoice_links_validate_insert','stock_invoice_links_validate_update','documents_protect_stock_links_update','documents_protect_stock_links_delete','documents_validate_relationships_insert','documents_validate_relationships_update','documents_protect_relationships_update','documents_protect_relationships_delete','documents_prevent_duplicate_active_revision_insert','documents_prevent_duplicate_active_revision_update','documents_prevent_duplicate_quotation_conversion_insert','documents_prevent_duplicate_quotation_conversion_update','clients_validate_name_insert','clients_validate_name_update','documents_validate_type_insert','documents_validate_type_update','documents_validate_money_insert','documents_validate_money_update','stock_intakes_validate_domain_insert','stock_intakes_validate_domain_update','stock_items_validate_domain_insert','stock_items_validate_domain_update','service_categories_validate_insert','service_categories_validate_update','services_validate_insert','services_validate_update','service_price_history_validate_insert','service_price_history_validate_update','audit_log_validate_insert','audit_log_prevent_update','audit_log_prevent_delete','document_revisions_validate_insert','document_revisions_prevent_update','document_revisions_prevent_delete','service_price_history_prevent_update','service_price_history_prevent_delete','action_approvals_validate_insert','action_approvals_validate_update','action_approvals_prevent_delete','action_approval_reconciliations_validate_insert','action_approval_reconciliations_prevent_update','action_approval_reconciliations_prevent_delete','document_creation_idempotency_validate_insert','document_creation_idempotency_prevent_update','document_creation_idempotency_prevent_delete','client_creation_idempotency_validate_insert','client_creation_idempotency_prevent_update','client_creation_idempotency_prevent_delete','quotation_revision_idempotency_validate_insert','quotation_revision_idempotency_prevent_update','quotation_revision_idempotency_prevent_delete','settings_validate_insert','settings_validate_update','schema_migrations_validate_insert','schema_migrations_prevent_update','schema_migrations_prevent_delete','stock_allocation_reversals_validate_insert','stock_allocation_reversals_prevent_update','stock_allocation_reversals_prevent_delete','service_usage_events_validate_insert','service_usage_events_prevent_update','service_usage_events_prevent_delete','contract_creation_idempotency_validate_insert','contract_creation_idempotency_prevent_update','contract_creation_idempotency_prevent_delete','append_operation_idempotency_validate_insert','append_operation_idempotency_prevent_update','append_operation_idempotency_prevent_delete')").Scan(&integrityTriggerCount); err != nil {
		t.Fatal(err)
	}
	if integrityTriggerCount != 75 {
		t.Fatalf("integrity trigger count = %d, want 75", integrityTriggerCount)
	}

	if _, err := db.Exec("INSERT INTO clients(id,name,created_at) VALUES('migration-client','Preserved Client','2026-12-16T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if err := migrateDatabase(db); err != nil {
		t.Fatalf("second migration should be a no-op: %v", err)
	}

	var ledgerRows, clients int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&ledgerRows); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT COUNT(*) FROM clients WHERE id='migration-client' AND name='Preserved Client'").Scan(&clients); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 41 || clients != 1 {
		t.Fatalf("idempotent migration changed ledger/data: ledger=%d clients=%d", ledgerRows, clients)
	}
}

func TestStockAndServiceCatalogueValidationTriggersPreserveLegacyRowsAndRejectInvalidWrites(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateBaselineSchema(db); err != nil {
		t.Fatalf("create legacy baseline schema: %v", err)
	}
	if _, err := db.Exec("PRAGMA ignore_check_constraints=ON"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at) VALUES('legacy-intake','purchase','Legacy Supplier',0,0,'2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE stock_intakes SET source='legacy-source' WHERE id='legacy-intake'"); err != nil {
		t.Fatalf("seed legacy stock source: %v", err)
	}
	if _, err := db.Exec("INSERT INTO stock_items(id,intake_id,description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents) VALUES('legacy-stock-item','legacy-intake',' ',0,0,99,0)"); err != nil {
		t.Fatalf("seed legacy stock item: %v", err)
	}
	if _, err := db.Exec("INSERT INTO service_categories(key,label) VALUES('legacy-category',' ')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO services(id,code,name,category,delivery_mode,price_basis,price_cents,price_unit,quote_required,booking_action,active,created_at,updated_at) VALUES('legacy-service','',' ','legacy-category','bad','bad',-1,'bad',2,'bad',2,'2026-12-17T00:00:00Z','2026-12-17T00:00:00Z')"); err != nil {
		t.Fatalf("seed legacy service: %v", err)
	}
	if _, err := db.Exec("INSERT INTO service_price_history(id,service_id,price_basis,price_cents,changed_at) VALUES('legacy-price-history','legacy-service','bad',-1,'2026-12-17T00:00:00Z')"); err != nil {
		t.Fatalf("seed legacy service price history: %v", err)
	}
	if err := migrateStockAndServiceCatalogueValidationTriggers(db); err != nil {
		t.Fatalf("apply stock/service validation triggers: %v", err)
	}
	if err := migrateStockAndServiceCatalogueValidationTriggers(db); err != nil {
		t.Fatalf("reapply stock/service validation triggers: %v", err)
	}
	var source, description, categoryLabel, deliveryMode, priceBasis, priceUnit, bookingAction, historyBasis string
	var quantity, unitCost, markup, quoteRequired, active int
	var priceCents, historyCents int64
	if err := db.QueryRow("SELECT source FROM stock_intakes WHERE id='legacy-intake'").Scan(&source); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT description,quantity_received,unit_cost_cents,markup_percent FROM stock_items WHERE id='legacy-stock-item'").Scan(&description, &quantity, &unitCost, &markup); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT label FROM service_categories WHERE key='legacy-category'").Scan(&categoryLabel); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT delivery_mode,price_basis,price_cents,price_unit,quote_required,booking_action,active FROM services WHERE id='legacy-service'").Scan(&deliveryMode, &priceBasis, &priceCents, &priceUnit, &quoteRequired, &bookingAction, &active); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT price_basis,price_cents FROM service_price_history WHERE id='legacy-price-history'").Scan(&historyBasis, &historyCents); err != nil {
		t.Fatal(err)
	}
	if source != "legacy-source" || description != " " || quantity != 0 || unitCost != 0 || markup != 99 || categoryLabel != " " || deliveryMode != "bad" || priceBasis != "bad" || priceCents != -1 || priceUnit != "bad" || quoteRequired != 2 || bookingAction != "bad" || active != 2 || historyBasis != "bad" || historyCents != -1 {
		t.Fatalf("migration rewrote legacy rows: intake=%q stock=%q/%d/%d/%d category=%q service=%q/%q/%d/%q/%d/%q/%d history=%q/%d", source, description, quantity, unitCost, markup, categoryLabel, deliveryMode, priceBasis, priceCents, priceUnit, quoteRequired, bookingAction, active, historyBasis, historyCents)
	}
	if _, err := db.Exec("INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at) VALUES('invalid-intake','legacy-source','',0,0,'2026-12-17T00:00:00Z')"); err == nil {
		t.Fatal("unsupported stock source insert was accepted")
	}
	if _, err := db.Exec("INSERT INTO stock_items(id,intake_id,description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents) VALUES('invalid-stock-item','legacy-intake',' ',0,0,99,0)"); err == nil {
		t.Fatal("invalid stock item insert was accepted")
	}
	if _, err := db.Exec("INSERT INTO service_categories(key,label) VALUES('invalid-category',' ')"); err == nil {
		t.Fatal("blank service category insert was accepted")
	}
	if _, err := db.Exec("INSERT INTO services(id,code,name,category,delivery_mode,price_basis,price_cents,price_unit,quote_required,booking_action,active,created_at,updated_at) VALUES('invalid-service','',' ','legacy-category','bad','bad',-1,'bad',2,'bad',2,'2026-12-17T00:00:00Z','2026-12-17T00:00:00Z')"); err == nil {
		t.Fatal("invalid service insert was accepted")
	}
	if _, err := db.Exec("INSERT INTO service_price_history(id,service_id,price_basis,price_cents,changed_at) VALUES('invalid-price-history','legacy-service','bad',-1,'2026-12-17T00:00:00Z')"); err == nil {
		t.Fatal("invalid service price history insert was accepted")
	}
	if _, err := db.Exec("UPDATE stock_intakes SET source='purchase',supplier='Recovered Supplier' WHERE id='legacy-intake'"); err != nil {
		t.Fatalf("valid stock intake repair blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE stock_items SET description='Recovered item',quantity_received=1,unit_cost_cents=1,markup_percent=8 WHERE id='legacy-stock-item'"); err != nil {
		t.Fatalf("valid stock item repair blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE service_categories SET label='Recovered category' WHERE key='legacy-category'"); err != nil {
		t.Fatalf("valid category repair blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE services SET code='RECOVERED',name='Recovered service',delivery_mode='remote',price_basis='fixed',price_cents=0,price_unit='service',quote_required=0,booking_action='book',active=1 WHERE id='legacy-service'"); err != nil {
		t.Fatalf("valid service repair blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE service_price_history SET price_basis='fixed',price_cents=0 WHERE id='legacy-price-history'"); err != nil {
		t.Fatalf("valid price history repair blocked: %v", err)
	}
}

func TestSettingsAndMigrationLedgerGuardsPreserveLegacyValuesAndRejectInvalidWrites(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateBaselineSchema(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY CHECK(version>0),name TEXT NOT NULL,applied_at TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO settings(id,json) VALUES(1,'not-json')"); err != nil {
		t.Fatalf("seed legacy invalid settings: %v", err)
	}
	if err := migrateSettingsAndMigrationLedgerGuards(db); err != nil {
		t.Fatalf("apply settings/ledger guards: %v", err)
	}
	if err := migrateSettingsAndMigrationLedgerGuards(db); err != nil {
		t.Fatalf("reapply settings/ledger guards: %v", err)
	}
	var legacyJSON string
	if err := db.QueryRow("SELECT json FROM settings WHERE id=1").Scan(&legacyJSON); err != nil {
		t.Fatal(err)
	}
	if legacyJSON != "not-json" {
		t.Fatalf("migration rewrote legacy settings: %q", legacyJSON)
	}
	if _, err := db.Exec("UPDATE settings SET json='not-json' WHERE id=1"); err == nil {
		t.Fatal("invalid settings JSON update was accepted")
	}
	if _, err := db.Exec("UPDATE settings SET json='{}' WHERE id=1"); err != nil {
		t.Fatalf("valid settings repair blocked: %v", err)
	}
	if _, err := db.Exec("DELETE FROM settings WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO settings(id,json) VALUES(1,'not-json')"); err == nil {
		t.Fatal("invalid settings JSON insert was accepted")
	}
	if _, err := db.Exec("INSERT INTO settings(id,json) VALUES(1,'{}')"); err != nil {
		t.Fatalf("valid settings insert blocked: %v", err)
	}

	if _, err := db.Exec("INSERT INTO schema_migrations(version,name,applied_at) VALUES(1,'baseline','2026-12-17T00:00:00Z')"); err != nil {
		t.Fatalf("first contiguous ledger insert blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE schema_migrations SET name='tampered' WHERE version=1"); err == nil {
		t.Fatal("migration ledger update was accepted")
	}
	if _, err := db.Exec("DELETE FROM schema_migrations WHERE version=1"); err == nil {
		t.Fatal("migration ledger delete was accepted")
	}
	if _, err := db.Exec("INSERT INTO schema_migrations(version,name,applied_at) VALUES(3,'gap','2026-12-17T00:00:00Z')"); err == nil {
		t.Fatal("non-contiguous migration ledger insert was accepted")
	}
	if _, err := db.Exec("INSERT INTO schema_migrations(version,name,applied_at) VALUES(2,'second','2026-12-17T00:01:00Z')"); err != nil {
		t.Fatalf("next contiguous migration ledger insert blocked: %v", err)
	}
}

func TestAppendOnlyRecordGuardsPreserveLegacyRowsAndRejectMutation(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateBaselineSchema(db); err != nil {
		t.Fatal(err)
	}
	for _, migrate := range []func(queryer) error{migrateDocumentCreationIdempotency, migrateClientCreationIdempotency, migrateQuotationRevisionIdempotency, migrateStockAndServiceCatalogueValidationTriggers} {
		if err := migrate(db); err != nil {
			t.Fatalf("prepare legacy schema: %v", err)
		}
	}
	if _, err := db.Exec("INSERT INTO clients(id,name,created_at) VALUES('append-client','Append Client','2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO documents(id,type,client_id,reference,status,created_at,updated_at) VALUES('append-document','quotation','append-client','Append-only test','draft','2026-12-17T00:00:00Z','2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO service_categories(key,label) VALUES('append-category','Append Category')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO services(id,code,name,category,delivery_mode,price_basis,price_cents,price_unit,created_at,updated_at) VALUES('append-service','APP-001','Append Service','append-category','remote','fixed',100,'service','2026-12-17T00:00:00Z','2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}

	// These rows represent data written before the append-only migration.
	if _, err := db.Exec("INSERT INTO audit_log(ts,source,action) VALUES('','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO document_revisions(id,document_id,recorded_at,snapshot) VALUES('legacy-revision','append-document','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO service_price_history(id,service_id,price_basis,price_cents,changed_at) VALUES('legacy-price','append-service','fixed',100,'2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO action_approvals(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at) VALUES('legacy-approval','legacy-action','legacy-target','Legacy approval','{}','','{}','pending','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO action_approval_reconciliations(approval_id,outcome,explanation,reconciled_at,operator_origin) VALUES('legacy-approval','confirmed_executed','','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO document_creation_idempotency(idempotency_key,request_fingerprint,document_id,created_at) VALUES('','','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO client_creation_idempotency(idempotency_key,request_fingerprint,client_id,created_at) VALUES('','','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO quotation_revision_idempotency(idempotency_key,request_fingerprint,document_id,result_snapshot,created_at) VALUES('','','','','')"); err != nil {
		t.Fatal(err)
	}

	if err := migrateAppendOnlyRecordGuards(db); err != nil {
		t.Fatalf("apply append-only guards: %v", err)
	}
	if err := migrateAppendOnlyRecordGuards(db); err != nil {
		t.Fatalf("reapply append-only guards: %v", err)
	}

	var auditTS, revisionSnapshot, approvalAction, reconciliationExplanation, docKey, clientKey, revisionKey string
	for query, dest := range map[string]*string{
		"SELECT ts FROM audit_log LIMIT 1":                                                            &auditTS,
		"SELECT snapshot FROM document_revisions WHERE id='legacy-revision'":                          &revisionSnapshot,
		"SELECT action FROM action_approvals WHERE id='legacy-approval'":                              &approvalAction,
		"SELECT explanation FROM action_approval_reconciliations WHERE approval_id='legacy-approval'": &reconciliationExplanation,
		"SELECT idempotency_key FROM document_creation_idempotency LIMIT 1":                           &docKey,
		"SELECT idempotency_key FROM client_creation_idempotency LIMIT 1":                             &clientKey,
		"SELECT idempotency_key FROM quotation_revision_idempotency LIMIT 1":                          &revisionKey,
	} {
		if err := db.QueryRow(query).Scan(dest); err != nil {
			t.Fatalf("read preserved legacy value: %v", err)
		}
	}
	if auditTS != "" || revisionSnapshot != "" || approvalAction != "legacy-action" || reconciliationExplanation != "" || docKey != "" || clientKey != "" || revisionKey != "" {
		t.Fatalf("append-only migration rewrote legacy records: audit=%q revision=%q action=%q reconciliation=%q keys=%q/%q/%q", auditTS, revisionSnapshot, approvalAction, reconciliationExplanation, docKey, clientKey, revisionKey)
	}

	reject := func(label, query string, args ...any) {
		t.Helper()
		if _, err := db.Exec(query, args...); err == nil {
			t.Errorf("%s unexpectedly succeeded", label)
		}
	}
	reject("blank audit insert", "INSERT INTO audit_log(ts,source,action) VALUES('2026-12-17T00:00:00Z','','new')")
	reject("blank revision insert", "INSERT INTO document_revisions(id,document_id,recorded_at,snapshot) VALUES('invalid-revision','append-document','2026-12-17T00:00:00Z','')")
	reject("non-pending approval insert", "INSERT INTO action_approvals(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at) VALUES('invalid-approval','issue_document','append-document','Invalid','{}',?,'{}','approved','2026-12-17T00:00:00Z','2026-12-17T00:15:00Z')", strings.Repeat("a", 64))
	reject("blank document idempotency insert", "INSERT INTO document_creation_idempotency(idempotency_key,request_fingerprint,document_id,created_at) VALUES('','','','')")
	reject("blank client idempotency insert", "INSERT INTO client_creation_idempotency(idempotency_key,request_fingerprint,client_id,created_at) VALUES('','','','')")
	reject("blank revision idempotency insert", "INSERT INTO quotation_revision_idempotency(idempotency_key,request_fingerprint,document_id,result_snapshot,created_at) VALUES('','','','','')")

	for label, query := range map[string]string{
		"audit update":                "UPDATE audit_log SET action='tampered'",
		"audit delete":                "DELETE FROM audit_log",
		"revision update":             "UPDATE document_revisions SET snapshot='tampered' WHERE id='legacy-revision'",
		"revision delete":             "DELETE FROM document_revisions WHERE id='legacy-revision'",
		"price history update":        "UPDATE service_price_history SET price_cents=999 WHERE id='legacy-price'",
		"price history delete":        "DELETE FROM service_price_history WHERE id='legacy-price'",
		"approval request mutation":   "UPDATE action_approvals SET summary='tampered' WHERE id='legacy-approval'",
		"approval delete":             "DELETE FROM action_approvals WHERE id='legacy-approval'",
		"reconciliation update":       "UPDATE action_approval_reconciliations SET explanation='tampered' WHERE approval_id='legacy-approval'",
		"reconciliation delete":       "DELETE FROM action_approval_reconciliations WHERE approval_id='legacy-approval'",
		"document idempotency update": "UPDATE document_creation_idempotency SET request_fingerprint='tampered'",
		"document idempotency delete": "DELETE FROM document_creation_idempotency",
		"client idempotency update":   "UPDATE client_creation_idempotency SET request_fingerprint='tampered'",
		"client idempotency delete":   "DELETE FROM client_creation_idempotency",
		"revision idempotency update": "UPDATE quotation_revision_idempotency SET request_fingerprint='tampered'",
		"revision idempotency delete": "DELETE FROM quotation_revision_idempotency",
	} {
		reject(label, query)
	}

	hash := strings.Repeat("b", 64)
	if _, err := db.Exec("INSERT INTO action_approvals(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at) VALUES('valid-approval','issue_document','append-document','Valid approval','{}',?,'{}','pending','2026-12-17T00:00:00Z','2026-12-17T00:15:00Z')", hash); err != nil {
		t.Fatalf("valid approval insert blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE action_approvals SET status='approved',decided_at='2026-12-17T00:01:00Z' WHERE id='valid-approval'"); err != nil {
		t.Fatalf("pending-to-approved transition blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE action_approvals SET status='executing' WHERE id='valid-approval'"); err != nil {
		t.Fatalf("approved-to-executing transition blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE action_approvals SET status='executed',executed_at='2026-12-17T00:02:00Z',result='success' WHERE id='valid-approval'"); err != nil {
		t.Fatalf("executing-to-executed transition blocked: %v", err)
	}
	reject("terminal approval transition", "UPDATE action_approvals SET status='pending' WHERE id='valid-approval'")
	if _, err := db.Exec("INSERT INTO action_approval_reconciliations(approval_id,outcome,explanation,reconciled_at,operator_origin) VALUES('valid-approval','confirmed_not_executed','Inspected and confirmed','2026-12-17T00:03:00Z','jobcard-app')"); err != nil {
		t.Fatalf("valid reconciliation insert blocked: %v", err)
	}
	if _, err := db.Exec("INSERT INTO audit_log(ts,source,action) VALUES('2026-12-17T00:04:00Z','api','append_only_test')"); err != nil {
		t.Fatalf("valid audit insert blocked: %v", err)
	}
	if _, err := db.Exec("INSERT INTO document_revisions(id,document_id,recorded_at,snapshot) VALUES('valid-revision','append-document','2026-12-17T00:05:00Z','{}')"); err != nil {
		t.Fatalf("valid revision insert blocked: %v", err)
	}
}

func TestDocumentMoneyValidationTriggersPreserveLegacyRowsAndRejectNegativeWrites(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateBaselineSchema(db); err != nil {
		t.Fatalf("create legacy baseline schema: %v", err)
	}
	if _, err := db.Exec("INSERT INTO clients(id,name,created_at) VALUES('money-client','Money Client','2026-12-16T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO documents(id,type,client_id,reference,status,tax_cents,subtotal_cents,total_cents,deposit_cents,created_at,updated_at) VALUES('legacy-negative-document','invoice','money-client','Legacy','draft',-1,-2,-3,-4,'2026-12-16T00:00:00Z','2026-12-16T00:00:00Z')"); err != nil {
		t.Fatalf("insert legacy negative monetary row: %v", err)
	}
	if err := migrateDocumentMoneyValidationTriggers(db); err != nil {
		t.Fatalf("apply document money triggers: %v", err)
	}
	if err := migrateDocumentMoneyValidationTriggers(db); err != nil {
		t.Fatalf("reapply document money triggers: %v", err)
	}
	var tax, subtotal, total, deposit int64
	if err := db.QueryRow("SELECT tax_cents,subtotal_cents,total_cents,deposit_cents FROM documents WHERE id='legacy-negative-document'").Scan(&tax, &subtotal, &total, &deposit); err != nil {
		t.Fatal(err)
	}
	if tax != -1 || subtotal != -2 || total != -3 || deposit != -4 {
		t.Fatalf("migration rewrote legacy monetary values: %d/%d/%d/%d", tax, subtotal, total, deposit)
	}
	if _, err := db.Exec("INSERT INTO documents(id,type,client_id,reference,status,tax_cents,subtotal_cents,total_cents,created_at,updated_at) VALUES('new-negative-document','invoice','money-client','New','draft',0,-1,0,'2026-12-16T00:00:00Z','2026-12-16T00:00:00Z')"); err == nil {
		t.Fatal("negative subtotal insert was accepted")
	}
	if _, err := db.Exec("UPDATE documents SET deposit_cents=-1 WHERE id='legacy-negative-document'"); err == nil {
		t.Fatal("negative deposit update was accepted")
	}
	if _, err := db.Exec("UPDATE documents SET tax_cents=0,subtotal_cents=0,total_cents=0,deposit_cents=0 WHERE id='legacy-negative-document'"); err != nil {
		t.Fatalf("valid repair of legacy monetary row was blocked: %v", err)
	}
}

func TestBaseRecordValidationTriggersPreserveLegacyRowsAndRejectInvalidWrites(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateBaselineSchema(db); err != nil {
		t.Fatalf("create legacy baseline schema: %v", err)
	}
	if _, err := db.Exec("INSERT INTO clients(id,name,created_at) VALUES('legacy-blank-client','   ','2026-12-16T00:00:00Z')"); err != nil {
		t.Fatalf("insert legacy blank client: %v", err)
	}
	if _, err := db.Exec("INSERT INTO documents(id,type,client_id,reference,status,created_at,updated_at) VALUES('legacy-unknown-document','legacy-type','legacy-blank-client','Legacy row','draft','2026-12-16T00:00:00Z','2026-12-16T00:00:00Z')"); err != nil {
		t.Fatalf("insert legacy unsupported document type: %v", err)
	}
	if err := migrateBaseRecordValidationTriggers(db); err != nil {
		t.Fatalf("apply validation triggers: %v", err)
	}
	if err := migrateBaseRecordValidationTriggers(db); err != nil {
		t.Fatalf("reapply validation triggers: %v", err)
	}
	var clientName, documentType string
	if err := db.QueryRow("SELECT name FROM clients WHERE id='legacy-blank-client'").Scan(&clientName); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT type FROM documents WHERE id='legacy-unknown-document'").Scan(&documentType); err != nil {
		t.Fatal(err)
	}
	if clientName != "   " || documentType != "legacy-type" {
		t.Fatalf("migration rewrote legacy values: client name=%q document type=%q", clientName, documentType)
	}
	if _, err := db.Exec("INSERT INTO clients(id,name,created_at) VALUES('new-blank-client',CHAR(9)||CHAR(13)||CHAR(10),'2026-12-16T00:00:00Z')"); err == nil {
		t.Fatal("blank client name insert was accepted")
	}
	if _, err := db.Exec("UPDATE clients SET name='  ' WHERE id='legacy-blank-client'"); err == nil {
		t.Fatal("blank client name update was accepted")
	}
	if _, err := db.Exec("INSERT INTO documents(id,type,client_id,reference,status,created_at,updated_at) VALUES('new-unknown-document','legacy-type','legacy-blank-client','New row','draft','2026-12-16T00:00:00Z','2026-12-16T00:00:00Z')"); err == nil {
		t.Fatal("unsupported document type insert was accepted")
	}
	if _, err := db.Exec("UPDATE documents SET type='legacy-type' WHERE id='legacy-unknown-document'"); err == nil {
		t.Fatal("unsupported document type update was accepted")
	}
	if _, err := db.Exec("UPDATE clients SET name='Recovered Client' WHERE id='legacy-blank-client'"); err != nil {
		t.Fatalf("valid repair of legacy client name was blocked: %v", err)
	}
	if _, err := db.Exec("UPDATE documents SET type='jobcard' WHERE id='legacy-unknown-document'"); err != nil {
		t.Fatalf("valid repair of legacy document type was blocked: %v", err)
	}
}

func TestMigrateDatabaseRollsBackSchemaWhenLedgerWriteFails(t *testing.T) {
	db := openMigrationTestDB(t)
	_, err := db.Exec(`
CREATE TABLE schema_migrations(
	version INTEGER PRIMARY KEY CHECK(version > 0),
	name TEXT NOT NULL,
	applied_at TEXT NOT NULL
);
CREATE TRIGGER reject_schema_migration
BEFORE INSERT ON schema_migrations
BEGIN
	SELECT RAISE(ABORT, 'injected migration ledger failure');
END;
`)
	if err != nil {
		t.Fatal(err)
	}

	err = migrateDatabase(db)
	if err == nil || !strings.Contains(err.Error(), "record schema migration") {
		t.Fatalf("migration error = %v, want injected ledger failure", err)
	}

	for _, table := range []string{"clients", "documents", "payments", "settings", "stock_items", "services", "document_creation_idempotency", "client_creation_idempotency", "quotation_revision_idempotency", "stock_allocation_reversals", "service_usage_events"} {
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("table %s survived failed migration transaction", table)
		}
	}
	var ledgerRows int
	if err := db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&ledgerRows); err != nil {
		t.Fatal(err)
	}
	if ledgerRows != 0 {
		t.Fatalf("failed migration wrote %d ledger rows", ledgerRows)
	}
	var applicationTriggers int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='trigger' AND name<>'reject_schema_migration'").Scan(&applicationTriggers); err != nil {
		t.Fatal(err)
	}
	if applicationTriggers != 0 {
		t.Fatalf("%d application triggers survived failed migration transaction", applicationTriggers)
	}
}

func TestMigrateDatabaseRejectsNonContiguousOrFutureLedger(t *testing.T) {
	tests := []struct {
		name, rows, wantError string
	}{
		{name: "non-contiguous", rows: "(2,'unknown','2026-12-16T00:00:00Z')", wantError: "not contiguous"},
		{name: "future-version", rows: "(1,'baseline_schema_and_legacy_upgrades','2026-12-16T00:00:00Z'),(2,'payment_integrity_triggers','2026-12-16T00:00:00Z'),(3,'payment_idempotency_keys','2026-12-16T00:00:00Z'),(4,'stock_intake_idempotency','2026-12-16T00:00:00Z'),(5,'stock_allocation_idempotency','2026-12-16T00:00:00Z'),(6,'stock_integrity_triggers','2026-12-16T00:00:00Z'),(7,'document_relationship_integrity_triggers','2026-12-16T00:00:00Z'),(8,'replacement_quotation_uniqueness','2026-12-16T00:00:00Z'),(9,'quotation_conversion_uniqueness','2026-12-16T00:00:00Z'),(10,'document_creation_idempotency','2026-12-16T00:00:00Z'),(11,'client_creation_idempotency','2026-12-16T00:00:00Z'),(12,'quotation_revision_idempotency','2026-12-16T00:00:00Z'),(13,'base_record_validation_triggers','2026-12-16T00:00:00Z'),(14,'document_money_validation_triggers','2026-12-16T00:00:00Z'),(15,'stock_and_service_catalogue_validation_triggers','2026-12-16T00:00:00Z'),(16,'append_only_record_guards','2026-12-16T00:00:00Z'),(17,'settings_and_migration_ledger_guards','2026-12-16T00:00:00Z'),(18,'stock_allocation_reversals_and_audit','2026-12-16T00:00:00Z'),(19,'service_usage_tracking','2026-12-16T00:00:00Z'),(20,'contracts_and_private_file_metadata','2026-12-16T00:00:00Z'),(21,'supplier_and_courier_master_data','2026-12-16T00:00:00Z'),(22,'purchase_orders_and_lines','2026-12-16T00:00:00Z'),(23,'purchase_receiving_and_stock_links','2026-12-16T00:00:00Z'),(24,'purchase_shipments_and_landed_cost_allocations','2026-12-16T00:00:00Z'),(25,'supplier_invoice_and_payment_ledger','2026-12-16T00:00:00Z'),(26,'supplier_invoice_documents_and_payment_proofs','2026-12-16T00:00:00Z'),(27,'supplier_payment_reversals_and_net_balances','2026-12-16T00:00:00Z'),(28,'supplier_credit_notes_and_net_settlement','2026-12-16T00:00:00Z'),(29,'supplier_invoice_line_reconciliation','2026-12-16T00:00:00Z'),(30,'supplier_payment_batches_and_allocations','2026-12-16T00:00:00Z'),(31,'freight_allocation_bases_and_item_weights','2026-12-16T00:00:00Z'),(32,'purchase_receipt_multiple_parcels','2026-12-16T00:00:00Z'),(33,'stock_adjustments_and_audit','2026-12-16T00:00:00Z'),(34,'supplier_returns_and_stock_reservations','2026-12-16T00:00:00Z'),(35,'customer_stock_reservations','2026-12-16T00:00:00Z'),(36,'stock_serials_and_warranty_history','2026-12-16T00:00:00Z'),(37,'supplier_return_courier_dispatch_and_proofs','2026-12-16T00:00:00Z'),(38,'client_payment_reversals','2026-12-16T00:00:00Z'),(39,'document_line_and_percentage_discounts','2026-12-16T00:00:00Z'),(40,'contract_creation_idempotency','2026-12-16T00:00:00Z'),(41,'append_operation_idempotency','2026-12-16T00:00:00Z'),(42,'future','2026-12-16T00:00:00Z')", wantError: "newer than this application supports"},
		{name: "version-name-mismatch", rows: "(1,'different_migration','2026-12-16T00:00:00Z')", wantError: "name mismatch"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := openMigrationTestDB(t)
			query := `
CREATE TABLE schema_migrations(
	version INTEGER PRIMARY KEY CHECK(version > 0),
	name TEXT NOT NULL,
	applied_at TEXT NOT NULL
);
INSERT INTO schema_migrations(version,name,applied_at) VALUES ` + tt.rows
			if _, err := db.Exec(query); err != nil {
				t.Fatal(err)
			}

			err := migrateDatabase(db)
			if err == nil || !strings.Contains(err.Error(), tt.wantError) {
				t.Fatalf("migration ledger error = %v, want %q", err, tt.wantError)
			}
			var clientsTable int
			if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='clients'").Scan(&clientsTable); err != nil {
				t.Fatal(err)
			}
			if clientsTable != 0 {
				t.Fatal("application schema was created despite invalid migration ledger")
			}
		})
	}
}

func openMigrationTestDB(t *testing.T) *sql.DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "migrations.sqlite")
	dsn := "file:" + filepath.ToSlash(path) + "?_txlock=immediate&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestNewServiceUpgradesInitialGoReleaseDatabaseWithoutLosingBusinessData(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)"
	legacy, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	legacy.SetMaxOpenConns(1)
	_, err = legacy.Exec(`
CREATE TABLE clients(
  id TEXT PRIMARY KEY, name TEXT NOT NULL,
  contact TEXT NOT NULL DEFAULT '', phone TEXT NOT NULL DEFAULT '', email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE TABLE documents(
  id TEXT PRIMARY KEY, type TEXT NOT NULL, number TEXT UNIQUE,
  client_id TEXT NOT NULL REFERENCES clients(id),
  job_card_id TEXT, quotation_id TEXT,
  issue_date TEXT, due_date TEXT, valid_until TEXT,
  reference TEXT NOT NULL, scope TEXT NOT NULL DEFAULT '',
  work_items TEXT NOT NULL DEFAULT '[]', lines TEXT NOT NULL DEFAULT '[]',
  tax_cents INTEGER NOT NULL DEFAULT 0, subtotal_cents INTEGER NOT NULL DEFAULT 0, total_cents INTEGER NOT NULL DEFAULT 0,
  deposit_cents INTEGER, status TEXT NOT NULL,
  terms TEXT NOT NULL DEFAULT '', exclusions TEXT NOT NULL DEFAULT '', turnaround TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX idx_documents_client ON documents(client_id);
CREATE INDEX idx_documents_type ON documents(type);
CREATE TABLE payments(
  id TEXT PRIMARY KEY, document_id TEXT NOT NULL REFERENCES documents(id),
  date TEXT NOT NULL, amount_cents INTEGER NOT NULL, method TEXT NOT NULL, reference TEXT NOT NULL DEFAULT '');
CREATE INDEX idx_payments_doc ON payments(document_id);
CREATE TABLE settings(id INTEGER PRIMARY KEY CHECK(id=1), json TEXT NOT NULL);
INSERT INTO clients(id,name,contact,phone,email,address,notes,created_at)
VALUES('legacy-client-001','Legacy Test Client','Sam Example','0820000000','legacy@example.test','1 Test Road','Keep this note','2026-11-08T09:00:00Z');
INSERT INTO documents(id,type,number,client_id,issue_date,due_date,reference,work_items,lines,tax_cents,subtotal_cents,total_cents,status,terms,exclusions,turnaround,notes,created_at,updated_at)
VALUES('legacy-invoice-001','invoice','INV-2026-001','legacy-client-001','2026-11-08','2026-11-15','LEGACY-REF-001','[]','[]',0,10000,10000,'partially_paid','','','','Legacy invoice note','2026-11-08T09:00:00Z','2026-11-08T09:00:00Z');
INSERT INTO payments(id,document_id,date,amount_cents,method,reference)
VALUES('legacy-payment-001','legacy-invoice-001','2026-11-09',2500,'EFT','LEGACY-PAY-001');
INSERT INTO payments(id,document_id,date,amount_cents,method,reference)
VALUES('legacy-payment-zero','legacy-invoice-001','2026-11-10',0,'EFT','LEGACY-ZERO-ROW');
INSERT INTO settings(id,json) VALUES(1,'{"defaultTermsDays":7,"quoteValidityDays":14}');
`)
	if err != nil {
		legacy.Close()
		t.Fatalf("create historical initial-release schema: %v", err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := NewService(dataDir, clientsDir, func() string { return "2026-12-16" })
	if err != nil {
		t.Fatalf("upgrade initial Go release database: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	client, err := s.GetClient("legacy-client-001")
	if err != nil {
		t.Fatal(err)
	}
	if client.Name != "Legacy Test Client" || client.Phone != "0820000000" || client.Notes != "Keep this note" {
		t.Fatalf("legacy client data changed during upgrade: %+v", client)
	}
	var clientArchived sql.NullString
	if err := s.DB.QueryRow("SELECT archived_at FROM clients WHERE id=?", client.ID).Scan(&clientArchived); err != nil {
		t.Fatal(err)
	}
	if clientArchived.Valid {
		t.Fatalf("new client archive field should default to null: %q", clientArchived.String)
	}

	doc, err := s.GetDocument("legacy-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	if doc.Number == nil || *doc.Number != "INV-2026-001" || doc.Status != "partially_paid" || doc.TotalCents != 10000 || len(doc.Payments) != 2 {
		t.Fatalf("legacy invoice/payment data changed during upgrade: %+v", doc)
	}
	if doc.Payments[0].Reference != "LEGACY-PAY-001" || doc.FollowUpDate != nil || doc.ArchivedAt != nil || doc.RevisionOfQuotationID != nil {
		t.Fatalf("legacy invoice fields or newly added defaults are incorrect: %+v", doc)
	}
	var legacyZeroPaymentCount int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM payments WHERE id='legacy-payment-zero' AND amount_cents=0").Scan(&legacyZeroPaymentCount); err != nil {
		t.Fatal(err)
	}
	if legacyZeroPaymentCount != 1 {
		t.Fatalf("migration rewrote or removed the pre-existing zero-value legacy payment: count=%d", legacyZeroPaymentCount)
	}
	var idempotencyColumn, idempotencyIndex int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM pragma_table_info('payments') WHERE name='idempotency_key'").Scan(&idempotencyColumn); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_payments_idempotency_key'").Scan(&idempotencyIndex); err != nil {
		t.Fatal(err)
	}
	if idempotencyColumn != 1 || idempotencyIndex != 1 {
		t.Fatalf("payment idempotency migration missing column/index: column=%d index=%d", idempotencyColumn, idempotencyIndex)
	}
	if len(doc.IntakeItems) != 0 || len(doc.DiagnosticSections) != 0 || doc.Authorization != (domain.Authorization{}) {
		t.Fatalf("new report fields did not receive safe defaults: %+v", doc)
	}

	settings, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if settings.DefaultTermsDays != 7 || settings.QuoteValidityDays != 14 || settings.BackupIntervalDays != 1 || settings.BackupRetentionCount != 14 || settings.BackupEnabled {
		t.Fatalf("legacy settings defaults not preserved/filled: %+v", settings)
	}

	for _, table := range []string{"schema_migrations", "document_revisions", "audit_log", "stock_intakes", "stock_items", "stock_allocations", "stock_invoice_links", "services", "service_categories", "service_price_history", "action_approvals", "action_approval_reconciliations"} {
		var count int
		if err := s.DB.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Errorf("upgraded initial release database is missing table %s", table)
		}
	}

	var migrationName string
	if err := s.DB.QueryRow("SELECT name FROM schema_migrations WHERE version=1").Scan(&migrationName); err != nil {
		t.Fatal(err)
	}
	if migrationName != "baseline_schema_and_legacy_upgrades" {
		t.Fatalf("unexpected baseline migration name %q", migrationName)
	}
	fkRows, err := s.DB.Query("PRAGMA foreign_key_check")
	if err != nil {
		t.Fatal(err)
	}
	if fkRows.Next() {
		var table string
		var rowID, foreignKeyID sql.NullInt64
		var parent sql.NullString
		if err := fkRows.Scan(&table, &rowID, &parent, &foreignKeyID); err != nil {
			fkRows.Close()
			t.Fatal(err)
		}
		fkRows.Close()
		t.Fatalf("upgraded legacy database has a foreign-key violation: table=%s rowid=%v parent=%v fk=%v", table, rowID, parent, foreignKeyID)
	}
	if err := fkRows.Err(); err != nil {
		fkRows.Close()
		t.Fatal(err)
	}
	if err := fkRows.Close(); err != nil {
		t.Fatal(err)
	}
	var integrity string
	if err := s.DB.QueryRow("PRAGMA integrity_check").Scan(&integrity); err != nil {
		t.Fatal(err)
	}
	if integrity != "ok" {
		t.Fatalf("upgraded legacy database integrity_check = %q", integrity)
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-12-16" })
	if err != nil {
		t.Fatalf("reopen already-upgraded legacy database: %v", err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	reopenedDoc, err := reopened.GetDocument("legacy-invoice-001")
	if err != nil {
		t.Fatal(err)
	}
	if reopenedDoc.Number == nil || *reopenedDoc.Number != "INV-2026-001" || len(reopenedDoc.Payments) != 2 || reopenedDoc.Payments[0].Reference != "LEGACY-PAY-001" {
		t.Fatalf("reopening upgraded legacy database changed business data: %+v", reopenedDoc)
	}
	var migrationCount int
	if err := reopened.DB.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&migrationCount); err != nil {
		t.Fatal(err)
	}
	if migrationCount != 41 {
		t.Fatalf("reopening upgraded database applied migrations again: count=%d", migrationCount)
	}
}

func TestStockIntakeIdempotencyMigrationPreservesLegacyRows(t *testing.T) {
	db := openMigrationTestDB(t)
	if _, err := db.Exec(`CREATE TABLE stock_intakes(
		id TEXT PRIMARY KEY,
		source TEXT NOT NULL CHECK(source IN ('purchase','on_hand')),
		supplier TEXT NOT NULL DEFAULT '',
		couriered INTEGER NOT NULL CHECK(couriered IN (0,1)),
		courier_cost_cents INTEGER NOT NULL DEFAULT 0,
		created_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at) VALUES('legacy-intake','purchase','Legacy Supplier',1,500,'2026-11-08T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if err := migrateDatabase(db); err != nil {
		t.Fatalf("migrate legacy stock intake table: %v", err)
	}

	var source, supplier, createdAt string
	var couriered int
	var courierCost int64
	var key, fingerprint sql.NullString
	if err := db.QueryRow("SELECT source,supplier,couriered,courier_cost_cents,created_at,idempotency_key,request_fingerprint FROM stock_intakes WHERE id='legacy-intake'").
		Scan(&source, &supplier, &couriered, &courierCost, &createdAt, &key, &fingerprint); err != nil {
		t.Fatal(err)
	}
	if source != "purchase" || supplier != "Legacy Supplier" || couriered != 1 || courierCost != 500 ||
		createdAt != "2026-11-08T00:00:00Z" || key.Valid || fingerprint.Valid {
		t.Fatalf("legacy stock intake changed during migration: source=%q supplier=%q couriered=%d courierCost=%d createdAt=%q key=%+v fingerprint=%+v",
			source, supplier, couriered, courierCost, createdAt, key, fingerprint)
	}
	var indexCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_stock_intakes_idempotency_key'").Scan(&indexCount); err != nil {
		t.Fatal(err)
	}
	if indexCount != 1 {
		t.Fatalf("stock intake idempotency index count = %d, want 1", indexCount)
	}
}

func TestStockAllocationIdempotencyMigrationPreservesLegacyRows(t *testing.T) {
	db := openMigrationTestDB(t)
	if _, err := db.Exec(`CREATE TABLE stock_allocations(
		id TEXT PRIMARY KEY,
		item_id TEXT NOT NULL,
		client_id TEXT NOT NULL,
		quantity INTEGER NOT NULL,
		courier_cost_cents INTEGER NOT NULL DEFAULT 0,
		invoice_id TEXT,
		created_at TEXT NOT NULL
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO stock_allocations(id,item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at) VALUES('legacy-allocation','item-legacy','client-legacy',2,150,'invoice-legacy','2026-11-08T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if err := migrateStockAllocationIdempotency(db); err != nil {
		t.Fatalf("migrate legacy stock allocations: %v", err)
	}

	var itemID, clientID, createdAt string
	var quantity int
	var courierCost int64
	var invoiceID, key, fingerprint sql.NullString
	if err := db.QueryRow("SELECT item_id,client_id,quantity,courier_cost_cents,invoice_id,created_at,idempotency_key,request_fingerprint FROM stock_allocations WHERE id='legacy-allocation'").
		Scan(&itemID, &clientID, &quantity, &courierCost, &invoiceID, &createdAt, &key, &fingerprint); err != nil {
		t.Fatal(err)
	}
	if itemID != "item-legacy" || clientID != "client-legacy" || quantity != 2 || courierCost != 150 ||
		!invoiceID.Valid || invoiceID.String != "invoice-legacy" || createdAt != "2026-11-08T00:00:00Z" || key.Valid || fingerprint.Valid {
		t.Fatalf("legacy allocation changed during migration: item=%q client=%q quantity=%d courier=%d invoice=%+v created=%q key=%+v fingerprint=%+v",
			itemID, clientID, quantity, courierCost, invoiceID, createdAt, key, fingerprint)
	}
	var indexCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='idx_stock_allocations_idempotency_key'").Scan(&indexCount); err != nil {
		t.Fatal(err)
	}
	if indexCount != 1 {
		t.Fatalf("stock allocation idempotency index count = %d, want 1", indexCount)
	}
}

func TestQuotationConversionMigrationPreservesLegacyDuplicateLinks(t *testing.T) {
	db := openMigrationTestDB(t)
	if _, err := db.Exec(`
		CREATE TABLE documents(id TEXT PRIMARY KEY,type TEXT NOT NULL,quotation_id TEXT);
		INSERT INTO documents(id,type,quotation_id) VALUES
			('legacy-invoice-a','invoice','legacy-quotation'),
			('legacy-invoice-b','invoice','legacy-quotation');
	`); err != nil {
		t.Fatal(err)
	}
	if err := migrateQuotationConversionUniqueness(db); err != nil {
		t.Fatalf("install quotation conversion triggers with legacy duplicates: %v", err)
	}
	var preserved int
	if err := db.QueryRow("SELECT COUNT(*) FROM documents WHERE type='invoice' AND quotation_id='legacy-quotation'").Scan(&preserved); err != nil {
		t.Fatal(err)
	}
	if preserved != 2 {
		t.Fatalf("migration changed existing duplicate invoice links: count=%d", preserved)
	}
	if _, err := db.Exec("INSERT INTO documents(id,type,quotation_id) VALUES('new-duplicate','invoice','legacy-quotation')"); err == nil {
		t.Fatal("migration did not prevent a new invoice from joining a legacy duplicate conversion")
	}
}

func TestSupplierCourierMigrationBackfillsLegacyStockSuppliers(t *testing.T) {
	db := openMigrationTestDB(t)
	if err := migrateBaselineSchema(db); err != nil {
		t.Fatal(err)
	}
	for _, intake := range []struct{ id, supplier string }{
		{"legacy-purchase-1", "Parts Shop"},
		{"legacy-purchase-2", " parts shop "},
		{"legacy-purchase-3", "Different Supplier"},
	} {
		if _, err := db.Exec(`INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at) VALUES(?,'purchase',?,0,0,'2026-12-17T00:00:00Z')`, intake.id, intake.supplier); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrateDatabase(db); err != nil {
		t.Fatalf("apply supplier/courier migration: %v", err)
	}
	var supplierCount int
	if err := db.QueryRow("SELECT COUNT(*) FROM suppliers").Scan(&supplierCount); err != nil {
		t.Fatal(err)
	}
	if supplierCount != 2 {
		t.Fatalf("backfilled supplier count = %d, want 2", supplierCount)
	}
	var firstID, secondID, thirdID, firstName, secondName string
	for _, item := range []struct {
		id       string
		idDest   *string
		nameDest *string
	}{
		{"legacy-purchase-1", &firstID, &firstName},
		{"legacy-purchase-2", &secondID, &secondName},
		{"legacy-purchase-3", &thirdID, nil},
	} {
		var supplierID sql.NullString
		var supplierName string
		if err := db.QueryRow("SELECT supplier_id,supplier FROM stock_intakes WHERE id=?", item.id).Scan(&supplierID, &supplierName); err != nil {
			t.Fatal(err)
		}
		if !supplierID.Valid || supplierID.String == "" {
			t.Fatalf("legacy intake %s was not linked to a supplier", item.id)
		}
		*item.idDest = supplierID.String
		if item.nameDest != nil {
			*item.nameDest = supplierName
		}
	}
	if firstID != secondID || firstID == thirdID || firstName != "Parts Shop" || secondName != " parts shop " {
		t.Fatalf("supplier backfill/legacy text preservation failed: ids=%q/%q/%q names=%q/%q", firstID, secondID, thirdID, firstName, secondName)
	}
	if _, err := db.Exec("DELETE FROM suppliers WHERE id=?", firstID); err == nil {
		t.Fatal("supplier hard delete was accepted")
	}
	var courierTables int
	if err := db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name IN ('couriers','courier_services')").Scan(&courierTables); err != nil {
		t.Fatal(err)
	}
	if courierTables != 2 {
		t.Fatalf("courier tables created = %d, want 2", courierTables)
	}
	if _, err := db.Exec(`INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at) VALUES('missing-supplier-link','purchase','Unlinked Supplier',0,0,'2026-12-17T00:00:00Z')`); err == nil {
		t.Fatal("new purchase without supplier_id was accepted")
	}
	if _, err := db.Exec(`INSERT INTO stock_intakes(id,source,supplier,supplier_id,couriered,courier_cost_cents,created_at) VALUES('mismatched-supplier-link','purchase','Wrong Name',? ,0,0,'2026-12-17T00:00:00Z')`, firstID); err == nil {
		t.Fatal("purchase with mismatched supplier name/id was accepted")
	}
}
