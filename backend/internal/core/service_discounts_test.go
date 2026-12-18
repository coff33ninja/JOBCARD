package core

import (
	"encoding/json"
	"testing"

	"jobcard/internal/domain"
)

func TestLineAndDocumentDiscountsPersistAndReduceVATBase(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	var input DraftInput
	payload := `{"type":"invoice","clientId":"` + client.ID + `","reference":"Discount test","documentDiscountBasisPoints":1000,"lines":[{"description":"Service A","qty":1,"unitPriceCents":10000,"discountBasisPoints":1000},{"description":"Part B","qty":1,"unitPriceCents":5000,"discountBasisPoints":2000}]}`
	if err := json.Unmarshal([]byte(payload), &input); err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateDraft(input)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	expectedTax := domain.Round(11700 * settings.TaxRate)
	if created.SubtotalCents != 15000 || created.DiscountCents != 3300 || created.DocumentDiscountCents != 1300 || created.TaxCents != expectedTax || created.TotalCents != 11700+expectedTax || created.DocumentDiscountBasisPoints != 1000 {
		t.Fatalf("created discount totals: %+v tax rate %.4f", created, settings.TaxRate)
	}
	if len(created.Lines) != 2 || created.Lines[0].DiscountCents != 1000 || created.Lines[0].TotalCents != 9000 || created.Lines[1].DiscountCents != 1000 || created.Lines[1].TotalCents != 4000 {
		t.Fatalf("line discount persistence: %+v", created.Lines)
	}
	updatedBps := int64(2000)
	updated, err := s.UpdateDraft(created.ID, DraftInput{DocumentDiscountBasisPoints: Opt[int64]{Set: true, Val: &updatedBps}})
	if err != nil {
		t.Fatal(err)
	}
	expectedDocDiscount := domain.PercentOfCents(13000, 2000)
	expectedDiscount := 2000 + expectedDocDiscount
	expectedTaxable := 15000 - expectedDiscount
	expectedTax = domain.Round(float64(expectedTaxable) * settings.TaxRate)
	if updated.DocumentDiscountBasisPoints != 2000 || updated.DocumentDiscountCents != expectedDocDiscount || updated.DiscountCents != expectedDiscount || updated.TaxCents != expectedTax || updated.TotalCents != expectedTaxable+expectedTax {
		t.Fatalf("updated discount totals: %+v", updated)
	}
	integrity, err := s.InspectIntegrity()
	if err != nil {
		t.Fatal(err)
	}
	if len(integrity.Findings) != 0 {
		t.Fatalf("valid discounts produced integrity findings: %+v", integrity.Findings)
	}
	if _, err := s.DB.Exec("UPDATE documents SET discount_cents=subtotal_cents+1 WHERE id=?", created.ID); err == nil {
		t.Fatal("database accepted a discount larger than the gross subtotal")
	}
	if _, err := s.CreateDraft(DraftInput{Type: str("invoice"), ClientID: str(client.ID), Reference: str("Invalid line discount"), Lines: Opt[[]domain.Line]{Set: true, Val: &[]domain.Line{{Description: "Bad", Qty: 1, UnitPriceCents: 100, DiscountBasisPoints: 10001}}}}); err == nil {
		t.Fatal("invalid line discount should be rejected")
	}
	badBps := int64(10001)
	if _, err := s.UpdateDraft(created.ID, DraftInput{DocumentDiscountBasisPoints: Opt[int64]{Set: true, Val: &badBps}}); err == nil {
		t.Fatal("invalid document discount should be rejected")
	}
}
