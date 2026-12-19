package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"jobcard/internal/domain"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	dir := t.TempDir()
	s, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func str(s string) Opt[string] { return Opt[string]{Set: true, Val: &s} }

func mustClient(t *testing.T, s *Service) domain.Client {
	t.Helper()
	c, err := s.CreateClient(ClientInput{Name: str("Test Client")})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func draft(t *testing.T, s *Service, typ, clientID string, unit int64) domain.Doc {
	t.Helper()
	lines := []domain.Line{{Description: "Item", Qty: 1, UnitPriceCents: unit}}
	d, err := s.CreateDraft(DraftInput{
		Type: str(typ), ClientID: str(clientID), Reference: str("Ref"),
		Lines: Opt[[]domain.Line]{Set: true, Val: &lines},
	})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func wantStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var ae *AppError
	if !errors.As(err, &ae) || ae.Status != status || ae.Code != code {
		t.Fatalf("want %d %s, got %v", status, code, err)
	}
}

func TestDocumentIntakeAndDiagnosticDataPersists(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)

	var in DraftInput
	err := json.Unmarshal([]byte(`{
		"type":"invoice",
		"clientId":"`+c.ID+`",
		"reference":"Laptop",
		"lines":[{"description":"SSD","detail":"1TB NVMe","qty":1,"unitPriceCents":100}],
		"intakeItems":[{"label":"Primary storage","value":"1TB HDD"}],
		"diagnosticSections":[{"title":"Drive health","status":"PASSED","details":"100% health"}],
		"authorization":{
			"technicianSignature":"Tech",
			"technicianDate":"2026-10-12",
			"clientSignature":"Client",
			"clientDate":"2026-10-12"
		}
	}`), &in)
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateDraft(in)
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Lines) != 1 || created.Lines[0].Detail != "1TB NVMe" {
		t.Fatalf("line detail did not persist: %+v", created.Lines)
	}
	createdJSON, err := json.Marshal(created)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Primary storage", "1TB HDD", "Drive health", "100% health", "Tech", "Client", "2026-10-12"} {
		if !strings.Contains(string(createdJSON), want) {
			t.Errorf("created document did not persist %q: %s", want, createdJSON)
		}
	}

	var update DraftInput
	if err := json.Unmarshal([]byte(`{
		"intakeItems":[{"label":"Accessories","value":"Carrying bag"}],
		"diagnosticSections":[{"title":"Resolution","status":"COMPLETE","details":"Tested stable"}],
		"authorization":{"clientSignature":"Approved"}
	}`), &update); err != nil {
		t.Fatal(err)
	}
	updated, err := s.UpdateDraft(created.ID, update)
	if err != nil {
		t.Fatal(err)
	}
	updatedJSON, err := json.Marshal(updated)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Accessories", "Carrying bag", "Resolution", "Tested stable", "Approved"} {
		if !strings.Contains(string(updatedJSON), want) {
			t.Errorf("updated document did not persist %q: %s", want, updatedJSON)
		}
	}
}

