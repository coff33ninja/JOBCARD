package core

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
)

type schemaMigration struct {
	Version int
	Name    string
	Apply   func(queryer) error
}

// schemaMigrations is append-only. Never renumber or edit a migration after release;
// add a new version for every future schema change.
var schemaMigrations = []schemaMigration{
	{
		Version: 1,
		Name:    "baseline_schema_and_legacy_upgrades",
		Apply:   migrateBaselineSchema,
	},
	{
		Version: 2,
		Name:    "payment_integrity_triggers",
		Apply:   migratePaymentIntegrityTriggers,
	},
	{
		Version: 3,
		Name:    "payment_idempotency_keys",
		Apply:   migratePaymentIdempotencyKeys,
	},
	{
		Version: 4,
		Name:    "stock_intake_idempotency",
		Apply:   migrateStockIntakeIdempotency,
	},
	{
		Version: 5,
		Name:    "stock_allocation_idempotency",
		Apply:   migrateStockAllocationIdempotency,
	},
	{
		Version: 6,
		Name:    "stock_integrity_triggers",
		Apply:   migrateStockIntegrityTriggers,
	},
	{
		Version: 7,
		Name:    "document_relationship_integrity_triggers",
		Apply:   migrateDocumentRelationshipIntegrityTriggers,
	},
	{
		Version: 8,
		Name:    "replacement_quotation_uniqueness",
		Apply:   migrateReplacementQuotationUniqueness,
	},
	{
		Version: 9,
		Name:    "quotation_conversion_uniqueness",
		Apply:   migrateQuotationConversionUniqueness,
	},
	{
		Version: 10,
		Name:    "document_creation_idempotency",
		Apply:   migrateDocumentCreationIdempotency,
	},
	{
		Version: 11,
		Name:    "client_creation_idempotency",
		Apply:   migrateClientCreationIdempotency,
	},
	{
		Version: 12,
		Name:    "quotation_revision_idempotency",
		Apply:   migrateQuotationRevisionIdempotency,
	},
	{
		Version: 13,
		Name:    "base_record_validation_triggers",
		Apply:   migrateBaseRecordValidationTriggers,
	},
	{
		Version: 14,
		Name:    "document_money_validation_triggers",
		Apply:   migrateDocumentMoneyValidationTriggers,
	},
	{
		Version: 15,
		Name:    "stock_and_service_catalogue_validation_triggers",
		Apply:   migrateStockAndServiceCatalogueValidationTriggers,
	},
	{
		Version: 16,
		Name:    "append_only_record_guards",
		Apply:   migrateAppendOnlyRecordGuards,
	},
	{
		Version: 17,
		Name:    "settings_and_migration_ledger_guards",
		Apply:   migrateSettingsAndMigrationLedgerGuards,
	},
	{
		Version: 18,
		Name:    "stock_allocation_reversals_and_audit",
		Apply:   migrateStockAllocationReversals,
	},
	{
		Version: 19,
		Name:    "service_usage_tracking",
		Apply:   migrateServiceUsageTracking,
	},
	{
		Version: 20,
		Name:    "contracts_and_private_file_metadata",
		Apply:   migrateContractsAndPrivateFileMetadata,
	},
	{
		Version: 21,
		Name:    "supplier_and_courier_master_data",
		Apply:   migrateSupplierAndCourierMasterData,
	},
	{
		Version: 22,
		Name:    "purchase_orders_and_lines",
		Apply:   migratePurchaseOrdersAndLines,
	},
	{
		Version: 23,
		Name:    "purchase_receiving_and_stock_links",
		Apply:   migratePurchaseReceivingAndStockLinks,
	},
	{
		Version: 24,
		Name:    "purchase_shipments_and_landed_cost_allocations",
		Apply:   migratePurchaseShipmentsAndLandedCostAllocations,
	},
	{
		Version: 25,
		Name:    "supplier_invoice_and_payment_ledger",
		Apply:   migrateSupplierInvoiceAndPaymentLedger,
	},
	{
		Version: 26,
		Name:    "supplier_invoice_documents_and_payment_proofs",
		Apply:   migrateSupplierInvoiceDocumentsAndPaymentProofs,
	},
	{
		Version: 27,
		Name:    "supplier_payment_reversals_and_net_balances",
		Apply:   migrateSupplierPaymentReversals,
	},
	{
		Version: 28,
		Name:    "supplier_credit_notes_and_net_settlement",
		Apply:   migrateSupplierCreditNotes,
	},
	{
		Version: 29,
		Name:    "supplier_invoice_line_reconciliation",
		Apply:   migrateSupplierInvoiceLineReconciliation,
	},
	{
		Version: 30,
		Name:    "supplier_payment_batches_and_allocations",
		Apply:   migrateSupplierPaymentBatches,
	},
	{
		Version: 31,
		Name:    "freight_allocation_bases_and_item_weights",
		Apply:   migrateFreightAllocationBases,
	},
	{
		Version: 32,
		Name:    "purchase_receipt_multiple_parcels",
		Apply:   migratePurchaseReceiptMultipleParcels,
	},
	{
		Version: 33,
		Name:    "stock_adjustments_and_audit",
		Apply:   migrateStockAdjustments,
	},
	{
		Version: 34,
		Name:    "supplier_returns_and_stock_reservations",
		Apply:   migrateSupplierReturns,
	},
	{
		Version: 35,
		Name:    "customer_stock_reservations",
		Apply:   migrateCustomerStockReservations,
	},
	{
		Version: 36,
		Name:    "stock_serials_and_warranty_history",
		Apply:   migrateStockSerialsAndWarranty,
	},
	{
		Version: 37,
		Name:    "supplier_return_courier_dispatch_and_proofs",
		Apply:   migrateSupplierReturnCourierDispatch,
	},
	{
		Version: 38,
		Name:    "client_payment_reversals",
		Apply:   migrateClientPaymentReversals,
	},
	{
		Version: 39,
		Name:    "document_line_and_percentage_discounts",
		Apply:   migrateDocumentDiscounts,
	},
	{
		Version: 40,
		Name:    "contract_creation_idempotency",
		Apply:   migrateContractCreationIdempotency,
	},
	{
		Version: 41,
		Name:    "append_operation_idempotency",
		Apply:   migrateAppendOperationIdempotency,
	},
}

func migrateDatabase(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin schema migration transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations(
		version INTEGER PRIMARY KEY CHECK(version > 0),
		name TEXT NOT NULL,
		applied_at TEXT NOT NULL
	)`); err != nil {
		return fmt.Errorf("create schema migration ledger: %w", err)
	}

	rows, err := tx.Query("SELECT version,name FROM schema_migrations ORDER BY version")
	if err != nil {
		return fmt.Errorf("read schema migration ledger: %w", err)
	}
	currentVersion := 0
	for rows.Next() {
		var version int
		var name string
		if err := rows.Scan(&version, &name); err != nil {
			rows.Close()
			return fmt.Errorf("read schema migration version: %w", err)
		}
		if version > len(schemaMigrations) {
			rows.Close()
			return fmt.Errorf("database schema version %d is newer than this application supports (latest %d)", version, len(schemaMigrations))
		}
		if version != currentVersion+1 {
			rows.Close()
			return fmt.Errorf("schema migration ledger is not contiguous: expected version %d, found %d", currentVersion+1, version)
		}
		if name != schemaMigrations[version-1].Name {
			rows.Close()
			return fmt.Errorf("schema migration ledger name mismatch for version %d: expected %q, found %q", version, schemaMigrations[version-1].Name, name)
		}
		currentVersion = version
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate schema migration ledger: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close schema migration ledger: %w", err)
	}

	if currentVersion > len(schemaMigrations) {
		return fmt.Errorf("database schema version %d is newer than this application supports (latest %d)", currentVersion, len(schemaMigrations))
	}

	for _, migration := range schemaMigrations {
		if migration.Version <= currentVersion {
			continue
		}
		if migration.Version != currentVersion+1 {
			return fmt.Errorf("schema migration sequence gap: expected version %d, found %d", currentVersion+1, migration.Version)
		}
		if err := migration.Apply(tx); err != nil {
			return fmt.Errorf("apply schema migration %d (%s): %w", migration.Version, migration.Name, err)
		}
		if _, err := tx.Exec("INSERT INTO schema_migrations(version,name,applied_at) VALUES(?,?,?)",
			migration.Version, migration.Name, nowISO()); err != nil {
			return fmt.Errorf("record schema migration %d (%s): %w", migration.Version, migration.Name, err)
		}
		currentVersion = migration.Version
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit schema migrations: %w", err)
	}
	return nil
}

func migrateBaselineSchema(q queryer) error {
	if _, err := q.Exec(schema); err != nil {
		return fmt.Errorf("create baseline tables and indexes: %w", err)
	}
	steps := []struct {
		name string
		run  func(queryer) error
	}{
		{"follow-up date column", ensureFollowUpDateColumn},
		{"client archive column", ensureClientArchivedAtColumn},
		{"document report columns", ensureDocumentReportColumns},
		{"document lifecycle columns", ensureDocumentLifecycleColumns},
		{"stock tables", ensureStockTables},
		{"service catalogue tables", ensureServiceTables},
		{"action approval columns", ensureActionApprovalColumns},
		{"action approval reconciliation table", ensureActionApprovalReconciliationTable},
	}
	for _, step := range steps {
		if err := step.run(q); err != nil {
			return fmt.Errorf("apply %s: %w", step.name, err)
		}
	}
	return nil
}

func migratePaymentIntegrityTriggers(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS payments_validate_insert
BEFORE INSERT ON payments
WHEN NEW.amount_cents <= 0
  OR NOT EXISTS (
    SELECT 1 FROM documents
    WHERE id=NEW.document_id AND type='invoice' AND number IS NOT NULL AND status <> 'cancelled'
  )
  OR NEW.amount_cents + COALESCE((
    SELECT SUM(amount_cents) FROM payments
    WHERE document_id=NEW.document_id AND amount_cents > 0
  ),0) > COALESCE((
    SELECT total_cents FROM documents WHERE id=NEW.document_id
  ),-1)
BEGIN
  SELECT RAISE(ABORT, 'payment must be positive, within invoice balance, and belong to an issued invoice');
END;
CREATE TRIGGER IF NOT EXISTS payments_immutable_update
BEFORE UPDATE ON payments
BEGIN
  SELECT RAISE(ABORT, 'payments are immutable');
END;
CREATE TRIGGER IF NOT EXISTS payments_immutable_delete
BEFORE DELETE ON payments
BEGIN
  SELECT RAISE(ABORT, 'payments are immutable');
END;
`)
	return err
}

func migratePaymentIdempotencyKeys(q queryer) error {
	rows, err := q.Query("PRAGMA table_info(payments)")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "idempotency_key" {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !found {
		if _, err := q.Exec("ALTER TABLE payments ADD COLUMN idempotency_key TEXT"); err != nil {
			return fmt.Errorf("add payment idempotency key column: %w", err)
		}
	}
	_, err = q.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_payments_idempotency_key ON payments(idempotency_key) WHERE idempotency_key IS NOT NULL AND idempotency_key <> ''")
	return err
}

func migrateStockIntakeIdempotency(q queryer) error {
	for _, column := range []struct {
		name        string
		declaration string
	}{
		{name: "idempotency_key", declaration: "TEXT"},
		{name: "request_fingerprint", declaration: "TEXT"},
	} {
		rows, err := q.Query("PRAGMA table_info(stock_intakes)")
		if err != nil {
			return err
		}
		found := false
		for rows.Next() {
			var cid, notNull, primaryKey int
			var name, columnType string
			var defaultValue sql.NullString
			if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
				rows.Close()
				return err
			}
			if name == column.name {
				found = true
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if !found {
			if _, err := q.Exec(fmt.Sprintf("ALTER TABLE stock_intakes ADD COLUMN %s %s", column.name, column.declaration)); err != nil {
				return fmt.Errorf("add stock intake %s column: %w", column.name, err)
			}
		}
	}
	_, err := q.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_intakes_idempotency_key ON stock_intakes(idempotency_key) WHERE idempotency_key IS NOT NULL AND idempotency_key <> ''")
	return err
}

func migrateStockAllocationIdempotency(q queryer) error {
	for _, column := range []struct {
		name        string
		declaration string
	}{
		{name: "idempotency_key", declaration: "TEXT"},
		{name: "request_fingerprint", declaration: "TEXT"},
	} {
		rows, err := q.Query("PRAGMA table_info(stock_allocations)")
		if err != nil {
			return err
		}
		found := false
		for rows.Next() {
			var cid, notNull, primaryKey int
			var name, columnType string
			var defaultValue sql.NullString
			if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
				rows.Close()
				return err
			}
			if name == column.name {
				found = true
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if !found {
			if _, err := q.Exec(fmt.Sprintf("ALTER TABLE stock_allocations ADD COLUMN %s %s", column.name, column.declaration)); err != nil {
				return fmt.Errorf("add stock allocation %s column: %w", column.name, err)
			}
		}
	}
	_, err := q.Exec("CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_allocations_idempotency_key ON stock_allocations(idempotency_key) WHERE idempotency_key IS NOT NULL AND idempotency_key <> ''")
	return err
}

func migrateStockIntegrityTriggers(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS stock_intakes_validate_insert
BEFORE INSERT ON stock_intakes
WHEN NEW.courier_cost_cents < 0
 OR (NEW.source='purchase' AND TRIM(NEW.supplier)='')
 OR (NEW.source='on_hand' AND (NEW.couriered<>0 OR NEW.courier_cost_cents<>0))
 OR (NEW.couriered=0 AND NEW.courier_cost_cents<>0)
BEGIN
 SELECT RAISE(ABORT, 'invalid stock intake courier details');
END;

CREATE TRIGGER IF NOT EXISTS stock_intakes_validate_update
BEFORE UPDATE ON stock_intakes
WHEN NEW.courier_cost_cents < 0
 OR (NEW.source='purchase' AND TRIM(NEW.supplier)='')
 OR (NEW.source='on_hand' AND (NEW.couriered<>0 OR NEW.courier_cost_cents<>0))
 OR (NEW.couriered=0 AND NEW.courier_cost_cents<>0)
 OR COALESCE((SELECT SUM(courier_allocated_cents) FROM stock_items WHERE intake_id=OLD.id),0)>NEW.courier_cost_cents
BEGIN
 SELECT RAISE(ABORT, 'stock intake change conflicts with courier allocations');
END;

CREATE TRIGGER IF NOT EXISTS stock_items_validate_insert
BEFORE INSERT ON stock_items
WHEN NEW.courier_allocated_cents < 0
 OR NOT EXISTS (
   SELECT 1 FROM stock_intakes t
   WHERE t.id=NEW.intake_id
     AND NEW.courier_allocated_cents<=t.courier_cost_cents
     AND NOT ((t.source='on_hand' OR t.couriered=0) AND NEW.courier_allocated_cents<>0)
 )
 OR COALESCE((SELECT SUM(courier_allocated_cents) FROM stock_items WHERE intake_id=NEW.intake_id),0)+NEW.courier_allocated_cents>
    COALESCE((SELECT courier_cost_cents FROM stock_intakes WHERE id=NEW.intake_id),0)
BEGIN
 SELECT RAISE(ABORT, 'stock item courier allocation exceeds intake courier cost');
END;

CREATE TRIGGER IF NOT EXISTS stock_items_validate_update
BEFORE UPDATE ON stock_items
WHEN NEW.quantity_received < COALESCE((SELECT SUM(quantity) FROM stock_allocations WHERE item_id=OLD.id),0)
 OR NEW.courier_allocated_cents < 0
 OR NEW.courier_allocated_cents < COALESCE((SELECT SUM(courier_cost_cents) FROM stock_allocations WHERE item_id=OLD.id),0)
 OR NOT EXISTS (
   SELECT 1 FROM stock_intakes t
   WHERE t.id=NEW.intake_id
     AND NEW.courier_allocated_cents<=t.courier_cost_cents
     AND NOT ((t.source='on_hand' OR t.couriered=0) AND NEW.courier_allocated_cents<>0)
 )
 OR COALESCE((SELECT SUM(courier_allocated_cents) FROM stock_items WHERE intake_id=NEW.intake_id AND id<>OLD.id),0)+NEW.courier_allocated_cents>
    COALESCE((SELECT courier_cost_cents FROM stock_intakes WHERE id=NEW.intake_id),0)
BEGIN
 SELECT RAISE(ABORT, 'stock item change conflicts with allocations or intake courier cost');
END;

CREATE TRIGGER IF NOT EXISTS stock_allocations_validate_insert
BEFORE INSERT ON stock_allocations
WHEN NEW.quantity < 1
 OR NEW.courier_cost_cents < 0
 OR COALESCE((SELECT SUM(quantity) FROM stock_allocations WHERE item_id=NEW.item_id),0)+NEW.quantity>
    COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.item_id),0)
 OR COALESCE((SELECT SUM(courier_cost_cents) FROM stock_allocations WHERE item_id=NEW.item_id),0)+NEW.courier_cost_cents>
    COALESCE((SELECT courier_allocated_cents FROM stock_items WHERE id=NEW.item_id),0)
 OR NOT EXISTS (SELECT 1 FROM clients WHERE id=NEW.client_id)
 OR NEW.invoice_id IS NULL
 OR NOT EXISTS (
   SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id
 )
BEGIN
 SELECT RAISE(ABORT, 'invalid stock allocation quantity, courier share, client, or invoice');
END;

CREATE TRIGGER IF NOT EXISTS stock_allocations_immutable_update
BEFORE UPDATE ON stock_allocations
BEGIN
 SELECT RAISE(ABORT, 'stock allocations are immutable');
END;

CREATE TRIGGER IF NOT EXISTS stock_allocations_immutable_delete
BEFORE DELETE ON stock_allocations
BEGIN
 SELECT RAISE(ABORT, 'stock allocations are immutable');
END;

CREATE TRIGGER IF NOT EXISTS stock_invoice_links_validate_insert
BEFORE INSERT ON stock_invoice_links
WHEN NOT EXISTS (
 SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id
)
BEGIN
 SELECT RAISE(ABORT, 'stock invoice link must reference an invoice for the same client');
END;

CREATE TRIGGER IF NOT EXISTS stock_invoice_links_validate_update
BEFORE UPDATE ON stock_invoice_links
WHEN NOT EXISTS (
 SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id
)
BEGIN
 SELECT RAISE(ABORT, 'stock invoice link must reference an invoice for the same client');
END;

CREATE TRIGGER IF NOT EXISTS documents_protect_stock_links_update
BEFORE UPDATE OF type,client_id ON documents
WHEN EXISTS (
 SELECT 1 FROM stock_allocations a
 WHERE a.invoice_id=OLD.id AND (NEW.type<>'invoice' OR NEW.client_id<>a.client_id)
)
OR EXISTS (
 SELECT 1 FROM stock_invoice_links l
 WHERE l.invoice_id=OLD.id AND (NEW.type<>'invoice' OR NEW.client_id<>l.client_id)
)
BEGIN
 SELECT RAISE(ABORT, 'document is linked to stock for another client or document type');
END;

CREATE TRIGGER IF NOT EXISTS documents_protect_stock_links_delete
BEFORE DELETE ON documents
WHEN EXISTS (SELECT 1 FROM stock_allocations WHERE invoice_id=OLD.id)
 OR EXISTS (SELECT 1 FROM stock_invoice_links WHERE invoice_id=OLD.id)
BEGIN
 SELECT RAISE(ABORT, 'document is linked to stock and cannot be deleted');
END;
`)
	if err != nil {
		return fmt.Errorf("create stock integrity triggers: %w", err)
	}
	return nil
}

func migrateDocumentRelationshipIntegrityTriggers(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS documents_validate_relationships_insert
BEFORE INSERT ON documents
WHEN (NEW.job_card_id IS NOT NULL AND (
   NEW.type='jobcard' OR NOT EXISTS (
     SELECT 1 FROM documents linked
     WHERE linked.id=NEW.job_card_id AND linked.id<>NEW.id
       AND linked.type='jobcard' AND linked.client_id=NEW.client_id
   )
))
OR (NEW.quotation_id IS NOT NULL AND (
   NEW.type<>'invoice' OR NOT EXISTS (
     SELECT 1 FROM documents linked
     WHERE linked.id=NEW.quotation_id AND linked.id<>NEW.id
       AND linked.type='quotation' AND linked.client_id=NEW.client_id
   )
))
OR (NEW.revision_of_quotation_id IS NOT NULL AND (
   NEW.type<>'quotation' OR NOT EXISTS (
     SELECT 1 FROM documents linked
     WHERE linked.id=NEW.revision_of_quotation_id AND linked.id<>NEW.id
       AND linked.type='quotation' AND linked.client_id=NEW.client_id
   )
))
BEGIN
 SELECT RAISE(ABORT, 'document relationship must reference the correct document type and same client');
END;

CREATE TRIGGER IF NOT EXISTS documents_validate_relationships_update
BEFORE UPDATE OF type,client_id,job_card_id,quotation_id,revision_of_quotation_id ON documents
WHEN (NEW.job_card_id IS NOT NULL AND (
   NEW.type='jobcard' OR NOT EXISTS (
     SELECT 1 FROM documents linked
     WHERE linked.id=NEW.job_card_id AND linked.id<>NEW.id
       AND linked.type='jobcard' AND linked.client_id=NEW.client_id
   )
))
OR (NEW.quotation_id IS NOT NULL AND (
   NEW.type<>'invoice' OR NOT EXISTS (
     SELECT 1 FROM documents linked
     WHERE linked.id=NEW.quotation_id AND linked.id<>NEW.id
       AND linked.type='quotation' AND linked.client_id=NEW.client_id
   )
))
OR (NEW.revision_of_quotation_id IS NOT NULL AND (
   NEW.type<>'quotation' OR NOT EXISTS (
     SELECT 1 FROM documents linked
     WHERE linked.id=NEW.revision_of_quotation_id AND linked.id<>NEW.id
       AND linked.type='quotation' AND linked.client_id=NEW.client_id
   )
))
BEGIN
 SELECT RAISE(ABORT, 'document relationship must reference the correct document type and same client');
END;

CREATE TRIGGER IF NOT EXISTS documents_protect_relationships_update
BEFORE UPDATE OF type,client_id ON documents
WHEN EXISTS (
 SELECT 1 FROM documents linked
 WHERE linked.job_card_id=OLD.id AND (NEW.type<>'jobcard' OR NEW.client_id<>linked.client_id)
)
OR EXISTS (
 SELECT 1 FROM documents linked
 WHERE linked.quotation_id=OLD.id AND (NEW.type<>'quotation' OR NEW.client_id<>linked.client_id)
)
OR EXISTS (
 SELECT 1 FROM documents linked
 WHERE linked.revision_of_quotation_id=OLD.id AND (NEW.type<>'quotation' OR NEW.client_id<>linked.client_id)
)
BEGIN
 SELECT RAISE(ABORT, 'document is referenced by another document and cannot change type or client');
END;

CREATE TRIGGER IF NOT EXISTS documents_protect_relationships_delete
BEFORE DELETE ON documents
WHEN EXISTS (SELECT 1 FROM documents WHERE job_card_id=OLD.id)
 OR EXISTS (SELECT 1 FROM documents WHERE quotation_id=OLD.id)
 OR EXISTS (SELECT 1 FROM documents WHERE revision_of_quotation_id=OLD.id)
BEGIN
 SELECT RAISE(ABORT, 'document is referenced by another document and cannot be deleted');
END;
`)
	if err != nil {
		return fmt.Errorf("create document relationship integrity triggers: %w", err)
	}
	return nil
}

func migrateReplacementQuotationUniqueness(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS documents_prevent_duplicate_active_revision_insert
BEFORE INSERT ON documents
WHEN NEW.type='quotation'
 AND NEW.revision_of_quotation_id IS NOT NULL
 AND NEW.number IS NULL
 AND NEW.archived_at IS NULL
 AND NEW.status='draft'
 AND EXISTS (
   SELECT 1 FROM documents existing
   WHERE existing.revision_of_quotation_id=NEW.revision_of_quotation_id
     AND existing.number IS NULL
     AND existing.archived_at IS NULL
     AND existing.status='draft'
 )
BEGIN
 SELECT RAISE(ABORT, 'an active draft replacement quotation already exists for this source');
END;

CREATE TRIGGER IF NOT EXISTS documents_prevent_duplicate_active_revision_update
BEFORE UPDATE OF type,revision_of_quotation_id,number,archived_at,status ON documents
WHEN NEW.type='quotation'
 AND NEW.revision_of_quotation_id IS NOT NULL
 AND NEW.number IS NULL
 AND NEW.archived_at IS NULL
 AND NEW.status='draft'
 AND EXISTS (
   SELECT 1 FROM documents existing
   WHERE existing.id<>NEW.id
     AND existing.revision_of_quotation_id=NEW.revision_of_quotation_id
     AND existing.number IS NULL
     AND existing.archived_at IS NULL
     AND existing.status='draft'
 )
BEGIN
 SELECT RAISE(ABORT, 'an active draft replacement quotation already exists for this source');
END;
`)
	if err != nil {
		return fmt.Errorf("create replacement quotation uniqueness triggers: %w", err)
	}
	return nil
}

func migrateQuotationConversionUniqueness(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS documents_prevent_duplicate_quotation_conversion_insert
BEFORE INSERT ON documents
WHEN NEW.type='invoice'
 AND NEW.quotation_id IS NOT NULL
 AND EXISTS (
   SELECT 1 FROM documents existing
   WHERE existing.type='invoice' AND existing.quotation_id=NEW.quotation_id
 )
BEGIN
 SELECT RAISE(ABORT, 'quotation already has a converted invoice');
END;

CREATE TRIGGER IF NOT EXISTS documents_prevent_duplicate_quotation_conversion_update
BEFORE UPDATE OF type,quotation_id ON documents
WHEN NEW.type='invoice'
 AND NEW.quotation_id IS NOT NULL
 AND EXISTS (
   SELECT 1 FROM documents existing
   WHERE existing.id<>NEW.id
     AND existing.type='invoice' AND existing.quotation_id=NEW.quotation_id
 )
BEGIN
 SELECT RAISE(ABORT, 'quotation already has a converted invoice');
END;
`)
	if err != nil {
		return fmt.Errorf("create quotation conversion uniqueness triggers: %w", err)
	}
	return nil
}

