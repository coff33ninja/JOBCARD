package core

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
)

type Supplier struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	ContactPerson    string  `json:"contactPerson"`
	Phone            string  `json:"phone"`
	Email            string  `json:"email"`
	Website          string  `json:"website"`
	AccountNumber    string  `json:"accountNumber"`
	VATNumber        string  `json:"vatNumber"`
	Address          string  `json:"address"`
	PaymentTermsDays int     `json:"paymentTermsDays"`
	LeadTimeDays     int     `json:"leadTimeDays"`
	Notes            string  `json:"notes"`
	ArchivedAt       *string `json:"archivedAt"`
	CreatedAt        string  `json:"createdAt"`
	UpdatedAt        string  `json:"updatedAt"`
}

type SupplierInput struct {
	Name             string `json:"name"`
	ContactPerson    string `json:"contactPerson"`
	Phone            string `json:"phone"`
	Email            string `json:"email"`
	Website          string `json:"website"`
	AccountNumber    string `json:"accountNumber"`
	VATNumber        string `json:"vatNumber"`
	Address          string `json:"address"`
	PaymentTermsDays int    `json:"paymentTermsDays"`
	LeadTimeDays     int    `json:"leadTimeDays"`
	Notes            string `json:"notes"`
}

type Courier struct {
	ID            string           `json:"id"`
	Name          string           `json:"name"`
	Phone         string           `json:"phone"`
	Email         string           `json:"email"`
	AccountNumber string           `json:"accountNumber"`
	TrackingURL   string           `json:"trackingUrl"`
	Notes         string           `json:"notes"`
	ArchivedAt    *string          `json:"archivedAt"`
	CreatedAt     string           `json:"createdAt"`
	UpdatedAt     string           `json:"updatedAt"`
	Services      []CourierService `json:"services"`
}

type CourierInput struct {
	Name          string `json:"name"`
	Phone         string `json:"phone"`
	Email         string `json:"email"`
	AccountNumber string `json:"accountNumber"`
	TrackingURL   string `json:"trackingUrl"`
	Notes         string `json:"notes"`
}

type CourierService struct {
	ID                   string  `json:"id"`
	CourierID            string  `json:"courierId"`
	Name                 string  `json:"name"`
	PricingModel         string  `json:"pricingModel"`
	BaseCents            int64   `json:"baseCents"`
	PerKGCents           int64   `json:"perKgCents"`
	PerKMCents           int64   `json:"perKmCents"`
	MinimumCents         int64   `json:"minimumCents"`
	FreeOverCents        *int64  `json:"freeOverCents"`
	FuelSurchargePercent float64 `json:"fuelSurchargePercent"`
	Zone                 string  `json:"zone"`
	Notes                string  `json:"notes"`
	ArchivedAt           *string `json:"archivedAt"`
	CreatedAt            string  `json:"createdAt"`
	UpdatedAt            string  `json:"updatedAt"`
}

type CourierServiceInput struct {
	Name                 string  `json:"name"`
	PricingModel         string  `json:"pricingModel"`
	BaseCents            int64   `json:"baseCents"`
	PerKGCents           int64   `json:"perKgCents"`
	PerKMCents           int64   `json:"perKmCents"`
	MinimumCents         int64   `json:"minimumCents"`
	FreeOverCents        *int64  `json:"freeOverCents"`
	FuelSurchargePercent float64 `json:"fuelSurchargePercent"`
	Zone                 string  `json:"zone"`
	Notes                string  `json:"notes"`
}

func normalizeSupplierInput(in SupplierInput) SupplierInput {
	in.Name = strings.TrimSpace(in.Name)
	in.ContactPerson = strings.TrimSpace(in.ContactPerson)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(in.Email)
	in.Website = strings.TrimSpace(in.Website)
	in.AccountNumber = strings.TrimSpace(in.AccountNumber)
	in.VATNumber = strings.TrimSpace(in.VATNumber)
	in.Address = strings.TrimSpace(in.Address)
	in.Notes = strings.TrimSpace(in.Notes)
	return in
}

