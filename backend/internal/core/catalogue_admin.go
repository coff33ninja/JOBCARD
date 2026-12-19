package core

import (
	"database/sql"
	"encoding/json"
	"regexp"
	"strings"
)

type ServiceCreateInput struct {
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
}

type ServiceCategoryInput struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	SortOrder int    `json:"sortOrder"`
}

type ServiceCategoryUpdateInput struct {
	Label     string `json:"label"`
	SortOrder int    `json:"sortOrder"`
}

var serviceCodePatternAdmin = regexp.MustCompile("^[A-Z0-9]+(?:-[A-Z0-9]+)*$")
var serviceCategoryKeyPatternAdmin = regexp.MustCompile("^[a-z0-9]+(?:-[a-z0-9]+)*$")

func (s *Service) CreateCatalogueService(input ServiceCreateInput) (CatalogueService, error) {
	in := input
	in.Code = strings.ToUpper(strings.TrimSpace(in.Code))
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
	if in.Name == "" || len(in.Name) > 160 || len(in.Code) > 40 || !serviceCodePatternAdmin.MatchString(in.Code) {
		return CatalogueService{}, invalid("Invalid service code or name", map[string]string{"code": "Use 1-40 uppercase letters, numbers and hyphens", "name": "Required (maximum 160 characters)"})
	}
	if !validDeliveryModes[in.DeliveryMode] || !validPriceBases[in.PriceBasis] || !validPriceUnits[in.PriceUnit] || !validBookingAction[in.BookingAction] {
		return CatalogueService{}, invalid("Invalid service catalogue fields", map[string]string{"deliveryMode": "Choose a supported delivery mode", "priceBasis": "Choose a supported price basis", "priceUnit": "Choose a supported price unit", "bookingAction": "Choose a supported booking action"})
	}
	if (in.PriceBasis == "custom" && in.PriceCents != nil) || (in.PriceBasis != "custom" && (in.PriceCents == nil || *in.PriceCents < 0)) {
		return CatalogueService{}, invalid("Price does not match the selected price basis", map[string]string{"priceCents": "Custom services must not have a price; other services require a non-negative price"})
	}
	if len(in.Description) > 4000 || len(in.Outcome) > 2000 || len(in.Exclusions) > 2000 || len(in.Notes) > 2000 || len(in.DurationText) > 120 {
		return CatalogueService{}, invalid("Service text is too long", map[string]string{"description": "Text fields exceed their allowed lengths"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return CatalogueService{}, err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM service_categories WHERE key=?", in.Category).Scan(&count); err != nil {
		return CatalogueService{}, err
	}
	if count == 0 {
		return CatalogueService{}, invalid("Unknown service category", map[string]string{"category": "Choose a valid category"})
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM services WHERE code=?", in.Code).Scan(&count); err != nil {
		return CatalogueService{}, err
	}
	if count > 0 {
		return CatalogueService{}, appErr(409, "SERVICE_CODE_EXISTS", "A service with this code already exists")
	}
	now, id := nowISO(), newID("svc")
	_, err = tx.Exec("INSERT INTO services(id,code,name,category,delivery_mode,price_basis,price_cents,price_unit,duration_text,description,outcome,exclusions,notes,quote_required,booking_action,sort_order,active,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,1,?,?)",
		id, in.Code, in.Name, in.Category, in.DeliveryMode, in.PriceBasis, in.PriceCents, in.PriceUnit, in.DurationText, in.Description, in.Outcome, in.Exclusions, in.Notes, boolInt(in.QuoteRequired), in.BookingAction, in.SortOrder, now, now)
	if err != nil {
		return CatalogueService{}, err
	}
	if in.PriceCents != nil {
		if err := insertServicePriceHistory(tx, id, in.PriceBasis, in.PriceCents, now, "initial catalogue entry"); err != nil {
			return CatalogueService{}, err
		}
	}
	detail, _ := json.Marshal(map[string]any{"code": in.Code, "category": in.Category, "priceBasis": in.PriceBasis})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "service_catalogue_created", id, string(detail)); err != nil {
		return CatalogueService{}, err
	}
	if err := tx.Commit(); err != nil {
		return CatalogueService{}, err
	}
	return s.GetService(id)
}

func validateServiceCategoryKeyAdmin(key string) error {
	if len(key) == 0 || len(key) > 48 || !serviceCategoryKeyPatternAdmin.MatchString(key) {
		return invalid("Invalid category key", map[string]string{"key": "Use 1-48 lowercase letters, numbers and hyphens"})
	}
	return nil
}
func validateServiceCategoryLabelAdmin(label string) error {
	if strings.TrimSpace(label) == "" || len(strings.TrimSpace(label)) > 100 {
		return invalid("Invalid category label", map[string]string{"label": "Required (maximum 100 characters)"})
	}
	return nil
}

func (s *Service) CreateServiceCategory(input ServiceCategoryInput) (ServiceCategory, error) {
	in := input
	in.Key = strings.TrimSpace(in.Key)
	in.Label = strings.TrimSpace(in.Label)
	if err := validateServiceCategoryKeyAdmin(in.Key); err != nil {
		return ServiceCategory{}, err
	}
	if err := validateServiceCategoryLabelAdmin(in.Label); err != nil {
		return ServiceCategory{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return ServiceCategory{}, err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM service_categories WHERE key=?", in.Key).Scan(&count); err != nil {
		return ServiceCategory{}, err
	}
	if count > 0 {
		return ServiceCategory{}, appErr(409, "CATEGORY_EXISTS", "A category with this key already exists")
	}
	now := nowISO()
	if _, err := tx.Exec("INSERT INTO service_categories(key,label,sort_order) VALUES(?,?,?)", in.Key, in.Label, in.SortOrder); err != nil {
		return ServiceCategory{}, err
	}
	detail, _ := json.Marshal(map[string]any{"label": in.Label, "sortOrder": in.SortOrder})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "service_category_created", in.Key, string(detail)); err != nil {
		return ServiceCategory{}, err
	}
	if err := tx.Commit(); err != nil {
		return ServiceCategory{}, err
	}
	return ServiceCategory{Key: in.Key, Label: in.Label, SortOrder: in.SortOrder}, nil
}

func (s *Service) UpdateServiceCategory(key string, input ServiceCategoryUpdateInput) (ServiceCategory, error) {
	key = strings.TrimSpace(key)
	input.Label = strings.TrimSpace(input.Label)
	if err := validateServiceCategoryKeyAdmin(key); err != nil {
		return ServiceCategory{}, err
	}
	if err := validateServiceCategoryLabelAdmin(input.Label); err != nil {
		return ServiceCategory{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return ServiceCategory{}, err
	}
	defer tx.Rollback()
	var count int
	if err := tx.QueryRow("SELECT COUNT(*) FROM service_categories WHERE key=?", key).Scan(&count); err != nil {
		return ServiceCategory{}, err
	}
	if count == 0 {
		return ServiceCategory{}, notFound("Service category", key)
	}
	var currentLabel string
	var currentSortOrder int
	if err := tx.QueryRow("SELECT label,sort_order FROM service_categories WHERE key=?", key).Scan(&currentLabel, &currentSortOrder); err != nil {
		return ServiceCategory{}, err
	}
	if currentLabel == input.Label && currentSortOrder == input.SortOrder {
		if err := tx.Commit(); err != nil {
			return ServiceCategory{}, err
		}
		return ServiceCategory{Key: key, Label: currentLabel, SortOrder: currentSortOrder}, nil
	}
	now := nowISO()
	if _, err := tx.Exec("UPDATE service_categories SET label=?,sort_order=? WHERE key=?", input.Label, input.SortOrder, key); err != nil {
		return ServiceCategory{}, err
	}
	detail, _ := json.Marshal(map[string]any{"label": input.Label, "sortOrder": input.SortOrder})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "service_category_updated", key, string(detail)); err != nil {
		return ServiceCategory{}, err
	}
	if err := tx.Commit(); err != nil {
		return ServiceCategory{}, err
	}
	return ServiceCategory{Key: key, Label: input.Label, SortOrder: input.SortOrder}, nil
}

func (s *Service) DeleteServiceCategory(key string) error {
	key = strings.TrimSpace(key)
	if err := validateServiceCategoryKeyAdmin(key); err != nil {
		return err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var exists, used int
	if err := tx.QueryRow("SELECT COUNT(*) FROM service_categories WHERE key=?", key).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return notFound("Service category", key)
	}
	if err := tx.QueryRow("SELECT COUNT(*) FROM services WHERE category=?", key).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return appErr(409, "CATEGORY_IN_USE", "This category cannot be deleted while services use it")
	}
	if _, err := tx.Exec("DELETE FROM service_categories WHERE key=?", key); err != nil {
		return err
	}
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", nowISO(), "api", "service_category_deleted", key, "{}"); err != nil {
		return err
	}
	return tx.Commit()
}

// Keep the SQL import type referenced here to make transaction semantics explicit for the package API.
var _ *sql.Tx