func migrateDocumentCreationIdempotency(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS document_creation_idempotency(
  idempotency_key TEXT PRIMARY KEY,
  request_fingerprint TEXT NOT NULL,
  document_id TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_document_creation_idempotency_document_id
  ON document_creation_idempotency(document_id);
`)
	if err != nil {
		return fmt.Errorf("create document creation idempotency storage: %w", err)
	}
	return nil
}

func migrateClientCreationIdempotency(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS client_creation_idempotency(
  idempotency_key TEXT PRIMARY KEY,
  request_fingerprint TEXT NOT NULL,
  client_id TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_client_creation_idempotency_client_id
  ON client_creation_idempotency(client_id);
`)
	if err != nil {
		return fmt.Errorf("create client creation idempotency storage: %w", err)
	}
	return nil
}

func migrateQuotationRevisionIdempotency(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS quotation_revision_idempotency(
  idempotency_key TEXT PRIMARY KEY,
  request_fingerprint TEXT NOT NULL,
  document_id TEXT NOT NULL,
  result_snapshot TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_quotation_revision_idempotency_document_id
  ON quotation_revision_idempotency(document_id);
`)
	if err != nil {
		return fmt.Errorf("create quotation revision idempotency storage: %w", err)
	}
	return nil
}

func migrateSettingsAndMigrationLedgerGuards(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS settings_validate_insert
BEFORE INSERT ON settings
WHEN NEW.id IS NULL OR NEW.id<>1
 OR NEW.json IS NULL OR LENGTH(TRIM(NEW.json))=0
 OR json_valid(NEW.json)=0
BEGIN
 SELECT RAISE(ABORT, 'settings key and valid JSON value are required');
END;
CREATE TRIGGER IF NOT EXISTS settings_validate_update
BEFORE UPDATE OF id,json ON settings
WHEN NEW.id IS NULL OR NEW.id<>1
 OR NEW.json IS NULL OR LENGTH(TRIM(NEW.json))=0
 OR json_valid(NEW.json)=0
BEGIN
 SELECT RAISE(ABORT, 'settings key and valid JSON value are required');
END;

CREATE TRIGGER IF NOT EXISTS schema_migrations_validate_insert
BEFORE INSERT ON schema_migrations
WHEN NEW.version IS NULL OR NEW.version<1
 OR NEW.name IS NULL OR LENGTH(TRIM(NEW.name))=0
 OR NEW.applied_at IS NULL OR LENGTH(TRIM(NEW.applied_at))=0
 OR NEW.version<>COALESCE((SELECT MAX(version)+1 FROM schema_migrations),1)
BEGIN
 SELECT RAISE(ABORT, 'schema migration ledger must be append-only and contiguous');
END;
CREATE TRIGGER IF NOT EXISTS schema_migrations_prevent_update
BEFORE UPDATE ON schema_migrations
BEGIN
 SELECT RAISE(ABORT, 'schema migration ledger is append-only');
END;
CREATE TRIGGER IF NOT EXISTS schema_migrations_prevent_delete
BEFORE DELETE ON schema_migrations
BEGIN
 SELECT RAISE(ABORT, 'schema migration ledger is append-only');
END;
`)
	if err != nil {
		return fmt.Errorf("create settings and migration ledger guards: %w", err)
	}
	return nil
}

func migrateAppendOnlyRecordGuards(q queryer) error {
	if err := ensureActionApprovalColumns(q); err != nil {
		return fmt.Errorf("upgrade action approval columns before guarding them: %w", err)
	}
	if err := ensureActionApprovalReconciliationTable(q); err != nil {
		return fmt.Errorf("ensure approval reconciliation table before guarding it: %w", err)
	}
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS audit_log_validate_insert
BEFORE INSERT ON audit_log
WHEN NEW.ts IS NULL OR LENGTH(TRIM(NEW.ts))=0
 OR NEW.source IS NULL OR LENGTH(TRIM(NEW.source))=0
 OR NEW.action IS NULL OR LENGTH(TRIM(NEW.action))=0
BEGIN
 SELECT RAISE(ABORT, 'audit timestamp, source and action are required');
END;
CREATE TRIGGER IF NOT EXISTS audit_log_prevent_update
BEFORE UPDATE ON audit_log
BEGIN
 SELECT RAISE(ABORT, 'audit log records are append-only');
END;
CREATE TRIGGER IF NOT EXISTS audit_log_prevent_delete
BEFORE DELETE ON audit_log
BEGIN
 SELECT RAISE(ABORT, 'audit log records are append-only');
END;

CREATE TRIGGER IF NOT EXISTS document_revisions_validate_insert
BEFORE INSERT ON document_revisions
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.document_id IS NULL OR LENGTH(TRIM(NEW.document_id))=0
 OR NEW.recorded_at IS NULL OR LENGTH(TRIM(NEW.recorded_at))=0
 OR NEW.snapshot IS NULL OR LENGTH(TRIM(NEW.snapshot))=0
BEGIN
 SELECT RAISE(ABORT, 'document revision snapshot fields are required');
END;
CREATE TRIGGER IF NOT EXISTS document_revisions_prevent_update
BEFORE UPDATE ON document_revisions
BEGIN
 SELECT RAISE(ABORT, 'document revision records are append-only');
END;
CREATE TRIGGER IF NOT EXISTS document_revisions_prevent_delete
BEFORE DELETE ON document_revisions
BEGIN
 SELECT RAISE(ABORT, 'document revision records are append-only');
END;

CREATE TRIGGER IF NOT EXISTS service_price_history_prevent_update
BEFORE UPDATE ON service_price_history
BEGIN
 SELECT RAISE(ABORT, 'service price history records are append-only');
END;
CREATE TRIGGER IF NOT EXISTS service_price_history_prevent_delete
BEFORE DELETE ON service_price_history
BEGIN
 SELECT RAISE(ABORT, 'service price history records are append-only');
END;

CREATE TRIGGER IF NOT EXISTS action_approvals_validate_insert
BEFORE INSERT ON action_approvals
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.action IS NULL OR NEW.action NOT IN ('allocate_stock','create_stock_intake','archive_draft','restore_draft','delete_draft','update_quotation_revision','issue_document','add_payment','reverse_payment','cancel_document','convert_quotation')
 OR NEW.target_id IS NULL OR LENGTH(TRIM(NEW.target_id))=0
 OR NEW.summary IS NULL OR LENGTH(TRIM(NEW.summary))=0
 OR NEW.payload IS NULL OR LENGTH(TRIM(NEW.payload))=0
 OR NEW.target_hash IS NULL OR LENGTH(NEW.target_hash)<>64
 OR NEW.target_snapshot IS NULL OR LENGTH(TRIM(NEW.target_snapshot))=0
 OR NEW.status IS NULL OR NEW.status<>'pending'
 OR NEW.created_at IS NULL OR LENGTH(TRIM(NEW.created_at))=0
 OR NEW.expires_at IS NULL OR LENGTH(TRIM(NEW.expires_at))=0
BEGIN
 SELECT RAISE(ABORT, 'invalid action approval request');
END;
CREATE TRIGGER IF NOT EXISTS action_approvals_validate_update
BEFORE UPDATE ON action_approvals
WHEN NEW.id IS NOT OLD.id
 OR NEW.action IS NOT OLD.action
 OR NEW.target_id IS NOT OLD.target_id
 OR NEW.summary IS NOT OLD.summary
 OR NEW.payload IS NOT OLD.payload
 OR NEW.target_hash IS NOT OLD.target_hash
 OR NEW.target_snapshot IS NOT OLD.target_snapshot
 OR NEW.created_at IS NOT OLD.created_at
 OR NEW.expires_at IS NOT OLD.expires_at
 OR (NEW.status<>OLD.status AND NOT (
   (OLD.status='pending' AND NEW.status IN ('approved','rejected','expired'))
   OR (OLD.status='approved' AND NEW.status IN ('executing','failed','expired'))
   OR (OLD.status='executing' AND NEW.status IN ('executed','failed'))
 ))
 OR (NEW.decided_at IS NOT OLD.decided_at AND NOT (OLD.status='pending' AND NEW.status IN ('approved','rejected')))
 OR (NEW.executed_at IS NOT OLD.executed_at AND NOT (OLD.status IN ('approved','executing') AND NEW.status IN ('executed','failed')))
 OR (NEW.result IS NOT OLD.result AND NOT (OLD.status IN ('approved','executing') AND NEW.status IN ('executed','failed')))
BEGIN
 SELECT RAISE(ABORT, 'action approval request is immutable or has an invalid state transition');
END;
CREATE TRIGGER IF NOT EXISTS action_approvals_prevent_delete
BEFORE DELETE ON action_approvals
BEGIN
 SELECT RAISE(ABORT, 'action approval records are append-only');
END;

CREATE TRIGGER IF NOT EXISTS action_approval_reconciliations_validate_insert
BEFORE INSERT ON action_approval_reconciliations
WHEN NEW.approval_id IS NULL OR LENGTH(TRIM(NEW.approval_id))=0
 OR NEW.outcome IS NULL OR NEW.outcome NOT IN ('confirmed_executed','confirmed_not_executed')
 OR NEW.explanation IS NULL OR LENGTH(TRIM(NEW.explanation))=0
 OR NEW.reconciled_at IS NULL OR LENGTH(TRIM(NEW.reconciled_at))=0
 OR NEW.operator_origin IS NULL OR LENGTH(TRIM(NEW.operator_origin))=0
BEGIN
 SELECT RAISE(ABORT, 'invalid approval reconciliation record');
END;
CREATE TRIGGER IF NOT EXISTS action_approval_reconciliations_prevent_update
BEFORE UPDATE ON action_approval_reconciliations
BEGIN
 SELECT RAISE(ABORT, 'approval reconciliation records are append-only');
END;
CREATE TRIGGER IF NOT EXISTS action_approval_reconciliations_prevent_delete
BEFORE DELETE ON action_approval_reconciliations
BEGIN
 SELECT RAISE(ABORT, 'approval reconciliation records are append-only');
END;

CREATE TRIGGER IF NOT EXISTS document_creation_idempotency_validate_insert
BEFORE INSERT ON document_creation_idempotency
WHEN NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(TRIM(NEW.request_fingerprint))=0
 OR NEW.document_id IS NULL OR LENGTH(TRIM(NEW.document_id))=0
 OR NEW.created_at IS NULL OR LENGTH(TRIM(NEW.created_at))=0
BEGIN
 SELECT RAISE(ABORT, 'invalid document creation idempotency record');
END;
CREATE TRIGGER IF NOT EXISTS document_creation_idempotency_prevent_update
BEFORE UPDATE ON document_creation_idempotency
BEGIN
 SELECT RAISE(ABORT, 'document creation idempotency records are immutable');
END;
CREATE TRIGGER IF NOT EXISTS document_creation_idempotency_prevent_delete
BEFORE DELETE ON document_creation_idempotency
BEGIN
 SELECT RAISE(ABORT, 'document creation idempotency records are immutable');
END;
CREATE TRIGGER IF NOT EXISTS client_creation_idempotency_validate_insert
BEFORE INSERT ON client_creation_idempotency
WHEN NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(TRIM(NEW.request_fingerprint))=0
 OR NEW.client_id IS NULL OR LENGTH(TRIM(NEW.client_id))=0
 OR NEW.created_at IS NULL OR LENGTH(TRIM(NEW.created_at))=0
BEGIN
 SELECT RAISE(ABORT, 'invalid client creation idempotency record');
END;
CREATE TRIGGER IF NOT EXISTS client_creation_idempotency_prevent_update
BEFORE UPDATE ON client_creation_idempotency
BEGIN
 SELECT RAISE(ABORT, 'client creation idempotency records are immutable');
END;
CREATE TRIGGER IF NOT EXISTS client_creation_idempotency_prevent_delete
BEFORE DELETE ON client_creation_idempotency
BEGIN
 SELECT RAISE(ABORT, 'client creation idempotency records are immutable');
END;
CREATE TRIGGER IF NOT EXISTS quotation_revision_idempotency_validate_insert
BEFORE INSERT ON quotation_revision_idempotency
WHEN NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(TRIM(NEW.request_fingerprint))=0
 OR NEW.document_id IS NULL OR LENGTH(TRIM(NEW.document_id))=0
 OR NEW.result_snapshot IS NULL OR LENGTH(TRIM(NEW.result_snapshot))=0
 OR NEW.created_at IS NULL OR LENGTH(TRIM(NEW.created_at))=0
BEGIN
 SELECT RAISE(ABORT, 'invalid quotation revision idempotency record');
END;
CREATE TRIGGER IF NOT EXISTS quotation_revision_idempotency_prevent_update
BEFORE UPDATE ON quotation_revision_idempotency
BEGIN
 SELECT RAISE(ABORT, 'quotation revision idempotency records are immutable');
END;
CREATE TRIGGER IF NOT EXISTS quotation_revision_idempotency_prevent_delete
BEFORE DELETE ON quotation_revision_idempotency
BEGIN
 SELECT RAISE(ABORT, 'quotation revision idempotency records are immutable');
END;
`)
	if err != nil {
		return fmt.Errorf("create append-only record guards: %w", err)
	}
	return nil
}

func migrateStockAndServiceCatalogueValidationTriggers(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS stock_intakes_validate_domain_insert
BEFORE INSERT ON stock_intakes
WHEN NEW.source IS NULL OR NEW.source NOT IN ('purchase','on_hand')
 OR NEW.couriered IS NULL OR NEW.couriered NOT IN (0,1)
BEGIN
 SELECT RAISE(ABORT, 'invalid stock intake source or courier flag');
END;

CREATE TRIGGER IF NOT EXISTS stock_intakes_validate_domain_update
BEFORE UPDATE OF source,couriered ON stock_intakes
WHEN NEW.source IS NULL OR NEW.source NOT IN ('purchase','on_hand')
 OR NEW.couriered IS NULL OR NEW.couriered NOT IN (0,1)
BEGIN
 SELECT RAISE(ABORT, 'invalid stock intake source or courier flag');
END;

CREATE TRIGGER IF NOT EXISTS stock_items_validate_domain_insert
BEFORE INSERT ON stock_items
WHEN NEW.description IS NULL OR LENGTH(TRIM(NEW.description))=0
 OR NEW.quantity_received IS NULL OR NEW.quantity_received<1
 OR NEW.unit_cost_cents IS NULL OR NEW.unit_cost_cents<=0
 OR NEW.markup_percent IS NULL OR NEW.markup_percent NOT BETWEEN 8 AND 10
 OR NEW.courier_allocated_cents IS NULL OR NEW.courier_allocated_cents<0
BEGIN
 SELECT RAISE(ABORT, 'invalid stock item description, quantity, cost, markup, or courier allocation');
END;

CREATE TRIGGER IF NOT EXISTS stock_items_validate_domain_update
BEFORE UPDATE OF description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents ON stock_items
WHEN NEW.description IS NULL OR LENGTH(TRIM(NEW.description))=0
 OR NEW.quantity_received IS NULL OR NEW.quantity_received<1
 OR NEW.unit_cost_cents IS NULL OR NEW.unit_cost_cents<=0
 OR NEW.markup_percent IS NULL OR NEW.markup_percent NOT BETWEEN 8 AND 10
 OR NEW.courier_allocated_cents IS NULL OR NEW.courier_allocated_cents<0
BEGIN
 SELECT RAISE(ABORT, 'invalid stock item description, quantity, cost, markup, or courier allocation');
END;

CREATE TRIGGER IF NOT EXISTS service_categories_validate_insert
BEFORE INSERT ON service_categories
WHEN NEW.key IS NULL OR LENGTH(TRIM(NEW.key))=0
 OR NEW.label IS NULL OR LENGTH(TRIM(NEW.label))=0
BEGIN
 SELECT RAISE(ABORT, 'service category key and label must not be blank');
END;

CREATE TRIGGER IF NOT EXISTS service_categories_validate_update
BEFORE UPDATE OF key,label ON service_categories
WHEN NEW.key IS NULL OR LENGTH(TRIM(NEW.key))=0
 OR NEW.label IS NULL OR LENGTH(TRIM(NEW.label))=0
BEGIN
 SELECT RAISE(ABORT, 'service category key and label must not be blank');
END;

CREATE TRIGGER IF NOT EXISTS services_validate_insert
BEFORE INSERT ON services
WHEN NEW.code IS NULL OR LENGTH(TRIM(NEW.code))=0
 OR NEW.name IS NULL OR LENGTH(TRIM(NEW.name))=0
 OR NEW.category IS NULL OR NOT EXISTS (SELECT 1 FROM service_categories WHERE key=NEW.category)
 OR NEW.delivery_mode IS NULL OR NEW.delivery_mode NOT IN ('remote','onsite','workshop','hybrid')
 OR NEW.price_basis IS NULL OR NEW.price_basis NOT IN ('fixed','from','custom','per_unit')
 OR NEW.price_unit IS NULL OR NEW.price_unit NOT IN ('service','hour','device_month','visit','pc')
 OR (NEW.price_cents IS NOT NULL AND NEW.price_cents<0)
 OR (NEW.price_basis='custom' AND NEW.price_cents IS NOT NULL)
 OR (NEW.price_basis<>'custom' AND NEW.price_cents IS NULL)
 OR NEW.quote_required IS NULL OR NEW.quote_required NOT IN (0,1)
 OR NEW.booking_action IS NULL OR NEW.booking_action NOT IN ('book','quote')
 OR NEW.active IS NULL OR NEW.active NOT IN (0,1)
BEGIN
 SELECT RAISE(ABORT, 'invalid service catalogue record');
END;

CREATE TRIGGER IF NOT EXISTS services_validate_update
BEFORE UPDATE OF code,name,category,delivery_mode,price_basis,price_cents,price_unit,quote_required,booking_action,active ON services
WHEN NEW.code IS NULL OR LENGTH(TRIM(NEW.code))=0
 OR NEW.name IS NULL OR LENGTH(TRIM(NEW.name))=0
 OR NEW.category IS NULL OR NOT EXISTS (SELECT 1 FROM service_categories WHERE key=NEW.category)
 OR NEW.delivery_mode IS NULL OR NEW.delivery_mode NOT IN ('remote','onsite','workshop','hybrid')
 OR NEW.price_basis IS NULL OR NEW.price_basis NOT IN ('fixed','from','custom','per_unit')
 OR NEW.price_unit IS NULL OR NEW.price_unit NOT IN ('service','hour','device_month','visit','pc')
 OR (NEW.price_cents IS NOT NULL AND NEW.price_cents<0)
 OR (NEW.price_basis='custom' AND NEW.price_cents IS NOT NULL)
 OR (NEW.price_basis<>'custom' AND NEW.price_cents IS NULL)
 OR NEW.quote_required IS NULL OR NEW.quote_required NOT IN (0,1)
 OR NEW.booking_action IS NULL OR NEW.booking_action NOT IN ('book','quote')
 OR NEW.active IS NULL OR NEW.active NOT IN (0,1)
BEGIN
 SELECT RAISE(ABORT, 'invalid service catalogue record');
END;

CREATE TRIGGER IF NOT EXISTS service_price_history_validate_insert
BEFORE INSERT ON service_price_history
WHEN NEW.price_basis IS NULL OR NEW.price_basis NOT IN ('fixed','from','custom','per_unit')
 OR (NEW.price_cents IS NOT NULL AND NEW.price_cents<0)
 OR (NEW.price_basis='custom' AND NEW.price_cents IS NOT NULL)
 OR (NEW.price_basis<>'custom' AND NEW.price_cents IS NULL)
BEGIN
 SELECT RAISE(ABORT, 'invalid service price history record');
END;

CREATE TRIGGER IF NOT EXISTS service_price_history_validate_update
BEFORE UPDATE OF price_basis,price_cents ON service_price_history
WHEN NEW.price_basis IS NULL OR NEW.price_basis NOT IN ('fixed','from','custom','per_unit')
 OR (NEW.price_cents IS NOT NULL AND NEW.price_cents<0)
 OR (NEW.price_basis='custom' AND NEW.price_cents IS NOT NULL)
 OR (NEW.price_basis<>'custom' AND NEW.price_cents IS NULL)
BEGIN
 SELECT RAISE(ABORT, 'invalid service price history record');
END;
`)
	if err != nil {
		return fmt.Errorf("create stock and service catalogue validation triggers: %w", err)
	}
	return nil
}

func migrateDocumentMoneyValidationTriggers(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS documents_validate_money_insert
BEFORE INSERT ON documents
WHEN NEW.tax_cents < 0 OR NEW.subtotal_cents < 0 OR NEW.total_cents < 0
 OR (NEW.deposit_cents IS NOT NULL AND NEW.deposit_cents < 0)
BEGIN
  SELECT RAISE(ABORT, 'document monetary amounts must not be negative');
END;

CREATE TRIGGER IF NOT EXISTS documents_validate_money_update
BEFORE UPDATE OF tax_cents,subtotal_cents,total_cents,deposit_cents ON documents
WHEN NEW.tax_cents < 0 OR NEW.subtotal_cents < 0 OR NEW.total_cents < 0
 OR (NEW.deposit_cents IS NOT NULL AND NEW.deposit_cents < 0)
BEGIN
  SELECT RAISE(ABORT, 'document monetary amounts must not be negative');
END;
`)
	if err != nil {
		return fmt.Errorf("create document monetary validation triggers: %w", err)
	}
	return nil
}

func migrateBaseRecordValidationTriggers(q queryer) error {
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS clients_validate_name_insert
BEFORE INSERT ON clients
WHEN LENGTH(TRIM(NEW.name, CHAR(9)||CHAR(10)||CHAR(11)||CHAR(12)||CHAR(13)||' '))=0
BEGIN
  SELECT RAISE(ABORT, 'client name must not be blank');
END;

CREATE TRIGGER IF NOT EXISTS clients_validate_name_update
BEFORE UPDATE OF name ON clients
WHEN LENGTH(TRIM(NEW.name, CHAR(9)||CHAR(10)||CHAR(11)||CHAR(12)||CHAR(13)||' '))=0
BEGIN
  SELECT RAISE(ABORT, 'client name must not be blank');
END;

CREATE TRIGGER IF NOT EXISTS documents_validate_type_insert
BEFORE INSERT ON documents
WHEN NEW.type NOT IN ('jobcard','quotation','invoice')
BEGIN
  SELECT RAISE(ABORT, 'document type is not supported');
END;

CREATE TRIGGER IF NOT EXISTS documents_validate_type_update
BEFORE UPDATE OF type ON documents
WHEN NEW.type NOT IN ('jobcard','quotation','invoice')
BEGIN
  SELECT RAISE(ABORT, 'document type is not supported');
END;
`)
	if err != nil {
		return fmt.Errorf("create base record validation triggers: %w", err)
	}
	return nil
}

func migrateStockAllocationReversals(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS stock_allocation_reversals(
  id TEXT PRIMARY KEY,
  allocation_id TEXT NOT NULL UNIQUE REFERENCES stock_allocations(id) ON DELETE RESTRICT,
  idempotency_key TEXT NOT NULL UNIQUE,
  request_fingerprint TEXT NOT NULL,
  reason TEXT NOT NULL,
  reversed_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stock_allocation_reversals_allocation
  ON stock_allocation_reversals(allocation_id);

CREATE TRIGGER IF NOT EXISTS stock_allocation_reversals_validate_insert
BEFORE INSERT ON stock_allocation_reversals
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.allocation_id IS NULL OR LENGTH(TRIM(NEW.allocation_id))=0
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.reason IS NULL OR LENGTH(TRIM(NEW.reason))=0
 OR LENGTH(NEW.reason)>300
 OR NEW.reversed_at IS NULL OR LENGTH(TRIM(NEW.reversed_at))=0
 OR NOT EXISTS (
   SELECT 1 FROM stock_allocations a
   JOIN documents d ON d.id=a.invoice_id
   WHERE a.id=NEW.allocation_id AND d.type='invoice'
     AND d.number IS NULL AND d.archived_at IS NULL AND d.status='draft'
 )
BEGIN
 SELECT RAISE(ABORT, 'invalid stock allocation reversal');
END;
CREATE TRIGGER IF NOT EXISTS stock_allocation_reversals_prevent_update
BEFORE UPDATE ON stock_allocation_reversals
BEGIN
 SELECT RAISE(ABORT, 'stock allocation reversal records are immutable');
END;
CREATE TRIGGER IF NOT EXISTS stock_allocation_reversals_prevent_delete
BEFORE DELETE ON stock_allocation_reversals
BEGIN
 SELECT RAISE(ABORT, 'stock allocation reversal records are immutable');
END;

DROP TRIGGER IF EXISTS stock_allocations_validate_insert;
CREATE TRIGGER stock_allocations_validate_insert
BEFORE INSERT ON stock_allocations
WHEN NEW.quantity < 1
 OR NEW.courier_cost_cents < 0
 OR COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a
              WHERE a.item_id=NEW.item_id
                AND NOT EXISTS (SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)+NEW.quantity>
     COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.item_id),0)
 OR COALESCE((SELECT SUM(a.courier_cost_cents) FROM stock_allocations a
              WHERE a.item_id=NEW.item_id
                AND NOT EXISTS (SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)+NEW.courier_cost_cents>
     COALESCE((SELECT courier_allocated_cents FROM stock_items WHERE id=NEW.item_id),0)
 OR NOT EXISTS (SELECT 1 FROM clients WHERE id=NEW.client_id)
 OR NEW.invoice_id IS NULL
 OR NOT EXISTS (SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id)
BEGIN
 SELECT RAISE(ABORT, 'invalid stock allocation quantity, courier share, client, or invoice');
END;
`)
	if err != nil {
		return fmt.Errorf("create stock allocation reversal ledger and guards: %w", err)
	}
	return nil
}

func migrateServiceUsageTracking(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS service_usage_events(
  id TEXT PRIMARY KEY,
  service_id TEXT NOT NULL REFERENCES services(id) ON DELETE RESTRICT,
  document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE RESTRICT,
  quantity REAL NOT NULL CHECK(quantity>0),
  selected_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_service_usage_service_date ON service_usage_events(service_id,selected_at DESC);
CREATE TRIGGER IF NOT EXISTS service_usage_events_validate_insert
BEFORE INSERT ON service_usage_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.service_id IS NULL OR NOT EXISTS(SELECT 1 FROM services WHERE id=NEW.service_id)
 OR NEW.document_id IS NULL OR NOT EXISTS(SELECT 1 FROM documents WHERE id=NEW.document_id)
 OR NEW.quantity IS NULL OR NEW.quantity<=0
 OR NEW.selected_at IS NULL OR LENGTH(TRIM(NEW.selected_at))=0
BEGIN
 SELECT RAISE(ABORT, 'invalid service usage event');
END;
CREATE TRIGGER IF NOT EXISTS service_usage_events_prevent_update
BEFORE UPDATE ON service_usage_events
BEGIN
 SELECT RAISE(ABORT, 'service usage events are append-only');
END;
CREATE TRIGGER IF NOT EXISTS service_usage_events_prevent_delete
BEFORE DELETE ON service_usage_events
BEGIN
 SELECT RAISE(ABORT, 'service usage events are append-only');
END;
`)
	if err != nil {
		return fmt.Errorf("create service usage tracking: %w", err)
	}
	return nil
}