func validateOptionalEmail(field, value string, fields map[string]string) {
	if value == "" {
		return
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value {
		fields[field] = "Enter a valid email address"
	}
}

func validateOptionalWebURL(field, value string, fields map[string]string) {
	if value == "" {
		return
	}
	parsed, err := url.ParseRequestURI(value)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		fields[field] = "Enter an absolute HTTP or HTTPS URL"
	}
}

func validateSupplierInput(in SupplierInput) error {
	fields := map[string]string{}
	if in.Name == "" || len(in.Name) > 160 {
		fields["name"] = "Required (maximum 160 characters)"
	}
	if len(in.ContactPerson) > 160 || len(in.Phone) > 80 || len(in.Email) > 254 || len(in.Website) > 500 || len(in.AccountNumber) > 120 || len(in.VATNumber) > 80 || len(in.Address) > 1000 || len(in.Notes) > 4000 {
		fields["details"] = "One or more supplier fields exceed the supported length"
	}
	validateOptionalEmail("email", in.Email, fields)
	validateOptionalWebURL("website", in.Website, fields)
	if in.PaymentTermsDays < 0 || in.PaymentTermsDays > 365 {
		fields["paymentTermsDays"] = "Must be between 0 and 365"
	}
	if in.LeadTimeDays < 0 || in.LeadTimeDays > 365 {
		fields["leadTimeDays"] = "Must be between 0 and 365"
	}
	if len(fields) > 0 {
		return invalid("Invalid supplier details", fields)
	}
	return nil
}

func normalizeCourierInput(in CourierInput) CourierInput {
	in.Name = strings.TrimSpace(in.Name)
	in.Phone = strings.TrimSpace(in.Phone)
	in.Email = strings.TrimSpace(in.Email)
	in.AccountNumber = strings.TrimSpace(in.AccountNumber)
	in.TrackingURL = strings.TrimSpace(in.TrackingURL)
	in.Notes = strings.TrimSpace(in.Notes)
	return in
}

func validateCourierInput(in CourierInput) error {
	fields := map[string]string{}
	if in.Name == "" || len(in.Name) > 160 {
		fields["name"] = "Required (maximum 160 characters)"
	}
	if len(in.Phone) > 80 || len(in.Email) > 254 || len(in.AccountNumber) > 120 || len(in.TrackingURL) > 1000 || len(in.Notes) > 4000 {
		fields["details"] = "One or more courier fields exceed the supported length"
	}
	validateOptionalEmail("email", in.Email, fields)
	validateOptionalWebURL("trackingUrl", in.TrackingURL, fields)
	if len(fields) > 0 {
		return invalid("Invalid courier details", fields)
	}
	return nil
}

func normalizeCourierServiceInput(in CourierServiceInput) CourierServiceInput {
	in.Name = strings.TrimSpace(in.Name)
	in.PricingModel = strings.TrimSpace(in.PricingModel)
	in.Zone = strings.TrimSpace(in.Zone)
	in.Notes = strings.TrimSpace(in.Notes)
	return in
}

func validateCourierServiceInput(in CourierServiceInput) error {
	fields := map[string]string{}
	if in.Name == "" || len(in.Name) > 160 {
		fields["name"] = "Required (maximum 160 characters)"
	}
	switch in.PricingModel {
	case "flat", "per_kg", "per_km", "zone", "percent_value", "manual":
	default:
		fields["pricingModel"] = "Unsupported pricing model"
	}
	if in.BaseCents < 0 || in.PerKGCents < 0 || in.PerKMCents < 0 || in.MinimumCents < 0 || (in.FreeOverCents != nil && *in.FreeOverCents < 0) {
		fields["costs"] = "Amounts must be zero or greater"
	}
	if math.IsNaN(in.FuelSurchargePercent) || math.IsInf(in.FuelSurchargePercent, 0) || in.FuelSurchargePercent < 0 || in.FuelSurchargePercent > 100 {
		fields["fuelSurchargePercent"] = "Must be between 0 and 100"
	}
	if len(in.Zone) > 120 || len(in.Notes) > 4000 {
		fields["details"] = "Zone or notes exceed the supported length"
	}
	if len(fields) > 0 {
		return invalid("Invalid courier service details", fields)
	}
	return nil
}

