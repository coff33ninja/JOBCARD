package core

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"jobcard/internal/domain"
)

const disclaimer = "Indicative pricing. Final cost is confirmed after diagnosis and your written approval. No unapproved work is billed."

func importCatalogue(t *testing.T, s *Service) map[string]CatalogueService {
	t.Helper()
	if _, err := s.ImportServiceCatalogue(filepath.Join("..", "..", "..", "seed", "service-catalogue.json")); err != nil {
		t.Fatal(err)
	}
	all, err := s.ListServices(ServiceFilter{IncludeInactive: true})
	if err != nil {
		t.Fatal(err)
	}
	byCode := map[string]CatalogueService{}
	for _, svc := range all {
		byCode[svc.Code] = svc
	}
	return byCode
}

func emptyDraft(t *testing.T, s *Service, typ, clientID string) domain.Doc {
	t.Helper()
	d, err := s.CreateDraft(DraftInput{Type: str(typ), ClientID: str(clientID), Reference: str("Picker test")})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func pick(code string, qty float64, cat map[string]CatalogueService) ServiceSelection {
	return ServiceSelection{ServiceID: cat[code].ID, Qty: qty}
}

func TestPickerQuotationGetsLineWorkItemAndScope(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	q := emptyDraft(t, s, "quotation", c.ID)

	d, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-01", 0, cat)}, "") // qty 0 defaults to 1
	if err != nil {
		t.Fatal(err)
	}
	svc := cat["REM-01"]
	if len(d.Lines) != 1 {
		t.Fatalf("want 1 line, got %d", len(d.Lines))
	}
	l := d.Lines[0]
	if l.Description != svc.Name || l.Detail != svc.Description || l.Qty != 1 || l.UnitPriceCents != *svc.PriceCents || l.TotalCents != *svc.PriceCents {
		t.Fatalf("line %+v does not match catalogue %+v", l, svc)
	}
	if l.ServiceID != svc.ID || l.ServiceCode != "REM-01" || l.PriceBasis != svc.PriceBasis || l.CataloguePriceCents == nil || *l.CataloguePriceCents != *svc.PriceCents {
		t.Fatalf("snapshot fields missing: %+v", l)
	}
	if len(d.WorkItems) != 1 || d.WorkItems[0].Title != svc.Name || d.WorkItems[0].Detail != svc.Outcome {
		t.Fatalf("work items %+v", d.WorkItems)
	}
	if d.Scope != svc.Name {
		t.Fatalf("scope %q, want %q", d.Scope, svc.Name)
	}
	if d.SubtotalCents != *svc.PriceCents || d.TotalCents != *svc.PriceCents {
		t.Fatalf("totals not recomputed: %d / %d", d.SubtotalCents, d.TotalCents)
	}
}

func TestPickerKeepsExistingScope(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	q, err := s.CreateDraft(DraftInput{Type: str("quotation"), ClientID: str(c.ID), Reference: str("R"), Scope: str("My own scope")})
	if err != nil {
		t.Fatal(err)
	}
	d, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-01", 1, cat)}, "")
	if err != nil || d.Scope != "My own scope" {
		t.Fatalf("scope %q err %v", d.Scope, err)
	}
}

func TestPickerFromPriceAddsDisclaimerOnce(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	q := emptyDraft(t, s, "quotation", c.ID)

	d, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("ONS-01", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	if d.Lines[0].PriceBasis != "from" {
		t.Fatalf("ONS-01 should be a 'from' line: %+v", d.Lines[0])
	}
	if !strings.Contains(d.Notes, disclaimer) || !strings.Contains(d.Terms, disclaimer) {
		t.Fatalf("disclaimer missing: notes=%q terms=%q", d.Notes, d.Terms)
	}
	d, err = s.AddServicesToDocument(q.ID, []ServiceSelection{pick("ONS-01", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(d.Notes, disclaimer) != 1 || strings.Count(d.Terms, disclaimer) != 1 {
		t.Fatalf("disclaimer duplicated: notes=%d terms=%d", strings.Count(d.Notes, disclaimer), strings.Count(d.Terms, disclaimer))
	}
	if len(d.Lines) != 2 {
		t.Fatalf("adding twice should append two lines, got %d", len(d.Lines))
	}
}

func TestPickerCustomServiceIsWorkItemOnly(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	q := emptyDraft(t, s, "quotation", c.ID)

	d, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("ONS-04", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Lines) != 0 || d.TotalCents != 0 {
		t.Fatalf("custom service must not create a priced line: %+v", d.Lines)
	}
	if len(d.WorkItems) != 1 || d.WorkItems[0].Title != cat["ONS-04"].Name {
		t.Fatalf("work items %+v", d.WorkItems)
	}
	if !strings.Contains(d.Notes, disclaimer) {
		t.Fatalf("custom service should add the disclaimer: %q", d.Notes)
	}

	inv := emptyDraft(t, s, "invoice", c.ID)
	_, err = s.AddServicesToDocument(inv.ID, []ServiceSelection{pick("ONS-04", 1, cat)}, "")
	wantStatus(t, err, 409, "SERVICE_NOT_QUOTABLE")
}

func TestPickerPerUnitQuantity(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	q := emptyDraft(t, s, "quotation", c.ID)

	d, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("BIZ-01", 4, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	unit := *cat["BIZ-01"].PriceCents
	l := d.Lines[0]
	if l.Qty != 4 || l.TotalCents != 4*unit || d.TotalCents != 4*unit {
		t.Fatalf("qty 4 line %+v, doc total %d", l, d.TotalCents)
	}
	if !strings.Contains(l.Description, "per device / month") {
		t.Fatalf("unit should be shown: %q", l.Description)
	}
}

func TestPickerExclusionsDedupedAndTurnaroundFilledOnce(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	q := emptyDraft(t, s, "quotation", c.ID)

	if cat["WS-03"].Exclusions == "" || cat["WS-01"].DurationText == "" {
		t.Skip("catalogue has no exclusions for WS-03 or duration for WS-01")
	}
	s.AddServicesToDocument(q.ID, []ServiceSelection{pick("WS-03", 1, cat)}, "")
	d, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("WS-03", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(d.Exclusions, cat["WS-03"].Exclusions) != 1 {
		t.Fatalf("exclusion should appear exactly once: %q", d.Exclusions)
	}
	d, err = s.AddServicesToDocument(q.ID, []ServiceSelection{pick("WS-01", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	first := d.Turnaround
	if first == "" {
		t.Fatal("turnaround should be filled from a service duration")
	}
	d, _ = s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-01", 1, cat)}, "")
	if d.Turnaround != first {
		t.Fatalf("turnaround must not be overwritten once set: %q -> %q", first, d.Turnaround)
	}
}

func TestPickerInvoiceOnlyGetsLinesAndNotes(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	inv := emptyDraft(t, s, "invoice", c.ID)

	d, err := s.AddServicesToDocument(inv.ID, []ServiceSelection{pick("WS-03", 1, cat), pick("ONS-01", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Lines) != 2 {
		t.Fatalf("lines %d", len(d.Lines))
	}
	if len(d.WorkItems) != 0 || d.Scope != "" || d.Exclusions != "" || d.Turnaround != "" {
		t.Fatalf("invoice must not get work items/scope/exclusions/turnaround: %+v", d)
	}
	if !strings.Contains(d.Notes, disclaimer) {
		t.Fatalf("invoice with a 'from' line should carry the disclaimer: %q", d.Notes)
	}
}

func TestPickerMultipleServicesIndicativeTotal(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)
	q := emptyDraft(t, s, "quotation", c.ID)

	d, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-01", 1, cat), pick("REM-02", 2, cat), pick("ONS-04", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	want := *cat["REM-01"].PriceCents + 2**cat["REM-02"].PriceCents
	if d.TotalCents != want || len(d.Lines) != 2 || len(d.WorkItems) != 3 {
		t.Fatalf("total %d (want %d), lines %d, work items %d", d.TotalCents, want, len(d.Lines), len(d.WorkItems))
	}
}

func TestPickerRejections(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)

	q := emptyDraft(t, s, "quotation", c.ID)
	_, err := s.AddServicesToDocument(q.ID, nil, "")
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.AddServicesToDocument(q.ID, []ServiceSelection{{ServiceID: "svc-nope", Qty: 1}}, "")
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.AddServicesToDocument(q.ID, []ServiceSelection{{ServiceID: cat["REM-01"].ID, Qty: -1}}, "")
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.AddServicesToDocument("doc-missing", []ServiceSelection{pick("REM-01", 1, cat)}, "")
	wantStatus(t, err, 404, "NOT_FOUND")

	// all-or-nothing: a bad second selection leaves the document untouched
	_, err = s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-01", 1, cat), {ServiceID: "svc-nope", Qty: 1}}, "")
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	if got, _ := s.GetDocument(q.ID); len(got.Lines) != 0 || len(got.WorkItems) != 0 {
		t.Fatalf("failed request changed the document: %+v", got)
	}

	// inactive service
	if _, err := s.DB.Exec(`UPDATE services SET active=0 WHERE id=?`, cat["REM-02"].ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-02", 1, cat)}, "")
	wantStatus(t, err, 409, "SERVICE_INACTIVE")

	// archived draft
	arch := emptyDraft(t, s, "quotation", c.ID)
	if _, err := s.DB.Exec(`UPDATE documents SET archived_at=? WHERE id=?`, nowISO(), arch.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.AddServicesToDocument(arch.ID, []ServiceSelection{pick("REM-01", 1, cat)}, "")
	wantStatus(t, err, 409, "DOCUMENT_ARCHIVED")

	// issued document
	issued := draft(t, s, "invoice", c.ID, 1000)
	if _, err := s.IssueDocument(issued.ID, ""); err != nil {
		t.Fatal(err)
	}
	_, err = s.AddServicesToDocument(issued.ID, []ServiceSelection{pick("REM-01", 1, cat)}, "")
	wantStatus(t, err, 409, "CANNOT_EDIT_ISSUED")
}

func TestIssueBlocksUnconfirmedFromPriceOnInvoices(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	c := mustClient(t, s)

	inv := emptyDraft(t, s, "invoice", c.ID)
	d, err := s.AddServicesToDocument(inv.ID, []ServiceSelection{pick("ONS-01", 1, cat)}, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.IssueDocument(inv.ID, "")
	wantStatus(t, err, 409, "SERVICE_PRICE_UNCONFIRMED")

	// confirming the price clears the flag (basis 'from' -> 'fixed') and allows issuing
	lines := append([]domain.Line(nil), d.Lines...)
	lines[0].PriceBasis = "fixed"
	lines[0].UnitPriceCents = 50000
	if _, err := s.UpdateDraft(inv.ID, DraftInput{Lines: Opt[[]domain.Line]{Set: true, Val: &lines}}); err != nil {
		t.Fatal(err)
	}
	issued, err := s.IssueDocument(inv.ID, "")
	if err != nil || issued.Number == nil || issued.TotalCents != 50000 {
		t.Fatalf("issue after confirming: %v %+v", err, issued)
	}

	// quotations may be issued with a 'from' price
	q := emptyDraft(t, s, "quotation", c.ID)
	if _, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("ONS-01", 1, cat)}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.IssueDocument(q.ID, ""); err != nil {
		t.Fatalf("quotation with a from price must issue: %v", err)
	}
}

func TestServiceUsageTrackingRanksSelectionsAndIsAppendOnly(t *testing.T) {
	s := newTestService(t)
	cat := importCatalogue(t, s)
	client := mustClient(t, s)
	q := emptyDraft(t, s, "quotation", client.ID)
	if _, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-01", 2, cat), pick("REM-02", 1, cat)}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddServicesToDocument(q.ID, []ServiceSelection{pick("REM-01", 1, cat)}, ""); err != nil {
		t.Fatal(err)
	}
	usage, err := s.ListServiceUsage(8)
	if err != nil {
		t.Fatal(err)
	}
	if len(usage) < 2 || usage[0].ServiceID != cat["REM-01"].ID || usage[0].Count != 2 {
		t.Fatalf("usage ranking = %+v", usage)
	}
	if usage[0].LastUsedAt == "" {
		t.Fatal("usage timestamp missing")
	}
	if _, err := s.DB.Exec("UPDATE service_usage_events SET quantity=99 WHERE service_id=?", cat["REM-01"].ID); err == nil {
		t.Fatal("service usage event update was accepted")
	}
	if _, err := s.DB.Exec("DELETE FROM service_usage_events WHERE service_id=?", cat["REM-01"].ID); err == nil {
		t.Fatal("service usage event deletion was accepted")
	}
}

func TestCatalogueAdministrationPreservesSnapshotsAndAuditsPriceChanges(t *testing.T) {
	s := newTestService(t)
	catalogue := importCatalogue(t, s)
	client := mustClient(t, s)
	service := catalogue["REM-01"]
	quote := emptyDraft(t, s, "quotation", client.ID)
	original, err := s.AddServicesToDocument(quote.ID, []ServiceSelection{pick("REM-01", 1, catalogue)}, "")
	if err != nil {
		t.Fatal(err)
	}
	oldPrice := original.Lines[0].UnitPriceCents

	newPrice := *service.PriceCents + 5000
	input := ServiceUpdateInput{
		Name: service.Name, Category: service.Category, DeliveryMode: service.DeliveryMode,
		PriceBasis: service.PriceBasis, PriceCents: &newPrice, PriceUnit: service.PriceUnit,
		DurationText: service.DurationText, Description: service.Description, Outcome: service.Outcome,
		Exclusions: service.Exclusions, Notes: service.Notes, QuoteRequired: service.QuoteRequired,
		BookingAction: service.BookingAction, SortOrder: service.SortOrder,
	}
	updated, err := s.UpdateCatalogueService(service.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	updatedRetry, err := s.UpdateCatalogueService(service.ID, input)
	if err != nil || updatedRetry.UpdatedAt != updated.UpdatedAt {
		t.Fatalf("identical catalogue update changed timestamp: first=%+v retry=%+v err=%v", updated, updatedRetry, err)
	}
	if updated.PriceCents == nil || *updated.PriceCents != newPrice {
		t.Fatalf("price not updated: %+v", updated)
	}
	stored, err := s.GetDocument(quote.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Lines[0].UnitPriceCents != oldPrice {
		t.Fatalf("existing document snapshot changed from %d to %d", oldPrice, stored.Lines[0].UnitPriceCents)
	}
	var history, audits int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM service_price_history WHERE service_id=? AND price_cents=?", service.ID, newPrice).Scan(&history); err != nil {
		t.Fatal(err)
	}
	if history != 1 {
		t.Fatalf("price history rows=%d, want 1", history)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE target=? AND action='service_catalogue_updated'", service.ID).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	if audits != 1 {
		t.Fatalf("service update audit rows=%d, want 1", audits)
	}

	archived, err := s.SetCatalogueServiceActive(service.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if archived.Active {
		t.Fatal("service remained active after archive")
	}
	if _, err := s.SetCatalogueServiceActive(service.ID, false); err != nil {
		t.Fatal(err)
	}
	var archiveAudits int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM audit_log WHERE target=? AND action='service_archived'", service.ID).Scan(&archiveAudits); err != nil {
		t.Fatal(err)
	}
	if archiveAudits != 1 {
		t.Fatalf("repeated archive wrote %d audit events", archiveAudits)
	}
	activeRows, err := s.ListServices(ServiceFilter{})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range activeRows {
		if row.ID == service.ID {
			t.Fatal("archived service still appears in active picker list")
		}
	}
	restored, err := s.SetCatalogueServiceActive(service.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if !restored.Active {
		t.Fatal("service was not restored")
	}
}

func TestAddServicesToDocumentIdempotency(t *testing.T) {
	s := newTestService(t)
	catalogue := importCatalogue(t, s)
	client := mustClient(t, s)
	doc := emptyDraft(t, s, "quotation", client.ID)
	selections := []ServiceSelection{pick("REM-01", 0, catalogue)}
	first, err := s.AddServicesToDocument(doc.ID, selections, "document-services-retry-001")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Lines) != 1 || len(first.WorkItems) != 1 {
		t.Fatalf("first result lines/work=%d/%d", len(first.Lines), len(first.WorkItems))
	}
	retry, err := s.AddServicesToDocument(doc.ID, selections, "document-services-retry-001")
	if err != nil || len(retry.Lines) != 1 || len(retry.WorkItems) != 1 {
		t.Fatalf("retry lines/work=%d/%d err=%v", len(retry.Lines), len(retry.WorkItems), err)
	}
	var usage, records int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM service_usage_events WHERE document_id=?", doc.ID).Scan(&usage); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM append_operation_idempotency WHERE operation='document_services_add' AND idempotency_key='document-services-retry-001'").Scan(&records); err != nil {
		t.Fatal(err)
	}
	if usage != 1 || records != 1 {
		t.Fatalf("usage/ledger counts=%d/%d", usage, records)
	}
	changed := []ServiceSelection{pick("REM-01", 2, catalogue)}
	if _, err := s.AddServicesToDocument(doc.ID, changed, "document-services-retry-001"); err == nil {
		t.Fatal("changed service selection reused key")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != 409 || ae.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("changed selection error=%v", err)
		}
	}
	if _, err := s.AddServicesToDocument(doc.ID, selections, " bad-key "); err == nil {
		t.Fatal("invalid key accepted")
	} else {
		var ae *AppError
		if !errors.As(err, &ae) || ae.Status != 400 {
			t.Fatalf("invalid key error=%v", err)
		}
	}
}

func TestAddServicesToDocumentLedgerFailureRollsBackDocumentAndUsage(t *testing.T) {
	s := newTestService(t)
	catalogue := importCatalogue(t, s)
	client := mustClient(t, s)
	doc := emptyDraft(t, s, "quotation", client.ID)
	if _, err := s.DB.Exec("CREATE TRIGGER fail_document_services_retry BEFORE INSERT ON append_operation_idempotency WHEN NEW.operation='document_services_add' BEGIN SELECT RAISE(ABORT,'injected ledger failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err := s.AddServicesToDocument(doc.ID, []ServiceSelection{pick("REM-01", 2, catalogue)}, "document-services-rollback-001")
	if err == nil {
		t.Fatal("injected idempotency ledger failure did not fail")
	}
	current, err := s.GetDocument(doc.ID)
	if err != nil {
		t.Fatal(err)
	}
	var usage, records int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM service_usage_events WHERE document_id=?", doc.ID).Scan(&usage); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM append_operation_idempotency WHERE operation='document_services_add'").Scan(&records); err != nil {
		t.Fatal(err)
	}
	if len(current.Lines) != 0 || len(current.WorkItems) != 0 || usage != 0 || records != 0 {
		t.Fatalf("rollback left lines=%d work=%d usage=%d records=%d", len(current.Lines), len(current.WorkItems), usage, records)
	}
}