func migrateContractsAndPrivateFileMetadata(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS contracts(
 id TEXT PRIMARY KEY,
 client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE RESTRICT,
 title TEXT NOT NULL,
 status TEXT NOT NULL CHECK(status IN ('draft','active','paused','ended','cancelled')),
 start_date TEXT NOT NULL,
 end_date TEXT,
 billing_cycle TEXT NOT NULL CHECK(billing_cycle IN ('weekly','monthly','quarterly','annual','once_off')),
 billing_day INTEGER CHECK(billing_day IS NULL OR billing_day BETWEEN 1 AND 31),
 amount_cents INTEGER NOT NULL CHECK(amount_cents>=0),
 description TEXT NOT NULL DEFAULT '',
 notes TEXT NOT NULL DEFAULT '',
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_contracts_client_status ON contracts(client_id,status);
CREATE INDEX IF NOT EXISTS idx_contracts_status_date ON contracts(status,start_date);

CREATE TABLE IF NOT EXISTS contract_documents(
 id TEXT PRIMARY KEY,
 contract_id TEXT NOT NULL REFERENCES contracts(id) ON DELETE RESTRICT,
 kind TEXT NOT NULL CHECK(kind IN ('signed_contract','addendum','acceptance','other')),
 original_filename TEXT NOT NULL,
 storage_path TEXT NOT NULL UNIQUE,
 mime_type TEXT NOT NULL CHECK(mime_type IN ('application/pdf','image/png','image/jpeg','image/webp')),
 size_bytes INTEGER NOT NULL CHECK(size_bytes BETWEEN 1 AND 10485760),
 sha256 TEXT NOT NULL CHECK(LENGTH(sha256)=64),
 uploaded_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_contract_documents_contract ON contract_documents(contract_id,uploaded_at);

CREATE TABLE IF NOT EXISTS payment_proofs(
 id TEXT PRIMARY KEY,
 payment_id TEXT NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
 original_filename TEXT NOT NULL,
 storage_path TEXT NOT NULL UNIQUE,
 mime_type TEXT NOT NULL CHECK(mime_type IN ('application/pdf','image/png','image/jpeg','image/webp')),
 size_bytes INTEGER NOT NULL CHECK(size_bytes BETWEEN 1 AND 10485760),
 sha256 TEXT NOT NULL CHECK(LENGTH(sha256)=64),
 uploaded_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_payment_proofs_payment ON payment_proofs(payment_id,uploaded_at);

CREATE TRIGGER IF NOT EXISTS contract_documents_prevent_update
BEFORE UPDATE ON contract_documents BEGIN SELECT RAISE(ABORT,'contract document metadata is immutable'); END;
CREATE TRIGGER IF NOT EXISTS contract_documents_prevent_delete
BEFORE DELETE ON contract_documents BEGIN SELECT RAISE(ABORT,'contract document metadata is immutable'); END;
CREATE TRIGGER IF NOT EXISTS payment_proofs_prevent_update
BEFORE UPDATE ON payment_proofs BEGIN SELECT RAISE(ABORT,'payment proof metadata is immutable'); END;
CREATE TRIGGER IF NOT EXISTS payment_proofs_prevent_delete
BEFORE DELETE ON payment_proofs BEGIN SELECT RAISE(ABORT,'payment proof metadata is immutable'); END;
`)
	if err != nil {
		return fmt.Errorf("create contracts and private file metadata: %w", err)
	}
	return nil
}

func migrateSupplierAndCourierMasterData(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS suppliers(
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 contact_person TEXT NOT NULL DEFAULT '',
 phone TEXT NOT NULL DEFAULT '',
 email TEXT NOT NULL DEFAULT '',
 website TEXT NOT NULL DEFAULT '',
 account_number TEXT NOT NULL DEFAULT '',
 vat_number TEXT NOT NULL DEFAULT '',
 address TEXT NOT NULL DEFAULT '',
 payment_terms_days INTEGER NOT NULL DEFAULT 0 CHECK(payment_terms_days BETWEEN 0 AND 365),
 lead_time_days INTEGER NOT NULL DEFAULT 0 CHECK(lead_time_days BETWEEN 0 AND 365),
 notes TEXT NOT NULL DEFAULT '',
 archived_at TEXT,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_suppliers_name ON suppliers(lower(name));
CREATE INDEX IF NOT EXISTS idx_suppliers_archived_name ON suppliers(archived_at,name);

CREATE TABLE IF NOT EXISTS couriers(
 id TEXT PRIMARY KEY,
 name TEXT NOT NULL,
 phone TEXT NOT NULL DEFAULT '',
 email TEXT NOT NULL DEFAULT '',
 account_number TEXT NOT NULL DEFAULT '',
 tracking_url TEXT NOT NULL DEFAULT '',
 notes TEXT NOT NULL DEFAULT '',
 archived_at TEXT,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_couriers_name ON couriers(lower(name));

CREATE TABLE IF NOT EXISTS courier_services(
 id TEXT PRIMARY KEY,
 courier_id TEXT NOT NULL REFERENCES couriers(id) ON DELETE RESTRICT,
 name TEXT NOT NULL,
 pricing_model TEXT NOT NULL CHECK(pricing_model IN ('flat','per_kg','per_km','zone','percent_value','manual')),
 base_cents INTEGER NOT NULL DEFAULT 0 CHECK(base_cents>=0),
 per_kg_cents INTEGER NOT NULL DEFAULT 0 CHECK(per_kg_cents>=0),
 per_km_cents INTEGER NOT NULL DEFAULT 0 CHECK(per_km_cents>=0),
 minimum_cents INTEGER NOT NULL DEFAULT 0 CHECK(minimum_cents>=0),
 free_over_cents INTEGER CHECK(free_over_cents IS NULL OR free_over_cents>=0),
 fuel_surcharge_percent REAL NOT NULL DEFAULT 0 CHECK(fuel_surcharge_percent BETWEEN 0 AND 100),
 zone TEXT NOT NULL DEFAULT '',
 notes TEXT NOT NULL DEFAULT '',
 archived_at TEXT,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_courier_services_name ON courier_services(courier_id,lower(name));
CREATE INDEX IF NOT EXISTS idx_courier_services_active ON courier_services(courier_id,archived_at,name);
`)
	if err != nil {
		return fmt.Errorf("create supplier and courier master tables: %w", err)
	}

	hasSupplierID := false
	rows, err := q.Query("PRAGMA table_info(stock_intakes)")
	if err != nil {
		return fmt.Errorf("inspect stock intake supplier column: %w", err)
	}
	for rows.Next() {
		var cid, notnull, pk int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notnull, &defaultValue, &pk); err != nil {
			rows.Close()
			return fmt.Errorf("read stock intake schema: %w", err)
		}
		if name == "supplier_id" {
			hasSupplierID = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("iterate stock intake schema: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close stock intake schema: %w", err)
	}
	if !hasSupplierID {
		if _, err := q.Exec("ALTER TABLE stock_intakes ADD COLUMN supplier_id TEXT REFERENCES suppliers(id) ON DELETE RESTRICT"); err != nil {
			return fmt.Errorf("add stock intake supplier relationship: %w", err)
		}
	}

	if _, err := q.Exec(`
INSERT OR IGNORE INTO suppliers(id,name,created_at,updated_at)
SELECT 'supplier-legacy-' || lower(hex(randomblob(12))), MIN(TRIM(supplier)), MIN(created_at), MIN(created_at)
FROM stock_intakes
WHERE TRIM(supplier)<>''
GROUP BY lower(TRIM(supplier));

UPDATE stock_intakes
SET supplier_id=(SELECT id FROM suppliers WHERE lower(name)=lower(trim(stock_intakes.supplier)))
WHERE supplier_id IS NULL AND TRIM(supplier)<>'';

CREATE TRIGGER IF NOT EXISTS stock_intakes_supplier_validate_insert
BEFORE INSERT ON stock_intakes
WHEN (NEW.source='purchase' AND NEW.supplier_id IS NULL)
 OR (NEW.supplier_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM suppliers s WHERE s.id=NEW.supplier_id AND lower(s.name)=lower(trim(NEW.supplier))))
BEGIN
 SELECT RAISE(ABORT,'stock intake supplier does not match supplier record');
END;
CREATE TRIGGER IF NOT EXISTS stock_intakes_supplier_validate_update
BEFORE UPDATE OF source,supplier,supplier_id ON stock_intakes
WHEN (NEW.source='purchase' AND NEW.supplier_id IS NULL)
 OR (NEW.supplier_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM suppliers s WHERE s.id=NEW.supplier_id AND lower(s.name)=lower(trim(NEW.supplier))))
BEGIN
 SELECT RAISE(ABORT,'stock intake supplier does not match supplier record');
END;
CREATE TRIGGER IF NOT EXISTS suppliers_prevent_delete
BEFORE DELETE ON suppliers
BEGIN
 SELECT RAISE(ABORT,'supplier records must be archived');
END;
CREATE TRIGGER IF NOT EXISTS couriers_prevent_delete
BEFORE DELETE ON couriers
BEGIN
 SELECT RAISE(ABORT,'courier records must be archived');
END;
CREATE TRIGGER IF NOT EXISTS courier_services_prevent_delete
BEFORE DELETE ON courier_services
BEGIN
 SELECT RAISE(ABORT,'courier service records must be archived');
END;
`); err != nil {
		return fmt.Errorf("backfill supplier records and protect master history: %w", err)
	}
	return nil
}

func migratePurchaseOrdersAndLines(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS purchases(
  id TEXT PRIMARY KEY,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  reference TEXT NOT NULL UNIQUE,
  supplier_invoice_number TEXT NOT NULL DEFAULT '',
  order_date TEXT NOT NULL,
  expected_date TEXT,
  status TEXT NOT NULL CHECK(status IN ('draft','ordered','partially_received','received','cancelled')),
  currency TEXT NOT NULL DEFAULT 'ZAR' CHECK(currency='ZAR'),
  notes TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT UNIQUE,
  request_fingerprint TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_purchases_supplier_date ON purchases(supplier_id,order_date);
CREATE INDEX IF NOT EXISTS idx_purchases_status_date ON purchases(status,order_date);
CREATE TABLE IF NOT EXISTS purchase_lines(
  id TEXT PRIMARY KEY,
  purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE RESTRICT,
  description TEXT NOT NULL,
  quantity_ordered INTEGER NOT NULL CHECK(quantity_ordered BETWEEN 1 AND 1000000),
  quantity_received INTEGER NOT NULL DEFAULT 0 CHECK(quantity_received BETWEEN 0 AND quantity_ordered),
  unit_cost_cents INTEGER NOT NULL CHECK(unit_cost_cents >= 0),
  markup_percent INTEGER NOT NULL DEFAULT 10 CHECK(markup_percent BETWEEN 8 AND 10),
  notes TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_purchase_lines_purchase ON purchase_lines(purchase_id);
CREATE TRIGGER IF NOT EXISTS purchases_prevent_delete BEFORE DELETE ON purchases BEGIN SELECT RAISE(ABORT,'purchase orders are retained'); END;
DROP TRIGGER IF EXISTS purchase_lines_prevent_delete;
CREATE TRIGGER IF NOT EXISTS purchase_lines_prevent_delete BEFORE DELETE ON purchase_lines WHEN (SELECT status FROM purchases WHERE id=OLD.purchase_id) <> 'draft' BEGIN SELECT RAISE(ABORT,'ordered purchase lines are retained'); END;
CREATE TRIGGER IF NOT EXISTS purchases_validate_insert BEFORE INSERT ON purchases
WHEN (SELECT archived_at FROM suppliers WHERE id=NEW.supplier_id) IS NOT NULL
BEGIN SELECT RAISE(ABORT,'cannot create a purchase for an archived supplier'); END;
CREATE TRIGGER IF NOT EXISTS purchases_validate_update BEFORE UPDATE ON purchases
WHEN (OLD.status='received' AND NEW.status<>'received')
 OR (OLD.status='cancelled' AND NEW.status<>'cancelled')
 OR (OLD.status='ordered' AND NEW.status NOT IN ('ordered','partially_received','received','cancelled'))
 OR (OLD.status='partially_received' AND NEW.status NOT IN ('partially_received','received','cancelled'))
 OR (OLD.status='draft' AND NEW.status NOT IN ('draft','ordered','cancelled'))
 OR (OLD.status<>'draft' AND (NEW.supplier_id<>OLD.supplier_id OR NEW.reference<>OLD.reference OR NEW.order_date<>OLD.order_date OR NEW.currency<>OLD.currency OR NEW.supplier_invoice_number<>OLD.supplier_invoice_number OR NEW.expected_date IS NOT OLD.expected_date OR NEW.notes<>OLD.notes OR NEW.idempotency_key IS NOT OLD.idempotency_key OR NEW.request_fingerprint IS NOT OLD.request_fingerprint OR NEW.created_at<>OLD.created_at))
BEGIN SELECT RAISE(ABORT,'invalid purchase order update'); END;
CREATE TRIGGER IF NOT EXISTS purchase_lines_validate_insert BEFORE INSERT ON purchase_lines
WHEN (SELECT status FROM purchases WHERE id=NEW.purchase_id) <> 'draft'
BEGIN SELECT RAISE(ABORT,'purchase lines can only be added to drafts'); END;
CREATE TRIGGER IF NOT EXISTS purchase_lines_validate_update BEFORE UPDATE ON purchase_lines
WHEN (SELECT status FROM purchases WHERE id=OLD.purchase_id) <> 'draft'
 OR NEW.id<>OLD.id OR NEW.purchase_id<>OLD.purchase_id OR NEW.quantity_received<>OLD.quantity_received
BEGIN SELECT RAISE(ABORT,'ordered purchase lines are immutable'); END;
`)
	return err
}

func ensureColumn(q queryer, table, column, definition string) error {
	rows, err := q.Query("PRAGMA table_info(" + table + ")")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == column {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if found {
		return nil
	}
	_, err = q.Exec("ALTER TABLE " + table + " ADD COLUMN " + column + " " + definition)
	return err
}

func migratePurchaseReceivingAndStockLinks(q queryer) error {
	if err := ensureColumn(q, "stock_intakes", "purchase_id", "TEXT REFERENCES purchases(id) ON DELETE RESTRICT"); err != nil {
		return err
	}
	if err := ensureColumn(q, "stock_items", "purchase_line_id", "TEXT REFERENCES purchase_lines(id) ON DELETE RESTRICT"); err != nil {
		return err
	}
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS purchase_receipts(
  id TEXT PRIMARY KEY,
  purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE RESTRICT,
  stock_intake_id TEXT NOT NULL UNIQUE REFERENCES stock_intakes(id) ON DELETE RESTRICT,
  received_at TEXT NOT NULL,
  idempotency_key TEXT NOT NULL UNIQUE,
  request_fingerprint TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_purchase_receipts_purchase ON purchase_receipts(purchase_id,received_at);
CREATE TABLE IF NOT EXISTS purchase_receipt_lines(
  id TEXT PRIMARY KEY,
  receipt_id TEXT NOT NULL REFERENCES purchase_receipts(id) ON DELETE RESTRICT,
  purchase_line_id TEXT NOT NULL REFERENCES purchase_lines(id) ON DELETE RESTRICT,
  stock_item_id TEXT NOT NULL UNIQUE REFERENCES stock_items(id) ON DELETE RESTRICT,
  quantity INTEGER NOT NULL CHECK(quantity > 0),
  applied_at TEXT,
  UNIQUE(receipt_id,purchase_line_id)
);
CREATE TRIGGER IF NOT EXISTS purchase_receipts_validate_insert BEFORE INSERT ON purchase_receipts
WHEN (SELECT status FROM purchases WHERE id=NEW.purchase_id) NOT IN ('ordered','partially_received')
BEGIN SELECT RAISE(ABORT,'only ordered purchases can be received'); END;
CREATE TRIGGER IF NOT EXISTS purchase_receipt_lines_validate_insert BEFORE INSERT ON purchase_receipt_lines
WHEN NOT EXISTS (
 SELECT 1 FROM purchase_receipts r JOIN purchase_lines pl ON pl.id=NEW.purchase_line_id
 JOIN stock_items si ON si.id=NEW.stock_item_id JOIN stock_intakes st ON st.id=r.stock_intake_id
 WHERE r.id=NEW.receipt_id AND r.purchase_id=pl.purchase_id
 AND si.purchase_line_id=pl.id AND si.intake_id=st.id AND st.purchase_id=r.purchase_id
 AND NEW.quantity=si.quantity_received
)
BEGIN SELECT RAISE(ABORT,'receipt line does not match its purchase and stock item'); END;
CREATE TRIGGER IF NOT EXISTS purchase_receipt_lines_apply_once BEFORE UPDATE ON purchase_receipt_lines
WHEN OLD.applied_at IS NOT NULL OR NEW.id<>OLD.id OR NEW.receipt_id<>OLD.receipt_id
 OR NEW.purchase_line_id<>OLD.purchase_line_id OR NEW.stock_item_id<>OLD.stock_item_id
 OR NEW.quantity<>OLD.quantity OR NEW.applied_at IS NULL
BEGIN SELECT RAISE(ABORT,'receipt line is immutable'); END;
CREATE TRIGGER IF NOT EXISTS purchase_receipts_prevent_update BEFORE UPDATE ON purchase_receipts BEGIN SELECT RAISE(ABORT,'purchase receipts are immutable'); END;
CREATE TRIGGER IF NOT EXISTS purchase_receipts_prevent_delete BEFORE DELETE ON purchase_receipts BEGIN SELECT RAISE(ABORT,'purchase receipts are retained'); END;
CREATE TRIGGER IF NOT EXISTS purchase_receipt_lines_prevent_delete BEFORE DELETE ON purchase_receipt_lines BEGIN SELECT RAISE(ABORT,'purchase receipt lines are retained'); END;
CREATE TRIGGER IF NOT EXISTS stock_intakes_purchase_link_immutable BEFORE UPDATE ON stock_intakes
WHEN NEW.purchase_id IS NOT OLD.purchase_id BEGIN SELECT RAISE(ABORT,'stock intake purchase links are immutable'); END;
CREATE TRIGGER IF NOT EXISTS stock_items_purchase_line_immutable BEFORE UPDATE ON stock_items
WHEN NEW.purchase_line_id IS NOT OLD.purchase_line_id BEGIN SELECT RAISE(ABORT,'stock item purchase line links are immutable'); END;
DROP TRIGGER IF EXISTS purchases_validate_update;
CREATE TRIGGER IF NOT EXISTS purchases_validate_update BEFORE UPDATE ON purchases
WHEN (OLD.status='received' AND NEW.status<>'received')
 OR (OLD.status='cancelled' AND NEW.status<>'cancelled')
 OR (OLD.status='ordered' AND NEW.status NOT IN ('ordered','partially_received','received','cancelled'))
 OR (OLD.status='partially_received' AND NEW.status NOT IN ('partially_received','received','cancelled'))
 OR (OLD.status='draft' AND NEW.status NOT IN ('draft','ordered','cancelled'))
 OR (NEW.status='partially_received' AND NOT EXISTS(SELECT 1 FROM purchase_lines WHERE purchase_id=NEW.id AND quantity_received>0))
 OR (NEW.status='received' AND EXISTS(SELECT 1 FROM purchase_lines WHERE purchase_id=NEW.id AND quantity_received<quantity_ordered))
 OR (OLD.status<>'draft' AND (NEW.supplier_id<>OLD.supplier_id OR NEW.reference<>OLD.reference OR NEW.order_date<>OLD.order_date OR NEW.currency<>OLD.currency OR NEW.supplier_invoice_number<>OLD.supplier_invoice_number OR NEW.expected_date IS NOT OLD.expected_date OR NEW.notes<>OLD.notes OR NEW.idempotency_key IS NOT OLD.idempotency_key OR NEW.request_fingerprint IS NOT OLD.request_fingerprint OR NEW.created_at<>OLD.created_at))
BEGIN SELECT RAISE(ABORT,'invalid purchase order update'); END;
DROP TRIGGER IF EXISTS purchase_lines_validate_update;
CREATE TRIGGER IF NOT EXISTS purchase_lines_validate_update BEFORE UPDATE ON purchase_lines
WHEN ((SELECT status FROM purchases WHERE id=OLD.purchase_id)='draft'
 AND (NEW.id<>OLD.id OR NEW.purchase_id<>OLD.purchase_id OR NEW.quantity_received<>OLD.quantity_received))
 OR ((SELECT status FROM purchases WHERE id=OLD.purchase_id) IN ('ordered','partially_received')
 AND NOT (
   NEW.id=OLD.id AND NEW.purchase_id=OLD.purchase_id
   AND NEW.description=OLD.description AND NEW.quantity_ordered=OLD.quantity_ordered
   AND NEW.unit_cost_cents=OLD.unit_cost_cents AND NEW.markup_percent=OLD.markup_percent
   AND NEW.notes=OLD.notes AND NEW.quantity_received>OLD.quantity_received
   AND NEW.quantity_received<=NEW.quantity_ordered
   AND EXISTS (SELECT 1 FROM purchase_receipt_lines rl JOIN purchase_receipts r ON r.id=rl.receipt_id
               WHERE rl.purchase_line_id=OLD.id AND r.purchase_id=OLD.purchase_id
               AND rl.quantity=NEW.quantity_received-OLD.quantity_received AND rl.applied_at IS NULL)
 ))
 OR (SELECT status FROM purchases WHERE id=OLD.purchase_id) IN ('received','cancelled')
BEGIN SELECT RAISE(ABORT,'purchase line changes require a draft or verified receipt'); END;
CREATE TRIGGER IF NOT EXISTS stock_intakes_purchase_link_validate BEFORE INSERT ON stock_intakes
WHEN NEW.purchase_id IS NOT NULL AND (
 NEW.source<>'purchase' OR NOT EXISTS(SELECT 1 FROM purchases p WHERE p.id=NEW.purchase_id AND p.supplier_id=NEW.supplier_id AND p.status IN ('ordered','partially_received'))
)
BEGIN SELECT RAISE(ABORT,'stock intake purchase link is invalid'); END;
CREATE TRIGGER IF NOT EXISTS stock_items_purchase_line_validate BEFORE INSERT ON stock_items
WHEN NEW.purchase_line_id IS NOT NULL AND NOT EXISTS(
 SELECT 1 FROM purchase_lines pl JOIN stock_intakes st ON st.purchase_id=pl.purchase_id
 WHERE pl.id=NEW.purchase_line_id AND st.id=NEW.intake_id AND pl.description=NEW.description
 AND pl.unit_cost_cents=NEW.unit_cost_cents AND pl.markup_percent=NEW.markup_percent
)
BEGIN SELECT RAISE(ABORT,'stock item does not match its purchase line'); END;
`)
	return err
}

func migratePurchaseShipmentsAndLandedCostAllocations(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS purchase_shipments(
  id TEXT PRIMARY KEY,
  purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE RESTRICT,
  receipt_id TEXT NOT NULL UNIQUE REFERENCES purchase_receipts(id) ON DELETE RESTRICT,
  courier_id TEXT NOT NULL REFERENCES couriers(id) ON DELETE RESTRICT,
  courier_service_id TEXT REFERENCES courier_services(id) ON DELETE RESTRICT,
  waybill TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('booked','in_transit','delivered','exception','cancelled')),
  shipped_at TEXT,
  expected_at TEXT,
  delivered_at TEXT,
  charge_cents INTEGER NOT NULL CHECK(charge_cents>=0),
  notes TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT NOT NULL UNIQUE,
  request_fingerprint TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_purchase_shipments_purchase ON purchase_shipments(purchase_id,created_at);
CREATE INDEX IF NOT EXISTS idx_purchase_shipments_courier_waybill ON purchase_shipments(courier_id,waybill);
CREATE TABLE IF NOT EXISTS purchase_shipment_events(
  id TEXT PRIMARY KEY,
  shipment_id TEXT NOT NULL REFERENCES purchase_shipments(id) ON DELETE RESTRICT,
  from_status TEXT,
  to_status TEXT NOT NULL CHECK(to_status IN ('booked','in_transit','delivered','exception','cancelled')),
  note TEXT NOT NULL DEFAULT '',
  occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_events_shipment ON purchase_shipment_events(shipment_id,occurred_at);
CREATE TABLE IF NOT EXISTS purchase_shipment_cost_allocations(
  id TEXT PRIMARY KEY,
  shipment_id TEXT NOT NULL REFERENCES purchase_shipments(id) ON DELETE RESTRICT,
  stock_item_id TEXT NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
  weight_cents INTEGER NOT NULL CHECK(weight_cents>0),
  allocated_cents INTEGER NOT NULL CHECK(allocated_cents>=0),
  created_at TEXT NOT NULL,
  UNIQUE(shipment_id,stock_item_id)
);
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_cost_stock ON purchase_shipment_cost_allocations(stock_item_id);

CREATE TRIGGER IF NOT EXISTS purchase_shipments_validate_insert
BEFORE INSERT ON purchase_shipments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.waybill IS NULL OR LENGTH(TRIM(NEW.waybill))=0
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL OR NEW.updated_at IS NULL
 OR NEW.status<>'booked' OR NEW.delivered_at IS NOT NULL
 OR NOT EXISTS(SELECT 1 FROM purchase_receipts r WHERE r.id=NEW.receipt_id AND r.purchase_id=NEW.purchase_id)
 OR NOT EXISTS(SELECT 1 FROM couriers c WHERE c.id=NEW.courier_id AND c.archived_at IS NULL)
 OR (NEW.courier_service_id IS NOT NULL AND NOT EXISTS(
   SELECT 1 FROM courier_services cs WHERE cs.id=NEW.courier_service_id
    AND cs.courier_id=NEW.courier_id AND cs.archived_at IS NULL
 ))
 OR NOT EXISTS(SELECT 1 FROM purchase_receipt_lines WHERE receipt_id=NEW.receipt_id)
 OR EXISTS(
   SELECT 1 FROM purchase_receipt_lines rl
   JOIN stock_allocations sa ON sa.item_id=rl.stock_item_id
   LEFT JOIN stock_allocation_reversals sr ON sr.allocation_id=sa.id
   WHERE rl.receipt_id=NEW.receipt_id AND sr.id IS NULL
 )
BEGIN SELECT RAISE(ABORT,'invalid purchase shipment or stock is already allocated'); END;

CREATE TRIGGER IF NOT EXISTS stock_allocations_block_pending_purchase_shipment
BEFORE INSERT ON stock_allocations
WHEN EXISTS(
  SELECT 1 FROM purchase_receipt_lines rl
  JOIN purchase_shipments sh ON sh.receipt_id=rl.receipt_id
  WHERE rl.stock_item_id=NEW.item_id
    AND sh.status NOT IN ('delivered','cancelled')
)
BEGIN SELECT RAISE(ABORT,'stock allocation is blocked until its purchase shipment is delivered or cancelled'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipments_validate_update
BEFORE UPDATE ON purchase_shipments
WHEN NEW.id<>OLD.id
 OR NEW.purchase_id<>OLD.purchase_id
 OR NEW.receipt_id<>OLD.receipt_id
 OR NEW.courier_id<>OLD.courier_id
 OR NEW.courier_service_id IS NOT OLD.courier_service_id
 OR NEW.waybill<>OLD.waybill
 OR NEW.shipped_at IS NOT OLD.shipped_at
 OR NEW.expected_at IS NOT OLD.expected_at
 OR NEW.charge_cents<>OLD.charge_cents
 OR NEW.notes<>OLD.notes
 OR NEW.idempotency_key<>OLD.idempotency_key
 OR NEW.request_fingerprint<>OLD.request_fingerprint
 OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status='booked' AND NEW.status IN ('in_transit','cancelled'))
   OR (OLD.status='in_transit' AND NEW.status IN ('delivered','exception','cancelled'))
   OR (OLD.status='exception' AND NEW.status IN ('in_transit','cancelled'))
 )
 OR (NEW.status='delivered' AND (NEW.delivered_at IS NULL OR OLD.delivered_at IS NOT NULL))
 OR (NEW.status<>'delivered' AND NEW.delivered_at IS NOT OLD.delivered_at)
BEGIN SELECT RAISE(ABORT,'shipment details are immutable or status transition is invalid'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipments_prevent_delete
BEFORE DELETE ON purchase_shipments
BEGIN SELECT RAISE(ABORT,'shipment records are retained'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipment_events_validate_insert
BEFORE INSERT ON purchase_shipment_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.note IS NULL OR LENGTH(NEW.note)>1000
 OR NEW.occurred_at IS NULL OR LENGTH(TRIM(NEW.occurred_at))=0
 OR NOT EXISTS(SELECT 1 FROM purchase_shipments sh WHERE sh.id=NEW.shipment_id AND sh.status=NEW.to_status)
 OR (NEW.from_status IS NULL AND NEW.to_status<>'booked')
 OR (NEW.from_status IS NOT NULL AND NEW.from_status=NEW.to_status)
BEGIN SELECT RAISE(ABORT,'invalid shipment status event'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_events_prevent_update
BEFORE UPDATE ON purchase_shipment_events
BEGIN SELECT RAISE(ABORT,'shipment status history is append-only'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_events_prevent_delete
BEFORE DELETE ON purchase_shipment_events
BEGIN SELECT RAISE(ABORT,'shipment status history is append-only'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipment_cost_allocations_validate_insert
BEFORE INSERT ON purchase_shipment_cost_allocations
WHEN NEW.id IS NULL OR NEW.weight_cents<=0 OR NEW.allocated_cents<0
 OR NOT EXISTS(
   SELECT 1 FROM purchase_shipments sh
   JOIN purchase_receipts r ON r.id=sh.receipt_id
   JOIN purchase_receipt_lines rl ON rl.receipt_id=r.id
   WHERE sh.id=NEW.shipment_id AND sh.status='delivered'
    AND rl.stock_item_id=NEW.stock_item_id
 )
BEGIN SELECT RAISE(ABORT,'invalid shipment landed-cost allocation'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_cost_allocations_prevent_update
BEFORE UPDATE ON purchase_shipment_cost_allocations
BEGIN SELECT RAISE(ABORT,'shipment cost allocations are immutable'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_cost_allocations_prevent_delete
BEFORE DELETE ON purchase_shipment_cost_allocations
BEGIN SELECT RAISE(ABORT,'shipment cost allocations are retained'); END;
`)
	if err != nil {
		return fmt.Errorf("create purchase shipment and landed-cost schema: %w", err)
	}
	return nil
}

func migrateSupplierInvoiceAndPaymentLedger(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS supplier_invoices(
  id TEXT PRIMARY KEY,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE RESTRICT,
  invoice_number TEXT NOT NULL,
  invoice_date TEXT NOT NULL,
  due_date TEXT NOT NULL,
  currency TEXT NOT NULL DEFAULT 'ZAR' CHECK(currency='ZAR'),
  subtotal_cents INTEGER NOT NULL CHECK(subtotal_cents>=0),
  tax_cents INTEGER NOT NULL CHECK(tax_cents>=0),
  total_cents INTEGER NOT NULL CHECK(total_cents>0 AND total_cents=subtotal_cents+tax_cents),
  status TEXT NOT NULL CHECK(status IN ('unpaid','partially_paid','paid','voided')),
  notes TEXT NOT NULL DEFAULT '',
  void_reason TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT NOT NULL UNIQUE,
  request_fingerprint TEXT NOT NULL,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_supplier_invoices_supplier_number
  ON supplier_invoices(supplier_id,lower(invoice_number));
CREATE INDEX IF NOT EXISTS idx_supplier_invoices_purchase
  ON supplier_invoices(purchase_id,invoice_date,created_at);
CREATE INDEX IF NOT EXISTS idx_supplier_invoices_due
  ON supplier_invoices(supplier_id,status,due_date);

CREATE TABLE IF NOT EXISTS supplier_payments(
  id TEXT PRIMARY KEY,
  supplier_invoice_id TEXT NOT NULL REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  date TEXT NOT NULL,
  amount_cents INTEGER NOT NULL CHECK(amount_cents>0),
  method TEXT NOT NULL CHECK(method IN ('Cash','EFT','Card','SnapScan','Zapper','Other')),
  reference TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT NOT NULL UNIQUE,
  request_fingerprint TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_supplier_payments_invoice
  ON supplier_payments(supplier_invoice_id,date,created_at);
CREATE INDEX IF NOT EXISTS idx_supplier_payments_supplier
  ON supplier_payments(supplier_id,date,created_at);

CREATE TABLE IF NOT EXISTS supplier_invoice_events(
  id TEXT PRIMARY KEY,
  supplier_invoice_id TEXT NOT NULL REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
  from_status TEXT,
  to_status TEXT NOT NULL CHECK(to_status IN ('unpaid','partially_paid','paid','voided')),
  note TEXT NOT NULL DEFAULT '',
  occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_supplier_invoice_events_invoice
  ON supplier_invoice_events(supplier_invoice_id,occurred_at);

CREATE TRIGGER IF NOT EXISTS supplier_invoices_validate_insert
BEFORE INSERT ON supplier_invoices
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(TRIM(NEW.invoice_number))=0
 OR LENGTH(NEW.invoice_date)<>10 OR LENGTH(NEW.due_date)<>10
 OR NEW.due_date<NEW.invoice_date
 OR NEW.status<>'unpaid'
 OR NEW.void_reason<>''
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL OR NEW.updated_at IS NULL
 OR NOT EXISTS(
   SELECT 1 FROM purchases p
   WHERE p.id=NEW.purchase_id AND p.supplier_id=NEW.supplier_id
     AND p.status IN ('ordered','partially_received','received')
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier invoice or purchase relationship'); END;

CREATE TRIGGER IF NOT EXISTS supplier_invoices_validate_update
BEFORE UPDATE ON supplier_invoices
WHEN NEW.id<>OLD.id
 OR NEW.supplier_id<>OLD.supplier_id
 OR NEW.purchase_id<>OLD.purchase_id
 OR NEW.invoice_number<>OLD.invoice_number
 OR NEW.invoice_date<>OLD.invoice_date
 OR NEW.due_date<>OLD.due_date
 OR NEW.currency<>OLD.currency
 OR NEW.subtotal_cents<>OLD.subtotal_cents
 OR NEW.tax_cents<>OLD.tax_cents
 OR NEW.total_cents<>OLD.total_cents
 OR NEW.notes<>OLD.notes
 OR (NEW.void_reason<>OLD.void_reason AND NOT (OLD.status='unpaid' AND NEW.status='voided' AND OLD.void_reason='' AND LENGTH(TRIM(NEW.void_reason))>0))
 OR NEW.idempotency_key<>OLD.idempotency_key
 OR NEW.request_fingerprint<>OLD.request_fingerprint
 OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status='unpaid' AND NEW.status IN ('partially_paid','paid','voided'))
   OR (OLD.status='partially_paid' AND NEW.status='paid')
 )
 OR (NEW.status='voided' AND LENGTH(TRIM(NEW.void_reason))=0)
 OR (NEW.status='voided' AND EXISTS(SELECT 1 FROM supplier_payments sp WHERE sp.supplier_invoice_id=OLD.id))
 OR (NEW.status='paid' AND COALESCE((SELECT SUM(amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=OLD.id),0)<>NEW.total_cents)
 OR (NEW.status='partially_paid' AND NOT (
   COALESCE((SELECT SUM(amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=OLD.id),0)>0
   AND COALESCE((SELECT SUM(amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=OLD.id),0)<NEW.total_cents
 ))
BEGIN SELECT RAISE(ABORT,'supplier invoice is immutable or status transition is invalid'); END;

CREATE TRIGGER IF NOT EXISTS supplier_invoices_prevent_delete
BEFORE DELETE ON supplier_invoices
BEGIN SELECT RAISE(ABORT,'supplier invoice records are retained'); END;

CREATE TRIGGER IF NOT EXISTS supplier_invoices_initial_event
AFTER INSERT ON supplier_invoices
BEGIN
  INSERT INTO supplier_invoice_events(id,supplier_invoice_id,from_status,to_status,note,occurred_at)
  VALUES('siev-'||NEW.id,NEW.id,NULL,'unpaid','Invoice recorded',NEW.created_at);
END;

CREATE TRIGGER IF NOT EXISTS supplier_invoices_status_event
AFTER UPDATE OF status ON supplier_invoices
WHEN NEW.status<>OLD.status
BEGIN
  INSERT INTO supplier_invoice_events(id,supplier_invoice_id,from_status,to_status,note,occurred_at)
  VALUES('siev-'||lower(hex(randomblob(16))),NEW.id,OLD.status,NEW.status,
    CASE NEW.status WHEN 'voided' THEN NEW.void_reason WHEN 'paid' THEN 'Invoice fully paid' ELSE 'Payment recorded' END,
    NEW.updated_at);
END;

CREATE TRIGGER IF NOT EXISTS supplier_payments_validate_insert
BEFORE INSERT ON supplier_payments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(NEW.date)<>10
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL
 OR NOT EXISTS(
   SELECT 1 FROM supplier_invoices si
   WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id
     AND si.status IN ('unpaid','partially_paid')
     AND NEW.amount_cents <= si.total_cents-COALESCE(
       (SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=si.id),0
     )
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier payment or invoice balance exceeded'); END;

CREATE TRIGGER IF NOT EXISTS supplier_payments_after_insert
AFTER INSERT ON supplier_payments
BEGIN
  UPDATE supplier_invoices
  SET status=CASE
    WHEN (SELECT SUM(amount_cents) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)=total_cents THEN 'paid'
    ELSE 'partially_paid'
  END,
  updated_at=NEW.created_at
  WHERE id=NEW.supplier_invoice_id;
END;

CREATE TRIGGER IF NOT EXISTS supplier_payments_prevent_update
BEFORE UPDATE ON supplier_payments
BEGIN SELECT RAISE(ABORT,'supplier payment records are immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payments_prevent_delete
BEFORE DELETE ON supplier_payments
BEGIN SELECT RAISE(ABORT,'supplier payment records are retained'); END;

CREATE TRIGGER IF NOT EXISTS supplier_invoice_events_validate_insert
BEFORE INSERT ON supplier_invoice_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.note IS NULL OR LENGTH(NEW.note)>1000
 OR NEW.occurred_at IS NULL
 OR NOT EXISTS(SELECT 1 FROM supplier_invoices si WHERE si.id=NEW.supplier_invoice_id AND si.status=NEW.to_status)
 OR (NEW.from_status IS NULL AND NEW.to_status<>'unpaid')
 OR (NEW.from_status IS NOT NULL AND NEW.from_status=NEW.to_status)
BEGIN SELECT RAISE(ABORT,'invalid supplier invoice event'); END;
CREATE TRIGGER IF NOT EXISTS supplier_invoice_events_prevent_update
BEFORE UPDATE ON supplier_invoice_events
BEGIN SELECT RAISE(ABORT,'supplier invoice history is append-only'); END;
CREATE TRIGGER IF NOT EXISTS supplier_invoice_events_prevent_delete
BEFORE DELETE ON supplier_invoice_events
BEGIN SELECT RAISE(ABORT,'supplier invoice history is append-only'); END;
`)
	if err != nil {
		return fmt.Errorf("create supplier invoice and payment ledger: %w", err)
	}
	return nil
}

func migrateSupplierCreditNotes(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS supplier_credit_notes(
  id TEXT PRIMARY KEY,
  supplier_invoice_id TEXT NOT NULL REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE RESTRICT,
  credit_note_number TEXT NOT NULL COLLATE NOCASE CHECK(LENGTH(TRIM(credit_note_number)) BETWEEN 1 AND 100),
  credit_date TEXT NOT NULL,
  subtotal_cents INTEGER NOT NULL CHECK(subtotal_cents>=0),
  tax_cents INTEGER NOT NULL CHECK(tax_cents>=0),
  total_cents INTEGER NOT NULL CHECK(total_cents>0 AND total_cents=subtotal_cents+tax_cents),
  reason TEXT NOT NULL CHECK(LENGTH(TRIM(reason)) BETWEEN 1 AND 1000),
  idempotency_key TEXT NOT NULL UNIQUE,
  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64),
  created_at TEXT NOT NULL,
  UNIQUE(supplier_id,credit_note_number)
);
CREATE INDEX IF NOT EXISTS idx_supplier_credit_notes_invoice
  ON supplier_credit_notes(supplier_invoice_id,credit_date,created_at);

DROP TRIGGER IF EXISTS supplier_invoices_validate_update;
CREATE TRIGGER supplier_invoices_validate_update
BEFORE UPDATE ON supplier_invoices
WHEN NEW.id<>OLD.id
 OR NEW.supplier_id<>OLD.supplier_id
 OR NEW.purchase_id<>OLD.purchase_id
 OR NEW.invoice_number<>OLD.invoice_number
 OR NEW.invoice_date<>OLD.invoice_date
 OR NEW.due_date<>OLD.due_date
 OR NEW.currency<>OLD.currency
 OR NEW.subtotal_cents<>OLD.subtotal_cents
 OR NEW.tax_cents<>OLD.tax_cents
 OR NEW.total_cents<>OLD.total_cents
 OR NEW.notes<>OLD.notes
 OR (NEW.void_reason<>OLD.void_reason AND NOT (OLD.status='unpaid' AND NEW.status='voided' AND OLD.void_reason='' AND LENGTH(TRIM(NEW.void_reason))>0))
 OR NEW.idempotency_key<>OLD.idempotency_key
 OR NEW.request_fingerprint<>OLD.request_fingerprint
 OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status IN ('unpaid','partially_paid','paid') AND NEW.status IN ('unpaid','partially_paid','paid'))
   OR (OLD.status='unpaid' AND NEW.status='voided')
 )
 OR (NEW.status='voided' AND (
   LENGTH(TRIM(NEW.void_reason))=0
   OR EXISTS(SELECT 1 FROM supplier_payments sp WHERE sp.supplier_invoice_id=OLD.id)
   OR EXISTS(SELECT 1 FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=OLD.id)
 ))
 OR (NEW.status='paid' AND (
   COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)
   + COALESCE((SELECT SUM(sc.total_cents) FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=NEW.id),0)
   <> NEW.total_cents
 ))
 OR (NEW.status='partially_paid' AND NOT (
   COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)>0
   AND COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)
   + COALESCE((SELECT SUM(sc.total_cents) FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=NEW.id),0)<NEW.total_cents
 ))
 OR (NEW.status='unpaid' AND (
   COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)<>0
   OR COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)
   + COALESCE((SELECT SUM(sc.total_cents) FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=NEW.id),0)=NEW.total_cents
 ))
BEGIN SELECT RAISE(ABORT,'supplier invoice is immutable or net settlement transition is invalid'); END;

DROP TRIGGER IF EXISTS supplier_payments_validate_insert;
CREATE TRIGGER supplier_payments_validate_insert
BEFORE INSERT ON supplier_payments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(NEW.date)<>10
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL
 OR NOT EXISTS(
   SELECT 1 FROM supplier_invoices si
   WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id
     AND si.status IN ('unpaid','partially_paid')
     AND NEW.amount_cents <= si.total_cents
       - COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=si.id),0)
       + COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=si.id),0)
       - COALESCE((SELECT SUM(sc.total_cents) FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=si.id),0)
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier payment or net invoice balance exceeded'); END;