func ensureUniqueName(q queryer, table, name, exceptID string) error {
	var count int
	query := fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE lower(name)=lower(?) AND id<>?", table)
	if err := q.QueryRow(query, name, exceptID).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return appErr(http.StatusConflict, "NAME_ALREADY_EXISTS", "A record with this name already exists")
	}
	return nil
}

func (s *Service) CreateSupplier(input SupplierInput) (Supplier, error) {
	in := normalizeSupplierInput(input)
	if err := validateSupplierInput(in); err != nil {
		return Supplier{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Supplier{}, err
	}
	defer tx.Rollback()
	if err := ensureUniqueName(tx, "suppliers", in.Name, ""); err != nil {
		return Supplier{}, err
	}
	now := nowISO()
	id := newID("supplier")
	_, err = tx.Exec(`INSERT INTO suppliers(id,name,contact_person,phone,email,website,account_number,vat_number,address,payment_terms_days,lead_time_days,notes,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, in.Name, in.ContactPerson, in.Phone, in.Email, in.Website, in.AccountNumber, in.VATNumber, in.Address, in.PaymentTermsDays, in.LeadTimeDays, in.Notes, now, now)
	if err != nil {
		return Supplier{}, err
	}
	detail, _ := json.Marshal(map[string]any{"paymentTermsDays": in.PaymentTermsDays, "leadTimeDays": in.LeadTimeDays})
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_created", id, string(detail)); err != nil {
		return Supplier{}, err
	}
	if err = tx.Commit(); err != nil {
		return Supplier{}, err
	}
	return s.GetSupplier(id)
}

func (s *Service) UpdateSupplier(id string, input SupplierInput) (Supplier, error) {
	id = strings.TrimSpace(id)
	in := normalizeSupplierInput(input)
	if err := validateSupplierInput(in); err != nil {
		return Supplier{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Supplier{}, err
	}
	defer tx.Rollback()
	var archived sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM suppliers WHERE id=?", id).Scan(&archived); err == sql.ErrNoRows {
		return Supplier{}, notFound("Supplier", id)
	} else if err != nil {
		return Supplier{}, err
	}
	if archived.Valid {
		return Supplier{}, appErr(http.StatusConflict, "SUPPLIER_ARCHIVED", "Restore the supplier before editing it")
	}
	current, err := scanSupplier(tx.QueryRow("SELECT id,name,contact_person,phone,email,website,account_number,vat_number,address,payment_terms_days,lead_time_days,notes,archived_at,created_at,updated_at FROM suppliers WHERE id=?", id))
	if err != nil {
		return Supplier{}, err
	}
	if current.Name == in.Name && current.ContactPerson == in.ContactPerson && current.Phone == in.Phone && current.Email == in.Email && current.Website == in.Website && current.AccountNumber == in.AccountNumber && current.VATNumber == in.VATNumber && current.Address == in.Address && current.PaymentTermsDays == in.PaymentTermsDays && current.LeadTimeDays == in.LeadTimeDays && current.Notes == in.Notes {
		if err := tx.Commit(); err != nil {
			return Supplier{}, err
		}
		return current, nil
	}
	if err := ensureUniqueName(tx, "suppliers", in.Name, id); err != nil {
		return Supplier{}, err
	}
	now := nowISO()
	_, err = tx.Exec(`UPDATE suppliers SET name=?,contact_person=?,phone=?,email=?,website=?,account_number=?,vat_number=?,address=?,payment_terms_days=?,lead_time_days=?,notes=?,updated_at=? WHERE id=?`,
		in.Name, in.ContactPerson, in.Phone, in.Email, in.Website, in.AccountNumber, in.VATNumber, in.Address, in.PaymentTermsDays, in.LeadTimeDays, in.Notes, now, id)
	if err != nil {
		return Supplier{}, err
	}
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "supplier_updated", id, `{}`); err != nil {
		return Supplier{}, err
	}
	if err = tx.Commit(); err != nil {
		return Supplier{}, err
	}
	return s.GetSupplier(id)
}

func (s *Service) SetSupplierArchived(id string, archived bool) (Supplier, error) {
	id = strings.TrimSpace(id)
	tx, err := s.DB.Begin()
	if err != nil {
		return Supplier{}, err
	}
	defer tx.Rollback()
	var current sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM suppliers WHERE id=?", id).Scan(&current); err == sql.ErrNoRows {
		return Supplier{}, notFound("Supplier", id)
	} else if err != nil {
		return Supplier{}, err
	}
	if current.Valid == archived {
		if err := tx.Commit(); err != nil {
			return Supplier{}, err
		}
		return s.GetSupplier(id)
	}
	now := nowISO()
	var value any
	action := "supplier_restored"
	if archived {
		value = now
		action = "supplier_archived"
	}
	_, err = tx.Exec("UPDATE suppliers SET archived_at=?,updated_at=? WHERE id=?", value, now, id)
	if err != nil {
		return Supplier{}, err
	}
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", action, id, `{}`); err != nil {
		return Supplier{}, err
	}
	if err = tx.Commit(); err != nil {
		return Supplier{}, err
	}
	return s.GetSupplier(id)
}

func (s *Service) ListSuppliers(includeArchived bool) ([]Supplier, error) {
	query := `SELECT id,name,contact_person,phone,email,website,account_number,vat_number,address,payment_terms_days,lead_time_days,notes,archived_at,created_at,updated_at FROM suppliers`
	if !includeArchived {
		query += " WHERE archived_at IS NULL"
	}
	query += " ORDER BY name COLLATE NOCASE"
	rows, err := s.DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Supplier{}
	for rows.Next() {
		v, err := scanSupplier(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) GetSupplier(id string) (Supplier, error) {
	return scanSupplier(s.DB.QueryRow(`SELECT id,name,contact_person,phone,email,website,account_number,vat_number,address,payment_terms_days,lead_time_days,notes,archived_at,created_at,updated_at FROM suppliers WHERE id=?`, id))
}

func scanSupplier(row interface{ Scan(...any) error }) (Supplier, error) {
	var v Supplier
	var archived sql.NullString
	err := row.Scan(&v.ID, &v.Name, &v.ContactPerson, &v.Phone, &v.Email, &v.Website, &v.AccountNumber, &v.VATNumber, &v.Address, &v.PaymentTermsDays, &v.LeadTimeDays, &v.Notes, &archived, &v.CreatedAt, &v.UpdatedAt)
	if err == sql.ErrNoRows {
		return Supplier{}, notFound("Supplier", "")
	}
	if err != nil {
		return Supplier{}, err
	}
	if archived.Valid {
		x := archived.String
		v.ArchivedAt = &x
	}
	return v, nil
}

func (s *Service) CreateCourier(input CourierInput) (Courier, error) {
	in := normalizeCourierInput(input)
	if err := validateCourierInput(in); err != nil {
		return Courier{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Courier{}, err
	}
	defer tx.Rollback()
	if err := ensureUniqueName(tx, "couriers", in.Name, ""); err != nil {
		return Courier{}, err
	}
	now := nowISO()
	id := newID("courier")
	_, err = tx.Exec(`INSERT INTO couriers(id,name,phone,email,account_number,tracking_url,notes,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?)`, id, in.Name, in.Phone, in.Email, in.AccountNumber, in.TrackingURL, in.Notes, now, now)
	if err != nil {
		return Courier{}, err
	}
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "courier_created", id, `{}`); err != nil {
		return Courier{}, err
	}
	if err = tx.Commit(); err != nil {
		return Courier{}, err
	}
	return s.GetCourier(id)
}

func (s *Service) UpdateCourier(id string, input CourierInput) (Courier, error) {
	id = strings.TrimSpace(id)
	in := normalizeCourierInput(input)
	if err := validateCourierInput(in); err != nil {
		return Courier{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return Courier{}, err
	}
	defer tx.Rollback()
	var archived sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM couriers WHERE id=?", id).Scan(&archived); err == sql.ErrNoRows {
		return Courier{}, notFound("Courier", id)
	} else if err != nil {
		return Courier{}, err
	}
	if archived.Valid {
		return Courier{}, appErr(http.StatusConflict, "COURIER_ARCHIVED", "Restore the courier before editing it")
	}
	current, err := scanCourier(tx.QueryRow("SELECT id,name,phone,email,account_number,tracking_url,notes,archived_at,created_at,updated_at FROM couriers WHERE id=?", id))
	if err != nil {
		return Courier{}, err
	}
	if current.Name == in.Name && current.Phone == in.Phone && current.Email == in.Email && current.AccountNumber == in.AccountNumber && current.TrackingURL == in.TrackingURL && current.Notes == in.Notes {
		if err := tx.Commit(); err != nil {
			return Courier{}, err
		}
		return current, nil
	}
	if err := ensureUniqueName(tx, "couriers", in.Name, id); err != nil {
		return Courier{}, err
	}
	now := nowISO()
	_, err = tx.Exec("UPDATE couriers SET name=?,phone=?,email=?,account_number=?,tracking_url=?,notes=?,updated_at=? WHERE id=?", in.Name, in.Phone, in.Email, in.AccountNumber, in.TrackingURL, in.Notes, now, id)
	if err != nil {
		return Courier{}, err
	}
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "courier_updated", id, `{}`); err != nil {
		return Courier{}, err
	}
	if err = tx.Commit(); err != nil {
		return Courier{}, err
	}
	return s.GetCourier(id)
}

func (s *Service) SetCourierArchived(id string, archived bool) (Courier, error) {
	id = strings.TrimSpace(id)
	tx, err := s.DB.Begin()
	if err != nil {
		return Courier{}, err
	}
	defer tx.Rollback()
	var current sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM couriers WHERE id=?", id).Scan(&current); err == sql.ErrNoRows {
		return Courier{}, notFound("Courier", id)
	} else if err != nil {
		return Courier{}, err
	}
	if current.Valid == archived {
		if err := tx.Commit(); err != nil {
			return Courier{}, err
		}
		return s.GetCourier(id)
	}
	now := nowISO()
	var value any
	action := "courier_restored"
	if archived {
		value = now
		action = "courier_archived"
	}
	if _, err = tx.Exec("UPDATE couriers SET archived_at=?,updated_at=? WHERE id=?", value, now, id); err != nil {
		return Courier{}, err
	}
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", action, id, `{}`); err != nil {
		return Courier{}, err
	}
	if err = tx.Commit(); err != nil {
		return Courier{}, err
	}
	return s.GetCourier(id)
}

func (s *Service) ListCouriers(includeArchived bool) ([]Courier, error) {
	query := `SELECT id,name,phone,email,account_number,tracking_url,notes,archived_at,created_at,updated_at FROM couriers`
	if !includeArchived {
		query += " WHERE archived_at IS NULL"
	}
	query += " ORDER BY name COLLATE NOCASE"
	rows, err := s.DB.Query(query)
	if err != nil {
		return nil, err
	}
	out := []Courier{}
	for rows.Next() {
		v, err := scanCourier(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for i := range out {
		services, err := s.ListCourierServices(out[i].ID, includeArchived)
		if err != nil {
			return nil, err
		}
		out[i].Services = services
	}
	return out, nil
}

func (s *Service) GetCourier(id string) (Courier, error) {
	v, err := scanCourier(s.DB.QueryRow(`SELECT id,name,phone,email,account_number,tracking_url,notes,archived_at,created_at,updated_at FROM couriers WHERE id=?`, id))
	if err != nil {
		return Courier{}, err
	}
	v.Services, err = s.ListCourierServices(id, false)
	return v, err
}

func scanCourier(row interface{ Scan(...any) error }) (Courier, error) {
	var v Courier
	var archived sql.NullString
	err := row.Scan(&v.ID, &v.Name, &v.Phone, &v.Email, &v.AccountNumber, &v.TrackingURL, &v.Notes, &archived, &v.CreatedAt, &v.UpdatedAt)
	if err == sql.ErrNoRows {
		return Courier{}, notFound("Courier", "")
	}
	if err != nil {
		return Courier{}, err
	}
	if archived.Valid {
		x := archived.String
		v.ArchivedAt = &x
	}
	v.Services = []CourierService{}
	return v, nil
}

func (s *Service) CreateCourierService(courierID string, input CourierServiceInput) (CourierService, error) {
	courierID = strings.TrimSpace(courierID)
	in := normalizeCourierServiceInput(input)
	if err := validateCourierServiceInput(in); err != nil {
		return CourierService{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return CourierService{}, err
	}
	defer tx.Rollback()
	var archived sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM couriers WHERE id=?", courierID).Scan(&archived); err == sql.ErrNoRows {
		return CourierService{}, notFound("Courier", courierID)
	} else if err != nil {
		return CourierService{}, err
	}
	if archived.Valid {
		return CourierService{}, appErr(http.StatusConflict, "COURIER_ARCHIVED", "Restore the courier before adding services")
	}
	var duplicate int
	if err := tx.QueryRow("SELECT COUNT(*) FROM courier_services WHERE courier_id=? AND lower(name)=lower(?)", courierID, in.Name).Scan(&duplicate); err != nil {
		return CourierService{}, err
	}
	if duplicate > 0 {
		return CourierService{}, appErr(http.StatusConflict, "NAME_ALREADY_EXISTS", "This courier already has a service with that name")
	}
	now := nowISO()
	id := newID("courier-service")
	_, err = tx.Exec(`INSERT INTO courier_services(id,courier_id,name,pricing_model,base_cents,per_kg_cents,per_km_cents,minimum_cents,free_over_cents,fuel_surcharge_percent,zone,notes,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		id, courierID, in.Name, in.PricingModel, in.BaseCents, in.PerKGCents, in.PerKMCents, in.MinimumCents, in.FreeOverCents, in.FuelSurchargePercent, in.Zone, in.Notes, now, now)
	if err != nil {
		return CourierService{}, err
	}
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "courier_service_created", id, `{}`); err != nil {
		return CourierService{}, err
	}
	if err := tx.Commit(); err != nil {
		return CourierService{}, err
	}
	return s.GetCourierService(id)
}

func (s *Service) UpdateCourierService(id string, input CourierServiceInput) (CourierService, error) {
	id = strings.TrimSpace(id)
	in := normalizeCourierServiceInput(input)
	if err := validateCourierServiceInput(in); err != nil {
		return CourierService{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return CourierService{}, err
	}
	defer tx.Rollback()
	current, err := scanCourierService(tx.QueryRow("SELECT id,courier_id,name,pricing_model,base_cents,per_kg_cents,per_km_cents,minimum_cents,free_over_cents,fuel_surcharge_percent,zone,notes,archived_at,created_at,updated_at FROM courier_services WHERE id=?", id))
	if err != nil {
		return CourierService{}, err
	}
	courierID := current.CourierID
	var courierArchived sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM couriers WHERE id=?", courierID).Scan(&courierArchived); err != nil {
		return CourierService{}, err
	}
	if courierArchived.Valid {
		return CourierService{}, appErr(http.StatusConflict, "COURIER_ARCHIVED", "Restore the courier before editing its services")
	}
	if current.ArchivedAt != nil {
		return CourierService{}, appErr(http.StatusConflict, "COURIER_SERVICE_ARCHIVED", "Restore the courier service before editing it")
	}
	var duplicate int
	if err := tx.QueryRow("SELECT COUNT(*) FROM courier_services WHERE courier_id=? AND lower(name)=lower(?) AND id<>?", courierID, in.Name, id).Scan(&duplicate); err != nil {
		return CourierService{}, err
	}
	if duplicate > 0 {
		return CourierService{}, appErr(http.StatusConflict, "NAME_ALREADY_EXISTS", "This courier already has a service with that name")
	}
	if current.Name == in.Name && current.PricingModel == in.PricingModel && current.BaseCents == in.BaseCents && current.PerKGCents == in.PerKGCents && current.PerKMCents == in.PerKMCents && current.MinimumCents == in.MinimumCents && sameOptionalValue(current.FreeOverCents, in.FreeOverCents) && current.FuelSurchargePercent == in.FuelSurchargePercent && current.Zone == in.Zone && current.Notes == in.Notes {
		if err := tx.Commit(); err != nil {
			return CourierService{}, err
		}
		return current, nil
	}
	now := nowISO()
	_, err = tx.Exec(`UPDATE courier_services SET name=?,pricing_model=?,base_cents=?,per_kg_cents=?,per_km_cents=?,minimum_cents=?,free_over_cents=?,fuel_surcharge_percent=?,zone=?,notes=?,updated_at=? WHERE id=?`,
		in.Name, in.PricingModel, in.BaseCents, in.PerKGCents, in.PerKMCents, in.MinimumCents, in.FreeOverCents, in.FuelSurchargePercent, in.Zone, in.Notes, now, id)
	if err != nil {
		return CourierService{}, err
	}
	if _, err = tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "courier_service_updated", id, `{}`); err != nil {
		return CourierService{}, err
	}
	if err := tx.Commit(); err != nil {
		return CourierService{}, err
	}
	return s.GetCourierService(id)
}

