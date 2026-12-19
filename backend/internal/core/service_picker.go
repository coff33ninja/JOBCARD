package core

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"

	"jobcard/internal/domain"
)

// IndicativeDisclaimer is appended to documents that contain a "from" or "custom" priced service.
const IndicativeDisclaimer = "Indicative pricing. Final cost is confirmed after diagnosis and your written approval. No unapproved work is billed."

var priceUnitLabel = map[string]string{
	"hour":         "per hour",
	"device_month": "per device / month",
	"visit":        "per visit",
	"pc":           "per PC",
}

// ServiceSelection is one catalogue service picked for a document.
type ServiceSelection struct {
	ServiceID string  `json:"serviceId"`
	Qty       float64 `json:"qty"`
}

func getServiceQ(q queryer, id string) (CatalogueService, error) {
	row := q.QueryRow(`SELECT id,code,name,category,delivery_mode,price_basis,price_cents,
		price_unit,duration_text,description,outcome,exclusions,notes,quote_required,
		booking_action,sort_order,active,created_at,updated_at FROM services WHERE id=?`, id)
	svc, err := scanCatalogueService(row)
	if errors.Is(err, sql.ErrNoRows) {
		return CatalogueService{}, notFound("service", id)
	}
	return svc, err
}

// appendUnique adds each non-empty text as its own line unless that exact line is already present.
func appendUnique(existing string, add ...string) string {
	have := map[string]bool{}
	var lines []string
	for _, l := range strings.Split(existing, "\n") {
		if t := strings.TrimSpace(l); t != "" {
			have[t] = true
			lines = append(lines, strings.TrimRight(l, " \t\r"))
		}
	}
	for _, a := range add {
		for _, l := range strings.Split(a, "\n") {
			if t := strings.TrimSpace(l); t != "" && !have[t] {
				have[t] = true
				lines = append(lines, t)
			}
		}
	}
	return strings.Join(lines, "\n")
}

func scopeFromNames(names []string) string {
	switch {
	case len(names) == 0:
		return ""
	case len(names) == 1:
		return names[0]
	}
	joined := strings.Join(names, ", ")
	if len(joined) <= 120 {
		return joined
	}
	return fmt.Sprintf("%s (+%d more)", names[0], len(names)-1)
}