DROP TRIGGER IF EXISTS supplier_payments_after_insert;
CREATE TRIGGER supplier_payments_after_insert
AFTER INSERT ON supplier_payments
BEGIN
  UPDATE supplier_invoices
  SET status=CASE
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      + (SELECT COALESCE(SUM(total_cents),0) FROM supplier_credit_notes WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )=total_cents THEN 'paid'
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )>0 THEN 'partially_paid'
    ELSE 'unpaid'
  END,
  updated_at=NEW.created_at
  WHERE id=NEW.supplier_invoice_id;
END;

DROP TRIGGER IF EXISTS supplier_payment_reversals_after_insert;
CREATE TRIGGER supplier_payment_reversals_after_insert
AFTER INSERT ON supplier_payment_reversals
BEGIN
  UPDATE supplier_invoices
  SET status=CASE
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      + (SELECT COALESCE(SUM(total_cents),0) FROM supplier_credit_notes WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )=total_cents THEN 'paid'
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )>0 THEN 'partially_paid'
    ELSE 'unpaid'
  END,
  updated_at=NEW.created_at
  WHERE id=NEW.supplier_invoice_id;
END;

DROP TRIGGER IF EXISTS supplier_invoices_status_event;
CREATE TRIGGER supplier_invoices_status_event
AFTER UPDATE OF status ON supplier_invoices
WHEN NEW.status<>OLD.status
BEGIN
  INSERT INTO supplier_invoice_events(id,supplier_invoice_id,from_status,to_status,note,occurred_at)
  VALUES('siev-'||lower(hex(randomblob(16))),NEW.id,OLD.status,NEW.status,
    CASE
      WHEN EXISTS(SELECT 1 FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id AND sr.created_at=NEW.updated_at) THEN 'Payment reversed'
      WHEN EXISTS(SELECT 1 FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=NEW.id AND sc.created_at=NEW.updated_at) THEN 'Supplier credit note recorded'
      WHEN NEW.status='voided' THEN NEW.void_reason
      WHEN NEW.status='paid' THEN 'Invoice fully settled'
      ELSE 'Payment recorded'
    END,
    NEW.updated_at);
END;

CREATE TRIGGER IF NOT EXISTS supplier_credit_notes_validate_insert
BEFORE INSERT ON supplier_credit_notes
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(TRIM(NEW.credit_note_number))=0 OR LENGTH(NEW.credit_note_number)>100
 OR LENGTH(NEW.credit_date)<>10
 OR NEW.subtotal_cents<0 OR NEW.tax_cents<0 OR NEW.total_cents<=0 OR NEW.total_cents<>NEW.subtotal_cents+NEW.tax_cents
 OR LENGTH(TRIM(NEW.reason))=0 OR LENGTH(NEW.reason)>1000
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL
 OR NOT EXISTS(
   SELECT 1 FROM supplier_invoices si
   WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id
     AND si.purchase_id=NEW.purchase_id
     AND si.status IN ('unpaid','partially_paid')
     AND NEW.total_cents <= si.total_cents
       - COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=si.id),0)
       + COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=si.id),0)
       - COALESCE((SELECT SUM(sc.total_cents) FROM supplier_credit_notes sc WHERE sc.supplier_invoice_id=si.id),0)
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier credit note or net invoice balance exceeded'); END;

CREATE TRIGGER IF NOT EXISTS supplier_credit_notes_after_insert
AFTER INSERT ON supplier_credit_notes
BEGIN
  UPDATE supplier_invoices
  SET status=CASE
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      + (SELECT COALESCE(SUM(total_cents),0) FROM supplier_credit_notes WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )=total_cents THEN 'paid'
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )>0 THEN 'partially_paid'
    ELSE 'unpaid'
  END,
  updated_at=NEW.created_at
  WHERE id=NEW.supplier_invoice_id;
END;

CREATE TRIGGER IF NOT EXISTS supplier_credit_notes_prevent_update
BEFORE UPDATE ON supplier_credit_notes
BEGIN SELECT RAISE(ABORT,'supplier credit notes are append-only'); END;
CREATE TRIGGER IF NOT EXISTS supplier_credit_notes_prevent_delete
BEFORE DELETE ON supplier_credit_notes
BEGIN SELECT RAISE(ABORT,'supplier credit notes are retained'); END;
`)
	if err != nil {
		return fmt.Errorf("create supplier credit note ledger: %w", err)
	}
	return nil
}

func migrateSupplierPaymentReversals(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS supplier_payment_reversals(
  id TEXT PRIMARY KEY,
  supplier_payment_id TEXT NOT NULL REFERENCES supplier_payments(id) ON DELETE RESTRICT,
  supplier_invoice_id TEXT NOT NULL REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  date TEXT NOT NULL,
  amount_cents INTEGER NOT NULL CHECK(amount_cents>0),
  reason TEXT NOT NULL CHECK(LENGTH(TRIM(reason)) BETWEEN 1 AND 1000),
  idempotency_key TEXT NOT NULL UNIQUE,
  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64),
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_supplier_payment_reversals_payment
  ON supplier_payment_reversals(supplier_payment_id,date,created_at);
CREATE INDEX IF NOT EXISTS idx_supplier_payment_reversals_invoice
  ON supplier_payment_reversals(supplier_invoice_id,date,created_at);

DROP TRIGGER IF EXISTS supplier_invoices_validate_update;
CREATE TRIGGER supplier_invoices_validate_update
BEFORE UPDATE ON supplier_invoices
WHEN NEW.id<>OLD.id
 OR NEW.supplier_id<>OLD.supplier_id
 OR NEW.purchase_id<>OLD.purchase_id
 OR NEW.invoice_number<>OLD.invoice_number
 OR NEW.invoice_date<>OLD.invoice_date
 OR NEW.due_date<>OLD.due_date
 OR NEW.currency<>OLD.currency
 OR NEW.subtotal_cents<>OLD.subtotal_cents
 OR NEW.tax_cents<>OLD.tax_cents
 OR NEW.total_cents<>OLD.total_cents
 OR NEW.notes<>OLD.notes
 OR (NEW.void_reason<>OLD.void_reason AND NOT (OLD.status='unpaid' AND NEW.status='voided' AND OLD.void_reason='' AND LENGTH(TRIM(NEW.void_reason))>0))
 OR NEW.idempotency_key<>OLD.idempotency_key
 OR NEW.request_fingerprint<>OLD.request_fingerprint
 OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status IN ('unpaid','partially_paid','paid') AND NEW.status IN ('unpaid','partially_paid','paid'))
   OR (OLD.status='unpaid' AND NEW.status='voided')
 )
 OR (NEW.status='voided' AND (LENGTH(TRIM(NEW.void_reason))=0 OR EXISTS(SELECT 1 FROM supplier_payments sp WHERE sp.supplier_invoice_id=OLD.id)))
 OR (NEW.status='paid' AND (
   COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)
   <> NEW.total_cents
 ))
 OR (NEW.status='partially_paid' AND NOT (
   COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)>0
   AND COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)<NEW.total_cents
 ))
 OR (NEW.status='unpaid' AND COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=NEW.id),0)
   - COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id),0)<>0)
BEGIN SELECT RAISE(ABORT,'supplier invoice is immutable or net balance transition is invalid'); END;

DROP TRIGGER IF EXISTS supplier_payments_validate_insert;
CREATE TRIGGER supplier_payments_validate_insert
BEFORE INSERT ON supplier_payments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(NEW.date)<>10
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL
 OR NOT EXISTS(
   SELECT 1 FROM supplier_invoices si
   WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id
     AND si.status IN ('unpaid','partially_paid')
     AND NEW.amount_cents <= si.total_cents
       - COALESCE((SELECT SUM(sp.amount_cents) FROM supplier_payments sp WHERE sp.supplier_invoice_id=si.id),0)
       + COALESCE((SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=si.id),0)
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier payment or net invoice balance exceeded'); END;

DROP TRIGGER IF EXISTS supplier_invoices_status_event;
CREATE TRIGGER supplier_invoices_status_event
AFTER UPDATE OF status ON supplier_invoices
WHEN NEW.status<>OLD.status
BEGIN
  INSERT INTO supplier_invoice_events(id,supplier_invoice_id,from_status,to_status,note,occurred_at)
  VALUES('siev-'||lower(hex(randomblob(16))),NEW.id,OLD.status,NEW.status,
    CASE
      WHEN EXISTS(SELECT 1 FROM supplier_payment_reversals sr WHERE sr.supplier_invoice_id=NEW.id AND sr.created_at=NEW.updated_at) THEN 'Payment reversed'
      WHEN NEW.status='voided' THEN NEW.void_reason
      WHEN NEW.status='paid' THEN 'Invoice fully paid'
      ELSE 'Payment recorded'
    END,
    NEW.updated_at);
END;

DROP TRIGGER IF EXISTS supplier_payments_after_insert;
CREATE TRIGGER supplier_payments_after_insert
AFTER INSERT ON supplier_payments
BEGIN
  UPDATE supplier_invoices
  SET status=CASE
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )=total_cents THEN 'paid'
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )>0 THEN 'partially_paid'
    ELSE 'unpaid'
  END,
  updated_at=NEW.created_at
  WHERE id=NEW.supplier_invoice_id;
END;

CREATE TRIGGER IF NOT EXISTS supplier_payment_reversals_validate_insert
BEFORE INSERT ON supplier_payment_reversals
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(NEW.date)<>10 OR NEW.reason IS NULL OR LENGTH(TRIM(NEW.reason))=0 OR LENGTH(NEW.reason)>1000
 OR NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL
 OR NOT EXISTS(
   SELECT 1 FROM supplier_payments sp
   JOIN supplier_invoices si ON si.id=sp.supplier_invoice_id
   WHERE sp.id=NEW.supplier_payment_id AND si.id=NEW.supplier_invoice_id
     AND si.supplier_id=NEW.supplier_id
     AND NEW.amount_cents <= sp.amount_cents-COALESCE(
       (SELECT SUM(sr.amount_cents) FROM supplier_payment_reversals sr WHERE sr.supplier_payment_id=sp.id),0
     )
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier payment reversal or amount exceeds unreversed payment'); END;

CREATE TRIGGER IF NOT EXISTS supplier_payment_reversals_after_insert
AFTER INSERT ON supplier_payment_reversals
BEGIN
  UPDATE supplier_invoices
  SET status=CASE
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )=total_cents THEN 'paid'
    WHEN (
      (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payments WHERE supplier_invoice_id=NEW.supplier_invoice_id)
      - (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_reversals WHERE supplier_invoice_id=NEW.supplier_invoice_id)
    )>0 THEN 'partially_paid'
    ELSE 'unpaid'
  END,
  updated_at=NEW.created_at
  WHERE id=NEW.supplier_invoice_id;
END;

CREATE TRIGGER IF NOT EXISTS supplier_payment_reversals_prevent_update
BEFORE UPDATE ON supplier_payment_reversals
BEGIN SELECT RAISE(ABORT,'supplier payment reversals are append-only'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_reversals_prevent_delete
BEFORE DELETE ON supplier_payment_reversals
BEGIN SELECT RAISE(ABORT,'supplier payment reversals are retained'); END;
`)
	if err != nil {
		return fmt.Errorf("create supplier payment reversal ledger: %w", err)
	}
	return nil
}