func TestIssueDocumentFillsMissingTechnicianSignOff(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	settings, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.Person = "Technician Name"
	if _, err := s.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}

	unfilled := draft(t, s, "jobcard", client.ID, 0)
	issued, err := s.IssueDocument(unfilled.ID, "2026-11-09")
	if err != nil {
		t.Fatal(err)
	}
	if issued.Authorization.TechnicianSignature != "Technician Name" || issued.Authorization.TechnicianDate != "2026-11-09" {
		t.Fatalf("issue should fill missing technician name/date from settings and issue date: %+v", issued.Authorization)
	}

	signature, date := "Manual Technician", "2026-11-07"
	manual, err := s.CreateDraft(DraftInput{
		Type: str("jobcard"), ClientID: str(client.ID), Reference: str("Manual sign-off"),
		Authorization: Opt[domain.Authorization]{Set: true, Val: &domain.Authorization{
			TechnicianSignature: signature,
			TechnicianDate:      date,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	issuedManual, err := s.IssueDocument(manual.ID, "2026-11-10")
	if err != nil {
		t.Fatal(err)
	}
	if issuedManual.Authorization.TechnicianSignature != signature || issuedManual.Authorization.TechnicianDate != date {
		t.Fatalf("issue must preserve manually provided technician sign-off: %+v", issuedManual.Authorization)
	}
}

func TestNumberAlreadyAssignedRejectsActiveDuplicate(t *testing.T) {
	candidate := "INV-2026-003"
	docs := []domain.Doc{
		{ID: "doc-1", Type: "invoice", Number: &candidate, Status: "sent"},
		{ID: "doc-2", Type: "invoice", Status: "cancelled", Number: &[]string{"INV-2026-004"}[0]},
		{ID: "doc-3", Type: "quotation", Number: &[]string{"QUO-2026-003"}[0], Status: "sent"},
	}
	if !numberAlreadyAssigned(docs, "invoice", candidate, "doc-new") {
		t.Fatal("active invoice number should be detected as already assigned")
	}
	if numberAlreadyAssigned(docs, "invoice", candidate, "doc-1") {
		t.Fatal("same document should not self-trigger the active-number conflict guard")
	}
	if numberAlreadyAssigned(docs, "invoice", "INV-2026-004", "doc-new") {
		t.Fatal("cancelled invoice should not count as an active duplicate")
	}
}

func TestDocumentReportColumnsMigrateLegacyDatabase(t *testing.T) {
	dir := t.TempDir()
	s, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	c := mustClient(t, s)
	doc := draft(t, s, "invoice", c.ID, 1000)
	if _, err := s.DB.Exec(`DROP TABLE schema_migrations`); err != nil {
		t.Fatalf("prepare unversioned legacy schema: %v", err)
	}
	for _, column := range []string{"intake_items", "diagnostic_sections", "authorization"} {
		if _, err := s.DB.Exec(`ALTER TABLE documents DROP COLUMN ` + column); err != nil {
			t.Fatalf("prepare legacy schema without %s: %v", column, err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatalf("open legacy database: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	got, err := s.GetDocument(doc.ID)
	if err != nil {
		t.Fatalf("read document after migration: %v", err)
	}
	if len(got.IntakeItems) != 0 || len(got.DiagnosticSections) != 0 || got.Authorization != (domain.Authorization{}) {
		t.Fatalf("legacy report fields should have empty defaults: %+v", got)
	}
}

func TestDocumentReportDecodeErrorsAreReturned(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	doc := draft(t, s, "invoice", c.ID, 1000)
	if _, err := s.DB.Exec(`UPDATE documents SET authorization='{' WHERE id=?`, doc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetDocument(doc.ID); err == nil || !strings.Contains(err.Error(), "decode document authorization") {
		t.Fatalf("want explicit authorization decode error, got %v", err)
	}
}

func TestCreateDraftWithClientRollsBackClientWhenDraftIsInvalid(t *testing.T) {
	s := newTestService(t)
	clientName := "Invalid Draft Client"
	_, err := s.CreateDraftWithClient(
		DraftInput{Type: str("invoice")},
		ClientInput{Name: str(clientName)},
	)
	if err == nil {
		t.Fatal("expected invalid draft error")
	}
	clients, err := s.ListClients()
	if err != nil {
		t.Fatal(err)
	}
	if len(clients) != 0 {
		t.Fatalf("client creation should roll back with invalid draft, got %+v", clients)
	}
}

func TestFindPotentialDuplicateClientsMatchesNamesAndContactDetails(t *testing.T) {
	s := newTestService(t)
	existing, err := s.CreateClient(ClientInput{
		Name:    str("Acme Holdings"),
		Contact: str("Jane Doe"),
		Phone:   str("082 123 4567"),
		Email:   str("accounts@acme.co.za"),
	})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := s.CreateClient(ClientInput{
		Name:    str("Former Client"),
		Contact: str("Alice Smith"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ArchiveClient(archived.ID); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name         string
		input        ClientInput
		wantID       string
		wantReason   string
		wantArchived bool
	}{
		{
			name:       "normalized company name",
			input:      ClientInput{Name: str("  ACME   HOLDINGS ")},
			wantID:     existing.ID,
			wantReason: "name/contact",
		},
		{
			name:       "person contact name",
			input:      ClientInput{Name: str("Jane Doe")},
			wantID:     existing.ID,
			wantReason: "name/contact",
		},
		{
			name:       "formatted phone",
			input:      ClientInput{Name: str("Different Client"), Phone: str("082-123-4567")},
			wantID:     existing.ID,
			wantReason: "phone",
		},
		{
			name:       "case-insensitive email",
			input:      ClientInput{Name: str("Different Client"), Email: str("ACCOUNTS@ACME.CO.ZA")},
			wantID:     existing.ID,
			wantReason: "email",
		},
		{
			name:         "archived client",
			input:        ClientInput{Name: str("alice   smith")},
			wantID:       archived.ID,
			wantReason:   "name/contact",
			wantArchived: true,
		},
		{
			name:  "distinct name does not fuzzy match",
			input: ClientInput{Name: str("Acme Holdings Ltd"), Phone: str("011 555 0199")},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			matches, err := s.FindPotentialDuplicateClients(tt.input)
			if err != nil {
				t.Fatal(err)
			}
			if tt.wantID == "" {
				if len(matches) != 0 {
					t.Fatalf("unexpected duplicate matches: %+v", matches)
				}
				return
			}
			if len(matches) != 1 || matches[0].Client.ID != tt.wantID {
				t.Fatalf("matches = %+v, want client %s", matches, tt.wantID)
			}
			if matches[0].Archived != tt.wantArchived {
				t.Fatalf("archived = %v, want %v", matches[0].Archived, tt.wantArchived)
			}
			if !strings.Contains(strings.Join(matches[0].Reasons, ","), tt.wantReason) {
				t.Fatalf("reasons = %v, want %q", matches[0].Reasons, tt.wantReason)
			}
		})
	}
}

func TestNumberingContinuesAndRestartsPerYear(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	a, _ := s.IssueDocument(draft(t, s, "invoice", c.ID, 1000).ID, "2026-11-08")
	b, _ := s.IssueDocument(draft(t, s, "invoice", c.ID, 1000).ID, "2026-11-09")
	n, _ := s.IssueDocument(draft(t, s, "invoice", c.ID, 1000).ID, "2027-01-02")
	q, _ := s.IssueDocument(draft(t, s, "quotation", c.ID, 1000).ID, "2026-11-08")
	if *a.Number != "INV-2026-001" || *b.Number != "INV-2026-002" || *n.Number != "INV-2027-001" || *q.Number != "QUO-2026-001" {
		t.Fatalf("numbers %s %s %s %s", *a.Number, *b.Number, *n.Number, *q.Number)
	}
	if b.DueDate == nil || *b.DueDate != "2026-11-16" {
		t.Fatalf("due date with default 7 day terms: %v", b.DueDate)
	}
}

func TestClientArchivePreservesDocumentsAndCanBeRestored(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	doc := draft(t, s, "invoice", c.ID, 1000)

	if _, err := s.ArchiveClient(c.ID); err != nil {
		t.Fatal(err)
	}
	active, err := s.ListClients()
	if err != nil || len(active) != 0 {
		t.Fatalf("active clients after archive = %v, %v", active, err)
	}
	archived, err := s.ListArchivedClients()
	if err != nil || len(archived) != 1 || archived[0].ID != c.ID {
		t.Fatalf("archived clients = %v, %v", archived, err)
	}
	if got, err := s.GetDocument(doc.ID); err != nil || got.ClientID != c.ID {
		t.Fatalf("historical document = %+v, %v", got, err)
	}
	if got, err := s.UpdateDraft(doc.ID, DraftInput{Scope: str("Existing draft remains editable")}); err != nil || got.Scope != "Existing draft remains editable" {
		t.Fatalf("edit existing draft for archived client = %+v, %v", got, err)
	}
	_, err = s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(c.ID), Reference: str("New work")})
	wantStatus(t, err, 400, "VALIDATION_FAILED")

	if _, err := s.RestoreClient(c.ID); err != nil {
		t.Fatal(err)
	}
	active, err = s.ListClients()
	if err != nil || len(active) != 1 || active[0].ID != c.ID {
		t.Fatalf("active clients after restore = %v, %v", active, err)
	}
	archived, err = s.ListArchivedClients()
	if err != nil || len(archived) != 0 {
		t.Fatalf("archived clients after restore = %v, %v", archived, err)
	}
}

func TestDraftArchiveRestoreAndDeleteBoundaries(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	doc := draft(t, s, "quotation", c.ID, 1000)

	archived, err := s.ArchiveDraft(doc.ID)
	if err != nil || archived.ArchivedAt == nil {
		t.Fatalf("archive draft = %+v, %v", archived, err)
	}
	archivedRetry, err := s.ArchiveDraft(doc.ID)
	if err != nil || archivedRetry.ArchivedAt == nil || *archivedRetry.ArchivedAt != *archived.ArchivedAt || archivedRetry.UpdatedAt != archived.UpdatedAt {
		t.Fatalf("archive retry changed the existing archive: first=%+v retry=%+v err=%v", archived, archivedRetry, err)
	}
	active, err := s.ListDocuments(DocFilters{})
	if err != nil || len(active) != 0 {
		t.Fatalf("active documents after archive = %v, %v", active, err)
	}
	archivedDocs, err := s.ListArchivedDocuments()
	if err != nil || len(archivedDocs) != 1 || archivedDocs[0].ID != doc.ID {
		t.Fatalf("archived documents = %v, %v", archivedDocs, err)
	}

	restored, err := s.RestoreDraft(doc.ID)
	if err != nil || restored.ArchivedAt != nil {
		t.Fatalf("restore draft = %+v, %v", restored, err)
	}
	restoredRetry, err := s.RestoreDraft(doc.ID)
	if err != nil || restoredRetry.ArchivedAt != nil || restoredRetry.UpdatedAt != restored.UpdatedAt {
		t.Fatalf("restore retry changed the existing restore: first=%+v retry=%+v err=%v", restored, restoredRetry, err)
	}
	if _, err := s.DeleteDraft(doc.ID); err != nil {
		t.Fatalf("delete restored draft: %v", err)
	}
	if _, err := s.GetDocument(doc.ID); err == nil {
		t.Fatal("deleted draft is still retrievable")
	}

	issued := draft(t, s, "quotation", c.ID, 1000)
	if _, err := s.IssueDocument(issued.ID, ""); err != nil {
		t.Fatal(err)
	}
	_, err = s.DeleteDraft(issued.ID)
	wantStatus(t, err, 409, "INVALID_STATE")
}

func TestReplacementQuotationCopiesFieldsAndCancelsSourceOnIssue(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	source := draft(t, s, "quotation", c.ID, 12500)
	source, err := s.UpdateDraft(source.ID, DraftInput{
		Scope:      str("Replace display"),
		Exclusions: str("Data recovery"),
		Turnaround: str("Two days"),
		Notes:      str("Bring charger"),
	})
	if err != nil {
		t.Fatal(err)
	}
	source, err = s.IssueDocument(source.ID, "")
	if err != nil {
		t.Fatal(err)
	}

	replacement, err := s.CreateReplacementQuotation(source.ID)
	if err != nil {
		t.Fatal(err)
	}
	retriedReplacement, err := s.CreateReplacementQuotation(source.ID)
	if err != nil {
		t.Fatalf("replacement retry failed: %v", err)
	}
	if retriedReplacement.ID != replacement.ID {
		t.Fatalf("replacement retry created a second draft: first=%s retry=%s", replacement.ID, retriedReplacement.ID)
	}
	if replacement.Number != nil || replacement.Status != "draft" ||
		replacement.RevisionOfQuotationID == nil || *replacement.RevisionOfQuotationID != source.ID ||
		replacement.ClientID != source.ClientID || replacement.Scope != source.Scope ||
		replacement.TotalCents != source.TotalCents || replacement.Exclusions != source.Exclusions ||
		replacement.Turnaround != source.Turnaround || replacement.Notes != source.Notes {
		t.Fatalf("replacement did not preserve source fields and linkage: %+v", replacement)
	}
	stillOpen, err := s.GetDocument(source.ID)
	if err != nil || stillOpen.Status != "sent" {
		t.Fatalf("source should remain open until replacement is issued: %+v, %v", stillOpen, err)
	}

	issuedReplacement, err := s.IssueDocument(replacement.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	cancelledSource, err := s.GetDocument(source.ID)
	if err != nil || cancelledSource.Status != "cancelled" {
		t.Fatalf("source quotation after replacement issue = %+v, %v", cancelledSource, err)
	}
	if issuedReplacement.Number == nil || issuedReplacement.Status != "sent" {
		t.Fatalf("replacement quotation was not issued: %+v", issuedReplacement)
	}
}

func TestIssuedQuotationRevisionRequiresConfirmationAndPreservesHistory(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	quote := draft(t, s, "quotation", c.ID, 12500)
	quote, err := s.IssueDocument(quote.ID, "")
	if err != nil {
		t.Fatal(err)
	}

	update := DraftInput{Scope: str("Updated scope"), Lines: Opt[[]domain.Line]{
		Set: true, Val: &[]domain.Line{{Description: "Updated work", Qty: 1, UnitPriceCents: 15000}},
	}}
	_, err = s.UpdateIssuedQuotation(quote.ID, update, false)
	wantStatus(t, err, 400, "CONFIRMATION_REQUIRED")

	updated, err := s.UpdateIssuedQuotation(quote.ID, update, true)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Number == nil || *updated.Number != *quote.Number || updated.Status != quote.Status ||
		updated.Scope != "Updated scope" || updated.TotalCents != 15000 {
		t.Fatalf("in-place revision changed immutable issue details or missed updates: %+v", updated)
	}
	revisions, err := s.ListQuotationRevisions(quote.ID)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("revision history = %v, %v", revisions, err)
	}
	if revisions[0].Snapshot.Scope != quote.Scope || revisions[0].Snapshot.TotalCents != quote.TotalCents {
		t.Fatalf("revision snapshot did not preserve the old quotation: %+v", revisions[0].Snapshot)
	}

	invalidUpdate := DraftInput{Lines: Opt[[]domain.Line]{Set: true, Val: &[]domain.Line{{Qty: 0}}}}
	_, err = s.UpdateIssuedQuotation(quote.ID, invalidUpdate, true)
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	revisions, err = s.ListQuotationRevisions(quote.ID)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("failed update must not add revision history: %v, %v", revisions, err)
	}
}

func TestArchivedAtColumnMigratesLegacyDatabase(t *testing.T) {
	dir := t.TempDir()
	s, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	c := mustClient(t, s)
	if _, err := s.DB.Exec(`DROP TABLE schema_migrations`); err != nil {
		t.Fatalf("prepare unversioned legacy schema: %v", err)
	}
	if _, err := s.DB.Exec(`ALTER TABLE clients DROP COLUMN archived_at`); err != nil {
		t.Fatalf("prepare legacy schema: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if clients, err := s.ListClients(); err != nil || len(clients) != 1 || clients[0].ID != c.ID {
		t.Fatalf("legacy clients after migration = %v, %v", clients, err)
	}
	if _, err := s.ArchiveClient(c.ID); err != nil {
		t.Fatalf("archive migrated client: %v", err)
	}
	if clients, err := s.ListArchivedClients(); err != nil || len(clients) != 1 || clients[0].ID != c.ID {
		t.Fatalf("archived clients after migration = %v, %v", clients, err)
	}
}

func TestFollowUpDatePersistsAndLegacyDatabaseMigrates(t *testing.T) {
	dir := t.TempDir()
	s, err := NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	c := mustClient(t, s)
	invoice := draft(t, s, "invoice", c.ID, 0)
	if _, err := s.IssueDocument(invoice.ID, "2026-11-08"); err != nil {
		t.Fatal(err)
	}
	date := "2026-11-09"
	if _, err := s.SetFollowUpDate(invoice.ID, &date); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetDocument(invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FollowUpDate == nil || *got.FollowUpDate != date {
		t.Fatalf("reopened follow-up date = %v, want %s", got.FollowUpDate, date)
	}
	if _, err := s.DB.Exec(`DROP TABLE schema_migrations`); err != nil {
		t.Fatalf("prepare unversioned legacy schema: %v", err)
	}
	if _, err := s.DB.Exec(`ALTER TABLE documents DROP COLUMN follow_up_date`); err != nil {
		t.Fatalf("prepare legacy schema: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = NewService(dir, filepath.Join(dir, "Clients"), func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	got, err = s.GetDocument(invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.FollowUpDate != nil {
		t.Fatalf("legacy document follow-up date = %v, want null", got.FollowUpDate)
	}
}

func TestIssuedDocumentIsImmutableAndIssueRetriesReturnExistingDocument(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	d := draft(t, s, "invoice", c.ID, 1000)
	issued, err := s.IssueDocument(d.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	retryWithSameDate, err := s.IssueDocument(d.ID, "2026-11-08")
	if err != nil {
		t.Fatalf("same-date issue retry failed: %v", err)
	}
	retryWithoutDate, err := s.IssueDocument(d.ID, "")
	if err != nil {
		t.Fatalf("issue retry without an explicit date failed: %v", err)
	}
	if retryWithSameDate.ID != issued.ID || retryWithSameDate.Number == nil || *retryWithSameDate.Number != *issued.Number ||
		retryWithoutDate.ID != issued.ID || retryWithoutDate.Number == nil || *retryWithoutDate.Number != *issued.Number {
		t.Fatalf("issue retry returned a different issued document: issued=%+v same-date=%+v no-date=%+v", issued, retryWithSameDate, retryWithoutDate)
	}
	_, err = s.IssueDocument(d.ID, "2026-11-09")
	wantStatus(t, err, 409, "ALREADY_ISSUED")
	_, err = s.UpdateDraft(d.ID, DraftInput{Scope: str("x")})
	wantStatus(t, err, 409, "CANNOT_EDIT_ISSUED")
}

func TestServerComputesMoney(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	lines := []domain.Line{{Description: "A", Qty: 2, UnitPriceCents: 1999, TotalCents: 1}} // bogus client total ignored
	d, err := s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(c.ID), Reference: str("R"), Lines: Opt[[]domain.Line]{Set: true, Val: &lines}})
	if err != nil || d.TotalCents != 3998 || d.Lines[0].TotalCents != 3998 {
		t.Fatalf("total %v %v", d.TotalCents, err)
	}
}

func TestPaymentRules(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	d := draft(t, s, "invoice", c.ID, 10000)
	_, err := s.AddPayment(d.ID, PaymentInput{Date: "2026-11-08", AmountCents: 100})
	wantStatus(t, err, 409, "INVALID_STATE") // not issued
	s.IssueDocument(d.ID, "")
	_, err = s.AddPayment(d.ID, PaymentInput{Date: "2026-11-08", AmountCents: 0})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.AddPayment(d.ID, PaymentInput{Date: "2026-11-08", AmountCents: -1})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.AddPayment(d.ID, PaymentInput{Date: "2026-02-30", AmountCents: 1})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.AddPayment(d.ID, PaymentInput{Date: "2026-11-08", AmountCents: 10001})
	wantStatus(t, err, 422, "OVERPAYMENT_REJECTED")
	got, _ := s.AddPayment(d.ID, PaymentInput{Date: "2026-11-08", AmountCents: 4000})
	if got.Status != "partially_paid" {
		t.Fatalf("status %s", got.Status)
	}
	got, _ = s.AddPayment(d.ID, PaymentInput{Date: "2026-11-09", AmountCents: 6000})
	if got.Status != "paid" || len(got.Payments) != 2 {
		t.Fatalf("status %s payments %d", got.Status, len(got.Payments))
	}
	q := draft(t, s, "quotation", c.ID, 100)
	_, err = s.AddPayment(q.ID, PaymentInput{Date: "2026-11-08", AmountCents: 1})
	wantStatus(t, err, 400, "INVALID_DOCUMENT_TYPE")
}

func TestStatusTransitionsAndCancel(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	inv := draft(t, s, "invoice", c.ID, 10000)
	s.IssueDocument(inv.ID, "")
	s.AddPayment(inv.ID, PaymentInput{Date: "2026-11-08", AmountCents: 1})
	_, err := s.SetStatus(inv.ID, "cancelled") // has payments
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.SetStatus(inv.ID, "paid")
	wantStatus(t, err, 400, "VALIDATION_FAILED")

	q := draft(t, s, "quotation", c.ID, 100)
	s.IssueDocument(q.ID, "")
	if got, err := s.SetStatus(q.ID, "accepted"); err != nil || got.Status != "accepted" {
		t.Fatalf("accept %v %v", got.Status, err)
	}
	_, err = s.SetStatus(q.ID, "accepted")
	wantStatus(t, err, 400, "VALIDATION_FAILED")
}

func TestConvertQuotation(t *testing.T) {
	s := newTestService(t)
	c := mustClient(t, s)
	q := draft(t, s, "quotation", c.ID, 12000)
	_, err := s.ConvertQuotation(q.ID)
	wantStatus(t, err, 409, "INVALID_STATE") // draft

	lines := []domain.Line{{Description: "E2E conversion service", Qty: 1, UnitPriceCents: 27500, DiscountBasisPoints: 500}}
	documentDiscount := int64(200)
	deposit := int64(5000)
	workItems := []domain.WorkItem{{Title: "Remote diagnostic", Detail: "Completed test work"}}
	intake := []domain.IntakeItem{{Label: "Device", Value: "Laptop"}}
	diagnostics := []domain.DiagnosticSection{{Title: "Health audit", Status: "PASSED", Details: "All checks passed"}}
	authorization := domain.Authorization{TechnicianSignature: "QA Technician", TechnicianDate: "2026-12-19", ClientSignature: "QA Client", ClientDate: "2026-12-19"}
	terms, exclusions, turnaround, notes := "Payment due within 7 days", "No accidental damage", "Same day", "Conversion snapshot acceptance"
	source, err := s.UpdateDraft(q.ID, DraftInput{
		Lines:                       Opt[[]domain.Line]{Set: true, Val: &lines},
		DocumentDiscountBasisPoints: Opt[int64]{Set: true, Val: &documentDiscount},
		DepositCents:                Opt[int64]{Set: true, Val: &deposit},
		WorkItems:                   Opt[[]domain.WorkItem]{Set: true, Val: &workItems},
		IntakeItems:                 Opt[[]domain.IntakeItem]{Set: true, Val: &intake},
		DiagnosticSections:          Opt[[]domain.DiagnosticSection]{Set: true, Val: &diagnostics},
		Authorization:               Opt[domain.Authorization]{Set: true, Val: &authorization},
		Terms:                       Opt[string]{Set: true, Val: &terms},
		Exclusions:                  Opt[string]{Set: true, Val: &exclusions},
		Turnaround:                  Opt[string]{Set: true, Val: &turnaround},
		Notes:                       Opt[string]{Set: true, Val: &notes},
	})
	if err != nil {
		t.Fatal(err)
	}
	if source.SubtotalCents != 27500 || source.DiscountCents != 1898 || source.DocumentDiscountCents != 523 || source.TotalCents != 25602 {
		t.Fatalf("source quotation totals do not match expected discount calculation: %+v", source)
	}
	if _, err := s.IssueDocument(q.ID, ""); err != nil {
		t.Fatal(err)
	}
	inv, err := s.ConvertQuotation(q.ID)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Type != "invoice" || inv.Number != nil || inv.QuotationID == nil || *inv.QuotationID != q.ID || inv.Status != "draft" {
		t.Fatalf("converted invoice identity/state = %+v", inv)
	}
	if inv.SubtotalCents != source.SubtotalCents || inv.TaxCents != source.TaxCents || inv.TotalCents != source.TotalCents ||
		inv.DocumentDiscountBasisPoints != source.DocumentDiscountBasisPoints || inv.DocumentDiscountCents != source.DocumentDiscountCents || inv.DiscountCents != source.DiscountCents {
		t.Fatalf("converted invoice lost financial snapshot: source=%+v invoice=%+v", source, inv)
	}
	if source.DepositCents == nil || *source.DepositCents != 5000 || inv.DepositCents != nil {
		t.Fatalf("quotation-only deposit must not be copied into invoice: source=%v invoice=%v", source.DepositCents, inv.DepositCents)
	}
	if !reflect.DeepEqual(inv.Lines, source.Lines) || !reflect.DeepEqual(inv.WorkItems, source.WorkItems) ||
		!reflect.DeepEqual(inv.IntakeItems, source.IntakeItems) || !reflect.DeepEqual(inv.DiagnosticSections, source.DiagnosticSections) ||
		inv.Authorization != source.Authorization || inv.Terms != source.Terms || inv.Exclusions != source.Exclusions ||
		inv.Turnaround != source.Turnaround || inv.Notes != source.Notes {
		t.Fatalf("converted invoice lost quotation content snapshot: source=%+v invoice=%+v", source, inv)
	}
	if len(inv.Payments) != 0 || inv.IssueDate != nil || inv.DueDate != nil {
		t.Fatalf("converted invoice inherited issued/payment state: %+v", inv)
	}
	after, _ := s.GetDocument(q.ID)
	if after.Status != "converted" {
		t.Fatalf("quotation status %s", after.Status)
	}
	retried, err := s.ConvertQuotation(q.ID)
	if err != nil || retried.ID != inv.ID {
		t.Fatalf("conversion retry did not return the original invoice: first=%s retry=%s err=%v", inv.ID, retried.ID, err)
	}
}

func TestValidation(t *testing.T) {
	s := newTestService(t)
	_, err := s.CreateClient(ClientInput{Name: str("  ")})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str("nope"), Reference: str("R")})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	c := mustClient(t, s)
	empty := draft(t, s, "invoice", c.ID, 100)
	s.UpdateDraft(empty.ID, DraftInput{Lines: Opt[[]domain.Line]{Set: true, Val: &[]domain.Line{}}})
	_, err = s.IssueDocument(empty.ID, "")
	wantStatus(t, err, 400, "VALIDATION_FAILED") // no lines
	_, err = s.IssueDocument(empty.ID, "08/11/2026")
	wantStatus(t, err, 400, "VALIDATION_FAILED") // bad date
}

func TestSeedOnlyIntoEmptyDatabase(t *testing.T) {
	s := newTestService(t)
	seeded, err := s.Seed(filepath.Join("..", "..", "..", "seed", "seed.json"))
	if err != nil || !seeded {
		t.Fatalf("seed %v %v", seeded, err)
	}
	again, err := s.Seed(filepath.Join("..", "..", "..", "seed", "seed.json"))
	if err != nil || again {
		t.Fatalf("second seed must be skipped: %v %v", again, err)
	}
	integrity, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	if len(integrity.Findings) != 0 {
		t.Fatalf("seeded business data contains integrity findings: %+v", integrity.Findings)
	}
	d, err := s.Dashboard(2026)
	if err != nil || len(d.Monthly) != 12 || d.Totals.InvoicedCents <= 0 {
		t.Fatalf("dashboard %+v %v", d.Totals, err)
	}
}

func TestSafeName(t *testing.T) {
	if SafeName(`A/B: "C"?`) != "A_B_ _C__" && SafeName(`A/B: "C"?`) == "" {
		t.Fatal("unexpected")
	}
	if SafeName("  ... ") != "_" || SafeName("Apex Logistics") != "Apex Logistics" {
		t.Fatal("SafeName")
	}
}

func TestSeedResolvesFollowUpDates(t *testing.T) {
	s := newTestService(t)
	if seeded, err := s.Seed(filepath.Join("..", "..", "..", "seed", "seed.json")); err != nil || !seeded {
		t.Fatalf("seed %v %v", seeded, err)
	}
	docs, err := s.AllDocuments()
	if err != nil {
		t.Fatal(err)
	}
	var withDate int
	for _, d := range docs {
		if d.FollowUpDate != nil {
			withDate++
			if len(*d.FollowUpDate) != 10 || (*d.FollowUpDate)[:2] != "20" {
				t.Fatalf("%s: follow-up date not resolved: %q", d.ID, *d.FollowUpDate)
			}
		}
	}
	if withDate == 0 {
		t.Fatal("seed should contain follow-up dates")
	}
	dash, err := s.Dashboard(2026)
	if err != nil || dash.Attention.FollowUpsDue != 1 {
		t.Fatalf("follow-ups due %d (%v), want 1 from the seeded overdue invoice", dash.Attention.FollowUpsDue, err)
	}
}

func TestDocumentLinksMustBelongToTheSameClient(t *testing.T) {
	s := newTestService(t)
	clientA, clientB := mustClient(t, s), mustClient(t, s)
	jobA := draft(t, s, "jobcard", clientA.ID, 10000)
	jobB := draft(t, s, "jobcard", clientB.ID, 10000)
	quoteA := draft(t, s, "quotation", clientA.ID, 10000)
	quoteB := draft(t, s, "quotation", clientB.ID, 10000)
	_, err := s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(clientA.ID), Reference: str("Cross client job"), JobCardID: str(jobB.ID)})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(clientA.ID), Reference: str("Cross client quote"), QuotationID: str(quoteB.ID)})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.CreateDraft(DraftInput{Type: str("jobcard"), ClientID: str(clientA.ID), Reference: str("Nested job card"), JobCardID: str(jobA.ID)})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.CreateDraft(DraftInput{Type: str("quotation"), ClientID: str(clientA.ID), Reference: str("Nested quotation"), QuotationID: str(quoteA.ID)})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	linked, err := s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(clientA.ID), Reference: str("Valid linked invoice"), JobCardID: str(jobA.ID), QuotationID: str(quoteA.ID)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateDraft(linked.ID, DraftInput{ClientID: str(clientB.ID)})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	unchanged, err := s.GetDocument(linked.ID)
	if err != nil || unchanged.ClientID != clientA.ID {
		t.Fatalf("failed relink changed client: %+v, %v", unchanged, err)
	}
	updated, err := s.UpdateDraft(linked.ID, DraftInput{ClientID: str(clientB.ID), JobCardID: str(jobB.ID), QuotationID: str(quoteB.ID)})
	if err != nil {
		t.Fatalf("valid same-client relink rejected: %v", err)
	}
	if updated.ClientID != clientB.ID || updated.JobCardID == nil || *updated.JobCardID != jobB.ID || updated.QuotationID == nil || *updated.QuotationID != quoteB.ID {
		t.Fatalf("updated links do not match client: %+v", updated)
	}
}

func TestReplacementQuotationCannotCrossClientBoundary(t *testing.T) {
	s := newTestService(t)
	clientA, clientB := mustClient(t, s), mustClient(t, s)
	source := draft(t, s, "quotation", clientA.ID, 15000)
	issued, err := s.IssueDocument(source.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := s.CreateReplacementQuotation(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateDraft(replacement.ID, DraftInput{ClientID: str(clientB.ID)})
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.UpdateIssuedQuotation(issued.ID, DraftInput{ClientID: str(clientB.ID)}, true)
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	jobB := draft(t, s, "jobcard", clientB.ID, 10000)
	// Deliberately bypass the new database guard to simulate legacy corruption
	// and verify the service checks still reject conversion/replacement/issue.
	if _, err := s.DB.Exec("DROP TRIGGER documents_validate_relationships_update"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`UPDATE documents SET job_card_id=? WHERE id=?`, jobB.ID, issued.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateReplacementQuotation(issued.ID)
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	_, err = s.ConvertQuotation(issued.ID)
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	if _, err := s.DB.Exec(`UPDATE documents SET job_card_id=NULL WHERE id=?`, issued.ID); err != nil {
		t.Fatal(err)
	}
	// Defend issuance too, in case a legacy or manually altered replacement row bypasses service validation.
	if _, err := s.DB.Exec(`UPDATE documents SET client_id=? WHERE id=?`, clientB.ID, replacement.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.IssueDocument(replacement.ID, "2026-11-08")
	wantStatus(t, err, 409, "INVALID_STATE")
}

func TestNewServiceUsesDurableWALAndForeignKeyPragmas(t *testing.T) {
	s := newTestService(t)
	var journalMode string
	var foreignKeys, busyTimeout, synchronous int
	if err := s.DB.QueryRow("PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("PRAGMA foreign_keys").Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("PRAGMA busy_timeout").Scan(&busyTimeout); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("PRAGMA synchronous").Scan(&synchronous); err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(journalMode, "wal") || foreignKeys != 1 || busyTimeout != 5000 || synchronous != 2 {
		t.Fatalf("SQLite pragmas: journal=%s foreign_keys=%d busy_timeout=%d synchronous=%d; want WAL, 1, 5000, FULL(2)",
			journalMode, foreignKeys, busyTimeout, synchronous)
	}
}

func TestConcurrentDocumentIssuingAcrossServiceInstances(t *testing.T) {
	dir := t.TempDir()
	today := func() string { return "2026-11-08" }
	first, err := NewService(dir, filepath.Join(dir, "Clients"), today)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := NewService(dir, filepath.Join(dir, "Clients"), today)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	client := mustClient(t, first)

	const count = 12
	var wg sync.WaitGroup
	errs := make(chan error, count)
	numbers := make(chan string, count)
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			svc := first
			if i%2 == 1 {
				svc = second
			}
			doc := draft(t, svc, "invoice", client.ID, int64(1000+i))
			issued, err := svc.IssueDocument(doc.ID, "2026-11-08")
			if err != nil {
				errs <- err
				return
			}
			if issued.Number == nil {
				errs <- errors.New("issued invoice has no number")
				return
			}
			numbers <- *issued.Number
		}(i)
	}
	wg.Wait()
	close(errs)
	close(numbers)
	for err := range errs {
		t.Errorf("concurrent issue failed: %v", err)
	}
	seen := map[string]bool{}
	for number := range numbers {
		if seen[number] {
			t.Errorf("duplicate invoice number %s", number)
		}
		seen[number] = true
	}
	if len(seen) != count {
		t.Fatalf("issued %d unique invoices, want %d", len(seen), count)
	}
}

func TestInspectIntegrityReportsLegacyBusinessRelationshipViolations(t *testing.T) {
	s := newTestService(t)
	clientA := mustClient(t, s)
	clientB, err := s.CreateClient(ClientInput{Name: str("Second Test Client")})
	if err != nil {
		t.Fatal(err)
	}
	job := draft(t, s, "jobcard", clientA.ID, 1000)
	quote := draft(t, s, "quotation", clientB.ID, 2000)
	invoice := draft(t, s, "invoice", clientA.ID, 3000)
	sameClientQuote := draft(t, s, "quotation", clientA.ID, 4000)
	duplicateInvoice := draft(t, s, "invoice", clientA.ID, 5000)
	sameClientInvoice := draft(t, s, "invoice", clientA.ID, 6000)
	legacyInvalidType := draft(t, s, "jobcard", clientB.ID, 0)
	legacyNegativeMoney := draft(t, s, "invoice", clientA.ID, 0)

	// Bypass the new document-link guard to simulate corruption from an older
	// application; the integrity scanner must still report the invalid links.
	if _, err := s.DB.Exec("DROP TRIGGER documents_validate_relationships_update"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("DROP TRIGGER documents_prevent_duplicate_quotation_conversion_update"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE documents SET job_card_id=?,quotation_id=?,revision_of_quotation_id=? WHERE id=?",
		quote.ID, quote.ID, quote.ID, invoice.ID); err != nil {
		t.Fatal(err)
	}
	for _, invoiceID := range []string{duplicateInvoice.ID, sameClientInvoice.ID} {
		if _, err := s.DB.Exec("UPDATE documents SET quotation_id=? WHERE id=?", sameClientQuote.ID, invoiceID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.Exec("DROP TRIGGER clients_validate_name_update"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE clients SET name='  ' WHERE id=?", clientB.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("DROP TRIGGER documents_validate_type_update"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE documents SET type='legacy-type' WHERE id=?", legacyInvalidType.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("DROP TRIGGER documents_validate_money_update"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE documents SET total_cents=-100 WHERE id=?", legacyNegativeMoney.ID); err != nil {
		t.Fatal(err)
	}
	// Simulate a record written by an older application before payment
	// integrity triggers existed. The integrity scanner must still detect it.
	if _, err := s.DB.Exec("DROP TRIGGER payments_validate_insert"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO payments(id,document_id,date,amount_cents,method,reference) VALUES('legacy-payment',?,'2026-11-08',100,'cash','')", quote.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("PRAGMA foreign_keys=OFF"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE documents SET client_id='missing-client' WHERE id=?", job.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("PRAGMA foreign_keys=ON"); err != nil {
		t.Fatal(err)
	}

	report, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, finding := range report.Findings {
		found[finding.Code] = true
	}
	for _, code := range []string{
		"SQLITE_FOREIGN_KEY_VIOLATION",
		"CLIENT_NAME_INVALID",
		"DOCUMENT_TYPE_INVALID",
		"DOCUMENT_MONEY_INVALID",
		"JOB_CARD_LINK_INVALID",
		"QUOTATION_LINK_INVALID",
		"QUOTATION_CONVERSION_DUPLICATE",
		"REVISION_LINK_INVALID",
		"PAYMENT_DOCUMENT_TYPE_INVALID",
	} {
		if !found[code] {
			t.Errorf("integrity report missing %s: %+v", code, report.Findings)
		}
	}
}

func TestInspectIntegrityReportsLegacyStockAndServiceCatalogueViolations(t *testing.T) {
	dataDir := t.TempDir()
	s, err := NewService(dataDir, filepath.Join(dataDir, "Clients"), func() string { return "2026-12-17" })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.DB.SetMaxOpenConns(1)
	if _, err := s.DB.Exec("PRAGMA ignore_check_constraints=ON"); err != nil {
		t.Fatal(err)
	}
	for _, trigger := range []string{"stock_intakes_validate_domain_insert", "stock_intakes_validate_domain_update", "stock_items_validate_domain_insert", "stock_items_validate_domain_update", "service_categories_validate_insert", "service_categories_validate_update", "services_validate_insert", "services_validate_update", "service_price_history_validate_insert", "service_price_history_validate_update"} {
		if _, err := s.DB.Exec("DROP TRIGGER " + trigger); err != nil {
			t.Fatalf("drop %s to simulate a legacy writer: %v", trigger, err)
		}
	}
	if _, err := s.DB.Exec("INSERT INTO stock_intakes(id,source,supplier,couriered,courier_cost_cents,created_at) VALUES('legacy-intake','legacy-source','',0,0,'2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO stock_items(id,intake_id,description,quantity_received,unit_cost_cents,markup_percent,courier_allocated_cents) VALUES('legacy-stock-item','legacy-intake',' ',0,0,99,0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO service_categories(key,label) VALUES('legacy-category',' ')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO services(id,code,name,category,delivery_mode,price_basis,price_cents,price_unit,quote_required,booking_action,active,created_at,updated_at) VALUES('legacy-service','',' ','legacy-category','bad','bad',-1,'bad',2,'bad',2,'2026-12-17T00:00:00Z','2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO service_price_history(id,service_id,price_basis,price_cents,changed_at) VALUES('legacy-price-history','legacy-service','bad',-1,'2026-12-17T00:00:00Z')"); err != nil {
		t.Fatal(err)
	}
	report, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, finding := range report.Findings {
		found[finding.Code] = true
	}
	for _, code := range []string{"STOCK_INTAKE_INVALID", "STOCK_ITEM_INVALID", "SERVICE_CATEGORY_INVALID", "SERVICE_INVALID", "SERVICE_PRICE_HISTORY_INVALID"} {
		if !found[code] {
			t.Errorf("integrity scan did not report %s: %+v", code, report.Findings)
		}
	}
}

func TestInspectIntegrityReportsLegacyAppendOnlyRecordViolations(t *testing.T) {
	dataDir := t.TempDir()
	s, err := NewService(dataDir, filepath.Join(dataDir, "Clients"), func() string { return "2026-12-17" })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.DB.SetMaxOpenConns(1)
	client := mustClient(t, s)
	doc := draft(t, s, "quotation", client.ID, 1000)
	if _, err := s.DB.Exec("PRAGMA ignore_check_constraints=ON"); err != nil {
		t.Fatal(err)
	}
	for _, trigger := range []string{
		"audit_log_validate_insert",
		"document_revisions_validate_insert",
		"action_approvals_validate_insert",
		"action_approval_reconciliations_validate_insert",
		"document_creation_idempotency_validate_insert",
		"client_creation_idempotency_validate_insert",
		"quotation_revision_idempotency_validate_insert",
		"contract_creation_idempotency_validate_insert",
		"contract_creation_idempotency_prevent_update",
		"contract_creation_idempotency_prevent_delete",
		"settings_validate_insert",
		"settings_validate_update",
		"schema_migrations_prevent_update",
	} {
		if _, err := s.DB.Exec("DROP TRIGGER " + trigger); err != nil {
			t.Fatalf("drop %s to simulate a legacy writer: %v", trigger, err)
		}
	}
	if _, err := s.DB.Exec("INSERT INTO audit_log(ts,source,action) VALUES('','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO document_revisions(id,document_id,recorded_at,snapshot) VALUES('legacy-revision',?,'','')", doc.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO action_approvals(id,action,target_id,summary,payload,target_hash,target_snapshot,status,created_at,expires_at) VALUES('legacy-approval','legacy-action','legacy-target','Legacy approval','{}','','{}','pending','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO action_approval_reconciliations(approval_id,outcome,explanation,reconciled_at,operator_origin) VALUES('legacy-approval','confirmed_executed','','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO document_creation_idempotency(idempotency_key,request_fingerprint,document_id,created_at) VALUES('','','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO client_creation_idempotency(idempotency_key,request_fingerprint,client_id,created_at) VALUES('','','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO quotation_revision_idempotency(idempotency_key,request_fingerprint,document_id,result_snapshot,created_at) VALUES('','','','','')"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO settings(id,json) VALUES(1,'not-json') ON CONFLICT(id) DO UPDATE SET json=excluded.json"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE schema_migrations SET name='' WHERE version=1"); err != nil {
		t.Fatal(err)
	}

	report, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, finding := range report.Findings {
		found[finding.Code] = true
	}
	for _, code := range []string{
		"AUDIT_LOG_INVALID",
		"DOCUMENT_REVISION_INVALID",
		"ACTION_APPROVAL_INVALID",
		"ACTION_APPROVAL_RECONCILIATION_INVALID",
		"DOCUMENT_IDEMPOTENCY_INVALID",
		"CLIENT_IDEMPOTENCY_INVALID",
		"QUOTATION_REVISION_IDEMPOTENCY_INVALID",
		"SETTINGS_JSON_INVALID",
		"SCHEMA_MIGRATION_LEDGER_INVALID",
	} {
		if !found[code] {
			t.Errorf("integrity scan did not report %s: %+v", code, report.Findings)
		}
	}
}

func TestInspectIntegrityReturnsNoFindingsForValidDatabase(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	job := draft(t, s, "jobcard", client.ID, 1000)
	quote, err := s.CreateDraft(DraftInput{Type: str("quotation"), ClientID: str(client.ID), Reference: str("Quote"), JobCardID: str(job.ID)})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(client.ID), Reference: str("Invoice"), QuotationID: str(quote.ID)})
	if err != nil {
		t.Fatal(err)
	}

	report, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Findings) != 0 {
		t.Fatalf("valid database has findings: %+v", report.Findings)
	}
}

func TestInspectIntegrityReportsStockLinkAndOverAllocationViolations(t *testing.T) {
	s := newTestService(t)
	clientA := mustClient(t, s)
	clientB, err := s.CreateClient(ClientInput{Name: str("Stock Test Client B")})
	if err != nil {
		t.Fatal(err)
	}
	items, err := s.CreateStockIntake(StockIntakeInput{
		Source: "purchase", Supplier: "Test Supplier",
		Items: []StockIntakeLineInput{{Description: "SSD", Quantity: 2, UnitCostCents: 1000, MarkupPercent: 8}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("stock items = %d, want 1", len(items))
	}
	allocation, err := s.AllocateStock(items[0].ID, clientA.ID, 1)
	if err != nil {
		t.Fatal(err)
	}
	otherInvoice := draft(t, s, "invoice", clientB.ID, 2000)
	// Deliberately bypass the new database guards to simulate legacy/manual
	// corruption that the integrity scanner must still detect.
	for _, trigger := range []string{"stock_invoice_links_validate_update", "stock_allocations_immutable_update"} {
		if _, err := s.DB.Exec("DROP TRIGGER " + trigger); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB.Exec("UPDATE stock_invoice_links SET invoice_id=? WHERE client_id=?", otherInvoice.ID, clientA.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE stock_allocations SET client_id=?,quantity=3 WHERE invoice_id=?", clientB.ID, allocation.Document.ID); err != nil {
		t.Fatal(err)
	}

	report, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, finding := range report.Findings {
		found[finding.Code] = true
	}
	for _, code := range []string{"STOCK_INVOICE_LINK_INVALID", "STOCK_ALLOCATION_INVOICE_INVALID", "STOCK_ALLOCATION_EXCEEDS_INTAKE"} {
		if !found[code] {
			t.Errorf("integrity report missing %s: %+v", code, report.Findings)
		}
	}
}

// TestAddPaymentRollsBackPaymentInsertWhenInvoiceUpdateFails proves the
// payment row and invoice status are one atomic business operation.
func TestAddPaymentRollsBackPaymentInsertWhenInvoiceUpdateFails(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 10000)
	issued, err := s.IssueDocument(invoice.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_invoice_payment_status
		BEFORE UPDATE ON documents WHEN OLD.id = '` + issued.ID + `'
		BEGIN SELECT RAISE(ABORT, 'forced invoice update failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPayment(issued.ID, PaymentInput{Date: "2026-11-08", AmountCents: 2500, Method: "EFT"}); err == nil {
		t.Fatal("expected invoice update failure")
	}
	var paymentCount int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM payments WHERE document_id=?`, issued.ID).Scan(&paymentCount); err != nil {
		t.Fatal(err)
	}
	if paymentCount != 0 {
		t.Fatalf("payment insert survived failed invoice update: count=%d", paymentCount)
	}
	after, err := s.GetDocument(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != "sent" || len(after.Payments) != 0 || after.TotalCents != issued.TotalCents {
		t.Fatalf("invoice changed despite rolled-back payment: status=%q payments=%d total=%d", after.Status, len(after.Payments), after.TotalCents)
	}
}

// TestConvertQuotationRollsBackInvoiceWhenSourceUpdateFails proves the
// invoice insert and source quotation transition commit or roll back together.
func TestConvertQuotationRollsBackInvoiceWhenSourceUpdateFails(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	quotation := draft(t, s, "quotation", client.ID, 10000)
	issued, err := s.IssueDocument(quotation.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_source_quotation_conversion
		BEFORE UPDATE ON documents WHEN OLD.id = '` + issued.ID + `'
		BEGIN SELECT RAISE(ABORT, 'forced quotation update failure'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConvertQuotation(issued.ID); err == nil {
		t.Fatal("expected source quotation update failure")
	}
	var linkedInvoices int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM documents WHERE type='invoice' AND quotation_id=?`, issued.ID).Scan(&linkedInvoices); err != nil {
		t.Fatal(err)
	}
	if linkedInvoices != 0 {
		t.Fatalf("invoice insert survived failed quotation update: count=%d", linkedInvoices)
	}
	after, err := s.GetDocument(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.Status != "sent" || after.Number == nil || *after.Number != *issued.Number {
		t.Fatalf("quotation changed despite rolled-back conversion: status=%q number=%v", after.Status, after.Number)
	}
}

func snapshotSQLiteTable(t *testing.T, db *sql.DB, table string) string {
	t.Helper()
	rows, err := db.Query("SELECT * FROM " + table + " ORDER BY rowid")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	all := make([][]any, 0)
	for rows.Next() {
		values := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range values {
			dest[i] = &values[i]
		}
		if err := rows.Scan(dest...); err != nil {
			t.Fatal(err)
		}
		for i, value := range values {
			if bytes, ok := value.([]byte); ok {
				values[i] = string(bytes)
			}
		}
		all = append(all, values)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(all)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestReplacementQuotationIssueRollsBackWhenSourceCancellationFails(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	source := draft(t, s, "quotation", client.ID, 12500)
	issuedSource, err := s.IssueDocument(source.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	replacement, err := s.CreateReplacementQuotation(issuedSource.ID)
	if err != nil {
		t.Fatal(err)
	}
	beforeDocuments := snapshotSQLiteTable(t, s.DB, "documents")
	beforeRevisions := snapshotSQLiteTable(t, s.DB, "document_revisions")
	beforeAudit := snapshotSQLiteTable(t, s.DB, "audit_log")
	trigger := "CREATE TRIGGER fail_replacement_source_cancel BEFORE UPDATE ON documents WHEN OLD.id='" + issuedSource.ID + "' BEGIN SELECT RAISE(ABORT, 'forced source cancellation failure'); END"
	if _, err := s.DB.Exec(trigger); err != nil {
		t.Fatal(err)
	}
	if _, err := s.IssueDocument(replacement.ID, "2026-11-09"); err == nil {
		t.Fatal("expected source cancellation failure")
	}
	if got := snapshotSQLiteTable(t, s.DB, "documents"); got != beforeDocuments {
		t.Fatalf("replacement issue/source cancellation failure changed documents: before=%s after=%s", beforeDocuments, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "document_revisions"); got != beforeRevisions {
		t.Fatalf("replacement issue failure changed document history: before=%s after=%s", beforeRevisions, got)
	}
	if got := snapshotSQLiteTable(t, s.DB, "audit_log"); got != beforeAudit {
		t.Fatalf("replacement issue failure changed audit history: before=%s after=%s", beforeAudit, got)
	}
	unchangedReplacement, err := s.GetDocument(replacement.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchangedReplacement.Number != nil || unchangedReplacement.Status != "draft" {
		t.Fatalf("replacement was partially issued: %+v", unchangedReplacement)
	}
	unchangedSource, err := s.GetDocument(issuedSource.ID)
	if err != nil {
		t.Fatal(err)
	}
	if unchangedSource.Number == nil || *unchangedSource.Number != *issuedSource.Number || unchangedSource.Status != "sent" {
		t.Fatalf("source quotation changed despite rollback: %+v", unchangedSource)
	}
}

func TestPaymentIntegrityTriggersRejectInvalidAndImmutableWrites(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 10000)

	insertPayment := func(id, documentID string, amount int64) error {
		_, err := s.DB.Exec(
			"INSERT INTO payments(id,document_id,date,amount_cents,method,reference) VALUES(?,?,?,?,?,?)",
			id, documentID, "2026-11-08", amount, "EFT", "DIRECT-SQL",
		)
		return err
	}

	if err := insertPayment("unissued-payment", invoice.ID, 100); err == nil {
		t.Fatal("database accepted payment for an unissued invoice")
	}
	issued, err := s.IssueDocument(invoice.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	if err := insertPayment("zero-payment", issued.ID, 0); err == nil {
		t.Fatal("database accepted a zero-value payment")
	}
	if _, err := s.AddPayment(issued.ID, PaymentInput{Date: "2026-11-08", AmountCents: 6000, Method: "EFT"}); err != nil {
		t.Fatalf("valid payment rejected by database trigger: %v", err)
	}
	if err := insertPayment("overpayment", issued.ID, 5000); err == nil {
		t.Fatal("database accepted a payment exceeding the outstanding balance")
	}

	var paymentID string
	if err := s.DB.QueryRow("SELECT id FROM payments WHERE document_id=?", issued.ID).Scan(&paymentID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE payments SET amount_cents=7000 WHERE id=?", paymentID); err == nil {
		t.Fatal("database allowed a recorded payment to be modified")
	}
	if _, err := s.DB.Exec("DELETE FROM payments WHERE id=?", paymentID); err == nil {
		t.Fatal("database allowed a recorded payment to be deleted")
	}

	quotation := draft(t, s, "quotation", client.ID, 1000)
	issuedQuotation, err := s.IssueDocument(quotation.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	if err := insertPayment("quotation-payment", issuedQuotation.ID, 100); err == nil {
		t.Fatal("database accepted a payment against a quotation")
	}

	got, err := s.GetDocument(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "partially_paid" || len(got.Payments) != 1 || got.Payments[0].AmountCents != 6000 {
		t.Fatalf("invalid direct writes changed invoice/payment state: %+v", got)
	}
}

func TestAddPaymentIdempotencyReplaysAndRejectsKeyReuse(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 10000)
	issued, err := s.IssueDocument(invoice.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	input := PaymentInput{
		Date: "2026-11-08", AmountCents: 3000, Method: "EFT",
		Reference: "IDEMPOTENT-001", IdempotencyKey: "payment-request-001",
	}
	first, err := s.AddPayment(issued.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	replayed, err := s.AddPayment(issued.ID, input)
	if err != nil {
		t.Fatalf("identical retry was not accepted: %v", err)
	}
	if len(first.Payments) != 1 || len(replayed.Payments) != 1 || replayed.Payments[0].ID != first.Payments[0].ID {
		t.Fatalf("idempotent retry created another payment: first=%+v replay=%+v", first.Payments, replayed.Payments)
	}

	changed := input
	changed.AmountCents = 4000
	if _, err := s.AddPayment(issued.ID, changed); err == nil {
		t.Fatal("reusing an idempotency key with a different amount was accepted")
	} else {
		var appError *AppError
		if !errors.As(err, &appError) || appError.Status != http.StatusConflict || appError.Code != "IDEMPOTENCY_KEY_REUSED" {
			t.Fatalf("key reuse error = %v, want IDEMPOTENCY_KEY_REUSED conflict", err)
		}
	}

	otherInvoice := draft(t, s, "invoice", client.ID, 5000)
	otherIssued, err := s.IssueDocument(otherInvoice.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddPayment(otherIssued.ID, input); err == nil {
		t.Fatal("reusing an idempotency key for another invoice was accepted")
	}

	invalidKey := input
	invalidKey.IdempotencyKey = "bad key"
	if _, err := s.AddPayment(issued.ID, invalidKey); err == nil {
		t.Fatal("invalid idempotency key was accepted")
	}
	invalidKey.IdempotencyKey = "        "
	if _, err := s.AddPayment(issued.ID, invalidKey); err == nil {
		t.Fatal("whitespace-only idempotency key was silently treated as absent")
	}
}

func TestConcurrentAddPaymentWithSameIdempotencyKeyCreatesOnePayment(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 10000)
	issued, err := s.IssueDocument(invoice.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	input := PaymentInput{
		Date: "2026-11-08", AmountCents: 3000, Method: "EFT",
		Reference: "CONCURRENT-IDEMPOTENCY", IdempotencyKey: "payment-concurrent-001",
	}

	start := make(chan struct{})
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := s.AddPayment(issued.ID, input)
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.GetDocument(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Payments) != 1 || got.Payments[0].Reference != input.Reference || got.Status != "partially_paid" {
		t.Fatalf("concurrent retry created duplicate or inconsistent payment: %+v", got)
	}
}

func TestAddPaymentIdempotencySurvivesServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.CreateClient(ClientInput{Name: str("Restart Idempotency Client")})
	if err != nil {
		t.Fatal(err)
	}
	invoice := draft(t, s, "invoice", client.ID, 10000)
	issued, err := s.IssueDocument(invoice.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	input := PaymentInput{
		Date: "2026-11-08", AmountCents: 2500, Method: "EFT",
		Reference: "RESTART-RETRY", IdempotencyKey: "payment-restart-001",
	}
	if _, err := s.AddPayment(issued.ID, input); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replayed, err := reopened.AddPayment(issued.ID, input)
	if err != nil {
		t.Fatalf("retry after application restart failed: %v", err)
	}
	if len(replayed.Payments) != 1 || replayed.Payments[0].Reference != input.Reference {
		t.Fatalf("idempotency key did not survive restart: %+v", replayed.Payments)
	}
}

func TestDocumentRelationshipTriggersRejectInvalidLinksAndProtectReferences(t *testing.T) {
	s := newTestService(t)
	clientA := mustClient(t, s)
	clientB := mustClient(t, s)
	jobA := draft(t, s, "jobcard", clientA.ID, 1000)
	quoteA := draft(t, s, "quotation", clientA.ID, 1000)
	quoteBPrevious := draft(t, s, "quotation", clientB.ID, 1000)
	quoteB := draft(t, s, "quotation", clientB.ID, 1000)
	invoiceA := draft(t, s, "invoice", clientA.ID, 1000)

	if _, err := s.DB.Exec("UPDATE documents SET job_card_id=?,quotation_id=? WHERE id=?", jobA.ID, quoteA.ID, invoiceA.ID); err != nil {
		t.Fatalf("valid invoice links were rejected: %v", err)
	}
	if _, err := s.DB.Exec("UPDATE documents SET revision_of_quotation_id=? WHERE id=?", quoteBPrevious.ID, quoteB.ID); err != nil {
		t.Fatalf("valid same-client quotation revision was rejected: %v", err)
	}

	assertRejected := func(name, query string, args ...any) {
		t.Helper()
		if _, err := s.DB.Exec(query, args...); err == nil {
			t.Errorf("%s: database accepted invalid relationship change", name)
		}
	}
	assertRejected("job card link points to quotation", "UPDATE documents SET job_card_id=? WHERE id=?", quoteA.ID, invoiceA.ID)
	assertRejected("invoice quotation belongs to another client", "UPDATE documents SET quotation_id=? WHERE id=?", quoteB.ID, invoiceA.ID)
	assertRejected("quotation revision points to jobcard", "UPDATE documents SET revision_of_quotation_id=? WHERE id=?", jobA.ID, quoteA.ID)
	assertRejected("quotation revision belongs to another client", "UPDATE documents SET revision_of_quotation_id=? WHERE id=?", quoteB.ID, quoteA.ID)
	assertRejected("quotation cannot revise itself", "UPDATE documents SET revision_of_quotation_id=? WHERE id=?", quoteA.ID, quoteA.ID)
	assertRejected("linked job card client reassignment", "UPDATE documents SET client_id=? WHERE id=?", clientB.ID, jobA.ID)
	assertRejected("linked quotation type change", "UPDATE documents SET type='invoice' WHERE id=?", quoteA.ID)
	assertRejected("delete linked job card", "DELETE FROM documents WHERE id=?", jobA.ID)
	assertRejected("delete linked quotation", "DELETE FROM documents WHERE id=?", quoteA.ID)

	_, err := s.DB.Exec(`INSERT INTO documents(id,type,client_id,job_card_id,reference,status,created_at,updated_at)
		VALUES('invalid-linked-document','invoice',?,?, '','draft','2026-11-08T00:00:00Z','2026-11-08T00:00:00Z')`,
		clientA.ID, quoteA.ID)
	if err == nil {
		t.Fatal("inserted invoice with a quotation as its job card")
	}

	invoice, err := s.GetDocument(invoiceA.ID)
	if err != nil {
		t.Fatal(err)
	}
	if invoice.JobCardID == nil || *invoice.JobCardID != jobA.ID || invoice.QuotationID == nil || *invoice.QuotationID != quoteA.ID {
		t.Fatalf("rejected relationship changes altered valid invoice links: %+v", invoice)
	}
	quote, err := s.GetDocument(quoteB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if quote.RevisionOfQuotationID == nil || *quote.RevisionOfQuotationID != quoteBPrevious.ID {
		t.Fatalf("rejected relationship changes altered valid revision link: %+v", quote)
	}
}

func TestIssueDocumentRollsBackNumberAndStatusWhenUpdateFails(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	invoice := draft(t, s, "invoice", client.ID, 5000)
	if _, err := s.DB.Exec(`CREATE TRIGGER fail_issue_document_update
		BEFORE UPDATE OF number ON documents
		WHEN OLD.id='` + invoice.ID + `'
		BEGIN SELECT RAISE(ABORT, 'injected issue update failure'); END`); err != nil {
		t.Fatal(err)
	}

	if _, err := s.IssueDocument(invoice.ID, "2026-11-08"); err == nil {
		t.Fatal("issue unexpectedly succeeded despite injected update failure")
	}
	stillDraft, err := s.GetDocument(invoice.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stillDraft.Number != nil || stillDraft.Status != "draft" || stillDraft.IssueDate != nil {
		t.Fatalf("failed issue left a partially issued document: %+v", stillDraft)
	}
	var numbered int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE type='invoice' AND number IS NOT NULL").Scan(&numbered); err != nil {
		t.Fatal(err)
	}
	if numbered != 0 {
		t.Fatalf("failed issue consumed an invoice number: count=%d", numbered)
	}

	if _, err := s.DB.Exec("DROP TRIGGER fail_issue_document_update"); err != nil {
		t.Fatal(err)
	}
	issued, err := s.IssueDocument(invoice.ID, "2026-11-08")
	if err != nil {
		t.Fatalf("issue after removing failure injection: %v", err)
	}
	if issued.Number == nil || *issued.Number != "INV-2026-001" || issued.Status != "sent" {
		t.Fatalf("failed issue consumed a number or changed state: %+v", issued)
	}
}

func TestReplacementQuotationRetryReturnsExistingDraftAndTriggerBlocksDuplicates(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	source := draft(t, s, "quotation", client.ID, 12000)
	issued, err := s.IssueDocument(source.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.CreateReplacementQuotation(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := s.CreateReplacementQuotation(issued.ID)
	if err != nil {
		t.Fatalf("replacement retry failed: %v", err)
	}
	if retry.ID != first.ID {
		t.Fatalf("replacement retry created a second draft: first=%s retry=%s", first.ID, retry.ID)
	}

	_, err = s.DB.Exec(`INSERT INTO documents(id,type,client_id,revision_of_quotation_id,reference,status,created_at,updated_at)
		VALUES('duplicate-active-replacement','quotation',?,?,'','draft','2026-11-08T00:00:00Z','2026-11-08T00:00:00Z')`,
		client.ID, issued.ID)
	if err == nil {
		t.Fatal("database accepted a second active replacement quotation for the same source")
	}
	var activeReplacements int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE revision_of_quotation_id=? AND number IS NULL AND archived_at IS NULL AND status='draft'", issued.ID).Scan(&activeReplacements); err != nil {
		t.Fatal(err)
	}
	if activeReplacements != 1 {
		t.Fatalf("active replacement count = %d, want 1", activeReplacements)
	}
}

func TestConcurrentReplacementQuotationRetriesReturnSingleDraft(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	source := draft(t, s, "quotation", client.ID, 18000)
	issued, err := s.IssueDocument(source.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan domain.Doc, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			replacement, err := s.CreateReplacementQuotation(issued.ID)
			if err != nil {
				errs <- err
				return
			}
			results <- replacement
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent replacement retry failed: %v", err)
	}

	var replacementID string
	for replacement := range results {
		if replacementID == "" {
			replacementID = replacement.ID
		} else if replacement.ID != replacementID {
			t.Fatalf("concurrent retries returned different drafts: %s and %s", replacementID, replacement.ID)
		}
	}
	if replacementID == "" {
		t.Fatal("concurrent requests returned no replacement")
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE revision_of_quotation_id=? AND number IS NULL AND archived_at IS NULL AND status='draft'", issued.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("active replacement count = %d, want 1", count)
	}
}

func TestConcurrentQuotationConversionRetriesReturnSingleInvoiceAndTriggerBlocksDuplicates(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	quotation := draft(t, s, "quotation", client.ID, 18000)
	issued, err := s.IssueDocument(quotation.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}

	start := make(chan struct{})
	results := make(chan domain.Doc, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			invoice, err := s.ConvertQuotation(issued.ID)
			if err != nil {
				errs <- err
				return
			}
			results <- invoice
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent conversion retry failed: %v", err)
	}

	var invoiceID string
	for invoice := range results {
		if invoiceID == "" {
			invoiceID = invoice.ID
		} else if invoice.ID != invoiceID {
			t.Fatalf("concurrent conversion retries returned different invoices: %s and %s", invoiceID, invoice.ID)
		}
	}
	if invoiceID == "" {
		t.Fatal("concurrent conversion returned no invoice")
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE type='invoice' AND quotation_id=?", issued.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("converted invoice count = %d, want 1", count)
	}

	quotationID := issued.ID
	duplicate := domain.Doc{
		ID: "duplicate-converted-invoice", Type: "invoice", ClientID: client.ID, QuotationID: &quotationID,
		Reference: "Direct SQL duplicate", Status: "draft", WorkItems: []domain.WorkItem{}, Lines: []domain.Line{},
		IntakeItems: []domain.IntakeItem{}, DiagnosticSections: []domain.DiagnosticSection{},
		CreatedAt: "2026-11-08T00:00:00Z", UpdatedAt: "2026-11-08T00:00:00Z",
	}
	if err := insertDoc(s.DB, &duplicate); err == nil {
		t.Fatal("database accepted a second invoice linked to the same converted quotation")
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE type='invoice' AND quotation_id=?", issued.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("direct SQL duplicate changed linked invoice count: %d", count)
	}

	otherQuotation := draft(t, s, "quotation", client.ID, 7000)
	otherIssued, err := s.IssueDocument(otherQuotation.ID, "2026-11-09")
	if err != nil {
		t.Fatal(err)
	}
	otherInvoice, err := s.CreateDraft(DraftInput{
		Type: str("invoice"), ClientID: str(client.ID), Reference: str("Invoice linked to another quotation"),
		QuotationID: Opt[string]{Set: true, Val: &otherIssued.ID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("UPDATE documents SET quotation_id=? WHERE id=?", issued.ID, otherInvoice.ID); err == nil {
		t.Fatal("database accepted updating an invoice to a quotation that already has a converted invoice")
	}
	var retainedQuotationID string
	if err := s.DB.QueryRow("SELECT quotation_id FROM documents WHERE id=?", otherInvoice.ID).Scan(&retainedQuotationID); err != nil {
		t.Fatal(err)
	}
	if retainedQuotationID != otherIssued.ID {
		t.Fatalf("rejected duplicate update changed existing invoice link: got %s want %s", retainedQuotationID, otherIssued.ID)
	}
}

func TestQuotationConversionRetrySurvivesServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.CreateClient(ClientInput{Name: str("Conversion Restart Client")})
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	quotation := draft(t, s, "quotation", client.ID, 9000)
	issued, err := s.IssueDocument(quotation.ID, "2026-11-08")
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	first, err := s.ConvertQuotation(issued.ID)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	retried, err := reopened.ConvertQuotation(issued.ID)
	if err != nil {
		t.Fatalf("conversion retry after restart failed: %v", err)
	}
	if retried.ID != first.ID || retried.QuotationID == nil || *retried.QuotationID != issued.ID {
		t.Fatalf("conversion retry after restart returned a different invoice: first=%+v retry=%+v", first, retried)
	}
}

func TestIssueDocumentRetryAfterRestartAndConcurrentRequestsReturnSameNumber(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.CreateClient(ClientInput{Name: str("Issue Retry Client")})
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	invoice := draft(t, s, "invoice", client.ID, 12000)
	issued, err := s.IssueDocument(invoice.ID, "2026-11-08")
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()

	start := make(chan struct{})
	results := make(chan domain.Doc, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			retry, err := reopened.IssueDocument(invoice.ID, "2026-11-08")
			if err != nil {
				errs <- err
				return
			}
			results <- retry
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent issue retry failed: %v", err)
	}
	for retry := range results {
		if retry.ID != issued.ID || retry.Number == nil || issued.Number == nil || *retry.Number != *issued.Number {
			t.Fatalf("issue retry changed document identity/number: original=%+v retry=%+v", issued, retry)
		}
	}
	var numberCount int
	if err := reopened.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE number=?", *issued.Number).Scan(&numberCount); err != nil {
		t.Fatal(err)
	}
	if numberCount != 1 {
		t.Fatalf("issued number appears on %d documents, want 1", numberCount)
	}
}

func TestCreateDraftIdempotencyReturnsExistingDocumentAndRejectsKeyReuse(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	lines := []domain.Line{{Description: "Remote support", Qty: 1, UnitPriceCents: 25000}}
	input := DraftInput{
		Type: str("invoice"), ClientID: str(client.ID), Reference: str("Draft idempotency test"),
		Lines: Opt[[]domain.Line]{Set: true, Val: &lines}, IdempotencyKey: "document-create-key-001",
	}
	first, err := s.CreateDraft(input)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := s.CreateDraft(input)
	if err != nil {
		t.Fatalf("identical draft retry failed: %v", err)
	}
	if retry.ID != first.ID {
		t.Fatalf("identical draft retry created another document: first=%s retry=%s", first.ID, retry.ID)
	}

	changed := input
	changed.Reference = str("Different payload")
	_, err = s.CreateDraft(changed)
	wantStatus(t, err, 409, "IDEMPOTENCY_KEY_REUSED")

	invalidKey := input
	invalidKey.IdempotencyKey = "bad key"
	_, err = s.CreateDraft(invalidKey)
	wantStatus(t, err, 400, "VALIDATION_FAILED")

	if _, err := s.DeleteDraft(first.ID); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateDraft(input)
	wantStatus(t, err, 409, "IDEMPOTENCY_TARGET_DELETED")
}

func TestConcurrentCreateDraftRetriesSurviveServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.CreateClient(ClientInput{Name: str("Draft Retry Client")})
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	lines := []domain.Line{{Description: "Hardware diagnostics", Qty: 1, UnitPriceCents: 35000}}
	input := DraftInput{
		Type: str("quotation"), ClientID: str(client.ID), Reference: str("Concurrent draft retry"),
		Lines: Opt[[]domain.Line]{Set: true, Val: &lines}, IdempotencyKey: "document-concurrent-key-001",
	}

	start := make(chan struct{})
	results := make(chan domain.Doc, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			doc, err := s.CreateDraft(input)
			if err != nil {
				errs <- err
				return
			}
			results <- doc
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent draft retry failed: %v", err)
	}
	var createdID string
	for doc := range results {
		if createdID == "" {
			createdID = doc.ID
		} else if doc.ID != createdID {
			t.Fatalf("concurrent draft retries returned different IDs: %s and %s", createdID, doc.ID)
		}
	}
	if createdID == "" {
		t.Fatal("concurrent draft creation returned no document")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	retry, err := reopened.CreateDraft(input)
	if err != nil {
		t.Fatalf("draft retry after restart failed: %v", err)
	}
	if retry.ID != createdID {
		t.Fatalf("restart retry returned a different draft: created=%s retry=%s", createdID, retry.ID)
	}
	var count int
	if err := reopened.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE reference=?", "Concurrent draft retry").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("concurrent draft creation count = %d, want 1", count)
	}
}

func TestCreateDraftDeletionTombstoneSurvivesServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.CreateClient(ClientInput{Name: str("Deleted Draft Retry Client")})
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	input := DraftInput{
		Type: str("jobcard"), ClientID: str(client.ID), Reference: str("Deleted draft tombstone"),
		IdempotencyKey: "document-deleted-key-001",
	}
	doc, err := s.CreateDraft(input)
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	if _, err := s.DeleteDraft(doc.ID); err != nil {
		s.Close()
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	_, err = reopened.CreateDraft(input)
	wantStatus(t, err, 409, "IDEMPOTENCY_TARGET_DELETED")
	var remaining int
	if err := reopened.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE reference='Deleted draft tombstone'").Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("delayed retry recreated deleted draft: count=%d", remaining)
	}
}

func TestCreateClientIdempotencyReturnsExistingAndRejectsKeyReuse(t *testing.T) {
	s := newTestService(t)
	input := ClientInput{
		Name: str("Client Idempotency Test"), Contact: str("Alex Example"),
		Phone: str("0821234567"), Email: str("alex@example.test"),
		IdempotencyKey: "client-create-key-001",
	}
	first, err := s.CreateClient(input)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := s.CreateClient(input)
	if err != nil {
		t.Fatalf("identical client retry failed: %v", err)
	}
	if retry.ID != first.ID {
		t.Fatalf("identical client retry created another client: first=%s retry=%s", first.ID, retry.ID)
	}
	changed := input
	changed.Email = str("different@example.test")
	_, err = s.CreateClient(changed)
	wantStatus(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
	invalidKey := input
	invalidKey.IdempotencyKey = "bad key"
	_, err = s.CreateClient(invalidKey)
	wantStatus(t, err, 400, "VALIDATION_FAILED")
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM clients WHERE name='Client Idempotency Test'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("client retry created %d client rows, want 1", count)
	}
}

func TestConcurrentCreateClientRetriesSurviveServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	input := ClientInput{
		Name: str("Concurrent Client Retry"), Phone: str("0827654321"),
		IdempotencyKey: "client-concurrent-key-001",
	}
	start := make(chan struct{})
	results := make(chan domain.Client, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			client, err := s.CreateClient(input)
			if err != nil {
				errs <- err
				return
			}
			results <- client
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent client retry failed: %v", err)
	}
	var createdID string
	for client := range results {
		if createdID == "" {
			createdID = client.ID
		} else if client.ID != createdID {
			t.Fatalf("concurrent client retries returned different IDs: %s and %s", createdID, client.ID)
		}
	}
	if createdID == "" {
		t.Fatal("concurrent client creation returned no client")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	retry, err := reopened.CreateClient(input)
	if err != nil {
		t.Fatalf("client retry after restart failed: %v", err)
	}
	if retry.ID != createdID {
		t.Fatalf("restart retry returned a different client: created=%s retry=%s", createdID, retry.ID)
	}
	var count int
	if err := reopened.DB.QueryRow("SELECT COUNT(*) FROM clients WHERE name='Concurrent Client Retry'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("concurrent client creation count = %d, want 1", count)
	}
}

func TestUpdateIssuedQuotationIdempotencyReturnsOriginalRevisionResult(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	quotation := draft(t, s, "quotation", client.ID, 16000)
	issued, err := s.IssueDocument(quotation.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	input := DraftInput{Scope: str("Revised diagnostic and repair scope"), IdempotencyKey: "quotation-revision-key-001"}
	first, err := s.UpdateIssuedQuotation(issued.ID, input, true)
	if err != nil {
		t.Fatal(err)
	}
	retry, err := s.UpdateIssuedQuotation(issued.ID, input, true)
	if err != nil {
		t.Fatalf("identical revision retry failed: %v", err)
	}
	if retry.ID != first.ID || retry.Scope != first.Scope || retry.UpdatedAt != first.UpdatedAt {
		t.Fatalf("revision retry did not return original result snapshot: first=%+v retry=%+v", first, retry)
	}
	revisions, err := s.ListQuotationRevisions(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(revisions) != 1 {
		t.Fatalf("identical revision retry created %d history entries, want 1", len(revisions))
	}

	changed := input
	changed.Scope = str("Different revision payload")
	_, err = s.UpdateIssuedQuotation(issued.ID, changed, true)
	wantStatus(t, err, 409, "IDEMPOTENCY_KEY_REUSED")
	invalidKey := input
	invalidKey.IdempotencyKey = "bad key"
	_, err = s.UpdateIssuedQuotation(issued.ID, invalidKey, true)
	wantStatus(t, err, 400, "VALIDATION_FAILED")
}

func TestIdempotentWriteLedgersRollbackWithBusinessWrites(t *testing.T) {
	s := newTestService(t)
	if _, err := s.DB.Exec("CREATE TRIGGER fail_client_creation_ledger BEFORE INSERT ON client_creation_idempotency BEGIN SELECT RAISE(ABORT,'forced client ledger failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err := s.CreateClient(ClientInput{Name: str("Rollback Client"), IdempotencyKey: "rollback-client-key-001"})
	if err == nil {
		t.Fatal("client creation succeeded despite idempotency ledger failure")
	}
	var clients, clientKeys int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM clients WHERE name='Rollback Client'").Scan(&clients); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM client_creation_idempotency WHERE idempotency_key='rollback-client-key-001'").Scan(&clientKeys); err != nil {
		t.Fatal(err)
	}
	if clients != 0 || clientKeys != 0 {
		t.Fatalf("failed client transaction left partial state: clients=%d keys=%d", clients, clientKeys)
	}
	if _, err := s.DB.Exec("DROP TRIGGER fail_client_creation_ledger"); err != nil {
		t.Fatal(err)
	}

	client := mustClient(t, s)
	lines := []domain.Line{{Description: "Rollback test", Qty: 1, UnitPriceCents: 1000}}
	draftInput := DraftInput{Type: str("quotation"), ClientID: str(client.ID), Reference: str("Rollback draft"), Lines: Opt[[]domain.Line]{Set: true, Val: &lines}, IdempotencyKey: "rollback-document-key-001"}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_document_creation_ledger BEFORE INSERT ON document_creation_idempotency BEGIN SELECT RAISE(ABORT,'forced document ledger failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateDraft(draftInput)
	if err == nil {
		t.Fatal("draft creation succeeded despite idempotency ledger failure")
	}
	var documents, documentKeys int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM documents WHERE reference='Rollback draft'").Scan(&documents); err != nil {
		t.Fatal(err)
	}
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM document_creation_idempotency WHERE idempotency_key='rollback-document-key-001'").Scan(&documentKeys); err != nil {
		t.Fatal(err)
	}
	if documents != 0 || documentKeys != 0 {
		t.Fatalf("failed draft transaction left partial state: documents=%d keys=%d", documents, documentKeys)
	}
	if _, err := s.DB.Exec("DROP TRIGGER fail_document_creation_ledger"); err != nil {
		t.Fatal(err)
	}

	quotation := draft(t, s, "quotation", client.ID, 1000)
	issued, err := s.IssueDocument(quotation.ID, "2026-11-08")
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.GetDocument(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("CREATE TRIGGER fail_quotation_revision_ledger BEFORE INSERT ON quotation_revision_idempotency BEGIN SELECT RAISE(ABORT,'forced revision ledger failure'); END"); err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateIssuedQuotation(issued.ID, DraftInput{Notes: str("This revision must roll back"), IdempotencyKey: "rollback-revision-key-001"}, true)
	if err == nil {
		t.Fatal("quotation revision succeeded despite idempotency ledger failure")
	}
	after, err := s.GetDocument(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	revisions, err := s.ListQuotationRevisions(issued.ID)
	if err != nil {
		t.Fatal(err)
	}
	var revisionKeys int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM quotation_revision_idempotency WHERE idempotency_key='rollback-revision-key-001'").Scan(&revisionKeys); err != nil {
		t.Fatal(err)
	}
	if after.Notes != before.Notes || after.UpdatedAt != before.UpdatedAt || len(revisions) != 0 || revisionKeys != 0 {
		t.Fatalf("failed revision transaction left partial state: before=%+v after=%+v revisions=%+v keys=%d", before, after, revisions, revisionKeys)
	}
}

func TestConcurrentQuotationRevisionRetriesSurviveServiceRestart(t *testing.T) {
	dataDir := t.TempDir()
	clientsDir := filepath.Join(dataDir, "Clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	client, err := s.CreateClient(ClientInput{Name: str("Revision Retry Client")})
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	quotation := draft(t, s, "quotation", client.ID, 11000)
	issued, err := s.IssueDocument(quotation.ID, "2026-11-08")
	if err != nil {
		s.Close()
		t.Fatal(err)
	}
	input := DraftInput{Notes: str("Customer approved updated diagnostic scope"), IdempotencyKey: "quotation-concurrent-key-001"}

	start := make(chan struct{})
	results := make(chan domain.Doc, 2)
	errs := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := s.UpdateIssuedQuotation(issued.ID, input, true)
			results <- result
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)
	for err := range errs {
		if err != nil {
			s.Close()
			t.Fatalf("concurrent first-time revision request failed: %v", err)
		}
	}
	var original domain.Doc
	for result := range results {
		if original.ID == "" {
			original = result
			continue
		}
		if result.ID != original.ID || result.Scope != original.Scope || result.Notes != original.Notes || result.UpdatedAt != original.UpdatedAt {
			s.Close()
			t.Fatalf("concurrent revision requests returned different results: first=%+v second=%+v", original, result)
		}
	}
	revisions, err := s.ListQuotationRevisions(issued.ID)
	if err != nil || len(revisions) != 1 {
		s.Close()
		t.Fatalf("concurrent first-time requests produced revision history %v, err=%v; want exactly one", revisions, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := NewService(dataDir, clientsDir, func() string { return "2026-11-08" })
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	replayed, err := reopened.UpdateIssuedQuotation(issued.ID, input, true)
	if err != nil {
		t.Fatalf("revision retry after service restart failed: %v", err)
	}
	if replayed.ID != original.ID || replayed.Scope != original.Scope || replayed.Notes != original.Notes || replayed.UpdatedAt != original.UpdatedAt {
		t.Fatalf("restart retry did not return the original result: first=%+v retry=%+v", original, replayed)
	}
	revisions, err = reopened.ListQuotationRevisions(issued.ID)
	if err != nil || len(revisions) != 1 {
		t.Fatalf("restart retry produced revision history %v, err=%v; want exactly one", revisions, err)
	}
}

func TestPaymentMethodValidationAcceptsCanonicalAndLegacyMethods(t *testing.T) {
	for _, method := range []string{"Cash", "EFT", "Card", "SnapScan", "Zapper", "Other"} {
		t.Run(method, func(t *testing.T) {
			s := newTestService(t)
			client := mustClient(t, s)
			draft := emptyDraft(t, s, "invoice", client.ID)
			draft.Lines = []domain.Line{{Description: "Test", Qty: 1, UnitPriceCents: 10000, TotalCents: 10000}}
			draft.SubtotalCents = 10000
			draft.TotalCents = 10000
			if err := updateDoc(s.DB, &draft); err != nil {
				t.Fatal(err)
			}
			issued, err := s.IssueDocument(draft.ID, "2026-12-17")
			if err != nil {
				t.Fatal(err)
			}
			_, err = s.AddPayment(issued.ID, PaymentInput{Date: "2026-12-17", AmountCents: 10000, Method: method})
			if err != nil {
				t.Fatalf("method %q rejected: %v", method, err)
			}
		})
	}
	t.Run("unknown method rejected without mutation", func(t *testing.T) {
		s := newTestService(t)
		client := mustClient(t, s)
		draft := emptyDraft(t, s, "invoice", client.ID)
		draft.Lines = []domain.Line{{Description: "Test", Qty: 1, UnitPriceCents: 10000, TotalCents: 10000}}
		draft.SubtotalCents = 10000
		draft.TotalCents = 10000
		if err := updateDoc(s.DB, &draft); err != nil {
			t.Fatal(err)
		}
		issued, err := s.IssueDocument(draft.ID, "2026-12-17")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.AddPayment(issued.ID, PaymentInput{Date: "2026-12-17", AmountCents: 10000, Method: "Bitcoin"}); err == nil {
			t.Fatal("unsupported payment method accepted")
		}
		var count int
		if err := s.DB.QueryRow("SELECT COUNT(*) FROM payments WHERE document_id=?", issued.ID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("invalid method persisted %d payments", count)
		}
	})
}
