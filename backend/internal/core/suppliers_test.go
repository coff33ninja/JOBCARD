package core

import (
	"errors"
	"testing"
)

func TestSupplierCRUDArchiveRestoreAndCaseInsensitiveUniqueness(t *testing.T) {
	s := newTestService(t)
	supplier, err := s.CreateSupplier(SupplierInput{
		Name:             "Parts Warehouse",
		ContactPerson:    "Accounts",
		Phone:            "0215550100",
		Email:            "accounts@example.test",
		PaymentTermsDays: 30,
		LeadTimeDays:     3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if supplier.Name != "Parts Warehouse" || supplier.PaymentTermsDays != 30 || supplier.LeadTimeDays != 3 {
		t.Fatalf("unexpected supplier: %+v", supplier)
	}
	if _, err := s.CreateSupplier(SupplierInput{Name: " parts warehouse "}); err == nil {
		t.Fatal("case-insensitive duplicate supplier was accepted")
	} else {
		var appErrValue *AppError
		if !errors.As(err, &appErrValue) || appErrValue.Code != "NAME_ALREADY_EXISTS" {
			t.Fatalf("duplicate error = %v", err)
		}
	}
	supplier.PaymentTermsDays = 45
	supplier.LeadTimeDays = 5
	updated, err := s.UpdateSupplier(supplier.ID, SupplierInput{
		Name: supplier.Name, ContactPerson: supplier.ContactPerson, Phone: supplier.Phone,
		Email: supplier.Email, PaymentTermsDays: supplier.PaymentTermsDays,
		LeadTimeDays: supplier.LeadTimeDays,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.PaymentTermsDays != 45 || updated.LeadTimeDays != 5 {
		t.Fatalf("supplier update = %+v", updated)
	}
	if _, err := s.SetSupplierArchived(supplier.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateSupplier(supplier.ID, SupplierInput{Name: "Archived edit"}); err == nil {
		t.Fatal("archived supplier was editable")
	}
	active, err := s.ListSuppliers(false)
	if err != nil || len(active) != 0 {
		t.Fatalf("active suppliers=%+v err=%v", active, err)
	}
	all, err := s.ListSuppliers(true)
	if err != nil || len(all) != 1 || all[0].ArchivedAt == nil {
		t.Fatalf("archived supplier list=%+v err=%v", all, err)
	}
	if _, err := s.SetSupplierArchived(supplier.ID, false); err != nil {
		t.Fatal(err)
	}
	active, err = s.ListSuppliers(false)
	if err != nil || len(active) != 1 || active[0].ArchivedAt != nil {
		t.Fatalf("restored suppliers=%+v err=%v", active, err)
	}
}

func TestCourierAndRateCardLifecycleValidationAndAuditAtomicity(t *testing.T) {
	s := newTestService(t)
	if _, err := s.CreateSupplier(SupplierInput{Name: "Bad email", Email: "not-an-email"}); err == nil {
		t.Fatal("invalid supplier email was accepted")
	}
	if _, err := s.CreateCourier(CourierInput{Name: "Unsafe URL", TrackingURL: "javascript:alert(1)"}); err == nil {
		t.Fatal("unsafe courier tracking URL was accepted")
	}
	courier, err := s.CreateCourier(CourierInput{Name: "Fast Parcel", TrackingURL: "https://tracking.example.test/{waybill}"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCourier(CourierInput{Name: " fast parcel "}); err == nil {
		t.Fatal("duplicate courier was accepted")
	}

	freeOver := int64(100000)
	service, err := s.CreateCourierService(courier.ID, CourierServiceInput{
		Name: "Overnight", PricingModel: "per_kg", BaseCents: 2500,
		PerKGCents: 1200, MinimumCents: 2500, FreeOverCents: &freeOver,
		FuelSurchargePercent: 8.5,
	})
	if err != nil {
		t.Fatal(err)
	}
	if service.PricingModel != "per_kg" || service.PerKGCents != 1200 || service.FreeOverCents == nil || *service.FreeOverCents != freeOver {
		t.Fatalf("unexpected courier service: %+v", service)
	}
	if _, err := s.CreateCourierService(courier.ID, CourierServiceInput{Name: "overnight", PricingModel: "flat"}); err == nil {
		t.Fatal("duplicate courier service was accepted")
	}
	if _, err := s.UpdateCourierService(service.ID, CourierServiceInput{Name: "Invalid", PricingModel: "manual", FuelSurchargePercent: 101}); err == nil {
		t.Fatal("invalid fuel surcharge was accepted")
	}

	if _, err := s.SetCourierServiceArchived(service.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateCourierService(service.ID, CourierServiceInput{Name: "Archived", PricingModel: "manual"}); err == nil {
		t.Fatal("archived courier service was editable")
	}
	if _, err := s.SetCourierServiceArchived(service.ID, false); err != nil {
		t.Fatal(err)
	}

	if _, err := s.DB.Exec(`CREATE TRIGGER fail_courier_service_audit BEFORE INSERT ON audit_log WHEN NEW.action='courier_service_created' BEGIN SELECT RAISE(ABORT,'injected audit failure'); END`); err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateCourierService(courier.ID, CourierServiceInput{Name: "Local", PricingModel: "flat", BaseCents: 1000})
	if err == nil {
		t.Fatal("injected audit failure did not fail courier service creation")
	}
	var count int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM courier_services WHERE courier_id=? AND name='Local'", courier.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("courier service survived audit rollback: %d", count)
	}

	if _, err := s.SetCourierArchived(courier.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateCourierService(courier.ID, CourierServiceInput{Name: "After archive", PricingModel: "manual"}); err == nil {
		t.Fatal("service was added to archived courier")
	}
	if _, err := s.SetCourierArchived(courier.ID, false); err != nil {
		t.Fatal(err)
	}
	couriers, err := s.ListCouriers(false)
	if err != nil || len(couriers) != 1 || len(couriers[0].Services) != 1 {
		t.Fatalf("courier list=%+v err=%v", couriers, err)
	}
}

func TestStockIntakeCreatesAndLinksSupplierMasterRecord(t *testing.T) {
	s := newTestService(t)
	input := StockIntakeInput{
		Source: "purchase", Supplier: "Parts Shop", Items: []StockIntakeLineInput{
			{Description: "SSD", Quantity: 1, UnitCostCents: 10000, MarkupPercent: 10},
		},
	}
	first, err := s.CreateStockIntake(input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreateStockIntake(input)
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != 1 || len(second) != 1 || first[0].SupplierID == "" || first[0].SupplierID != second[0].SupplierID {
		t.Fatalf("stock intake supplier links differ: first=%+v second=%+v", first, second)
	}
	var linked int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM stock_intakes WHERE supplier_id=?", first[0].SupplierID).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if linked != 2 {
		t.Fatalf("supplier linked stock intakes=%d, want 2", linked)
	}
	if _, err := s.SetSupplierArchived(first[0].SupplierID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateStockIntake(input); err == nil {
		t.Fatal("purchase against archived supplier was accepted")
	}
}
