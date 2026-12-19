package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

const serviceSchema = `
CREATE TABLE IF NOT EXISTS service_categories(
  key TEXT PRIMARY KEY,
  label TEXT NOT NULL,
  sort_order INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS services(
  id TEXT PRIMARY KEY,
  code TEXT NOT NULL UNIQUE,
  name TEXT NOT NULL,
  category TEXT NOT NULL REFERENCES service_categories(key),
  delivery_mode TEXT NOT NULL CHECK(delivery_mode IN ('remote','onsite','workshop','hybrid')),
  price_basis TEXT NOT NULL CHECK(price_basis IN ('fixed','from','custom','per_unit')),
  price_cents INTEGER CHECK(price_cents IS NULL OR price_cents >= 0),
  price_unit TEXT NOT NULL DEFAULT 'service' CHECK(price_unit IN ('service','hour','device_month','visit','pc')),
  duration_text TEXT NOT NULL DEFAULT '',
  description TEXT NOT NULL DEFAULT '',
  outcome TEXT NOT NULL DEFAULT '',
  exclusions TEXT NOT NULL DEFAULT '',
  notes TEXT NOT NULL DEFAULT '',
  quote_required INTEGER NOT NULL DEFAULT 0 CHECK(quote_required IN (0,1)),
  booking_action TEXT NOT NULL DEFAULT 'book' CHECK(booking_action IN ('book','quote')),
  sort_order INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1 CHECK(active IN (0,1)),
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  CHECK ((price_basis = 'custom' AND price_cents IS NULL) OR (price_basis <> 'custom' AND price_cents IS NOT NULL)));
CREATE INDEX IF NOT EXISTS idx_services_category ON services(category, sort_order);
CREATE INDEX IF NOT EXISTS idx_services_active ON services(active, name);
CREATE TABLE IF NOT EXISTS service_price_history(
  id TEXT PRIMARY KEY,
  service_id TEXT NOT NULL REFERENCES services(id) ON DELETE CASCADE,
  price_basis TEXT NOT NULL,
  price_cents INTEGER,
  changed_at TEXT NOT NULL,
  note TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS idx_service_price_history_service ON service_price_history(service_id, changed_at);
`

func ensureServiceTables(q queryer) error {
	_, err := q.Exec(serviceSchema)
	return err
}

// ServiceCategory groups catalogue services.
type ServiceCategory struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	SortOrder int    `json:"sortOrder"`
}

