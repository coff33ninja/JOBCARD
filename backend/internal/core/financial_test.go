package core

import (
	"math"
	"testing"

	"jobcard/internal/domain"
)

func TestDraftDepositBoundariesAndTaxRounding(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	settings, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.TaxRate = 0.15
	if _, err := s.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}

	lines := []domain.Line{{Description: "Fractional service", Qty: 1.5, UnitPriceCents: 10}}
	deposit := int64(12)
	doc, err := s.CreateDraft(DraftInput{
		Type: str("invoice"), ClientID: str(client.ID), Reference: str("Rounding boundary"),
		Lines:        Opt[[]domain.Line]{Set: true, Val: &lines},
		DepositCents: Opt[int64]{Set: true, Val: &deposit},
	})
	if err != nil {
		t.Fatal(err)
	}
	if doc.SubtotalCents != 15 || doc.TaxCents != 2 || doc.TotalCents != 17 || doc.DepositCents == nil || *doc.DepositCents != 12 {
		t.Fatalf("unexpected rounded document totals: %+v", doc)
	}

	tooLarge := int64(18)
	if _, err := s.CreateDraft(DraftInput{
		Type: str("invoice"), ClientID: str(client.ID), Reference: str("Excess deposit"),
		Lines:        Opt[[]domain.Line]{Set: true, Val: &lines},
		DepositCents: Opt[int64]{Set: true, Val: &tooLarge},
	}); err == nil {
		t.Fatal("deposit above document total was accepted")
	}

	negative := int64(-1)
	if _, err := s.CreateDraft(DraftInput{
		Type: str("invoice"), ClientID: str(client.ID), Reference: str("Negative deposit"),
		Lines:        Opt[[]domain.Line]{Set: true, Val: &lines},
		DepositCents: Opt[int64]{Set: true, Val: &negative},
	}); err == nil {
		t.Fatal("negative deposit was accepted")
	}

	lowerLines := []domain.Line{{Description: "Reduced scope", Qty: 1, UnitPriceCents: 5}}
	if _, err := s.UpdateDraft(doc.ID, DraftInput{Lines: Opt[[]domain.Line]{Set: true, Val: &lowerLines}}); err == nil {
		t.Fatal("line reduction that made existing deposit exceed total was accepted")
	}
	updated, err := s.UpdateDraft(doc.ID, DraftInput{
		Lines:        Opt[[]domain.Line]{Set: true, Val: &lowerLines},
		DepositCents: Opt[int64]{Set: true, Val: nil},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.DepositCents != nil || updated.TotalCents != 6 {
		t.Fatalf("cleared deposit/update totals = %+v", updated)
	}
}

func TestRequiredDepositLimitTracksLineAndDocumentDiscounts(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	settings, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.TaxRate = 0.15
	if _, err := s.UpdateSettings(settings); err != nil {
		t.Fatal(err)
	}
	lines := []domain.Line{{Description: "Discounted repair", Qty: 1, UnitPriceCents: 10000, DiscountBasisPoints: 1000}}
	documentBps := int64(1000)
	deposit := int64(9000)
	doc, err := s.CreateDraft(DraftInput{Type: str("quotation"), ClientID: str(client.ID), Reference: str("Deposit with discounts"), Lines: Opt[[]domain.Line]{Set: true, Val: &lines}, DocumentDiscountBasisPoints: Opt[int64]{Set: true, Val: &documentBps}, DepositCents: Opt[int64]{Set: true, Val: &deposit}})
	if err != nil {
		t.Fatal(err)
	}
	if doc.TotalCents != 9315 || doc.DepositCents == nil || *doc.DepositCents != 9000 {
		t.Fatalf("discounted quote/deposit: %+v", doc)
	}
	largerDiscount := int64(2000)
	if _, err := s.UpdateDraft(doc.ID, DraftInput{DocumentDiscountBasisPoints: Opt[int64]{Set: true, Val: &largerDiscount}}); err == nil {
		t.Fatal("increasing discounts below the required deposit was accepted")
	}
	newDeposit := int64(8000)
	updated, err := s.UpdateDraft(doc.ID, DraftInput{DocumentDiscountBasisPoints: Opt[int64]{Set: true, Val: &largerDiscount}, DepositCents: Opt[int64]{Set: true, Val: &newDeposit}})
	if err != nil {
		t.Fatal(err)
	}
	if updated.TotalCents != 8280 || updated.DepositCents == nil || *updated.DepositCents != 8000 {
		t.Fatalf("updated discounted quote/deposit: %+v", updated)
	}
}

func TestDraftRejectsNonFiniteAndOverflowingLineAmounts(t *testing.T) {
	s := newTestService(t)
	client := mustClient(t, s)
	cases := []struct {
		name string
		line domain.Line
	}{
		{"nan quantity", domain.Line{Description: "Bad", Qty: math.NaN(), UnitPriceCents: 100}},
		{"infinite quantity", domain.Line{Description: "Bad", Qty: math.Inf(1), UnitPriceCents: 100}},
		{"negative price", domain.Line{Description: "Bad", Qty: 1, UnitPriceCents: -1}},
		{"overflowing product", domain.Line{Description: "Bad", Qty: 1e300, UnitPriceCents: 100}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := []domain.Line{tc.line}
			if _, err := s.CreateDraft(DraftInput{
				Type: str("invoice"), ClientID: str(client.ID), Reference: str(tc.name),
				Lines: Opt[[]domain.Line]{Set: true, Val: &lines},
			}); err == nil {
				t.Fatal("invalid monetary line was accepted")
			}
		})
	}
}