// AddServicesToDocument appends catalogue services to an unissued draft in one transaction:
// priced lines (with a snapshot of the catalogue price) and, for quotations and job cards, work items,
// scope, exclusions and turnaround. Invoices only get lines and notes. Nothing is issued or paid.
func (s *Service) AddServicesToDocument(id string, selections []ServiceSelection, idempotencyKey string) (domain.Doc, error) {
	if len(selections) == 0 || len(selections) > 50 {
		return domain.Doc{}, invalid("Select between 1 and 50 services", map[string]string{"services": "Select between 1 and 50 services"})
	}
	normalized := make([]ServiceSelection, len(selections))
	for i, selection := range selections {
		selection.ServiceID = strings.TrimSpace(selection.ServiceID)
		if selection.Qty == 0 {
			selection.Qty = 1
		}
		if selection.ServiceID == "" || math.IsNaN(selection.Qty) || math.IsInf(selection.Qty, 0) || selection.Qty <= 0 || selection.Qty > 999 {
			return domain.Doc{}, invalid("Invalid service selection", map[string]string{"services": "Each service needs an ID and a finite quantity greater than 0 and no more than 999"})
		}
		normalized[i] = selection
	}
	selections = normalized
	key, err := optionalIdempotencyKey(idempotencyKey)
	if err != nil {
		return domain.Doc{}, err
	}
	fingerprint := ""
	if key != "" {
		fingerprint, err = appendOperationFingerprint("document_services_add", id, selections)
		if err != nil {
			return domain.Doc{}, err
		}
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()

	if key != "" {
		resourceID, found, err := findAppendOperationIdempotency(tx, "document_services_add", key, fingerprint)
		if err != nil {
			return domain.Doc{}, err
		}
		if found {
			if resourceID != id {
				return domain.Doc{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different document")
			}
			d, err := s.getDoc(tx, id)
			if errors.Is(err, sql.ErrNoRows) {
				return domain.Doc{}, appErr(http.StatusConflict, "IDEMPOTENCY_TARGET_DELETED", "The document updated by this Idempotency-Key no longer exists; use a new key")
			}
			return d, err
		}
	}
	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Number != nil {
		return d, appErr(http.StatusConflict, "CANNOT_EDIT_ISSUED", "Cannot edit an already issued document")
	}
	if d.ArchivedAt != nil {
		return d, appErr(http.StatusConflict, "DOCUMENT_ARCHIVED", "Restore the draft before adding services")
	}
	if d.Status != "draft" {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "Services can only be added to a draft")
	}

	isInvoice := d.Type == "invoice"
	var (
		names      []string
		exclusions []string
		notes      []string
		duration   string
		indicative bool
	)
	for i, sel := range selections {
		qty := sel.Qty
		if qty == 0 {
			qty = 1
		}
		if math.IsNaN(qty) || math.IsInf(qty, 0) || qty <= 0 || qty > 999 {
			return d, invalid("Quantity must be between 0 and 999", map[string]string{"services": fmt.Sprintf("Service %d: quantity must be a finite number greater than 0 and no more than 999", i+1)})
		}
		svc, err := getServiceQ(tx, sel.ServiceID)
		if err != nil {
			var ae *AppError
			if errors.As(err, &ae) && ae.Status == http.StatusNotFound {
				return d, invalid("Unknown service "+sel.ServiceID, map[string]string{"services": "Unknown service " + sel.ServiceID})
			}
			return d, err
		}
		if !svc.Active {
			return d, appErr(http.StatusConflict, "SERVICE_INACTIVE", fmt.Sprintf("Service %s is archived and can no longer be added", svc.Code))
		}
		if svc.PriceBasis == "custom" && isInvoice {
			return d, appErr(http.StatusConflict, "SERVICE_NOT_QUOTABLE", fmt.Sprintf("Service %s has no fixed price. Quote it first, then add a priced line to the invoice", svc.Code))
		}
		if svc.PriceBasis == "from" || svc.PriceBasis == "custom" {
			indicative = true
		}
		if _, err := tx.Exec(`INSERT INTO service_usage_events(id,service_id,document_id,quantity,selected_at) VALUES(?,?,?,?,?)`, newID("service-usage"), svc.ID, d.ID, qty, nowISO()); err != nil {
			return d, fmt.Errorf("record service usage: %w", err)
		}

		if svc.PriceBasis != "custom" {
			desc := svc.Name
			if label := priceUnitLabel[svc.PriceUnit]; svc.PriceBasis == "per_unit" && label != "" {
				desc += " (" + label + ")"
			}
			price := *svc.PriceCents
			d.Lines = append(d.Lines, domain.Line{
				Description: desc, Detail: svc.Description, Qty: qty,
				UnitPriceCents: price, TotalCents: domain.LineTotal(qty, price),
				ServiceID: svc.ID, ServiceCode: svc.Code, PriceBasis: svc.PriceBasis, CataloguePriceCents: &price,
			})
		}
		if !isInvoice {
			d.WorkItems = append(d.WorkItems, domain.WorkItem{Title: svc.Name, Detail: svc.Outcome})
			names = append(names, svc.Name)
			exclusions = append(exclusions, svc.Exclusions)
			if duration == "" {
				duration = strings.TrimSpace(svc.DurationText)
			}
		}
		notes = append(notes, svc.Notes)
	}

	if !isInvoice {
		if strings.TrimSpace(d.Scope) == "" {
			d.Scope = scopeFromNames(names)
		}
		d.Exclusions = appendUnique(d.Exclusions, exclusions...)
		if strings.TrimSpace(d.Turnaround) == "" {
			d.Turnaround = duration
		}
	}
	if indicative {
		notes = append(notes, IndicativeDisclaimer)
		if d.Type == "quotation" {
			d.Terms = appendUnique(d.Terms, IndicativeDisclaimer)
		}
	}
	d.Notes = appendUnique(d.Notes, notes...)

	st, err := getSettings(tx)
	if err != nil {
		return d, err
	}
	if err := validLines(d.Lines); err != nil {
		return d, err
	}
	if err := validateTaxableTotal(d.Lines, st.TaxRate, d.DocumentDiscountBasisPoints); err != nil {
		return d, err
	}
	d.Lines = domain.NormalizeLines(d.Lines)
	t := domain.CalcTotals(d.Lines, st.TaxRate, nil, d.DocumentDiscountBasisPoints)
	if err := validateDeposit(d.DepositCents, t.Total); err != nil {
		return d, err
	}
	d.SubtotalCents, d.TaxCents, d.TotalCents = t.Subtotal, t.Tax, t.Total
	d.DocumentDiscountCents = t.DocumentDiscount
	d.DiscountCents = t.Discount
	d.UpdatedAt = nowISO()
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	if key != "" {
		if err := recordAppendOperationIdempotency(tx, "document_services_add", key, fingerprint, id); err != nil {
			return d, err
		}
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return s.GetDocument(id)
}