func migrateSupplierInvoiceDocumentsAndPaymentProofs(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS supplier_invoice_documents(
  id TEXT PRIMARY KEY,
  supplier_invoice_id TEXT NOT NULL REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE RESTRICT,
  original_filename TEXT NOT NULL,
  storage_path TEXT NOT NULL UNIQUE,
  mime_type TEXT NOT NULL CHECK(mime_type IN ('application/pdf','image/png','image/jpeg','image/webp')),
  size_bytes INTEGER NOT NULL CHECK(size_bytes BETWEEN 1 AND 10485760),
  sha256 TEXT NOT NULL CHECK(LENGTH(sha256)=64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
  uploaded_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_supplier_invoice_documents_invoice
  ON supplier_invoice_documents(supplier_invoice_id,uploaded_at);

CREATE TABLE IF NOT EXISTS supplier_payment_proofs(
  id TEXT PRIMARY KEY,
  supplier_payment_id TEXT NOT NULL REFERENCES supplier_payments(id) ON DELETE RESTRICT,
  supplier_invoice_id TEXT NOT NULL REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  purchase_id TEXT NOT NULL REFERENCES purchases(id) ON DELETE RESTRICT,
  original_filename TEXT NOT NULL,
  storage_path TEXT NOT NULL UNIQUE,
  mime_type TEXT NOT NULL CHECK(mime_type IN ('application/pdf','image/png','image/jpeg','image/webp')),
  size_bytes INTEGER NOT NULL CHECK(size_bytes BETWEEN 1 AND 10485760),
  sha256 TEXT NOT NULL CHECK(LENGTH(sha256)=64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
  uploaded_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_supplier_payment_proofs_payment
  ON supplier_payment_proofs(supplier_payment_id,uploaded_at);
CREATE INDEX IF NOT EXISTS idx_supplier_payment_proofs_invoice
  ON supplier_payment_proofs(supplier_invoice_id,uploaded_at);

CREATE TRIGGER IF NOT EXISTS supplier_invoice_documents_validate_insert
BEFORE INSERT ON supplier_invoice_documents
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(TRIM(NEW.original_filename))=0 OR LENGTH(NEW.original_filename)>180
 OR INSTR(NEW.original_filename,'/')>0 OR INSTR(NEW.original_filename,char(92))>0
 OR NEW.storage_path NOT LIKE 'attachments/suppliers/'||NEW.supplier_id||'/purchases/'||NEW.purchase_id||'/invoices/'||NEW.supplier_invoice_id||'/%'
 OR INSTR(NEW.storage_path,'..')>0 OR INSTR(NEW.storage_path,char(92))>0
 OR NEW.uploaded_at IS NULL
 OR NOT EXISTS(SELECT 1 FROM supplier_invoices si WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id AND si.purchase_id=NEW.purchase_id)
BEGIN SELECT RAISE(ABORT,'invalid supplier invoice document metadata'); END;

CREATE TRIGGER IF NOT EXISTS supplier_payment_proofs_validate_insert
BEFORE INSERT ON supplier_payment_proofs
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR LENGTH(TRIM(NEW.original_filename))=0 OR LENGTH(NEW.original_filename)>180
 OR INSTR(NEW.original_filename,'/')>0 OR INSTR(NEW.original_filename,char(92))>0
 OR NEW.storage_path NOT LIKE 'attachments/suppliers/'||NEW.supplier_id||'/purchases/'||NEW.purchase_id||'/payments/'||NEW.supplier_payment_id||'/%'
 OR INSTR(NEW.storage_path,'..')>0 OR INSTR(NEW.storage_path,char(92))>0
 OR NEW.uploaded_at IS NULL
 OR NOT EXISTS(
   SELECT 1 FROM supplier_payments sp
   JOIN supplier_invoices si ON si.id=sp.supplier_invoice_id
   WHERE sp.id=NEW.supplier_payment_id AND si.id=NEW.supplier_invoice_id
     AND si.supplier_id=NEW.supplier_id AND si.purchase_id=NEW.purchase_id
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier payment proof metadata'); END;

CREATE TRIGGER IF NOT EXISTS supplier_invoice_documents_prevent_update
BEFORE UPDATE ON supplier_invoice_documents
BEGIN SELECT RAISE(ABORT,'supplier invoice document metadata is immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_invoice_documents_prevent_delete
BEFORE DELETE ON supplier_invoice_documents
BEGIN SELECT RAISE(ABORT,'supplier invoice document metadata is retained'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_proofs_prevent_update
BEFORE UPDATE ON supplier_payment_proofs
BEGIN SELECT RAISE(ABORT,'supplier payment proof metadata is immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_proofs_prevent_delete
BEFORE DELETE ON supplier_payment_proofs
BEGIN SELECT RAISE(ABORT,'supplier payment proof metadata is retained'); END;
`)
	if err != nil {
		return fmt.Errorf("create supplier invoice attachment metadata: %w", err)
	}
	return nil
}

func migrateSupplierInvoiceLineReconciliation(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS supplier_invoice_reconciliations(
 id TEXT PRIMARY KEY,
 supplier_invoice_id TEXT NOT NULL UNIQUE REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
 reconciled_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS supplier_invoice_reconciliation_lines(
 id TEXT PRIMARY KEY,
 reconciliation_id TEXT NOT NULL REFERENCES supplier_invoice_reconciliations(id) ON DELETE RESTRICT,
 purchase_line_id TEXT NOT NULL REFERENCES purchase_lines(id) ON DELETE RESTRICT,
 description TEXT NOT NULL CHECK(length(trim(description)) BETWEEN 1 AND 200),
 quantity INTEGER NOT NULL CHECK(quantity > 0),
 ordered_quantity INTEGER NOT NULL CHECK(ordered_quantity >= quantity),
 received_quantity INTEGER NOT NULL CHECK(received_quantity >= 0 AND received_quantity <= ordered_quantity),
 subtotal_cents INTEGER NOT NULL CHECK(subtotal_cents >= 0),
 tax_cents INTEGER NOT NULL CHECK(tax_cents >= 0),
 previous_billed_quantity INTEGER NOT NULL CHECK(previous_billed_quantity >= 0),
 purchase_unit_cost_cents INTEGER NOT NULL CHECK(purchase_unit_cost_cents >= 0),
 unit_price_variance_cents INTEGER NOT NULL,
 not_yet_received_quantity INTEGER NOT NULL CHECK(not_yet_received_quantity >= 0 AND not_yet_received_quantity <= quantity)
);
CREATE INDEX IF NOT EXISTS idx_supplier_invoice_reconciliation_lines_purchase
 ON supplier_invoice_reconciliation_lines(purchase_line_id);
CREATE TRIGGER IF NOT EXISTS supplier_invoice_reconciliation_line_validate
BEFORE INSERT ON supplier_invoice_reconciliation_lines
WHEN NOT EXISTS(
 SELECT 1 FROM supplier_invoice_reconciliations r
 JOIN supplier_invoices i ON i.id=r.supplier_invoice_id
 JOIN purchases p ON p.id=i.purchase_id
 JOIN purchase_lines pl ON pl.id=NEW.purchase_line_id AND pl.purchase_id=p.id
 WHERE r.id=NEW.reconciliation_id
 AND NEW.previous_billed_quantity=(SELECT COALESCE(SUM(existing.quantity),0) FROM supplier_invoice_reconciliation_lines existing WHERE existing.purchase_line_id=pl.id)
 AND NEW.previous_billed_quantity+NEW.quantity<=pl.quantity_ordered
 AND NEW.ordered_quantity=pl.quantity_ordered
 AND NEW.received_quantity=pl.quantity_received
 AND NEW.purchase_unit_cost_cents=pl.unit_cost_cents
 AND NEW.not_yet_received_quantity=
   max(0,NEW.previous_billed_quantity+NEW.quantity-NEW.received_quantity)
   - max(0,NEW.previous_billed_quantity-NEW.received_quantity)
)
BEGIN SELECT RAISE(ABORT,'supplier invoice reconciliation line must belong to its invoice purchase order'); END;
CREATE TRIGGER IF NOT EXISTS supplier_invoice_reconciliations_prevent_update
BEFORE UPDATE ON supplier_invoice_reconciliations
BEGIN SELECT RAISE(ABORT,'supplier invoice reconciliations are immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_invoice_reconciliations_prevent_delete
BEFORE DELETE ON supplier_invoice_reconciliations
BEGIN SELECT RAISE(ABORT,'supplier invoice reconciliations are immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_invoice_reconciliation_lines_prevent_update
BEFORE UPDATE ON supplier_invoice_reconciliation_lines
BEGIN SELECT RAISE(ABORT,'supplier invoice reconciliation lines are immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_invoice_reconciliation_lines_prevent_delete
BEFORE DELETE ON supplier_invoice_reconciliation_lines
BEGIN SELECT RAISE(ABORT,'supplier invoice reconciliation lines are immutable'); END;
`)
	return err
}

func migrateSupplierPaymentBatches(q queryer) error {
	if _, err := q.Exec(`
CREATE TABLE IF NOT EXISTS supplier_payment_batches(
 id TEXT PRIMARY KEY,
 supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
 date TEXT NOT NULL,
 total_amount_cents INTEGER NOT NULL CHECK(total_amount_cents > 0),
 method TEXT NOT NULL CHECK(method IN ('Cash','EFT','Card','SnapScan','Zapper','Other')),
 reference TEXT NOT NULL DEFAULT '',
 notes TEXT NOT NULL DEFAULT '',
 status TEXT NOT NULL CHECK(status IN ('pending','posted')),
 idempotency_key TEXT NOT NULL UNIQUE,
 request_fingerprint TEXT NOT NULL CHECK(length(request_fingerprint)=64),
 created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_supplier_payment_batches_supplier
 ON supplier_payment_batches(supplier_id,date,created_at);
`); err != nil {
		return err
	}
	rows, err := q.Query("PRAGMA table_info(supplier_payments)")
	if err != nil {
		return err
	}
	hasBatchColumn := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "payment_batch_id" {
			hasBatchColumn = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !hasBatchColumn {
		if _, err := q.Exec("ALTER TABLE supplier_payments ADD COLUMN payment_batch_id TEXT REFERENCES supplier_payment_batches(id) ON DELETE RESTRICT"); err != nil {
			return fmt.Errorf("add supplier payment batch relationship: %w", err)
		}
	}
	_, err = q.Exec(`
CREATE TABLE IF NOT EXISTS supplier_payment_allocations(
 id TEXT PRIMARY KEY,
 payment_batch_id TEXT NOT NULL REFERENCES supplier_payment_batches(id) ON DELETE RESTRICT,
 supplier_payment_id TEXT NOT NULL UNIQUE REFERENCES supplier_payments(id) ON DELETE RESTRICT,
 supplier_invoice_id TEXT NOT NULL REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
 amount_cents INTEGER NOT NULL CHECK(amount_cents > 0),
 created_at TEXT NOT NULL,
 UNIQUE(payment_batch_id,supplier_invoice_id)
);
CREATE INDEX IF NOT EXISTS idx_supplier_payment_allocations_invoice
 ON supplier_payment_allocations(supplier_invoice_id,created_at);
CREATE TRIGGER IF NOT EXISTS supplier_payment_batches_validate_insert
BEFORE INSERT ON supplier_payment_batches
WHEN NEW.id IS NULL OR length(trim(NEW.id))=0
 OR NEW.date IS NULL OR length(NEW.date)<>10
 OR NEW.total_amount_cents<=0
 OR NEW.status<>'pending'
 OR NEW.idempotency_key IS NULL OR length(trim(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR length(NEW.request_fingerprint)<>64
 OR NEW.created_at IS NULL
 OR NOT EXISTS(SELECT 1 FROM suppliers WHERE id=NEW.supplier_id)
BEGIN SELECT RAISE(ABORT,'invalid supplier payment batch'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_batches_validate_update
BEFORE UPDATE ON supplier_payment_batches
WHEN NEW.id<>OLD.id
 OR NEW.supplier_id<>OLD.supplier_id
 OR NEW.date<>OLD.date
 OR NEW.total_amount_cents<>OLD.total_amount_cents
 OR NEW.method<>OLD.method
 OR NEW.reference<>OLD.reference
 OR NEW.notes<>OLD.notes
 OR NEW.idempotency_key<>OLD.idempotency_key
 OR NEW.request_fingerprint<>OLD.request_fingerprint
 OR NEW.created_at<>OLD.created_at
 OR OLD.status<>'pending'
 OR NEW.status<>'posted'
 OR (SELECT COUNT(*) FROM supplier_payment_allocations WHERE payment_batch_id=OLD.id)<2
 OR (SELECT COALESCE(SUM(amount_cents),0) FROM supplier_payment_allocations WHERE payment_batch_id=OLD.id)<>NEW.total_amount_cents
 OR (SELECT COUNT(*) FROM supplier_payments WHERE payment_batch_id=OLD.id)
    <>(SELECT COUNT(*) FROM supplier_payment_allocations WHERE payment_batch_id=OLD.id)
BEGIN SELECT RAISE(ABORT,'supplier payment batch is incomplete or immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_batches_prevent_delete
BEFORE DELETE ON supplier_payment_batches
BEGIN SELECT RAISE(ABORT,'supplier payment batches are retained'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payments_batch_validate_insert
BEFORE INSERT ON supplier_payments
WHEN NEW.payment_batch_id IS NOT NULL
 AND NOT EXISTS(
   SELECT 1 FROM supplier_payment_batches b
   WHERE b.id=NEW.payment_batch_id AND b.status='pending' AND b.supplier_id=NEW.supplier_id
 )
BEGIN SELECT RAISE(ABORT,'supplier payment batch must be pending and match the payment supplier'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_allocations_validate_insert
BEFORE INSERT ON supplier_payment_allocations
WHEN NOT EXISTS(
 SELECT 1 FROM supplier_payment_batches b
 JOIN supplier_payments sp ON sp.id=NEW.supplier_payment_id
 JOIN supplier_invoices si ON si.id=NEW.supplier_invoice_id
 WHERE b.id=NEW.payment_batch_id AND b.status='pending'
 AND b.supplier_id=si.supplier_id AND sp.supplier_id=b.supplier_id
 AND sp.payment_batch_id=b.id AND sp.supplier_invoice_id=si.id
 AND sp.date=b.date AND sp.method=b.method AND sp.reference=b.reference AND sp.notes=b.notes
 AND sp.amount_cents=NEW.amount_cents AND NEW.amount_cents>0
 AND (SELECT COALESCE(SUM(a.amount_cents),0) FROM supplier_payment_allocations a WHERE a.payment_batch_id=b.id)+NEW.amount_cents<=b.total_amount_cents
)
BEGIN SELECT RAISE(ABORT,'supplier payment allocation must match its batch, invoice and payment'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_allocations_prevent_update
BEFORE UPDATE ON supplier_payment_allocations
BEGIN SELECT RAISE(ABORT,'supplier payment allocations are immutable'); END;
CREATE TRIGGER IF NOT EXISTS supplier_payment_allocations_prevent_delete
BEFORE DELETE ON supplier_payment_allocations
BEGIN SELECT RAISE(ABORT,'supplier payment allocations are retained'); END;
`)
	return err
}

func migrateFreightAllocationBases(q queryer) error {
	columns := []struct{ table, name, definition string }{
		{"purchase_lines", "weight_grams", "INTEGER NOT NULL DEFAULT 0 CHECK(weight_grams>=0)"},
		{"stock_items", "weight_grams", "INTEGER NOT NULL DEFAULT 0 CHECK(weight_grams>=0)"},
		{"stock_intakes", "courier_allocation_basis", "TEXT NOT NULL DEFAULT 'value' CHECK(courier_allocation_basis IN ('value','quantity','weight','equal'))"},
		{"purchase_shipments", "allocation_basis", "TEXT NOT NULL DEFAULT 'value' CHECK(allocation_basis IN ('value','quantity','weight','equal'))"},
		{"purchase_shipment_cost_allocations", "allocation_basis", "TEXT NOT NULL DEFAULT 'value' CHECK(allocation_basis IN ('value','quantity','weight','equal'))"},
		{"purchase_shipment_cost_allocations", "allocation_weight", "INTEGER NOT NULL DEFAULT 0 CHECK(allocation_weight>=0)"},
	}
	for _, column := range columns {
		if err := ensureColumn(q, column.table, column.name, column.definition); err != nil {
			return fmt.Errorf("add %s.%s: %w", column.table, column.name, err)
		}
	}
	_, err := q.Exec(`
CREATE TRIGGER IF NOT EXISTS purchase_lines_weight_validate_insert
BEFORE INSERT ON purchase_lines
WHEN NEW.weight_grams IS NULL OR NEW.weight_grams<0
BEGIN SELECT RAISE(ABORT,'purchase line weight must be zero or greater'); END;
CREATE TRIGGER IF NOT EXISTS purchase_lines_weight_immutable_after_order
BEFORE UPDATE OF weight_grams ON purchase_lines
WHEN NEW.weight_grams<>OLD.weight_grams
 AND (SELECT status FROM purchases WHERE id=OLD.purchase_id)<>'draft'
BEGIN SELECT RAISE(ABORT,'purchase line weight is immutable after ordering'); END;
CREATE TRIGGER IF NOT EXISTS stock_items_weight_validate_insert
BEFORE INSERT ON stock_items
WHEN NEW.weight_grams IS NULL OR NEW.weight_grams<0
BEGIN SELECT RAISE(ABORT,'stock item weight must be zero or greater'); END;
CREATE TRIGGER IF NOT EXISTS stock_items_weight_validate_update
BEFORE UPDATE OF weight_grams ON stock_items
WHEN NEW.weight_grams IS NULL OR NEW.weight_grams<0
BEGIN SELECT RAISE(ABORT,'stock item weight must be zero or greater'); END;
CREATE TRIGGER IF NOT EXISTS stock_items_weight_immutable
BEFORE UPDATE OF weight_grams ON stock_items
WHEN NEW.weight_grams<>OLD.weight_grams
BEGIN SELECT RAISE(ABORT,'stock item weight is an immutable receipt snapshot'); END;
CREATE TRIGGER IF NOT EXISTS stock_items_purchase_line_weight_validate
BEFORE INSERT ON stock_items
WHEN NEW.purchase_line_id IS NOT NULL AND NOT EXISTS(
 SELECT 1 FROM purchase_lines pl WHERE pl.id=NEW.purchase_line_id AND pl.weight_grams=NEW.weight_grams
)
BEGIN SELECT RAISE(ABORT,'stock item weight must match its purchase line'); END;
CREATE TRIGGER IF NOT EXISTS stock_intakes_allocation_basis_validate_insert
BEFORE INSERT ON stock_intakes
WHEN NEW.courier_allocation_basis NOT IN ('value','quantity','weight','equal')
BEGIN SELECT RAISE(ABORT,'invalid courier allocation basis'); END;
CREATE TRIGGER IF NOT EXISTS stock_intakes_allocation_basis_validate_update
BEFORE UPDATE OF courier_allocation_basis ON stock_intakes
WHEN NEW.courier_allocation_basis NOT IN ('value','quantity','weight','equal')
BEGIN SELECT RAISE(ABORT,'invalid courier allocation basis'); END;
CREATE TRIGGER IF NOT EXISTS stock_intakes_allocation_basis_immutable
BEFORE UPDATE OF courier_allocation_basis ON stock_intakes
WHEN NEW.courier_allocation_basis<>OLD.courier_allocation_basis
 AND (OLD.courier_cost_cents>0
   OR EXISTS(SELECT 1 FROM purchase_receipts r JOIN purchase_shipments sh ON sh.receipt_id=r.id WHERE r.stock_intake_id=OLD.id)
   OR EXISTS(SELECT 1 FROM stock_allocations a LEFT JOIN stock_allocation_reversals ar ON ar.allocation_id=a.id WHERE a.item_id IN (SELECT id FROM stock_items WHERE intake_id=OLD.id) AND ar.id IS NULL))
BEGIN SELECT RAISE(ABORT,'courier allocation basis is immutable after shipment, charge or stock allocation'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipments_allocation_basis_validate_insert
BEFORE INSERT ON purchase_shipments
WHEN NEW.allocation_basis NOT IN ('value','quantity','weight','equal')
BEGIN SELECT RAISE(ABORT,'invalid shipment allocation basis'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipments_allocation_basis_immutable
BEFORE UPDATE OF allocation_basis ON purchase_shipments
WHEN NEW.allocation_basis<>OLD.allocation_basis
BEGIN SELECT RAISE(ABORT,'shipment allocation basis is immutable'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_cost_allocations_validate_basis
BEFORE INSERT ON purchase_shipment_cost_allocations
WHEN NEW.allocation_basis NOT IN ('value','quantity','weight','equal')
 OR NEW.allocation_weight<=0
 OR NOT EXISTS(
   SELECT 1 FROM purchase_shipments sh
   JOIN purchase_receipts r ON r.id=sh.receipt_id
   JOIN purchase_receipt_lines rl ON rl.receipt_id=r.id
   JOIN stock_items si ON si.id=rl.stock_item_id
   WHERE sh.id=NEW.shipment_id AND sh.allocation_basis=NEW.allocation_basis
    AND si.id=NEW.stock_item_id
    AND NEW.weight_cents=si.unit_cost_cents*rl.quantity
    AND NEW.allocation_weight=CASE sh.allocation_basis
      WHEN 'value' THEN si.unit_cost_cents*rl.quantity
      WHEN 'quantity' THEN rl.quantity
      WHEN 'weight' THEN si.weight_grams*rl.quantity
      WHEN 'equal' THEN 1
      ELSE 0 END
 )
BEGIN SELECT RAISE(ABORT,'shipment allocation basis or weight does not match its receipt stock'); END;
`)
	return err
}

func migratePurchaseReceiptMultipleParcels(q queryer) error {
	if _, err := q.Exec(`
CREATE TABLE IF NOT EXISTS purchase_shipment_parcels(
  id TEXT PRIMARY KEY,
  shipment_id TEXT NOT NULL REFERENCES purchase_shipments(id) ON DELETE RESTRICT,
  is_primary INTEGER NOT NULL DEFAULT 0 CHECK(is_primary IN (0,1)),
  courier_id TEXT NOT NULL REFERENCES couriers(id) ON DELETE RESTRICT,
  courier_service_id TEXT REFERENCES courier_services(id) ON DELETE RESTRICT,
  waybill TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('booked','in_transit','delivered','exception','cancelled')),
  shipped_at TEXT,
  expected_at TEXT,
  delivered_at TEXT,
  charge_cents INTEGER NOT NULL CHECK(charge_cents>=0),
  allocation_basis TEXT NOT NULL DEFAULT 'value' CHECK(allocation_basis IN ('value','quantity','weight','equal')),
  notes TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT UNIQUE,
  request_fingerprint TEXT,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK((idempotency_key IS NULL AND request_fingerprint IS NULL) OR
        (LENGTH(TRIM(idempotency_key))>0 AND LENGTH(request_fingerprint)=64)),
  UNIQUE(shipment_id,id)
);
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_parcels_shipment ON purchase_shipment_parcels(shipment_id,created_at,id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_purchase_shipment_parcels_primary ON purchase_shipment_parcels(shipment_id) WHERE is_primary=1;
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_parcels_courier_waybill ON purchase_shipment_parcels(courier_id,waybill);

CREATE TABLE IF NOT EXISTS purchase_shipment_parcel_lines(
  id TEXT PRIMARY KEY,
  parcel_id TEXT NOT NULL REFERENCES purchase_shipment_parcels(id) ON DELETE RESTRICT,
  receipt_line_id TEXT NOT NULL REFERENCES purchase_receipt_lines(id) ON DELETE RESTRICT,
  quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 1000000),
  created_at TEXT NOT NULL,
  UNIQUE(parcel_id,receipt_line_id)
);
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_parcel_lines_receipt_line ON purchase_shipment_parcel_lines(receipt_line_id,parcel_id);

CREATE TABLE IF NOT EXISTS purchase_shipment_parcel_events(
  id TEXT PRIMARY KEY,
  parcel_id TEXT NOT NULL REFERENCES purchase_shipment_parcels(id) ON DELETE RESTRICT,
  from_status TEXT,
  to_status TEXT NOT NULL CHECK(to_status IN ('booked','in_transit','delivered','exception','cancelled')),
  note TEXT NOT NULL DEFAULT '',
  occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_parcel_events_parcel ON purchase_shipment_parcel_events(parcel_id,occurred_at,id);

CREATE TABLE IF NOT EXISTS purchase_shipment_parcel_cost_allocations(
  id TEXT PRIMARY KEY,
  shipment_id TEXT NOT NULL REFERENCES purchase_shipments(id) ON DELETE RESTRICT,
  parcel_id TEXT NOT NULL REFERENCES purchase_shipment_parcels(id) ON DELETE RESTRICT,
  stock_item_id TEXT NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
  quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 1000000),
  value_weight_cents INTEGER NOT NULL CHECK(value_weight_cents>0),
  allocated_cents INTEGER NOT NULL CHECK(allocated_cents>=0),
  allocation_basis TEXT NOT NULL CHECK(allocation_basis IN ('value','quantity','weight','equal')),
  allocation_weight INTEGER NOT NULL CHECK(allocation_weight>0),
  created_at TEXT NOT NULL,
  UNIQUE(parcel_id,stock_item_id)
);
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_parcel_cost_stock ON purchase_shipment_parcel_cost_allocations(stock_item_id);
CREATE INDEX IF NOT EXISTS idx_purchase_shipment_parcel_cost_shipment ON purchase_shipment_parcel_cost_allocations(shipment_id,parcel_id);

-- Every existing one-consignment shipment becomes its own primary parcel.
INSERT INTO purchase_shipment_parcels(
  id,shipment_id,is_primary,courier_id,courier_service_id,waybill,status,shipped_at,expected_at,
  delivered_at,charge_cents,allocation_basis,notes,created_at,updated_at
)
SELECT id,id,1,courier_id,courier_service_id,waybill,status,shipped_at,expected_at,
  delivered_at,charge_cents,allocation_basis,notes,created_at,updated_at
FROM purchase_shipments;

-- Existing shipments covered the complete receipt. Preserve those exact quantities.
INSERT INTO purchase_shipment_parcel_lines(id,parcel_id,receipt_line_id,quantity,created_at)
SELECT 'legacy-parcel-line-'||rl.id,sh.id,rl.id,rl.quantity,sh.created_at
FROM purchase_shipments sh
JOIN purchase_receipt_lines rl ON rl.receipt_id=sh.receipt_id;

-- Keep the old event ledger untouched and expose its history through the primary parcel.
INSERT INTO purchase_shipment_parcel_events(id,parcel_id,from_status,to_status,note,occurred_at)
SELECT 'legacy-parcel-event-'||ev.id,ev.shipment_id,ev.from_status,ev.to_status,ev.note,ev.occurred_at
FROM purchase_shipment_events ev;

-- Copy, rather than rewrite, historical cost rows into the parcel-aware read ledger.
INSERT INTO purchase_shipment_parcel_cost_allocations(
  id,shipment_id,parcel_id,stock_item_id,quantity,value_weight_cents,allocated_cents,allocation_basis,allocation_weight,created_at
)
SELECT 'legacy-parcel-cost-'||a.id,a.shipment_id,a.shipment_id,a.stock_item_id,rl.quantity,a.weight_cents,
  a.allocated_cents,a.allocation_basis,
  CASE WHEN a.allocation_weight=0 AND a.allocation_basis='value' THEN a.weight_cents ELSE a.allocation_weight END,
  a.created_at
FROM purchase_shipment_cost_allocations a
JOIN purchase_receipt_lines rl ON rl.receipt_id=(SELECT receipt_id FROM purchase_shipments WHERE id=a.shipment_id)
  AND rl.stock_item_id=a.stock_item_id;

DROP TRIGGER IF EXISTS stock_allocations_block_pending_purchase_shipment;

CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcels_validate_insert
BEFORE INSERT ON purchase_shipment_parcels
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.waybill IS NULL OR LENGTH(TRIM(NEW.waybill))=0 OR LENGTH(NEW.waybill)>160
 OR NEW.notes IS NULL OR LENGTH(NEW.notes)>4000
 OR NEW.allocation_basis NOT IN ('value','quantity','weight','equal')
 OR NEW.status<>'booked' OR NEW.delivered_at IS NOT NULL
 OR (NEW.is_primary=1 AND (NEW.id<>NEW.shipment_id OR NOT EXISTS(
   SELECT 1 FROM purchase_shipments sh WHERE sh.id=NEW.shipment_id
     AND sh.courier_id=NEW.courier_id AND sh.waybill=NEW.waybill
     AND sh.charge_cents=NEW.charge_cents AND sh.allocation_basis=NEW.allocation_basis
 )))
 OR (NEW.is_primary=0 AND (NEW.id=NEW.shipment_id OR NEW.idempotency_key IS NULL OR NEW.request_fingerprint IS NULL))
BEGIN SELECT RAISE(ABORT,'invalid purchase shipment parcel'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcels_validate_update
BEFORE UPDATE ON purchase_shipment_parcels
WHEN NEW.id<>OLD.id OR NEW.shipment_id<>OLD.shipment_id OR NEW.is_primary<>OLD.is_primary
 OR NEW.courier_id<>OLD.courier_id OR NEW.courier_service_id IS NOT OLD.courier_service_id
 OR NEW.waybill<>OLD.waybill OR NEW.shipped_at IS NOT OLD.shipped_at OR NEW.expected_at IS NOT OLD.expected_at
 OR NEW.charge_cents<>OLD.charge_cents OR NEW.allocation_basis<>OLD.allocation_basis
 OR NEW.notes<>OLD.notes OR NEW.idempotency_key IS NOT OLD.idempotency_key
 OR NEW.request_fingerprint IS NOT OLD.request_fingerprint OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status='booked' AND NEW.status IN ('in_transit','cancelled'))
   OR (OLD.status='in_transit' AND NEW.status IN ('delivered','exception','cancelled'))
   OR (OLD.status='exception' AND NEW.status IN ('in_transit','cancelled'))
 )
 OR (NEW.status='delivered' AND (NEW.delivered_at IS NULL OR OLD.delivered_at IS NOT NULL))
 OR (NEW.status<>'delivered' AND NEW.delivered_at IS NOT OLD.delivered_at)
 OR (NEW.is_primary=1 AND NOT EXISTS(
   SELECT 1 FROM purchase_shipments sh WHERE sh.id=NEW.shipment_id
     AND sh.status=NEW.status AND sh.delivered_at IS NEW.delivered_at
 ))
BEGIN SELECT RAISE(ABORT,'shipment parcel details are immutable or status transition is invalid'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcels_prevent_delete
BEFORE DELETE ON purchase_shipment_parcels
BEGIN SELECT RAISE(ABORT,'shipment parcels are retained'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipments_sync_primary_parcel
AFTER UPDATE OF status,delivered_at ON purchase_shipments
BEGIN
  UPDATE purchase_shipment_parcels
  SET status=NEW.status,delivered_at=NEW.delivered_at,updated_at=NEW.updated_at
  WHERE id=NEW.id AND is_primary=1 AND status<>NEW.status;
END;

CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_lines_validate_insert
BEFORE INSERT ON purchase_shipment_parcel_lines
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.quantity<1
 OR NOT EXISTS(
   SELECT 1 FROM purchase_shipment_parcels p
   JOIN purchase_shipments sh ON sh.id=p.shipment_id
   JOIN purchase_receipt_lines rl ON rl.receipt_id=sh.receipt_id
   WHERE p.id=NEW.parcel_id AND rl.id=NEW.receipt_line_id
    AND NEW.quantity<=rl.quantity-COALESCE((
      SELECT SUM(pl.quantity) FROM purchase_shipment_parcel_lines pl
      JOIN purchase_shipment_parcels existing ON existing.id=pl.parcel_id
      WHERE pl.receipt_line_id=NEW.receipt_line_id AND existing.status<>'cancelled'
    ),0)
 )
 OR EXISTS(
   SELECT 1 FROM stock_allocations sa
   LEFT JOIN stock_allocation_reversals sr ON sr.allocation_id=sa.id
   WHERE sa.item_id=(SELECT stock_item_id FROM purchase_receipt_lines WHERE id=NEW.receipt_line_id)
     AND sr.id IS NULL
 )
BEGIN SELECT RAISE(ABORT,'parcel line does not match receipt or exceeds unassigned quantity'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_lines_prevent_update
BEFORE UPDATE ON purchase_shipment_parcel_lines
BEGIN SELECT RAISE(ABORT,'shipment parcel contents are immutable'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_lines_prevent_delete
BEFORE DELETE ON purchase_shipment_parcel_lines
BEGIN SELECT RAISE(ABORT,'shipment parcel contents are retained'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_events_validate_insert
BEFORE INSERT ON purchase_shipment_parcel_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.note IS NULL OR LENGTH(NEW.note)>1000
 OR NEW.occurred_at IS NULL OR LENGTH(TRIM(NEW.occurred_at))=0
 OR NOT EXISTS(SELECT 1 FROM purchase_shipment_parcels p WHERE p.id=NEW.parcel_id AND p.status=NEW.to_status)
 OR (NEW.from_status IS NULL AND NEW.to_status<>'booked')
 OR (NEW.from_status IS NOT NULL AND NEW.from_status=NEW.to_status)
BEGIN SELECT RAISE(ABORT,'invalid shipment parcel status event'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_events_prevent_update
BEFORE UPDATE ON purchase_shipment_parcel_events
BEGIN SELECT RAISE(ABORT,'shipment parcel status history is append-only'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_events_prevent_delete
BEFORE DELETE ON purchase_shipment_parcel_events
BEGIN SELECT RAISE(ABORT,'shipment parcel status history is append-only'); END;

CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_cost_allocations_validate_insert
BEFORE INSERT ON purchase_shipment_parcel_cost_allocations
WHEN NEW.id IS NULL OR NEW.quantity<1 OR NEW.value_weight_cents<=0 OR NEW.allocated_cents<0
 OR NEW.allocation_basis NOT IN ('value','quantity','weight','equal') OR NEW.allocation_weight<=0
 OR NOT EXISTS(
   SELECT 1 FROM purchase_shipment_parcels p
   JOIN purchase_shipments sh ON sh.id=p.shipment_id
   JOIN purchase_shipment_parcel_lines pl ON pl.parcel_id=p.id
   JOIN purchase_receipt_lines rl ON rl.id=pl.receipt_line_id
   JOIN stock_items si ON si.id=rl.stock_item_id
   WHERE p.id=NEW.parcel_id AND p.shipment_id=NEW.shipment_id AND p.status='delivered'
    AND rl.stock_item_id=NEW.stock_item_id AND pl.quantity=NEW.quantity
    AND NEW.value_weight_cents=si.unit_cost_cents*pl.quantity
    AND NEW.allocation_basis=p.allocation_basis
    AND NEW.allocation_weight=CASE p.allocation_basis
      WHEN 'value' THEN si.unit_cost_cents*pl.quantity
      WHEN 'quantity' THEN pl.quantity
      WHEN 'weight' THEN si.weight_grams*pl.quantity
      WHEN 'equal' THEN 1
      ELSE 0 END
 )
BEGIN SELECT RAISE(ABORT,'invalid parcel landed-cost allocation'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_cost_allocations_prevent_update
BEFORE UPDATE ON purchase_shipment_parcel_cost_allocations
BEGIN SELECT RAISE(ABORT,'parcel landed-cost allocations are immutable'); END;
CREATE TRIGGER IF NOT EXISTS purchase_shipment_parcel_cost_allocations_prevent_delete
BEFORE DELETE ON purchase_shipment_parcel_cost_allocations
BEGIN SELECT RAISE(ABORT,'parcel landed-cost allocations are retained'); END;

CREATE TRIGGER IF NOT EXISTS stock_allocations_block_pending_purchase_shipment
BEFORE INSERT ON stock_allocations
WHEN EXISTS(
  SELECT 1 FROM purchase_receipt_lines rl
  JOIN purchase_shipments sh ON sh.receipt_id=rl.receipt_id
  WHERE rl.stock_item_id=NEW.item_id
   AND NOT (
     (SELECT COUNT(*) FROM purchase_shipment_parcels p WHERE p.shipment_id=sh.id)>0
     AND (
       (SELECT COUNT(*) FROM purchase_shipment_parcels p WHERE p.shipment_id=sh.id AND p.status='cancelled')
         =(SELECT COUNT(*) FROM purchase_shipment_parcels p WHERE p.shipment_id=sh.id)
       OR (
         COALESCE((
           SELECT SUM(pl.quantity) FROM purchase_shipment_parcel_lines pl
           JOIN purchase_shipment_parcels p ON p.id=pl.parcel_id
           WHERE pl.receipt_line_id=rl.id AND p.status<>'cancelled'
         ),0)=rl.quantity
         AND NOT EXISTS(
           SELECT 1 FROM purchase_shipment_parcel_lines pl
           JOIN purchase_shipment_parcels p ON p.id=pl.parcel_id
           WHERE pl.receipt_line_id=rl.id AND p.status NOT IN ('delivered','cancelled')
         )
       )
     )
   )
)
BEGIN SELECT RAISE(ABORT,'stock allocation is blocked until all parcel freight for this item has landed or the shipment is cancelled'); END;
`); err != nil {
		return fmt.Errorf("create purchase shipment parcel schema: %w", err)
	}
	if _, err := q.Exec(`
INSERT INTO purchase_shipment_parcels(id,shipment_id,is_primary,courier_id,courier_service_id,waybill,status,shipped_at,expected_at,delivered_at,charge_cents,allocation_basis,notes,created_at,updated_at)
SELECT id,id,1,courier_id,courier_service_id,waybill,status,shipped_at,expected_at,delivered_at,charge_cents,allocation_basis,notes,created_at,updated_at
FROM purchase_shipments WHERE NOT EXISTS(SELECT 1 FROM purchase_shipment_parcels p WHERE p.id=purchase_shipments.id);
`); err != nil {
		return fmt.Errorf("backfill primary shipment parcels: %w", err)
	}
	return nil
}

func migrateStockAdjustments(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS stock_adjustments(
  id TEXT PRIMARY KEY,
  stock_item_id TEXT NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
  kind TEXT NOT NULL CHECK(kind IN ('damaged','lost','internal_use','stock_count')),
  quantity_delta INTEGER NOT NULL CHECK(quantity_delta<>0 AND quantity_delta BETWEEN -1000000 AND 1000000),
  quantity_before INTEGER NOT NULL CHECK(quantity_before>=0),
  quantity_after INTEGER NOT NULL CHECK(quantity_after>=0),
  reason TEXT NOT NULL CHECK(LENGTH(TRIM(reason)) BETWEEN 1 AND 300),
  idempotency_key TEXT NOT NULL CHECK(LENGTH(idempotency_key) BETWEEN 8 AND 128),
  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64),
  created_at TEXT NOT NULL,
  CHECK(quantity_after=quantity_before+quantity_delta),
  UNIQUE(idempotency_key)
);
CREATE INDEX IF NOT EXISTS idx_stock_adjustments_item_created ON stock_adjustments(stock_item_id,created_at DESC);
CREATE TRIGGER IF NOT EXISTS stock_adjustments_validate_insert
BEFORE INSERT ON stock_adjustments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.quantity_after < COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)
 OR NEW.quantity_before <> COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)+COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
BEGIN SELECT RAISE(ABORT,'stock adjustment would make on-hand quantity negative or lower than allocated stock'); END;
CREATE TRIGGER IF NOT EXISTS stock_adjustments_immutable_update BEFORE UPDATE ON stock_adjustments
BEGIN SELECT RAISE(ABORT,'stock adjustment records are immutable'); END;
CREATE TRIGGER IF NOT EXISTS stock_adjustments_immutable_delete BEFORE DELETE ON stock_adjustments
BEGIN SELECT RAISE(ABORT,'stock adjustment records are immutable'); END;
DROP TRIGGER IF EXISTS stock_allocations_validate_insert;
CREATE TRIGGER stock_allocations_validate_insert
BEFORE INSERT ON stock_allocations
WHEN NEW.quantity < 1 OR NEW.courier_cost_cents < 0
 OR COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)+NEW.quantity >
    COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.item_id),0)+COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.item_id),0)
 OR COALESCE((SELECT SUM(a.courier_cost_cents) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)+NEW.courier_cost_cents > COALESCE((SELECT courier_allocated_cents FROM stock_items WHERE id=NEW.item_id),0)
 OR NOT EXISTS(SELECT 1 FROM clients WHERE id=NEW.client_id)
 OR NEW.invoice_id IS NULL OR NOT EXISTS(SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id)
BEGIN SELECT RAISE(ABORT,'invalid stock allocation quantity, courier share, client, or invoice'); END;
`)
	if err != nil {
		return fmt.Errorf("create stock adjustment ledger and guards: %w", err)
	}
	return nil
}

func migrateSupplierReturns(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS stock_returns(
  id TEXT PRIMARY KEY,
  stock_item_id TEXT NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
  supplier_id TEXT NOT NULL REFERENCES suppliers(id) ON DELETE RESTRICT,
  supplier_invoice_id TEXT REFERENCES supplier_invoices(id) ON DELETE RESTRICT,
  quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 1000000),
  expected_credit_cents INTEGER NOT NULL CHECK(expected_credit_cents>=0),
  reason TEXT NOT NULL CHECK(LENGTH(TRIM(reason)) BETWEEN 1 AND 1000),
  status TEXT NOT NULL CHECK(status IN ('requested','approved','dispatched','accepted','credited','rejected','cancelled')),
  idempotency_key TEXT NOT NULL UNIQUE CHECK(LENGTH(idempotency_key) BETWEEN 8 AND 128),
  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stock_returns_item_status ON stock_returns(stock_item_id,status);
CREATE INDEX IF NOT EXISTS idx_stock_returns_supplier_created ON stock_returns(supplier_id,created_at DESC);
CREATE TABLE IF NOT EXISTS stock_return_events(
  id TEXT PRIMARY KEY,
  stock_return_id TEXT NOT NULL REFERENCES stock_returns(id) ON DELETE RESTRICT,
  from_status TEXT,
  to_status TEXT NOT NULL CHECK(to_status IN ('requested','approved','dispatched','accepted','credited','rejected','cancelled')),
  note TEXT NOT NULL CHECK(LENGTH(note)<=1000),
  occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stock_return_events_return ON stock_return_events(stock_return_id,occurred_at);
CREATE TABLE IF NOT EXISTS stock_return_credit_links(
  id TEXT PRIMARY KEY,
  stock_return_id TEXT NOT NULL UNIQUE REFERENCES stock_returns(id) ON DELETE RESTRICT,
  supplier_credit_note_id TEXT NOT NULL UNIQUE REFERENCES supplier_credit_notes(id) ON DELETE RESTRICT,
  amount_cents INTEGER NOT NULL CHECK(amount_cents>0),
  created_at TEXT NOT NULL
);

CREATE TRIGGER IF NOT EXISTS stock_returns_validate_insert
BEFORE INSERT ON stock_returns
WHEN NEW.status<>'requested'
 OR NOT EXISTS(
   SELECT 1 FROM stock_items i JOIN stock_intakes t ON t.id=i.intake_id
   WHERE i.id=NEW.stock_item_id AND t.supplier_id=NEW.supplier_id
 )
 OR (NEW.supplier_invoice_id IS NOT NULL AND NOT EXISTS(
   SELECT 1 FROM supplier_invoices si
   JOIN stock_items i ON i.id=NEW.stock_item_id
   JOIN stock_intakes t ON t.id=i.intake_id
   WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id AND si.status<>'voided'
     AND (t.purchase_id IS NULL OR si.purchase_id=t.purchase_id)
 ))
 OR NEW.quantity >
   COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
   -COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals ar WHERE ar.allocation_id=a.id)),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
BEGIN SELECT RAISE(ABORT,'invalid supplier return or insufficient unallocated stock'); END;

CREATE TRIGGER IF NOT EXISTS stock_returns_validate_update
BEFORE UPDATE ON stock_returns
WHEN NEW.id<>OLD.id OR NEW.stock_item_id<>OLD.stock_item_id OR NEW.supplier_id<>OLD.supplier_id
 OR NEW.supplier_invoice_id IS NOT OLD.supplier_invoice_id OR NEW.quantity<>OLD.quantity
 OR NEW.expected_credit_cents<>OLD.expected_credit_cents OR NEW.reason<>OLD.reason
 OR NEW.idempotency_key<>OLD.idempotency_key OR NEW.request_fingerprint<>OLD.request_fingerprint
 OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status='requested' AND NEW.status IN ('approved','cancelled'))
   OR (OLD.status='approved' AND NEW.status IN ('dispatched','cancelled'))
   OR (OLD.status='dispatched' AND NEW.status IN ('accepted','rejected'))
   OR (OLD.status='accepted' AND NEW.status IN ('credited','rejected'))
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier return transition or attempted modification of immutable return details'); END;

CREATE TRIGGER IF NOT EXISTS stock_return_events_validate_insert
BEFORE INSERT ON stock_return_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.note IS NULL OR LENGTH(NEW.note)>1000
 OR NOT EXISTS(SELECT 1 FROM stock_returns r WHERE r.id=NEW.stock_return_id AND r.status=NEW.to_status)
 OR EXISTS(SELECT 1 FROM stock_return_events e WHERE e.stock_return_id=NEW.stock_return_id AND e.to_status=NEW.to_status)
 OR (NEW.from_status IS NULL AND EXISTS(SELECT 1 FROM stock_return_events e WHERE e.stock_return_id=NEW.stock_return_id))
 OR (NEW.from_status IS NOT NULL AND NOT EXISTS(SELECT 1 FROM stock_return_events e WHERE e.stock_return_id=NEW.stock_return_id AND e.to_status=NEW.from_status))
 OR NOT (
   (NEW.from_status IS NULL AND NEW.to_status='requested')
   OR (NEW.from_status='requested' AND NEW.to_status IN ('approved','cancelled'))
   OR (NEW.from_status='approved' AND NEW.to_status IN ('dispatched','cancelled'))
   OR (NEW.from_status='dispatched' AND NEW.to_status IN ('accepted','rejected'))
   OR (NEW.from_status='accepted' AND NEW.to_status IN ('credited','rejected'))
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier return event'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_events_immutable_update BEFORE UPDATE ON stock_return_events
BEGIN SELECT RAISE(ABORT,'supplier return events are append-only'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_events_immutable_delete BEFORE DELETE ON stock_return_events
BEGIN SELECT RAISE(ABORT,'supplier return events are append-only'); END;

CREATE TRIGGER IF NOT EXISTS stock_return_credit_links_validate_insert
BEFORE INSERT ON stock_return_credit_links
WHEN NEW.id IS NULL OR NEW.amount_cents<=0
 OR NOT EXISTS(
   SELECT 1 FROM stock_returns r
   JOIN supplier_credit_notes cn ON cn.id=NEW.supplier_credit_note_id
   WHERE r.id=NEW.stock_return_id AND r.status='accepted'
     AND r.supplier_id=cn.supplier_id
     AND (r.supplier_invoice_id IS NULL OR r.supplier_invoice_id=cn.supplier_invoice_id)
     AND NEW.amount_cents<=r.expected_credit_cents
     AND NEW.amount_cents<=cn.total_cents
 )
BEGIN SELECT RAISE(ABORT,'supplier credit note does not match accepted return'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_credit_links_immutable_update BEFORE UPDATE ON stock_return_credit_links
BEGIN SELECT RAISE(ABORT,'supplier return credit links are immutable'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_credit_links_immutable_delete BEFORE DELETE ON stock_return_credit_links
BEGIN SELECT RAISE(ABORT,'supplier return credit links are immutable'); END;

DROP TRIGGER IF EXISTS stock_adjustments_validate_insert;
CREATE TRIGGER stock_adjustments_validate_insert
BEFORE INSERT ON stock_adjustments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.quantity_after < COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)
   +COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
 OR NEW.quantity_before <> COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
BEGIN SELECT RAISE(ABORT,'stock adjustment would make on-hand quantity negative or lower than allocated/reserved stock'); END;

DROP TRIGGER IF EXISTS stock_allocations_validate_insert;
CREATE TRIGGER stock_allocations_validate_insert
BEFORE INSERT ON stock_allocations
WHEN NEW.quantity < 1 OR NEW.courier_cost_cents < 0
 OR COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)
   +COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.item_id AND r.status IN ('requested','approved')),0)+NEW.quantity >
    COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.item_id AND r.status IN ('dispatched','accepted','credited')),0)
 OR COALESCE((SELECT SUM(a.courier_cost_cents) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)+NEW.courier_cost_cents > COALESCE((SELECT courier_allocated_cents FROM stock_items WHERE id=NEW.item_id),0)
 OR NOT EXISTS(SELECT 1 FROM clients WHERE id=NEW.client_id)
 OR NEW.invoice_id IS NULL OR NOT EXISTS(SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id)
BEGIN SELECT RAISE(ABORT,'invalid stock allocation quantity, courier share, client, or invoice'); END;
`)
	if err != nil {
		return fmt.Errorf("create supplier return workflow and stock reservations: %w", err)
	}
	return nil
}