// CatalogueService is one selectable labour or service price.
type CatalogueService struct {
	ID            string `json:"id"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	Category      string `json:"category"`
	DeliveryMode  string `json:"deliveryMode"`
	PriceBasis    string `json:"priceBasis"`
	PriceCents    *int64 `json:"priceCents"`
	PriceUnit     string `json:"priceUnit"`
	DurationText  string `json:"durationText"`
	Description   string `json:"description"`
	Outcome       string `json:"outcome"`
	Exclusions    string `json:"exclusions"`
	Notes         string `json:"notes"`
	QuoteRequired bool   `json:"quoteRequired"`
	BookingAction string `json:"bookingAction"`
	SortOrder     int    `json:"sortOrder"`
	Active        bool   `json:"active"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

// ServiceFilter narrows a catalogue listing. Empty fields are ignored.
type ServiceFilter struct {
	Category        string
	DeliveryMode    string
	PriceBasis      string
	Query           string
	IncludeInactive bool
}

// ServiceImportResult reports what one catalogue import changed.
type ServiceImportResult struct {
	Inserted     int `json:"inserted"`
	Updated      int `json:"updated"`
	Unchanged    int `json:"unchanged"`
	Deactivated  int `json:"deactivated"`
	PriceChanges int `json:"priceChanges"`
}

type serviceCatalogueFile struct {
	Version    int                `json:"version"`
	Currency   string             `json:"currency"`
	Source     string             `json:"source"`
	Categories []ServiceCategory  `json:"categories"`
	Services   []CatalogueService `json:"services"`
}

var (
	validDeliveryModes = map[string]bool{"remote": true, "onsite": true, "workshop": true, "hybrid": true}
	validPriceBases    = map[string]bool{"fixed": true, "from": true, "custom": true, "per_unit": true}
	validPriceUnits    = map[string]bool{"service": true, "hour": true, "device_month": true, "visit": true, "pc": true}
	validBookingAction = map[string]bool{"book": true, "quote": true}
)

// ImportServiceCatalogue upserts a catalogue file by service code.
// Existing services are updated, never deleted; a service missing from the
// file is deactivated. A price change writes one service_price_history row.
func (s *Service) ImportServiceCatalogue(path string) (ServiceImportResult, error) {
	var res ServiceImportResult

	raw, err := os.ReadFile(path)
	if err != nil {
		return res, fmt.Errorf("read service catalogue: %w", err)
	}
	var file serviceCatalogueFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return res, fmt.Errorf("parse service catalogue: %w", err)
	}
	if len(file.Categories) == 0 {
		return res, errors.New("service catalogue has no categories")
	}
	if len(file.Services) == 0 {
		return res, errors.New("service catalogue has no services")
	}

	knownCategory := make(map[string]bool, len(file.Categories))
	for _, c := range file.Categories {
		if strings.TrimSpace(c.Key) == "" || strings.TrimSpace(c.Label) == "" {
			return res, fmt.Errorf("service category %q needs a key and label", c.Key)
		}
		if knownCategory[c.Key] {
			return res, fmt.Errorf("duplicate service category %q", c.Key)
		}
		knownCategory[c.Key] = true
	}

	seenCode := make(map[string]bool, len(file.Services))
	for i := range file.Services {
		svc := &file.Services[i]
		svc.Code = strings.TrimSpace(svc.Code)
		svc.Name = strings.TrimSpace(svc.Name)
		if svc.Code == "" || svc.Name == "" {
			return res, fmt.Errorf("service %d needs a code and name", i+1)
		}
		if seenCode[svc.Code] {
			return res, fmt.Errorf("duplicate service code %q", svc.Code)
		}
		seenCode[svc.Code] = true
		if !knownCategory[svc.Category] {
			return res, fmt.Errorf("service %s has unknown category %q", svc.Code, svc.Category)
		}
		if !validDeliveryModes[svc.DeliveryMode] {
			return res, fmt.Errorf("service %s has invalid deliveryMode %q", svc.Code, svc.DeliveryMode)
		}
		if !validPriceBases[svc.PriceBasis] {
			return res, fmt.Errorf("service %s has invalid priceBasis %q", svc.Code, svc.PriceBasis)
		}
		if svc.PriceUnit == "" {
			svc.PriceUnit = "service"
		}
		if !validPriceUnits[svc.PriceUnit] {
			return res, fmt.Errorf("service %s has invalid priceUnit %q", svc.Code, svc.PriceUnit)
		}
		if svc.BookingAction == "" {
			svc.BookingAction = "book"
		}
		if !validBookingAction[svc.BookingAction] {
			return res, fmt.Errorf("service %s has invalid bookingAction %q", svc.Code, svc.BookingAction)
		}
		if svc.PriceBasis == "custom" {
			if svc.PriceCents != nil {
				return res, fmt.Errorf("custom service %s cannot have a price", svc.Code)
			}
		} else if svc.PriceCents == nil || *svc.PriceCents < 0 {
			return res, fmt.Errorf("service %s needs a non-negative price", svc.Code)
		}
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return res, err
	}
	defer tx.Rollback()

	now := nowISO()
	for _, c := range file.Categories {
		if _, err := tx.Exec(`INSERT INTO service_categories(key,label,sort_order) VALUES(?,?,?)
			ON CONFLICT(key) DO UPDATE SET label=excluded.label, sort_order=excluded.sort_order`,
			c.Key, c.Label, c.SortOrder); err != nil {
			return res, err
		}
	}

	for _, svc := range file.Services {
		var (
			id       string
			oldBasis string
			oldPrice sql.NullInt64
		)
		err := tx.QueryRow(`SELECT id,price_basis,price_cents FROM services WHERE code=?`, svc.Code).
			Scan(&id, &oldBasis, &oldPrice)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			id = newID("svc")
			if _, err := tx.Exec(`INSERT INTO services(
				id,code,name,category,delivery_mode,price_basis,price_cents,price_unit,duration_text,
				description,outcome,exclusions,notes,quote_required,booking_action,sort_order,active,created_at,updated_at)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?)`,
				id, svc.Code, svc.Name, svc.Category, svc.DeliveryMode, svc.PriceBasis, svc.PriceCents,
				svc.PriceUnit, svc.DurationText, svc.Description, svc.Outcome, svc.Exclusions, svc.Notes,
				boolInt(svc.QuoteRequired), svc.BookingAction, svc.SortOrder, now, now); err != nil {
				return res, err
			}
			if svc.PriceCents != nil {
				if err := insertServicePriceHistory(tx, id, svc.PriceBasis, svc.PriceCents, now, "initial import"); err != nil {
					return res, err
				}
				res.PriceChanges++
			}
			res.Inserted++
			continue
		case err != nil:
			return res, err
		}

		priceChanged := svc.PriceBasis != oldBasis ||
			(svc.PriceCents != nil) != oldPrice.Valid ||
			(svc.PriceCents != nil && oldPrice.Valid && *svc.PriceCents != oldPrice.Int64)

		if _, err := tx.Exec(`UPDATE services SET
			name=?,category=?,delivery_mode=?,price_basis=?,price_cents=?,price_unit=?,duration_text=?,
			description=?,outcome=?,exclusions=?,notes=?,quote_required=?,booking_action=?,sort_order=?,
			active=1,updated_at=?
			WHERE id=?`,
			svc.Name, svc.Category, svc.DeliveryMode, svc.PriceBasis, svc.PriceCents, svc.PriceUnit,
			svc.DurationText, svc.Description, svc.Outcome, svc.Exclusions, svc.Notes,
			boolInt(svc.QuoteRequired), svc.BookingAction, svc.SortOrder, now, id); err != nil {
			return res, err
		}
		if priceChanged {
			if err := insertServicePriceHistory(tx, id, svc.PriceBasis, svc.PriceCents, now, "catalogue import"); err != nil {
				return res, err
			}
			res.PriceChanges++
			res.Updated++
		} else {
			res.Unchanged++
		}
	}

	rows, err := tx.Query(`SELECT id,code FROM services WHERE active=1`)
	if err != nil {
		return res, err
	}
	var deactivate []string
	for rows.Next() {
		var id, code string
		if err := rows.Scan(&id, &code); err != nil {
			rows.Close()
			return res, err
		}
		if !seenCode[code] {
			deactivate = append(deactivate, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return res, err
	}
	rows.Close()
	for _, id := range deactivate {
		if _, err := tx.Exec(`UPDATE services SET active=0,updated_at=? WHERE id=?`, now, id); err != nil {
			return res, err
		}
		res.Deactivated++
	}

	return res, tx.Commit()
}

func insertServicePriceHistory(tx *sql.Tx, serviceID, basis string, price *int64, at, note string) error {
	_, err := tx.Exec(`INSERT INTO service_price_history(id,service_id,price_basis,price_cents,changed_at,note)
		VALUES(?,?,?,?,?,?)`, newID("svc-price"), serviceID, basis, price, at, note)
	return err
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

// ListServiceCategories returns the catalogue categories in display order.
func (s *Service) ListServiceCategories() ([]ServiceCategory, error) {
	rows, err := s.DB.Query(`SELECT key,label,sort_order FROM service_categories ORDER BY sort_order,label`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServiceCategory{}
	for rows.Next() {
		var c ServiceCategory
		if err := rows.Scan(&c.Key, &c.Label, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListServices returns catalogue entries in category then display order.
func (s *Service) ListServices(f ServiceFilter) ([]CatalogueService, error) {
	where := []string{"1=1"}
	args := []any{}
	if !f.IncludeInactive {
		where = append(where, "s.active=1")
	}
	if f.Category != "" {
		where = append(where, "s.category=?")
		args = append(args, f.Category)
	}
	if f.DeliveryMode != "" {
		where = append(where, "s.delivery_mode=?")
		args = append(args, f.DeliveryMode)
	}
	if f.PriceBasis != "" {
		where = append(where, "s.price_basis=?")
		args = append(args, f.PriceBasis)
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, "(LOWER(s.name) LIKE ? OR LOWER(s.code) LIKE ? OR LOWER(s.description) LIKE ?)")
		args = append(args, like, like, like)
	}

	rows, err := s.DB.Query(`SELECT s.id,s.code,s.name,s.category,s.delivery_mode,s.price_basis,s.price_cents,
		s.price_unit,s.duration_text,s.description,s.outcome,s.exclusions,s.notes,s.quote_required,
		s.booking_action,s.sort_order,s.active,s.created_at,s.updated_at
		FROM services s JOIN service_categories c ON c.key=s.category
		WHERE `+strings.Join(where, " AND ")+`
		ORDER BY c.sort_order,s.sort_order,s.name`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CatalogueService{}
	for rows.Next() {
		svc, err := scanCatalogueService(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, svc)
	}
	return out, rows.Err()
}

// GetService returns one catalogue entry by id.
func (s *Service) GetService(id string) (CatalogueService, error) {
	row := s.DB.QueryRow(`SELECT id,code,name,category,delivery_mode,price_basis,price_cents,
		price_unit,duration_text,description,outcome,exclusions,notes,quote_required,
		booking_action,sort_order,active,created_at,updated_at FROM services WHERE id=?`, id)
	svc, err := scanCatalogueService(row)
	if errors.Is(err, sql.ErrNoRows) {
		return CatalogueService{}, notFound("service", id)
	}
	return svc, err
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCatalogueService(row rowScanner) (CatalogueService, error) {
	var (
		svc           CatalogueService
		price         sql.NullInt64
		quote, active int
	)
	if err := row.Scan(&svc.ID, &svc.Code, &svc.Name, &svc.Category, &svc.DeliveryMode,
		&svc.PriceBasis, &price, &svc.PriceUnit, &svc.DurationText, &svc.Description,
		&svc.Outcome, &svc.Exclusions, &svc.Notes, &quote, &svc.BookingAction,
		&svc.SortOrder, &active, &svc.CreatedAt, &svc.UpdatedAt); err != nil {
		return CatalogueService{}, err
	}
	if price.Valid {
		v := price.Int64
		svc.PriceCents = &v
	}
	svc.QuoteRequired = quote != 0
	svc.Active = active != 0
	return svc, nil
}

// ServiceUsage is a privacy-minimal aggregate used to rank quick picks.
type ServiceUsage struct {
	ServiceID  string `json:"serviceId"`
	Count      int    `json:"count"`
	LastUsedAt string `json:"lastUsedAt"`
}

// ListServiceUsage returns active services ranked by recent selection frequency.
func (s *Service) ListServiceUsage(limit int) ([]ServiceUsage, error) {
	if limit < 1 || limit > 50 {
		limit = 8
	}
	rows, err := s.DB.Query(`SELECT service_id,COUNT(*),MAX(selected_at)
FROM service_usage_events
GROUP BY service_id
ORDER BY COUNT(*) DESC,MAX(selected_at) DESC,service_id
LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServiceUsage{}
	for rows.Next() {
		var usage ServiceUsage
		if err := rows.Scan(&usage.ServiceID, &usage.Count, &usage.LastUsedAt); err != nil {
			return nil, err
		}
		out = append(out, usage)
	}
	return out, rows.Err()
}

// ServiceUpdateInput contains editable catalogue fields. Service codes remain stable identifiers.
type ServiceUpdateInput struct {
	Name          string `json:"name"`
	Category      string `json:"category"`
	DeliveryMode  string `json:"deliveryMode"`
	PriceBasis    string `json:"priceBasis"`
	PriceCents    *int64 `json:"priceCents"`
	PriceUnit     string `json:"priceUnit"`
	DurationText  string `json:"durationText"`
	Description   string `json:"description"`
	Outcome       string `json:"outcome"`
	Exclusions    string `json:"exclusions"`
	Notes         string `json:"notes"`
	QuoteRequired bool   `json:"quoteRequired"`
	BookingAction string `json:"bookingAction"`
	SortOrder     int    `json:"sortOrder"`
}

// UpdateCatalogueService edits one service and preserves every actual price/basis change.
func (s *Service) UpdateCatalogueService(id string, in ServiceUpdateInput) (CatalogueService, error) {
	id = strings.TrimSpace(id)
	in.Name = strings.TrimSpace(in.Name)
	in.Category = strings.TrimSpace(in.Category)
	in.DeliveryMode = strings.TrimSpace(in.DeliveryMode)
	in.PriceBasis = strings.TrimSpace(in.PriceBasis)
	in.PriceUnit = strings.TrimSpace(in.PriceUnit)
	in.BookingAction = strings.TrimSpace(in.BookingAction)
	if in.PriceUnit == "" {
		in.PriceUnit = "service"
	}
	if in.BookingAction == "" {
		in.BookingAction = "book"
	}
	if in.Name == "" || len(in.Name) > 160 || !validDeliveryModes[in.DeliveryMode] || !validPriceBases[in.PriceBasis] || !validPriceUnits[in.PriceUnit] || !validBookingAction[in.BookingAction] {
		return CatalogueService{}, invalid("Invalid service catalogue fields", map[string]string{"name": "Required (maximum 160 characters)", "deliveryMode": "Choose a supported delivery mode", "priceBasis": "Choose a supported price basis"})
	}
	if (in.PriceBasis == "custom" && in.PriceCents != nil) || (in.PriceBasis != "custom" && (in.PriceCents == nil || *in.PriceCents < 0)) {
		return CatalogueService{}, invalid("Price does not match the selected price basis", map[string]string{"priceCents": "Custom services must not have a price; other services require a non-negative price"})
	}
	if len(in.Description) > 4000 || len(in.Outcome) > 2000 || len(in.Exclusions) > 2000 || len(in.Notes) > 2000 || len(in.DurationText) > 120 {
		return CatalogueService{}, invalid("Service text is too long", map[string]string{"description": "Description/outcome/exclusions/notes/duration exceed the allowed length"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return CatalogueService{}, err
	}
	defer tx.Rollback()
	old, err := getServiceQ(tx, id)
	if err != nil {
		return CatalogueService{}, err
	}
	var categoryExists int
	if err := tx.QueryRow("SELECT COUNT(*) FROM service_categories WHERE key=?", in.Category).Scan(&categoryExists); err != nil {
		return CatalogueService{}, err
	}
	if categoryExists == 0 {
		return CatalogueService{}, invalid("Unknown service category", map[string]string{"category": "Choose a valid category"})
	}
	priceChanged := old.PriceBasis != in.PriceBasis || !sameOptionalValue(old.PriceCents, in.PriceCents)
	if old.Name == in.Name && old.Category == in.Category && old.DeliveryMode == in.DeliveryMode && old.PriceBasis == in.PriceBasis && sameOptionalValue(old.PriceCents, in.PriceCents) && old.PriceUnit == in.PriceUnit && old.DurationText == in.DurationText && old.Description == in.Description && old.Outcome == in.Outcome && old.Exclusions == in.Exclusions && old.Notes == in.Notes && old.QuoteRequired == in.QuoteRequired && old.BookingAction == in.BookingAction && old.SortOrder == in.SortOrder {
		if err := tx.Commit(); err != nil {
			return CatalogueService{}, err
		}
		return old, nil
	}
	now := nowISO()
	_, err = tx.Exec(`UPDATE services SET name=?,category=?,delivery_mode=?,price_basis=?,price_cents=?,price_unit=?,duration_text=?,description=?,outcome=?,exclusions=?,notes=?,quote_required=?,booking_action=?,sort_order=?,updated_at=? WHERE id=?`,
		in.Name, in.Category, in.DeliveryMode, in.PriceBasis, in.PriceCents, in.PriceUnit, in.DurationText, in.Description, in.Outcome, in.Exclusions, in.Notes, boolInt(in.QuoteRequired), in.BookingAction, in.SortOrder, now, id)
	if err != nil {
		return CatalogueService{}, err
	}
	if priceChanged {
		if err := insertServicePriceHistory(tx, id, in.PriceBasis, in.PriceCents, now, "manual catalogue edit"); err != nil {
			return CatalogueService{}, err
		}
	}
	detail, _ := json.Marshal(map[string]any{"priceChanged": priceChanged, "priceBasis": in.PriceBasis})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "service_catalogue_updated", id, string(detail)); err != nil {
		return CatalogueService{}, err
	}
	if err := tx.Commit(); err != nil {
		return CatalogueService{}, err
	}
	return s.GetService(id)
}

// SetCatalogueServiceActive archives or restores a service without deleting history.
func (s *Service) SetCatalogueServiceActive(id string, active bool) (CatalogueService, error) {
	id = strings.TrimSpace(id)
	tx, err := s.DB.Begin()
	if err != nil {
		return CatalogueService{}, err
	}
	defer tx.Rollback()
	current, err := getServiceQ(tx, id)
	if err != nil {
		return CatalogueService{}, err
	}
	if current.Active == active {
		if err := tx.Commit(); err != nil {
			return CatalogueService{}, err
		}
		return current, nil
	}
	now := nowISO()
	_, err = tx.Exec("UPDATE services SET active=?,updated_at=? WHERE id=?", boolInt(active), now, id)
	if err != nil {
		return CatalogueService{}, err
	}
	action := "service_archived"
	if active {
		action = "service_restored"
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", action, id, `{}`); err != nil {
		return CatalogueService{}, err
	}
	if err := tx.Commit(); err != nil {
		return CatalogueService{}, err
	}
	return s.GetService(id)
}

// ServicePriceHistory records catalogue price-basis and price changes.
type ServicePriceHistory struct {
	ID         string `json:"id"`
	PriceBasis string `json:"priceBasis"`
	PriceCents *int64 `json:"priceCents"`
	ChangedAt  string `json:"changedAt"`
	Note       string `json:"note"`
}

func (s *Service) ListServicePriceHistory(serviceID string) ([]ServicePriceHistory, error) {
	if _, err := s.GetService(serviceID); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query("SELECT id,price_basis,price_cents,changed_at,note FROM service_price_history WHERE service_id=? ORDER BY rowid DESC", serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServicePriceHistory{}
	for rows.Next() {
		var row ServicePriceHistory
		var price sql.NullInt64
		if err := rows.Scan(&row.ID, &row.PriceBasis, &price, &row.ChangedAt, &row.Note); err != nil {
			return nil, err
		}
		if price.Valid {
			v := price.Int64
			row.PriceCents = &v
		}
		out = append(out, row)
	}
	return out, rows.Err()
}