func (s *Service) SetCourierServiceArchived(id string, archived bool) (CourierService, error) {
	id = strings.TrimSpace(id)
	tx, err := s.DB.Begin()
	if err != nil {
		return CourierService{}, err
	}
	defer tx.Rollback()
	var current sql.NullString
	if err := tx.QueryRow("SELECT archived_at FROM courier_services WHERE id=?", id).Scan(&current); errors.Is(err, sql.ErrNoRows) {
		return CourierService{}, notFound("Courier service", id)
	} else if err != nil {
		return CourierService{}, err
	}
	if current.Valid == archived {
		if err := tx.Commit(); err != nil {
			return CourierService{}, err
		}
		return s.GetCourierService(id)
	}
	now := nowISO()
	var value any
	action := "courier_service_restored"
	if archived {
		value = now
		action = "courier_service_archived"
	}
	if _, err := tx.Exec("UPDATE courier_services SET archived_at=?,updated_at=? WHERE id=?", value, now, id); err != nil {
		return CourierService{}, err
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", action, id, `{}`); err != nil {
		return CourierService{}, err
	}
	if err := tx.Commit(); err != nil {
		return CourierService{}, err
	}
	return s.GetCourierService(id)
}

func (s *Service) ListCourierServices(courierID string, includeArchived bool) ([]CourierService, error) {
	var exists int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM couriers WHERE id=?", courierID).Scan(&exists); err != nil {
		return nil, err
	}
	if exists == 0 {
		return nil, notFound("Courier", courierID)
	}
	query := `SELECT id,courier_id,name,pricing_model,base_cents,per_kg_cents,per_km_cents,minimum_cents,free_over_cents,fuel_surcharge_percent,zone,notes,archived_at,created_at,updated_at FROM courier_services WHERE courier_id=?`
	if !includeArchived {
		query += " AND archived_at IS NULL"
	}
	query += " ORDER BY name COLLATE NOCASE"
	rows, err := s.DB.Query(query, courierID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CourierService{}
	for rows.Next() {
		v, err := scanCourierService(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Service) GetCourierService(id string) (CourierService, error) {
	return scanCourierService(s.DB.QueryRow(`SELECT id,courier_id,name,pricing_model,base_cents,per_kg_cents,per_km_cents,minimum_cents,free_over_cents,fuel_surcharge_percent,zone,notes,archived_at,created_at,updated_at FROM courier_services WHERE id=?`, id))
}

func scanCourierService(row interface{ Scan(...any) error }) (CourierService, error) {
	var v CourierService
	var free sql.NullInt64
	var archived sql.NullString
	err := row.Scan(&v.ID, &v.CourierID, &v.Name, &v.PricingModel, &v.BaseCents, &v.PerKGCents, &v.PerKMCents, &v.MinimumCents, &free, &v.FuelSurchargePercent, &v.Zone, &v.Notes, &archived, &v.CreatedAt, &v.UpdatedAt)
	if err == sql.ErrNoRows {
		return CourierService{}, notFound("Courier service", "")
	}
	if err != nil {
		return CourierService{}, err
	}
	if free.Valid {
		x := free.Int64
		v.FreeOverCents = &x
	}
	if archived.Valid {
		x := archived.String
		v.ArchivedAt = &x
	}
	return v, nil
}