func migrateCustomerStockReservations(q queryer) error {
	// Legacy databases may already have the allocation table extended by a previous unversioned build.
	if _, err := q.Exec(`CREATE TABLE IF NOT EXISTS stock_reservations(
	  id TEXT PRIMARY KEY, stock_item_id TEXT NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
	  client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE RESTRICT, job_card_id TEXT REFERENCES documents(id) ON DELETE RESTRICT,
	  quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 1000000), reason TEXT NOT NULL CHECK(LENGTH(TRIM(reason)) BETWEEN 1 AND 300),
	  expires_at TEXT CHECK(expires_at IS NULL OR datetime(expires_at) IS NOT NULL),
	  status TEXT NOT NULL CHECK(status IN ('reserved','converted','released','expired')),
	  idempotency_key TEXT NOT NULL UNIQUE CHECK(LENGTH(idempotency_key) BETWEEN 8 AND 128),
	  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64), created_at TEXT NOT NULL, updated_at TEXT NOT NULL
	);
	CREATE TABLE IF NOT EXISTS stock_reservation_events(
	  id TEXT PRIMARY KEY, reservation_id TEXT NOT NULL REFERENCES stock_reservations(id) ON DELETE RESTRICT,
	  from_status TEXT, to_status TEXT NOT NULL CHECK(to_status IN ('reserved','converted','released','expired')),
	  note TEXT NOT NULL CHECK(LENGTH(note)<=1000), occurred_at TEXT NOT NULL
	);`); err != nil {
		return fmt.Errorf("create customer reservation tables: %w", err)
	}
	rows, err := q.Query("PRAGMA table_info(stock_allocations)")
	if err != nil {
		return err
	}
	found := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "reservation_id" {
			found = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !found {
		if _, err := q.Exec("ALTER TABLE stock_allocations ADD COLUMN reservation_id TEXT REFERENCES stock_reservations(id) ON DELETE RESTRICT"); err != nil {
			return fmt.Errorf("add stock allocation reservation link: %w", err)
		}
	}
	_, err = q.Exec(`
CREATE TABLE IF NOT EXISTS stock_reservations(
  id TEXT PRIMARY KEY,
  stock_item_id TEXT NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
  client_id TEXT NOT NULL REFERENCES clients(id) ON DELETE RESTRICT,
  job_card_id TEXT REFERENCES documents(id) ON DELETE RESTRICT,
  quantity INTEGER NOT NULL CHECK(quantity BETWEEN 1 AND 1000000),
  reason TEXT NOT NULL CHECK(LENGTH(TRIM(reason)) BETWEEN 1 AND 300),
  expires_at TEXT CHECK(expires_at IS NULL OR datetime(expires_at) IS NOT NULL),
  status TEXT NOT NULL CHECK(status IN ('reserved','converted','released','expired')),
  idempotency_key TEXT NOT NULL UNIQUE CHECK(LENGTH(idempotency_key) BETWEEN 8 AND 128),
  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stock_reservations_item_status ON stock_reservations(stock_item_id,status,expires_at);
CREATE INDEX IF NOT EXISTS idx_stock_reservations_client_created ON stock_reservations(client_id,created_at DESC);
CREATE TABLE IF NOT EXISTS stock_reservation_events(
  id TEXT PRIMARY KEY,
  reservation_id TEXT NOT NULL REFERENCES stock_reservations(id) ON DELETE RESTRICT,
  from_status TEXT,
  to_status TEXT NOT NULL CHECK(to_status IN ('reserved','converted','released','expired')),
  note TEXT NOT NULL CHECK(LENGTH(note)<=1000),
  occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stock_reservation_events_reservation ON stock_reservation_events(reservation_id,occurred_at);
CREATE UNIQUE INDEX IF NOT EXISTS idx_stock_allocations_reservation_id ON stock_allocations(reservation_id) WHERE reservation_id IS NOT NULL;

CREATE TRIGGER IF NOT EXISTS stock_reservations_validate_insert
BEFORE INSERT ON stock_reservations
WHEN NEW.status<>'reserved'
 OR (NEW.expires_at IS NOT NULL AND datetime(NEW.expires_at)<=datetime('now'))
 OR NOT EXISTS(SELECT 1 FROM clients c WHERE c.id=NEW.client_id)
 OR (NEW.job_card_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM documents d WHERE d.id=NEW.job_card_id AND d.type='jobcard' AND d.client_id=NEW.client_id))
 OR NEW.quantity >
   COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
   -COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals ar WHERE ar.allocation_id=a.id)),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
   -COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.stock_item_id AND sr.status='reserved' AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)
BEGIN SELECT RAISE(ABORT,'invalid customer stock reservation or insufficient available stock'); END;

CREATE TRIGGER IF NOT EXISTS stock_reservations_validate_update
BEFORE UPDATE ON stock_reservations
WHEN NEW.id<>OLD.id OR NEW.stock_item_id<>OLD.stock_item_id OR NEW.client_id<>OLD.client_id
 OR NEW.job_card_id IS NOT OLD.job_card_id OR NEW.quantity<>OLD.quantity OR NEW.reason<>OLD.reason
 OR NEW.expires_at IS NOT OLD.expires_at OR NEW.idempotency_key<>OLD.idempotency_key
 OR NEW.request_fingerprint<>OLD.request_fingerprint OR NEW.created_at<>OLD.created_at
 OR NOT (OLD.status='reserved' AND NEW.status IN ('converted','released','expired'))
 OR (NEW.status='converted' AND NOT EXISTS(SELECT 1 FROM stock_allocations a WHERE a.reservation_id=OLD.id AND a.item_id=OLD.stock_item_id AND a.client_id=OLD.client_id AND a.quantity=OLD.quantity))
 OR (NEW.status<>'converted' AND EXISTS(SELECT 1 FROM stock_allocations a WHERE a.reservation_id=OLD.id))
BEGIN SELECT RAISE(ABORT,'invalid stock reservation transition or attempted modification of immutable reservation details'); END;

CREATE TRIGGER IF NOT EXISTS stock_reservation_events_validate_insert
BEFORE INSERT ON stock_reservation_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.note IS NULL OR LENGTH(NEW.note)>1000
 OR NOT EXISTS(SELECT 1 FROM stock_reservations r WHERE r.id=NEW.reservation_id AND r.status=NEW.to_status)
 OR EXISTS(SELECT 1 FROM stock_reservation_events e WHERE e.reservation_id=NEW.reservation_id AND e.to_status=NEW.to_status)
 OR (NEW.from_status IS NULL AND EXISTS(SELECT 1 FROM stock_reservation_events e WHERE e.reservation_id=NEW.reservation_id))
 OR (NEW.from_status IS NOT NULL AND NOT EXISTS(SELECT 1 FROM stock_reservation_events e WHERE e.reservation_id=NEW.reservation_id AND e.to_status=NEW.from_status))
 OR NOT (
   (NEW.from_status IS NULL AND NEW.to_status='reserved')
   OR (NEW.from_status='reserved' AND NEW.to_status IN ('converted','released','expired'))
 )
BEGIN SELECT RAISE(ABORT,'invalid stock reservation event'); END;
CREATE TRIGGER IF NOT EXISTS stock_reservation_events_immutable_update BEFORE UPDATE ON stock_reservation_events
BEGIN SELECT RAISE(ABORT,'stock reservation events are append-only'); END;
CREATE TRIGGER IF NOT EXISTS stock_reservation_events_immutable_delete BEFORE DELETE ON stock_reservation_events
BEGIN SELECT RAISE(ABORT,'stock reservation events are append-only'); END;

DROP TRIGGER IF EXISTS stock_allocations_validate_insert;
CREATE TRIGGER stock_allocations_validate_insert
BEFORE INSERT ON stock_allocations
WHEN NEW.quantity < 1 OR NEW.courier_cost_cents < 0
 OR (NEW.reservation_id IS NOT NULL AND NOT EXISTS(
   SELECT 1 FROM stock_reservations sr WHERE sr.id=NEW.reservation_id AND sr.status='reserved'
     AND sr.stock_item_id=NEW.item_id AND sr.client_id=NEW.client_id AND sr.quantity=NEW.quantity
     AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))
 ))
 OR COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)
   +COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.item_id AND r.status IN ('requested','approved')),0)
   +COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.item_id AND sr.status='reserved' AND sr.id<>COALESCE(NEW.reservation_id,'') AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)+NEW.quantity >
    COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.item_id AND r.status IN ('dispatched','accepted','credited')),0)
 OR COALESCE((SELECT SUM(a.courier_cost_cents) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)+NEW.courier_cost_cents > COALESCE((SELECT courier_allocated_cents FROM stock_items WHERE id=NEW.item_id),0)
 OR NOT EXISTS(SELECT 1 FROM clients WHERE id=NEW.client_id)
 OR NEW.invoice_id IS NULL OR NOT EXISTS(SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id)
BEGIN SELECT RAISE(ABORT,'invalid stock allocation quantity, reservation, courier share, client, or invoice'); END;

DROP TRIGGER IF EXISTS stock_adjustments_validate_insert;
CREATE TRIGGER stock_adjustments_validate_insert
BEFORE INSERT ON stock_adjustments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.quantity_after < COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)
   +COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
   +COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.stock_item_id AND sr.status='reserved' AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)
 OR NEW.quantity_before <> COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
BEGIN SELECT RAISE(ABORT,'stock adjustment would make on-hand quantity negative or lower than allocated/reserved stock'); END;

DROP TRIGGER IF EXISTS stock_returns_validate_insert;
CREATE TRIGGER stock_returns_validate_insert
BEFORE INSERT ON stock_returns
WHEN NEW.status<>'requested'
 OR NOT EXISTS(
   SELECT 1 FROM stock_items i JOIN stock_intakes t ON t.id=i.intake_id
   WHERE i.id=NEW.stock_item_id AND t.supplier_id=NEW.supplier_id
 )
 OR (NEW.supplier_invoice_id IS NOT NULL AND NOT EXISTS(
   SELECT 1 FROM supplier_invoices si
   JOIN stock_items i ON i.id=NEW.stock_item_id
   JOIN stock_intakes t ON t.id=i.intake_id
   WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id AND si.status<>'voided'
     AND (t.purchase_id IS NULL OR si.purchase_id=t.purchase_id)
 ))
 OR NEW.quantity >
   COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
   -COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals ar WHERE ar.allocation_id=a.id)),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
   -COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.stock_item_id AND sr.status='reserved' AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)
BEGIN SELECT RAISE(ABORT,'invalid supplier return or insufficient unallocated stock'); END;
`)
	if err != nil {
		return fmt.Errorf("create customer stock reservations and allocation conversion: %w", err)
	}
	return nil
}

func migrateStockSerialsAndWarranty(q queryer) error {
	rows, err := q.Query("PRAGMA table_info(stock_items)")
	if err != nil {
		return err
	}
	hasTracking := false
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		if name == "serial_tracking_enabled" {
			hasTracking = true
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if !hasTracking {
		if _, err := q.Exec("ALTER TABLE stock_items ADD COLUMN serial_tracking_enabled INTEGER NOT NULL DEFAULT 0 CHECK(serial_tracking_enabled IN (0,1))"); err != nil {
			return fmt.Errorf("add stock serial tracking flag: %w", err)
		}
	}
	_, err = q.Exec(`
CREATE TABLE IF NOT EXISTS stock_serials(
  id TEXT PRIMARY KEY,
  stock_item_id TEXT NOT NULL REFERENCES stock_items(id) ON DELETE RESTRICT,
  serial_number TEXT NOT NULL COLLATE NOCASE UNIQUE CHECK(LENGTH(TRIM(serial_number)) BETWEEN 1 AND 160),
  status TEXT NOT NULL CHECK(status IN ('available','allocated','return_reserved','returned')),
  allocation_id TEXT REFERENCES stock_allocations(id) ON DELETE RESTRICT,
  warranty_start TEXT,
  warranty_end TEXT,
  warranty_terms TEXT NOT NULL DEFAULT '' CHECK(LENGTH(warranty_terms)<=300),
  warranty_status TEXT NOT NULL CHECK(warranty_status IN ('none','open','in_repair','repaired','replaced','failed','closed')),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK(warranty_end IS NULL OR warranty_start IS NULL OR datetime(warranty_end)>=datetime(warranty_start)),
  CHECK((status='allocated' AND allocation_id IS NOT NULL) OR (status<>'allocated' AND allocation_id IS NULL))
);
CREATE INDEX IF NOT EXISTS idx_stock_serials_item_status ON stock_serials(stock_item_id,status);
CREATE INDEX IF NOT EXISTS idx_stock_serials_warranty ON stock_serials(warranty_status,warranty_end);
CREATE TABLE IF NOT EXISTS stock_serial_events(
  id TEXT PRIMARY KEY,
  serial_id TEXT NOT NULL REFERENCES stock_serials(id) ON DELETE RESTRICT,
  event_type TEXT NOT NULL CHECK(event_type IN ('received','allocated','allocation_reversed','supplier_return_reserved','supplier_return_dispatched','supplier_return_cancelled','supplier_return_rejected','warranty_claim_opened','repair_sent','repair_returned','replacement_received','failed','warranty_closed','note')),
  from_status TEXT,
  to_status TEXT NOT NULL CHECK(to_status IN ('available','allocated','return_reserved','returned')),
  from_warranty_status TEXT,
  to_warranty_status TEXT NOT NULL CHECK(to_warranty_status IN ('none','open','in_repair','repaired','replaced','failed','closed')),
  note TEXT NOT NULL CHECK(LENGTH(note)<=1000),
  related_serial_id TEXT REFERENCES stock_serials(id) ON DELETE RESTRICT,
  occurred_at TEXT NOT NULL,
  idempotency_key TEXT UNIQUE CHECK(idempotency_key IS NULL OR LENGTH(idempotency_key) BETWEEN 8 AND 128),
  request_fingerprint TEXT CHECK(request_fingerprint IS NULL OR LENGTH(request_fingerprint)=64),
  CHECK((idempotency_key IS NULL AND request_fingerprint IS NULL) OR (idempotency_key IS NOT NULL AND request_fingerprint IS NOT NULL))
);
CREATE INDEX IF NOT EXISTS idx_stock_serial_events_serial ON stock_serial_events(serial_id,occurred_at);
CREATE TABLE IF NOT EXISTS stock_return_serials(
  stock_return_id TEXT NOT NULL REFERENCES stock_returns(id) ON DELETE RESTRICT,
  serial_id TEXT NOT NULL UNIQUE REFERENCES stock_serials(id) ON DELETE RESTRICT,
  created_at TEXT NOT NULL,
  PRIMARY KEY(stock_return_id,serial_id)
);

CREATE TRIGGER IF NOT EXISTS stock_serials_validate_insert
BEFORE INSERT ON stock_serials
WHEN NEW.status<>'available' OR NEW.warranty_status<>'none'
 OR NOT EXISTS(SELECT 1 FROM stock_items i WHERE i.id=NEW.stock_item_id AND i.serial_tracking_enabled=1)
 OR LENGTH(TRIM(NEW.serial_number))=0
BEGIN SELECT RAISE(ABORT,'invalid stock serial registration'); END;

CREATE TRIGGER IF NOT EXISTS stock_serials_validate_update
BEFORE UPDATE ON stock_serials
WHEN NEW.id<>OLD.id OR NEW.stock_item_id<>OLD.stock_item_id OR NEW.serial_number<>OLD.serial_number
 OR NEW.warranty_start IS NOT OLD.warranty_start OR NEW.warranty_end IS NOT OLD.warranty_end
 OR NEW.warranty_terms<>OLD.warranty_terms OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status='available' AND NEW.status='allocated' AND NEW.allocation_id IS NOT NULL
     AND OLD.warranty_status NOT IN ('open','in_repair','failed','replaced') AND EXISTS(SELECT 1 FROM stock_allocations a WHERE a.id=NEW.allocation_id AND a.item_id=OLD.stock_item_id))
   OR (OLD.status='allocated' AND NEW.status='available' AND NEW.allocation_id IS NULL
     AND EXISTS(SELECT 1 FROM stock_allocation_reversals ar WHERE ar.allocation_id=OLD.allocation_id))
   OR (OLD.status='available' AND NEW.status='return_reserved' AND NEW.allocation_id IS NULL
     AND EXISTS(SELECT 1 FROM stock_return_serials rs JOIN stock_returns r ON r.id=rs.stock_return_id WHERE rs.serial_id=OLD.id AND r.status IN ('requested','approved')))
   OR (OLD.status='return_reserved' AND NEW.status='returned' AND NEW.allocation_id IS NULL
     AND EXISTS(SELECT 1 FROM stock_return_serials rs JOIN stock_returns r ON r.id=rs.stock_return_id WHERE rs.serial_id=OLD.id AND r.status IN ('dispatched','accepted','credited')))
   OR (OLD.status='return_reserved' AND NEW.status='available' AND NEW.allocation_id IS NULL
     AND EXISTS(SELECT 1 FROM stock_return_serials rs JOIN stock_returns r ON r.id=rs.stock_return_id WHERE rs.serial_id=OLD.id AND r.status='cancelled'))
   OR (OLD.status='returned' AND NEW.status='available' AND NEW.allocation_id IS NULL
     AND EXISTS(SELECT 1 FROM stock_return_serials rs JOIN stock_returns r ON r.id=rs.stock_return_id WHERE rs.serial_id=OLD.id AND r.status='rejected'))
   OR (OLD.status=NEW.status AND OLD.allocation_id IS NEW.allocation_id)
 )
 OR NOT (
   (OLD.warranty_status=NEW.warranty_status)
   OR (OLD.warranty_status IN ('none','repaired') AND NEW.warranty_status='open')
   OR (OLD.warranty_status IN ('open','failed') AND NEW.warranty_status='in_repair')
   OR (OLD.warranty_status='in_repair' AND NEW.warranty_status IN ('repaired','failed','replaced'))
   OR (OLD.warranty_status IN ('open','failed') AND NEW.warranty_status='replaced')
   OR (OLD.warranty_status IN ('open','repaired','replaced','failed') AND NEW.warranty_status='closed')
 )
 OR ((NEW.status<>OLD.status OR NEW.warranty_status<>OLD.warranty_status) AND NOT EXISTS(
   SELECT 1 FROM stock_serial_events e WHERE e.serial_id=OLD.id
     AND e.from_status=OLD.status AND e.to_status=NEW.status
     AND e.from_warranty_status=OLD.warranty_status AND e.to_warranty_status=NEW.warranty_status
 ))
BEGIN SELECT RAISE(ABORT,'invalid stock serial or warranty transition without matching immutable event'); END;

CREATE TRIGGER IF NOT EXISTS stock_serial_events_validate_insert
BEFORE INSERT ON stock_serial_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.note IS NULL OR LENGTH(NEW.note)>1000
 OR NOT EXISTS(SELECT 1 FROM stock_serials s WHERE s.id=NEW.serial_id AND ((NEW.from_status IS NULL AND s.status=NEW.to_status AND s.warranty_status=NEW.to_warranty_status) OR (NEW.from_status IS NOT NULL AND s.status=NEW.from_status AND s.warranty_status=NEW.from_warranty_status)))
 OR ((NEW.idempotency_key IS NULL)<>(NEW.request_fingerprint IS NULL))
 OR (NEW.from_status IS NULL AND EXISTS(SELECT 1 FROM stock_serial_events e WHERE e.serial_id=NEW.serial_id))
 OR (NEW.from_status IS NOT NULL AND NOT EXISTS(SELECT 1 FROM stock_serial_events e WHERE e.serial_id=NEW.serial_id AND e.to_status=NEW.from_status AND e.to_warranty_status=NEW.from_warranty_status))
 OR NOT (
   (NEW.event_type='received' AND NEW.from_status IS NULL AND NEW.to_status='available' AND NEW.from_warranty_status IS NULL AND NEW.to_warranty_status='none')
   OR (NEW.event_type='allocated' AND NEW.from_status='available' AND NEW.to_status='allocated' AND NEW.from_warranty_status=NEW.to_warranty_status)
   OR (NEW.event_type='allocation_reversed' AND NEW.from_status='allocated' AND NEW.to_status='available' AND NEW.from_warranty_status=NEW.to_warranty_status)
   OR (NEW.event_type='supplier_return_reserved' AND NEW.from_status='available' AND NEW.to_status='return_reserved' AND NEW.from_warranty_status=NEW.to_warranty_status)
   OR (NEW.event_type='supplier_return_dispatched' AND NEW.from_status='return_reserved' AND NEW.to_status='returned' AND NEW.from_warranty_status=NEW.to_warranty_status)
   OR (NEW.event_type='supplier_return_cancelled' AND NEW.from_status='return_reserved' AND NEW.to_status='available' AND NEW.from_warranty_status=NEW.to_warranty_status)
   OR (NEW.event_type='supplier_return_rejected' AND NEW.from_status='returned' AND NEW.to_status='available' AND NEW.from_warranty_status=NEW.to_warranty_status)
   OR (NEW.event_type='warranty_claim_opened' AND NEW.from_status=NEW.to_status AND NEW.from_warranty_status IN ('none','repaired') AND NEW.to_warranty_status='open')
   OR (NEW.event_type='repair_sent' AND NEW.from_status=NEW.to_status AND NEW.from_warranty_status IN ('open','failed') AND NEW.to_warranty_status='in_repair')
   OR (NEW.event_type='repair_returned' AND NEW.from_status=NEW.to_status AND NEW.from_warranty_status='in_repair' AND NEW.to_warranty_status='repaired')
   OR (NEW.event_type='replacement_received' AND NEW.from_status=NEW.to_status AND NEW.from_warranty_status IN ('open','failed','in_repair') AND NEW.to_warranty_status='replaced')
   OR (NEW.event_type='failed' AND NEW.from_status=NEW.to_status AND NEW.from_warranty_status IN ('open','in_repair') AND NEW.to_warranty_status='failed')
   OR (NEW.event_type='warranty_closed' AND NEW.from_status=NEW.to_status AND NEW.from_warranty_status IN ('open','repaired','replaced','failed') AND NEW.to_warranty_status='closed')
   OR (NEW.event_type='note' AND NEW.from_status=NEW.to_status AND NEW.from_warranty_status=NEW.to_warranty_status)
 )
BEGIN SELECT RAISE(ABORT,'invalid stock serial event'); END;
CREATE TRIGGER IF NOT EXISTS stock_serial_events_immutable_update BEFORE UPDATE ON stock_serial_events
BEGIN SELECT RAISE(ABORT,'stock serial events are append-only'); END;
CREATE TRIGGER IF NOT EXISTS stock_serial_events_immutable_delete BEFORE DELETE ON stock_serial_events
BEGIN SELECT RAISE(ABORT,'stock serial events are append-only'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_serials_validate_insert
BEFORE INSERT ON stock_return_serials
WHEN NOT EXISTS(
  SELECT 1 FROM stock_returns r JOIN stock_serials s ON s.id=NEW.serial_id
  WHERE r.id=NEW.stock_return_id AND r.stock_item_id=s.stock_item_id AND r.status='requested' AND s.status='available'
)
BEGIN SELECT RAISE(ABORT,'serial does not match an active supplier return'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_serials_immutable_update BEFORE UPDATE ON stock_return_serials
BEGIN SELECT RAISE(ABORT,'supplier return serial links are immutable'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_serials_immutable_delete BEFORE DELETE ON stock_return_serials
BEGIN SELECT RAISE(ABORT,'supplier return serial links are immutable'); END;

DROP TRIGGER IF EXISTS stock_allocations_validate_insert;
CREATE TRIGGER stock_allocations_validate_insert
BEFORE INSERT ON stock_allocations
WHEN NEW.quantity < 1 OR NEW.courier_cost_cents < 0
 OR (NEW.reservation_id IS NOT NULL AND NOT EXISTS(
   SELECT 1 FROM stock_reservations sr WHERE sr.id=NEW.reservation_id AND sr.status='reserved'
     AND sr.stock_item_id=NEW.item_id AND sr.client_id=NEW.client_id AND sr.quantity=NEW.quantity
     AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))
 ))
 OR COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)
   +COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.item_id AND r.status IN ('requested','approved')),0)
   +COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.item_id AND sr.status='reserved' AND sr.id<>COALESCE(NEW.reservation_id,'') AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)+NEW.quantity >
    COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.item_id AND r.status IN ('dispatched','accepted','credited')),0)
 OR COALESCE((SELECT SUM(a.courier_cost_cents) FROM stock_allocations a WHERE a.item_id=NEW.item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)+NEW.courier_cost_cents > COALESCE((SELECT courier_allocated_cents FROM stock_items WHERE id=NEW.item_id),0)
 OR NOT EXISTS(SELECT 1 FROM clients WHERE id=NEW.client_id)
 OR NEW.invoice_id IS NULL OR NOT EXISTS(SELECT 1 FROM documents WHERE id=NEW.invoice_id AND type='invoice' AND client_id=NEW.client_id)
 OR (COALESCE((SELECT serial_tracking_enabled FROM stock_items WHERE id=NEW.item_id),0)=1 AND
     NEW.quantity>COALESCE((SELECT COUNT(*) FROM stock_serials ss WHERE ss.stock_item_id=NEW.item_id AND ss.status='available' AND ss.warranty_status NOT IN ('open','in_repair','failed','replaced')),0))
BEGIN SELECT RAISE(ABORT,'invalid stock allocation quantity, serial, reservation, courier share, client, or invoice'); END;

DROP TRIGGER IF EXISTS stock_returns_validate_insert;
CREATE TRIGGER stock_returns_validate_insert
BEFORE INSERT ON stock_returns
WHEN NEW.status<>'requested'
 OR NOT EXISTS(
   SELECT 1 FROM stock_items i JOIN stock_intakes t ON t.id=i.intake_id
   WHERE i.id=NEW.stock_item_id AND t.supplier_id=NEW.supplier_id
 )
 OR (NEW.supplier_invoice_id IS NOT NULL AND NOT EXISTS(
   SELECT 1 FROM supplier_invoices si
   JOIN stock_items i ON i.id=NEW.stock_item_id
   JOIN stock_intakes t ON t.id=i.intake_id
   WHERE si.id=NEW.supplier_invoice_id AND si.supplier_id=NEW.supplier_id AND si.status<>'voided'
     AND (t.purchase_id IS NULL OR si.purchase_id=t.purchase_id)
 ))
 OR NEW.quantity >
   COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
   -COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals ar WHERE ar.allocation_id=a.id)),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
   -COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.stock_item_id AND sr.status='reserved' AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)
 OR (COALESCE((SELECT serial_tracking_enabled FROM stock_items WHERE id=NEW.stock_item_id),0)=1 AND
     NEW.quantity>COALESCE((SELECT COUNT(*) FROM stock_serials ss WHERE ss.stock_item_id=NEW.stock_item_id AND ss.status='available'),0))
BEGIN SELECT RAISE(ABORT,'invalid supplier return, serial, or insufficient unallocated stock'); END;

DROP TRIGGER IF EXISTS stock_reservations_validate_insert;
CREATE TRIGGER stock_reservations_validate_insert
BEFORE INSERT ON stock_reservations
WHEN NEW.quantity<1 OR LENGTH(TRIM(NEW.reason))=0 OR LENGTH(NEW.reason)>300
 OR NOT EXISTS(SELECT 1 FROM stock_items WHERE id=NEW.stock_item_id)
 OR NOT EXISTS(SELECT 1 FROM clients WHERE id=NEW.client_id)
 OR (NEW.job_card_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM documents WHERE id=NEW.job_card_id AND type='jobcard' AND client_id=NEW.client_id))
 OR (NEW.expires_at IS NOT NULL AND (datetime(NEW.expires_at) IS NULL OR datetime(NEW.expires_at)<=datetime('now')))
 OR NEW.quantity >
   COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
   -COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals ar WHERE ar.allocation_id=a.id)),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
   -COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.stock_item_id AND sr.status='reserved' AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)
 OR (COALESCE((SELECT serial_tracking_enabled FROM stock_items WHERE id=NEW.stock_item_id),0)=1 AND
     NEW.quantity>MAX(0,COALESCE((SELECT COUNT(*) FROM stock_serials ss WHERE ss.stock_item_id=NEW.stock_item_id AND ss.status='available' AND ss.warranty_status NOT IN ('open','in_repair','failed','replaced')),0)
     -COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.stock_item_id AND sr.status='reserved' AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)))
BEGIN SELECT RAISE(ABORT,'invalid stock reservation or insufficient available serial-tracked stock'); END;
`)
	if err != nil {
		return fmt.Errorf("create stock serial and warranty schema: %w", err)
	}
	_, err = q.Exec(`
DROP TRIGGER IF EXISTS stock_adjustments_validate_insert;
CREATE TRIGGER stock_adjustments_validate_insert
BEFORE INSERT ON stock_adjustments
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.quantity_after < COALESCE((SELECT SUM(a.quantity) FROM stock_allocations a WHERE a.item_id=NEW.stock_item_id AND NOT EXISTS(SELECT 1 FROM stock_allocation_reversals r WHERE r.allocation_id=a.id)),0)
   +COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('requested','approved')),0)
   +COALESCE((SELECT SUM(sr.quantity) FROM stock_reservations sr WHERE sr.stock_item_id=NEW.stock_item_id AND sr.status='reserved' AND (sr.expires_at IS NULL OR datetime(sr.expires_at)>datetime('now'))),0)
 OR NEW.quantity_before <> COALESCE((SELECT quantity_received FROM stock_items WHERE id=NEW.stock_item_id),0)
   +COALESCE((SELECT SUM(quantity_delta) FROM stock_adjustments WHERE stock_item_id=NEW.stock_item_id),0)
   -COALESCE((SELECT SUM(r.quantity) FROM stock_returns r WHERE r.stock_item_id=NEW.stock_item_id AND r.status IN ('dispatched','accepted','credited')),0)
 OR COALESCE((SELECT serial_tracking_enabled FROM stock_items WHERE id=NEW.stock_item_id),0)=1
BEGIN SELECT RAISE(ABORT,'serial-tracked stock must be changed through its serial lifecycle'); END;
`)
	if err != nil {
		return fmt.Errorf("protect serial-tracked inventory adjustments: %w", err)
	}
	return nil
}

func migrateSupplierReturnCourierDispatch(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS stock_return_dispatches(
  id TEXT PRIMARY KEY,
  stock_return_id TEXT NOT NULL UNIQUE REFERENCES stock_returns(id) ON DELETE RESTRICT,
  courier_id TEXT NOT NULL REFERENCES couriers(id) ON DELETE RESTRICT,
  courier_service_id TEXT REFERENCES courier_services(id) ON DELETE RESTRICT,
  waybill TEXT NOT NULL COLLATE NOCASE CHECK(LENGTH(TRIM(waybill)) BETWEEN 1 AND 160),
  status TEXT NOT NULL CHECK(status IN ('booked','collected','in_transit','delivered','exception','cancelled')),
  booked_at TEXT NOT NULL,
  dispatched_at TEXT,
  expected_delivery_at TEXT,
  delivered_at TEXT,
  notes TEXT NOT NULL DEFAULT '' CHECK(LENGTH(notes)<=1000),
  idempotency_key TEXT NOT NULL UNIQUE CHECK(LENGTH(idempotency_key) BETWEEN 8 AND 128),
  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  UNIQUE(courier_id,waybill),
  CHECK(expected_delivery_at IS NULL OR datetime(expected_delivery_at) IS NOT NULL),
  CHECK(dispatched_at IS NULL OR datetime(dispatched_at) IS NOT NULL),
  CHECK(delivered_at IS NULL OR datetime(delivered_at) IS NOT NULL),
  CHECK((status IN ('booked','cancelled') AND dispatched_at IS NULL AND delivered_at IS NULL) OR status NOT IN ('booked','cancelled')),
  CHECK((status='delivered' AND delivered_at IS NOT NULL AND dispatched_at IS NOT NULL) OR (status<>'delivered' AND delivered_at IS NULL))
);
CREATE INDEX IF NOT EXISTS idx_stock_return_dispatches_courier ON stock_return_dispatches(courier_id,status,created_at);
CREATE TABLE IF NOT EXISTS stock_return_dispatch_events(
  id TEXT PRIMARY KEY,
  dispatch_id TEXT NOT NULL REFERENCES stock_return_dispatches(id) ON DELETE RESTRICT,
  from_status TEXT,
  to_status TEXT NOT NULL CHECK(to_status IN ('booked','collected','in_transit','delivered','exception','cancelled')),
  note TEXT NOT NULL CHECK(LENGTH(note) BETWEEN 1 AND 1000),
  occurred_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_stock_return_dispatch_events_dispatch ON stock_return_dispatch_events(dispatch_id,occurred_at);
CREATE TABLE IF NOT EXISTS stock_return_dispatch_proofs(
  id TEXT PRIMARY KEY,
  dispatch_id TEXT NOT NULL REFERENCES stock_return_dispatches(id) ON DELETE RESTRICT,
  proof_type TEXT NOT NULL CHECK(proof_type IN ('dispatch','receipt')),
  original_filename TEXT NOT NULL CHECK(LENGTH(original_filename) BETWEEN 1 AND 180),
  storage_path TEXT NOT NULL UNIQUE,
  mime_type TEXT NOT NULL CHECK(mime_type IN ('application/pdf','image/png','image/jpeg','image/webp')),
  size_bytes INTEGER NOT NULL CHECK(size_bytes BETWEEN 1 AND 10485760),
  sha256 TEXT NOT NULL CHECK(LENGTH(sha256)=64),
  uploaded_at TEXT NOT NULL,
  UNIQUE(dispatch_id,proof_type,sha256)
);
CREATE INDEX IF NOT EXISTS idx_stock_return_dispatch_proofs_dispatch ON stock_return_dispatch_proofs(dispatch_id,proof_type,uploaded_at);

CREATE TRIGGER IF NOT EXISTS stock_return_dispatches_validate_insert
BEFORE INSERT ON stock_return_dispatches
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.status<>'booked'
 OR NEW.idempotency_key IS NULL OR LENGTH(NEW.idempotency_key) NOT BETWEEN 8 AND 128
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR NOT EXISTS(SELECT 1 FROM stock_returns r WHERE r.id=NEW.stock_return_id AND r.status='approved')
 OR NOT EXISTS(SELECT 1 FROM couriers c WHERE c.id=NEW.courier_id AND c.archived_at IS NULL)
 OR (NEW.courier_service_id IS NOT NULL AND NOT EXISTS(SELECT 1 FROM courier_services cs WHERE cs.id=NEW.courier_service_id AND cs.courier_id=NEW.courier_id AND cs.archived_at IS NULL))
BEGIN SELECT RAISE(ABORT,'invalid supplier return courier dispatch'); END;

CREATE TRIGGER IF NOT EXISTS stock_return_dispatches_validate_update
BEFORE UPDATE ON stock_return_dispatches
WHEN NEW.id<>OLD.id OR NEW.stock_return_id<>OLD.stock_return_id OR NEW.courier_id<>OLD.courier_id
 OR NEW.courier_service_id IS NOT OLD.courier_service_id OR NEW.waybill<>OLD.waybill OR NEW.booked_at<>OLD.booked_at
 OR NEW.expected_delivery_at IS NOT OLD.expected_delivery_at OR NEW.notes<>OLD.notes
 OR NEW.idempotency_key<>OLD.idempotency_key OR NEW.request_fingerprint<>OLD.request_fingerprint OR NEW.created_at<>OLD.created_at
 OR NOT (
   (OLD.status='booked' AND NEW.status IN ('collected','cancelled'))
   OR (OLD.status='collected' AND NEW.status IN ('in_transit','delivered','exception'))
   OR (OLD.status='in_transit' AND NEW.status IN ('delivered','exception'))
   OR (OLD.status='exception' AND NEW.status IN ('in_transit','delivered'))
 )
 OR (OLD.status='booked' AND NEW.status='collected' AND (OLD.dispatched_at IS NOT NULL OR NEW.dispatched_at IS NULL))
 OR (NOT (OLD.status='booked' AND NEW.status='collected') AND NEW.dispatched_at IS NOT OLD.dispatched_at)
 OR (NEW.status='delivered' AND (NEW.delivered_at IS NULL OR OLD.delivered_at IS NOT NULL))
 OR (NEW.status<>'delivered' AND NEW.delivered_at IS NOT OLD.delivered_at)
 OR NOT EXISTS(SELECT 1 FROM stock_return_dispatch_events e WHERE e.dispatch_id=OLD.id AND e.from_status=OLD.status AND e.to_status=NEW.status)
BEGIN SELECT RAISE(ABORT,'invalid supplier return dispatch transition or immutable detail change'); END;

CREATE TRIGGER IF NOT EXISTS stock_return_dispatch_events_validate_insert
BEFORE INSERT ON stock_return_dispatch_events
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR LENGTH(TRIM(NEW.note)) NOT BETWEEN 1 AND 1000
 OR NOT EXISTS(SELECT 1 FROM stock_return_dispatches d WHERE d.id=NEW.dispatch_id AND ((NEW.from_status IS NULL AND d.status=NEW.to_status) OR (NEW.from_status IS NOT NULL AND d.status=NEW.from_status)))
 OR (NEW.from_status IS NULL AND EXISTS(SELECT 1 FROM stock_return_dispatch_events e WHERE e.dispatch_id=NEW.dispatch_id))
 OR (NEW.from_status IS NOT NULL AND NOT EXISTS(SELECT 1 FROM stock_return_dispatch_events e WHERE e.dispatch_id=NEW.dispatch_id AND e.to_status=NEW.from_status))
 OR NOT (
   (NEW.from_status IS NULL AND NEW.to_status='booked')
   OR (NEW.from_status='booked' AND NEW.to_status IN ('collected','cancelled'))
   OR (NEW.from_status='collected' AND NEW.to_status IN ('in_transit','delivered','exception'))
   OR (NEW.from_status='in_transit' AND NEW.to_status IN ('delivered','exception'))
   OR (NEW.from_status='exception' AND NEW.to_status IN ('in_transit','delivered'))
 )
BEGIN SELECT RAISE(ABORT,'invalid supplier return dispatch event'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_dispatch_events_immutable_update BEFORE UPDATE ON stock_return_dispatch_events BEGIN SELECT RAISE(ABORT,'supplier return dispatch events are append-only'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_dispatch_events_immutable_delete BEFORE DELETE ON stock_return_dispatch_events BEGIN SELECT RAISE(ABORT,'supplier return dispatch events are append-only'); END;

CREATE TRIGGER IF NOT EXISTS stock_return_dispatch_proofs_validate_insert
BEFORE INSERT ON stock_return_dispatch_proofs
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.storage_path NOT LIKE 'attachments/supplier-returns/%'
 OR NEW.storage_path LIKE '%..%' OR NEW.storage_path LIKE '%\\%'
 OR NOT EXISTS(SELECT 1 FROM stock_return_dispatches d WHERE d.id=NEW.dispatch_id AND ((NEW.proof_type='dispatch' AND d.status<>'cancelled') OR (NEW.proof_type='receipt' AND d.status='delivered')))
BEGIN SELECT RAISE(ABORT,'invalid supplier return dispatch proof'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_dispatch_proofs_immutable_update BEFORE UPDATE ON stock_return_dispatch_proofs BEGIN SELECT RAISE(ABORT,'supplier return dispatch proofs are immutable'); END;
CREATE TRIGGER IF NOT EXISTS stock_return_dispatch_proofs_immutable_delete BEFORE DELETE ON stock_return_dispatch_proofs BEGIN SELECT RAISE(ABORT,'supplier return dispatch proofs are immutable'); END;

CREATE TRIGGER IF NOT EXISTS stock_returns_require_courier_dispatch
BEFORE UPDATE ON stock_returns
WHEN OLD.status='approved' AND NEW.status='dispatched'
 AND NOT EXISTS(SELECT 1 FROM stock_return_dispatches d WHERE d.stock_return_id=OLD.id AND d.status IN ('collected','in_transit','delivered','exception'))
BEGIN SELECT RAISE(ABORT,'supplier return cannot be dispatched before courier collection is recorded'); END;
`)
	if err != nil {
		return fmt.Errorf("create supplier return courier dispatch and proof schema: %w", err)
	}
	return nil
}

func migrateClientPaymentReversals(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS payment_reversals(
  id TEXT PRIMARY KEY,
  payment_id TEXT NOT NULL REFERENCES payments(id) ON DELETE RESTRICT,
  document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE RESTRICT,
  date TEXT NOT NULL CHECK(date(date) IS NOT NULL AND date(date)=date),
  amount_cents INTEGER NOT NULL CHECK(amount_cents>0),
  reason TEXT NOT NULL CHECK(LENGTH(TRIM(reason)) BETWEEN 1 AND 1000),
  idempotency_key TEXT NOT NULL UNIQUE CHECK(LENGTH(idempotency_key) BETWEEN 8 AND 128),
  request_fingerprint TEXT NOT NULL CHECK(LENGTH(request_fingerprint)=64),
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_payment_reversals_payment ON payment_reversals(payment_id,date,created_at);
CREATE INDEX IF NOT EXISTS idx_payment_reversals_document ON payment_reversals(document_id,date,created_at);

DROP TRIGGER IF EXISTS payments_validate_insert;
CREATE TRIGGER payments_validate_insert
BEFORE INSERT ON payments
WHEN NEW.amount_cents <= 0
  OR NOT EXISTS (SELECT 1 FROM documents WHERE id=NEW.document_id AND type='invoice' AND number IS NOT NULL AND status<>'cancelled')
  OR NEW.amount_cents + COALESCE((SELECT SUM(amount_cents) FROM payments WHERE document_id=NEW.document_id AND amount_cents>0),0)
     - COALESCE((SELECT SUM(r.amount_cents) FROM payment_reversals r WHERE r.document_id=NEW.document_id),0)
     > COALESCE((SELECT total_cents FROM documents WHERE id=NEW.document_id),-1)
BEGIN SELECT RAISE(ABORT,'payment must be positive, within net invoice balance, and belong to an issued invoice'); END;

CREATE TRIGGER IF NOT EXISTS payment_reversals_validate_insert
BEFORE INSERT ON payment_reversals
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0 OR NEW.amount_cents<=0
 OR LENGTH(TRIM(NEW.reason)) NOT BETWEEN 1 AND 1000
 OR NEW.idempotency_key IS NULL OR LENGTH(NEW.idempotency_key) NOT BETWEEN 8 AND 128
 OR NEW.request_fingerprint IS NULL OR LENGTH(NEW.request_fingerprint)<>64
 OR date(NEW.date) IS NULL OR date(NEW.date)<>NEW.date
 OR NOT EXISTS(SELECT 1 FROM payments p JOIN documents d ON d.id=p.document_id WHERE p.id=NEW.payment_id AND p.document_id=NEW.document_id AND d.type='invoice' AND d.number IS NOT NULL AND d.status<>'cancelled' AND date(NEW.date)>=date(p.date))
 OR NEW.amount_cents + COALESCE((SELECT SUM(amount_cents) FROM payment_reversals WHERE payment_id=NEW.payment_id),0)
    > COALESCE((SELECT amount_cents FROM payments WHERE id=NEW.payment_id),0)
BEGIN SELECT RAISE(ABORT,'payment reversal must be positive, dated after payment, within the original payment and linked to an issued invoice'); END;
CREATE TRIGGER IF NOT EXISTS payment_reversals_immutable_update BEFORE UPDATE ON payment_reversals BEGIN SELECT RAISE(ABORT,'payment reversals are append-only'); END;
CREATE TRIGGER IF NOT EXISTS payment_reversals_immutable_delete BEFORE DELETE ON payment_reversals BEGIN SELECT RAISE(ABORT,'payment reversals are append-only'); END;

DROP TRIGGER IF EXISTS action_approvals_validate_insert;
CREATE TRIGGER action_approvals_validate_insert
BEFORE INSERT ON action_approvals
WHEN NEW.id IS NULL OR LENGTH(TRIM(NEW.id))=0
 OR NEW.action IS NULL OR NEW.action NOT IN ('allocate_stock','create_stock_intake','archive_draft','restore_draft','delete_draft','update_quotation_revision','issue_document','add_payment','reverse_payment','cancel_document','convert_quotation')
 OR NEW.target_id IS NULL OR LENGTH(TRIM(NEW.target_id))=0
 OR NEW.summary IS NULL OR LENGTH(TRIM(NEW.summary))=0
 OR NEW.payload IS NULL OR LENGTH(TRIM(NEW.payload))=0
 OR NEW.target_hash IS NULL OR LENGTH(NEW.target_hash)<>64
 OR NEW.target_snapshot IS NULL OR LENGTH(TRIM(NEW.target_snapshot))=0
 OR NEW.status IS NULL OR NEW.status<>'pending'
 OR NEW.created_at IS NULL OR LENGTH(TRIM(NEW.created_at))=0
 OR NEW.expires_at IS NULL OR LENGTH(TRIM(NEW.expires_at))=0
BEGIN SELECT RAISE(ABORT,'invalid action approval request'); END;
`)
	if err != nil {
		return fmt.Errorf("create client payment reversal ledger: %w", err)
	}
	return nil
}

func migrateDocumentDiscounts(q queryer) error {
	columns := []struct{ name, ddl string }{
		{"document_discount_basis_points", "document_discount_basis_points INTEGER NOT NULL DEFAULT 0 CHECK(document_discount_basis_points BETWEEN 0 AND 10000)"},
		{"document_discount_cents", "document_discount_cents INTEGER NOT NULL DEFAULT 0 CHECK(document_discount_cents>=0)"},
		{"discount_cents", "discount_cents INTEGER NOT NULL DEFAULT 0 CHECK(discount_cents>=0)"},
	}
	for _, column := range columns {
		rows, err := q.Query("PRAGMA table_info(documents)")
		if err != nil {
			return err
		}
		found := false
		for rows.Next() {
			var cid, notnull, pk int
			var name, kind string
			var defaultValue sql.NullString
			if err := rows.Scan(&cid, &name, &kind, &notnull, &defaultValue, &pk); err != nil {
				rows.Close()
				return err
			}
			if name == column.name {
				found = true
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		if !found {
			if _, err := q.Exec("ALTER TABLE documents ADD COLUMN " + column.ddl); err != nil {
				return fmt.Errorf("add %s: %w", column.name, err)
			}
		}
	}
	_, err := q.Exec(`DROP TRIGGER IF EXISTS documents_discount_validate_insert;
DROP TRIGGER IF EXISTS documents_discount_validate_update;
CREATE TRIGGER documents_discount_validate_insert BEFORE INSERT ON documents
WHEN NEW.document_discount_basis_points<0 OR NEW.document_discount_basis_points>10000 OR NEW.document_discount_cents<0 OR NEW.discount_cents<0 OR NEW.document_discount_cents>NEW.discount_cents OR NEW.discount_cents>NEW.subtotal_cents
BEGIN SELECT RAISE(ABORT,'invalid document discount values'); END;
CREATE TRIGGER documents_discount_validate_update BEFORE UPDATE OF document_discount_basis_points,document_discount_cents,discount_cents,subtotal_cents ON documents
WHEN NEW.document_discount_basis_points<0 OR NEW.document_discount_basis_points>10000 OR NEW.document_discount_cents<0 OR NEW.discount_cents<0 OR NEW.document_discount_cents>NEW.discount_cents OR NEW.discount_cents>NEW.subtotal_cents
BEGIN SELECT RAISE(ABORT,'invalid document discount values'); END;`)
	if err != nil {
		return fmt.Errorf("create document discount guards: %w", err)
	}
	return nil
}

func migrateContractCreationIdempotency(q queryer) error {
	_, err := q.Exec(`
CREATE TABLE IF NOT EXISTS contract_creation_idempotency(
 idempotency_key TEXT PRIMARY KEY, request_fingerprint TEXT NOT NULL,
 contract_id TEXT NOT NULL, created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_contract_creation_idempotency_contract_id ON contract_creation_idempotency(contract_id);
CREATE TRIGGER IF NOT EXISTS contract_creation_idempotency_validate_insert
BEFORE INSERT ON contract_creation_idempotency
WHEN NEW.idempotency_key IS NULL OR LENGTH(TRIM(NEW.idempotency_key))=0
 OR NEW.request_fingerprint IS NULL OR LENGTH(TRIM(NEW.request_fingerprint))=0
 OR NEW.contract_id IS NULL OR LENGTH(TRIM(NEW.contract_id))=0
 OR NEW.created_at IS NULL OR LENGTH(TRIM(NEW.created_at))=0
BEGIN SELECT RAISE(ABORT, 'invalid contract creation idempotency record'); END;
CREATE TRIGGER IF NOT EXISTS contract_creation_idempotency_prevent_update
BEFORE UPDATE ON contract_creation_idempotency
BEGIN SELECT RAISE(ABORT, 'contract creation idempotency records are immutable'); END;
CREATE TRIGGER IF NOT EXISTS contract_creation_idempotency_prevent_delete
BEFORE DELETE ON contract_creation_idempotency
BEGIN SELECT RAISE(ABORT, 'contract creation idempotency records are immutable'); END;
`)
	if err != nil {
		return fmt.Errorf("create contract creation idempotency storage: %w", err)
	}
	return nil
}

func migrateAppendOperationIdempotency(q queryer) error {
	_, err := q.Exec("CREATE TABLE IF NOT EXISTS append_operation_idempotency(\n" +
		" operation TEXT NOT NULL CHECK(operation IN ('purchase_line_add','document_services_add')),\n" +
		" idempotency_key TEXT NOT NULL,\n" +
		" request_fingerprint TEXT NOT NULL CHECK(length(request_fingerprint)=64),\n" +
		" resource_id TEXT NOT NULL,\n" +
		" created_at TEXT NOT NULL,\n" +
		" PRIMARY KEY(operation,idempotency_key)\n" +
		");\n" +
		"CREATE INDEX IF NOT EXISTS idx_append_operation_idempotency_resource ON append_operation_idempotency(operation,resource_id);\n" +
		"CREATE TRIGGER IF NOT EXISTS append_operation_idempotency_validate_insert BEFORE INSERT ON append_operation_idempotency WHEN NEW.operation NOT IN ('purchase_line_add','document_services_add') OR NEW.idempotency_key IS NULL OR length(trim(NEW.idempotency_key))<8 OR length(NEW.idempotency_key)>128 OR NEW.request_fingerprint IS NULL OR length(NEW.request_fingerprint)<>64 OR NEW.resource_id IS NULL OR trim(NEW.resource_id)='' OR NEW.created_at IS NULL OR trim(NEW.created_at)='' BEGIN SELECT RAISE(ABORT,'invalid append operation idempotency record'); END;\n" +
		"CREATE TRIGGER IF NOT EXISTS append_operation_idempotency_prevent_update BEFORE UPDATE ON append_operation_idempotency BEGIN SELECT RAISE(ABORT,'append operation idempotency records are immutable'); END;\n" +
		"CREATE TRIGGER IF NOT EXISTS append_operation_idempotency_prevent_delete BEFORE DELETE ON append_operation_idempotency BEGIN SELECT RAISE(ABORT,'append operation idempotency records are retained'); END;")
	return err
}

// MigrateDatabaseFile applies the registered forward-only migrations to an
// existing database file. Callers must operate on a private staging copy.
func MigrateDatabaseFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("inspect database file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("database path is not a regular file")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_txlock=immediate&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(DELETE)&_pragma=synchronous(FULL)")
	if err != nil {
		return fmt.Errorf("open staged database: %w", err)
	}
	defer db.Close()
	if err := migrateDatabase(db); err != nil {
		return fmt.Errorf("apply registered database migrations: %w", err)
	}
	return nil
}
