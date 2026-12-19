// Package core is the single place business rules are enforced. The HTTP API
// (and later the MCP server) are thin wrappers over Service.
package core

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"jobcard/internal/branding"
	"jobcard/internal/domain"
)

// ---------- errors ----------

type AppError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string]string
}

func (e *AppError) Error() string { return e.Code + ": " + e.Message }

func appErr(status int, code, msg string) *AppError {
	return &AppError{Status: status, Code: code, Message: msg}
}

func invalid(msg string, fields map[string]string) *AppError {
	return &AppError{Status: http.StatusBadRequest, Code: "VALIDATION_FAILED", Message: msg, Fields: fields}
}

func notFound(what, id string) *AppError {
	return appErr(http.StatusNotFound, "NOT_FOUND", fmt.Sprintf("%s %s not found", what, id))
}

// ---------- optional JSON fields (absent vs null vs value) ----------

type Opt[T any] struct {
	Set bool
	Val *T
}

func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Val = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Val = &v
	return nil
}

// Or returns the value when present and non-null, else def.
func (o Opt[T]) Or(def T) T {
	if o.Set && o.Val != nil {
		return *o.Val
	}
	return def
}

// ---------- service ----------

func sameOptionalValue[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

type Service struct {
	DB         *sql.DB
	Today      func() string
	DataDir    string
	DBPath     string
	ClientsDir string
}

type queryer interface {
	Query(q string, args ...any) (*sql.Rows, error)
	QueryRow(q string, args ...any) *sql.Row
	Exec(q string, args ...any) (sql.Result, error)
}

const schema = `
CREATE TABLE IF NOT EXISTS clients(
  id TEXT PRIMARY KEY, name TEXT NOT NULL,
  contact TEXT NOT NULL DEFAULT '', phone TEXT NOT NULL DEFAULT '', email TEXT NOT NULL DEFAULT '',
  address TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL, archived_at TEXT);
CREATE TABLE IF NOT EXISTS documents(
  id TEXT PRIMARY KEY, type TEXT NOT NULL, number TEXT UNIQUE,
  client_id TEXT NOT NULL REFERENCES clients(id),
  job_card_id TEXT, quotation_id TEXT,
  issue_date TEXT, due_date TEXT, valid_until TEXT, follow_up_date TEXT,
  reference TEXT NOT NULL, scope TEXT NOT NULL DEFAULT '',
  work_items TEXT NOT NULL DEFAULT '[]', lines TEXT NOT NULL DEFAULT '[]',
  intake_items TEXT NOT NULL DEFAULT '[]', diagnostic_sections TEXT NOT NULL DEFAULT '[]',
  authorization TEXT NOT NULL DEFAULT '{}',
  tax_cents INTEGER NOT NULL DEFAULT 0, subtotal_cents INTEGER NOT NULL DEFAULT 0, total_cents INTEGER NOT NULL DEFAULT 0,
  deposit_cents INTEGER, status TEXT NOT NULL, archived_at TEXT, revision_of_quotation_id TEXT,
  terms TEXT NOT NULL DEFAULT '', exclusions TEXT NOT NULL DEFAULT '', turnaround TEXT NOT NULL DEFAULT '', notes TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL, updated_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS idx_documents_client ON documents(client_id);
CREATE INDEX IF NOT EXISTS idx_documents_type ON documents(type);
CREATE TABLE IF NOT EXISTS document_revisions(
  id TEXT PRIMARY KEY, document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
  recorded_at TEXT NOT NULL, snapshot TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS idx_document_revisions_document ON document_revisions(document_id, recorded_at);
CREATE TABLE IF NOT EXISTS payments(
  id TEXT PRIMARY KEY, document_id TEXT NOT NULL REFERENCES documents(id),
  date TEXT NOT NULL, amount_cents INTEGER NOT NULL, method TEXT NOT NULL, reference TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS idx_payments_doc ON payments(document_id);
CREATE TABLE IF NOT EXISTS settings(id INTEGER PRIMARY KEY CHECK(id=1), json TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS audit_log(
  id INTEGER PRIMARY KEY AUTOINCREMENT, ts TEXT NOT NULL, source TEXT NOT NULL,
  action TEXT NOT NULL, target TEXT NOT NULL DEFAULT '', detail TEXT NOT NULL DEFAULT '');
CREATE TABLE IF NOT EXISTS action_approvals(
  id TEXT PRIMARY KEY, action TEXT NOT NULL, target_id TEXT NOT NULL DEFAULT '',
  summary TEXT NOT NULL, payload TEXT NOT NULL, target_hash TEXT NOT NULL, target_snapshot TEXT NOT NULL,
  status TEXT NOT NULL CHECK(status IN ('pending','approved','rejected','executing','executed','failed','expired')),
  created_at TEXT NOT NULL, expires_at TEXT NOT NULL,
  decided_at TEXT, executed_at TEXT, result TEXT NOT NULL DEFAULT '');
CREATE INDEX IF NOT EXISTS idx_action_approvals_status ON action_approvals(status, created_at);
CREATE TABLE IF NOT EXISTS action_approval_idempotency(
  action TEXT NOT NULL,
  idempotency_key TEXT NOT NULL,
  request_fingerprint TEXT NOT NULL,
  approval_id TEXT NOT NULL REFERENCES action_approvals(id) ON DELETE RESTRICT,
  created_at TEXT NOT NULL,
  PRIMARY KEY(action,idempotency_key)
);
CREATE TRIGGER IF NOT EXISTS action_approval_idempotency_no_update
BEFORE UPDATE ON action_approval_idempotency
BEGIN SELECT RAISE(ABORT, 'action approval idempotency ledger is immutable'); END;
CREATE TRIGGER IF NOT EXISTS action_approval_idempotency_no_delete
BEFORE DELETE ON action_approval_idempotency
BEGIN SELECT RAISE(ABORT, 'action approval idempotency ledger is immutable'); END;
`

func NewService(dataDir, clientsDir string, today func() string) (*Service, error) {
	if err := EnsurePrivateDir(dataDir); err != nil {
		return nil, err
	}
	if clientsDir != "" {
		if err := EnsurePrivateDir(clientsDir); err != nil {
			return nil, fmt.Errorf("prepare client files directory: %w", err)
		}
	}
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	dsn := "file:" + filepath.ToSlash(dbPath) + "?_txlock=immediate&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1) // one connection per process; SQLite coordinates writers across processes.
	initialized := false
	defer func() {
		if !initialized {
			_ = db.Close()
		}
	}()
	if err := migrateDatabase(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database schema: %w", err)
	}
	if err := RestrictFilePermissions(dbPath); err != nil {
		db.Close()
		return nil, fmt.Errorf("restrict database file permissions: %w", err)
	}
	s := &Service{DB: db, Today: today, DataDir: dataDir, DBPath: dbPath, ClientsDir: clientsDir}
	def, _ := json.Marshal(defaultSettings())
	if _, err := db.Exec(`INSERT OR IGNORE INTO settings(id, json) VALUES(1, ?)`, string(def)); err != nil {
		return nil, err
	}
	initialized = true
	return s, nil
}

func ensureFollowUpDateColumn(q queryer) error {
	rows, err := q.Query(`PRAGMA table_info(documents)`)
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
		if name == "follow_up_date" {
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
	_, err = q.Exec(`ALTER TABLE documents ADD COLUMN follow_up_date TEXT`)
	return err
}

func ensureClientArchivedAtColumn(q queryer) error {
	rows, err := q.Query(`PRAGMA table_info(clients)`)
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
		if name == "archived_at" {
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
	_, err = q.Exec(`ALTER TABLE clients ADD COLUMN archived_at TEXT`)
	return err
}

func ensureDocumentReportColumns(q queryer) error {
	rows, err := q.Query(`PRAGMA table_info(documents)`)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}

	for _, column := range []struct{ name, definition string }{
		{"intake_items", `TEXT NOT NULL DEFAULT '[]'`},
		{"diagnostic_sections", `TEXT NOT NULL DEFAULT '[]'`},
		{"authorization", `TEXT NOT NULL DEFAULT '{}'`},
	} {
		if found[column.name] {
			continue
		}
		if _, err := q.Exec(`ALTER TABLE documents ADD COLUMN ` + column.name + ` ` + column.definition); err != nil {
			return err
		}
	}
	return nil
}

func ensureDocumentLifecycleColumns(q queryer) error {
	rows, err := q.Query(`PRAGMA table_info(documents)`)
	if err != nil {
		return err
	}
	found := map[string]bool{}
	for rows.Next() {
		var cid, notNull, primaryKey int
		var name, columnType string
		var defaultValue sql.NullString
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			rows.Close()
			return err
		}
		found[name] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, column := range []string{"archived_at", "revision_of_quotation_id"} {
		if found[column] {
			continue
		}
		if _, err := q.Exec(`ALTER TABLE documents ADD COLUMN ` + column + ` TEXT`); err != nil {
			return err
		}
	}
	_, err = q.Exec(`CREATE INDEX IF NOT EXISTS idx_documents_archived ON documents(archived_at)`)
	return err
}

func (s *Service) Close() error { return s.DB.Close() }

func defaultSettings() domain.Settings {
	return domain.Settings{DefaultTermsDays: 7, QuoteValidityDays: 14, BackupIntervalDays: 1, BackupRetentionCount: 14}
}

func pathsOverlap(a, b string) bool {
	a, errA := filepath.Abs(filepath.Clean(a))
	b, errB := filepath.Abs(filepath.Clean(b))
	if errA != nil || errB != nil {
		return true
	}
	contains := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && (rel == "." || (rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator))))
	}
	return contains(a, b) || contains(b, a)
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + "-" + hex.EncodeToString(b)
}

func nowISO() string { return time.Now().UTC().Format(time.RFC3339) }

func nullStr(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullInt(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func strPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

// ---------- settings ----------

func getSettings(q queryer) (domain.Settings, error) {
	var js string
	if err := q.QueryRow(`SELECT json FROM settings WHERE id=1`).Scan(&js); err != nil {
		return defaultSettings(), err
	}
	st := defaultSettings()
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		return st, err
	}
	return st, nil
}

func (s *Service) GetSettings() (domain.Settings, error) { return getSettings(s.DB) }

func (s *Service) UpdateSettings(in domain.Settings) (domain.Settings, error) {
	f := map[string]string{}
	if in.TaxRate < 0 || in.TaxRate > 1 {
		f["taxRate"] = "Must be between 0 and 1 (0.15 = 15%)"
	}
	if in.DefaultTermsDays < 0 || in.DefaultTermsDays > 365 {
		f["defaultTermsDays"] = "Must be between 0 and 365"
	}
	if in.QuoteValidityDays < 1 || in.QuoteValidityDays > 365 {
		f["quoteValidityDays"] = "Must be between 1 and 365"
	}
	if in.BackupIntervalDays < 1 || in.BackupIntervalDays > 365 {
		f["backupIntervalDays"] = "Must be between 1 and 365"
	}
	if in.BackupRetentionCount < 1 || in.BackupRetentionCount > 100 {
		f["backupRetentionCount"] = "Must be between 1 and 100"
	}
	in.BackupDirectory = strings.TrimSpace(in.BackupDirectory)
	if in.BackupEnabled && in.BackupDirectory == "" {
		f["backupDirectory"] = "Choose a backup directory before enabling automatic backups"
	} else if in.BackupDirectory != "" {
		if !filepath.IsAbs(in.BackupDirectory) {
			f["backupDirectory"] = "Backup directory must be an absolute path"
		} else {
			for _, source := range []string{s.DataDir, s.ClientsDir} {
				if source != "" && pathsOverlap(in.BackupDirectory, source) {
					f["backupDirectory"] = "Backup directory must be separate from application data and client files"
					break
				}
			}
		}
	}
	if _, err := branding.DecodeDataURL(in.CompanyLogo); err != nil {
		f["companyLogo"] = err.Error()
	}
	if _, err := branding.DecodeDataURL(in.TechnicianSignatureImage); err != nil {
		f["technicianSignatureImage"] = err.Error()
	}
	if len(f) > 0 {
		return in, invalid("Invalid settings", f)
	}
	js, _ := json.Marshal(in)
	if _, err := s.DB.Exec(`UPDATE settings SET json=? WHERE id=1`, string(js)); err != nil {
		return in, err
	}
	return in, nil
}

// ---------- clients ----------

type ClientInput struct {
	IdempotencyKey string      `json:"-"`
	Name           Opt[string] `json:"name"`
	Contact        Opt[string] `json:"contact"`
	Phone          Opt[string] `json:"phone"`
	Email          Opt[string] `json:"email"`
	Address        Opt[string] `json:"address"`
	Notes          Opt[string] `json:"notes"`
}

type ClientDuplicateMatch struct {
	Client   domain.Client `json:"client"`
	Archived bool          `json:"archived"`
	Reasons  []string      `json:"reasons"`
}

func (s *Service) ListClients() ([]domain.Client, error) {
	return s.listClients(false)
}

func (s *Service) ListArchivedClients() ([]domain.Client, error) {
	return s.listClients(true)
}

func (s *Service) listClients(archived bool) ([]domain.Client, error) {
	query := `SELECT id,name,contact,phone,email,address,notes FROM clients WHERE archived_at IS NULL`
	if archived {
		query = `SELECT id,name,contact,phone,email,address,notes FROM clients WHERE archived_at IS NOT NULL`
	}
	rows, err := s.DB.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Client{}
	for rows.Next() {
		var c domain.Client
		if err := rows.Scan(&c.ID, &c.Name, &c.Contact, &c.Phone, &c.Email, &c.Address, &c.Notes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, rows.Err()
}

func getClient(q queryer, id string) (domain.Client, error) {
	var c domain.Client
	err := q.QueryRow(`SELECT id,name,contact,phone,email,address,notes FROM clients WHERE id=?`, id).
		Scan(&c.ID, &c.Name, &c.Contact, &c.Phone, &c.Email, &c.Address, &c.Notes)
	if errors.Is(err, sql.ErrNoRows) {
		return c, notFound("Client", id)
	}
	return c, err
}

func (s *Service) GetClient(id string) (domain.Client, error) { return getClient(s.DB, id) }

func getActiveClient(q queryer, id string) (domain.Client, error) {
	var c domain.Client
	err := q.QueryRow(`SELECT id,name,contact,phone,email,address,notes FROM clients WHERE id=? AND archived_at IS NULL`, id).
		Scan(&c.ID, &c.Name, &c.Contact, &c.Phone, &c.Email, &c.Address, &c.Notes)
	if errors.Is(err, sql.ErrNoRows) {
		return c, notFound("Client", id)
	}
	return c, err
}

func clientRequestFingerprint(in ClientInput) (string, error) {
	in.IdempotencyKey = ""
	payload, err := json.Marshal(in)
	if err != nil {
		return "", fmt.Errorf("encode client idempotency fingerprint: %w", err)
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func (s *Service) findIdempotentClient(tx *sql.Tx, key, fingerprint string) (domain.Client, bool, error) {
	var storedFingerprint, clientID string
	err := tx.QueryRow("SELECT request_fingerprint,client_id FROM client_creation_idempotency WHERE idempotency_key=?", key).
		Scan(&storedFingerprint, &clientID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Client{}, false, nil
	}
	if err != nil {
		return domain.Client{}, false, err
	}
	if storedFingerprint != fingerprint {
		return domain.Client{}, false, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different client request")
	}
	client, err := getClient(tx, clientID)
	if err != nil {
		var appError *AppError
		if errors.As(err, &appError) && appError.Status == http.StatusNotFound {
			return domain.Client{}, false, appErr(http.StatusConflict, "IDEMPOTENCY_TARGET_DELETED", "The client created by this Idempotency-Key no longer exists; use a new key for a new client")
		}
		return domain.Client{}, false, err
	}
	return client, true, nil
}

func (s *Service) CreateClient(in ClientInput) (domain.Client, error) {
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != "" && (rawKey != key || !validIdempotencyKey(key)) {
		return domain.Client{}, invalid("Idempotency-Key must be 8-128 ASCII letters, digits, or . _ : - characters", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	if key == "" {
		return createClient(s.DB, in)
	}
	fingerprint, err := clientRequestFingerprint(in)
	if err != nil {
		return domain.Client{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Client{}, err
	}
	defer tx.Rollback()

	if existing, found, err := s.findIdempotentClient(tx, key, fingerprint); err != nil {
		return domain.Client{}, err
	} else if found {
		if err := tx.Commit(); err != nil {
			return domain.Client{}, err
		}
		return existing, nil
	}

	client, err := createClient(tx, in)
	if err != nil {
		return domain.Client{}, err
	}
	if _, err := tx.Exec("INSERT INTO client_creation_idempotency(idempotency_key,request_fingerprint,client_id,created_at) VALUES(?,?,?,?)",
		key, fingerprint, client.ID, nowISO()); err != nil {
		return domain.Client{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Client{}, err
	}
	return client, nil
}

func (s *Service) FindPotentialDuplicateClients(in ClientInput) ([]ClientDuplicateMatch, error) {
	if strings.TrimSpace(in.Name.Or("")) == "" {
		return nil, invalid("Client name is required", map[string]string{"name": "Name is required"})
	}
	rows, err := s.DB.Query(`SELECT id,name,contact,phone,email,address,notes,archived_at FROM clients ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	matches := []ClientDuplicateMatch{}
	for rows.Next() {
		var client domain.Client
		var archivedAt sql.NullString
		if err := rows.Scan(&client.ID, &client.Name, &client.Contact, &client.Phone, &client.Email,
			&client.Address, &client.Notes, &archivedAt); err != nil {
			return nil, err
		}
		reasons := clientDuplicateReasons(in, client)
		if len(reasons) > 0 {
			matches = append(matches, ClientDuplicateMatch{
				Client: client, Archived: archivedAt.Valid, Reasons: reasons,
			})
		}
	}
	return matches, rows.Err()
}

func clientDuplicateReasons(in ClientInput, existing domain.Client) []string {
	inputNames := []string{in.Name.Or(""), in.Contact.Or("")}
	existingNames := []string{existing.Name, existing.Contact}
	nameMatch := false
	for _, inputName := range inputNames {
		normalizedInput := normalizeClientName(inputName)
		if normalizedInput == "" {
			continue
		}
		for _, existingName := range existingNames {
			if normalizedInput == normalizeClientName(existingName) {
				nameMatch = true
				break
			}
		}
		if nameMatch {
			break
		}
	}

	var reasons []string
	if nameMatch {
		reasons = append(reasons, "name/contact")
	}
	if phone := normalizeClientPhone(in.Phone.Or("")); phone != "" &&
		phone == normalizeClientPhone(existing.Phone) {
		reasons = append(reasons, "phone")
	}
	if email := normalizeClientEmail(in.Email.Or("")); email != "" &&
		email == normalizeClientEmail(existing.Email) {
		reasons = append(reasons, "email")
	}
	return reasons
}

func normalizeClientName(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(value)), " ")
}

func normalizeClientPhone(value string) string {
	var digits strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	return digits.String()
}

func normalizeClientEmail(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func createClient(q queryer, in ClientInput) (domain.Client, error) {
	name := strings.TrimSpace(in.Name.Or(""))
	if name == "" {
		return domain.Client{}, invalid("Client name is required", map[string]string{"name": "Name is required"})
	}
	c := domain.Client{
		ID: newID("cli"), Name: name,
		Contact: strings.TrimSpace(in.Contact.Or("")), Phone: strings.TrimSpace(in.Phone.Or("")),
		Email: strings.TrimSpace(in.Email.Or("")), Address: strings.TrimSpace(in.Address.Or("")),
		Notes: strings.TrimSpace(in.Notes.Or("")),
	}
	_, err := q.Exec(`INSERT INTO clients(id,name,contact,phone,email,address,notes,created_at) VALUES(?,?,?,?,?,?,?,?)`,
		c.ID, c.Name, c.Contact, c.Phone, c.Email, c.Address, c.Notes, nowISO())
	return c, err
}

func (s *Service) ArchiveClient(id string) (domain.Client, error) {
	c, err := getClient(s.DB, id)
	if err != nil {
		return c, err
	}
	_, err = s.DB.Exec(`UPDATE clients SET archived_at=COALESCE(archived_at, ?) WHERE id=?`, nowISO(), id)
	return c, err
}

func (s *Service) RestoreClient(id string) (domain.Client, error) {
	c, err := getClient(s.DB, id)
	if err != nil {
		return c, err
	}
	_, err = s.DB.Exec(`UPDATE clients SET archived_at=NULL WHERE id=?`, id)
	return c, err
}

func (s *Service) UpdateClient(id string, in ClientInput) (domain.Client, error) {
	c, err := getClient(s.DB, id)
	if err != nil {
		return c, err
	}
	if in.Name.Set {
		n := strings.TrimSpace(in.Name.Or(""))
		if n == "" {
			return c, invalid("Client name cannot be empty", map[string]string{"name": "Name is required"})
		}
		c.Name = n
	}
	c.Contact = strings.TrimSpace(in.Contact.Or(c.Contact))
	c.Phone = strings.TrimSpace(in.Phone.Or(c.Phone))
	c.Email = strings.TrimSpace(in.Email.Or(c.Email))
	c.Address = strings.TrimSpace(in.Address.Or(c.Address))
	c.Notes = strings.TrimSpace(in.Notes.Or(c.Notes))
	_, err = s.DB.Exec(`UPDATE clients SET name=?,contact=?,phone=?,email=?,address=?,notes=? WHERE id=?`,
		c.Name, c.Contact, c.Phone, c.Email, c.Address, c.Notes, id)
	return c, err
}

// ---------- folders ----------

var badName = strings.NewReplacer(`\`, "_", "/", "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_")

// SafeName makes a string usable as a Windows folder or file name.
func SafeName(s string) string {
	s = strings.Trim(strings.TrimSpace(badName.Replace(s)), ". ")
	if s == "" {
		return "_"
	}
	return s
}

func (s *Service) ClientFolder(clientName string) string {
	return filepath.Join(s.ClientsDir, SafeName(clientName))
}

// EnsureClientFolder creates (if needed) and returns the folder for a document's client.
func (s *Service) EnsureClientFolder(clientID string) (string, error) {
	c, err := getClient(s.DB, clientID)
	if err != nil {
		return "", err
	}
	p := s.ClientFolder(c.Name)
	return p, EnsurePrivateDir(p)
}

// ---------- documents ----------

const docCols = `id,type,number,client_id,job_card_id,quotation_id,issue_date,due_date,valid_until,follow_up_date,archived_at,revision_of_quotation_id,reference,scope,work_items,lines,intake_items,diagnostic_sections,authorization,
tax_cents,subtotal_cents,total_cents,document_discount_basis_points,document_discount_cents,discount_cents,deposit_cents,status,terms,exclusions,turnaround,notes,created_at,updated_at`

func scanDoc(r interface{ Scan(...any) error }) (domain.Doc, error) {
	var d domain.Doc
	var number, jc, qu, issue, due, valid, followUp, archivedAt, revisionOfQuotation sql.NullString
	var deposit sql.NullInt64
	var wi, ln, ii, ds, auth string
	err := r.Scan(&d.ID, &d.Type, &number, &d.ClientID, &jc, &qu, &issue, &due, &valid, &followUp, &archivedAt, &revisionOfQuotation, &d.Reference, &d.Scope, &wi, &ln,
		&ii, &ds, &auth, &d.TaxCents, &d.SubtotalCents, &d.TotalCents, &d.DocumentDiscountBasisPoints, &d.DocumentDiscountCents, &d.DiscountCents, &deposit, &d.Status, &d.Terms, &d.Exclusions, &d.Turnaround, &d.Notes,
		&d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return d, err
	}
	d.Number, d.JobCardID, d.QuotationID = strPtr(number), strPtr(jc), strPtr(qu)
	d.IssueDate, d.DueDate, d.ValidUntil = strPtr(issue), strPtr(due), strPtr(valid)
	d.FollowUpDate = strPtr(followUp)
	d.ArchivedAt, d.RevisionOfQuotationID = strPtr(archivedAt), strPtr(revisionOfQuotation)
	if deposit.Valid {
		v := deposit.Int64
		d.DepositCents = &v
	}
	d.WorkItems, d.Lines = []domain.WorkItem{}, []domain.Line{}
	d.IntakeItems, d.DiagnosticSections = []domain.IntakeItem{}, []domain.DiagnosticSection{}
	for _, field := range []struct {
		name string
		data string
		dest any
	}{
		{"work items", wi, &d.WorkItems},
		{"line items", ln, &d.Lines},
		{"intake items", ii, &d.IntakeItems},
		{"diagnostic sections", ds, &d.DiagnosticSections},
		{"authorization", auth, &d.Authorization},
	} {
		if err := json.Unmarshal([]byte(field.data), field.dest); err != nil {
			return d, fmt.Errorf("decode document %s: %w", field.name, err)
		}
	}
	if d.WorkItems == nil {
		d.WorkItems = []domain.WorkItem{}
	}
	if d.Lines == nil {
		d.Lines = []domain.Line{}
	}
	if d.IntakeItems == nil {
		d.IntakeItems = []domain.IntakeItem{}
	}
	if d.DiagnosticSections == nil {
		d.DiagnosticSections = []domain.DiagnosticSection{}
	}
	d.Payments = []domain.Payment{}
	return d, nil
}

// attach loads payments and computes the client folder path for each document.
func (s *Service) attach(q queryer, docs []domain.Doc) error {
	pay := map[string][]domain.Payment{}
	rows, err := q.Query(`SELECT id,document_id,date,amount_cents,method,reference FROM payments ORDER BY date, rowid`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var p domain.Payment
		var docID string
		if err := rows.Scan(&p.ID, &docID, &p.Date, &p.AmountCents, &p.Method, &p.Reference); err != nil {
			rows.Close()
			return err
		}
		pay[docID] = append(pay[docID], p)
	}
	rows.Close()

	reversals := map[string][]domain.PaymentReversal{}
	reversalRows, err := q.Query("SELECT id,payment_id,date,amount_cents,reason,created_at FROM payment_reversals ORDER BY date,rowid")
	if err != nil {
		return err
	}
	for reversalRows.Next() {
		var reversal domain.PaymentReversal
		var paymentID string
		if err := reversalRows.Scan(&reversal.ID, &paymentID, &reversal.Date, &reversal.AmountCents, &reversal.Reason, &reversal.CreatedAt); err != nil {
			reversalRows.Close()
			return err
		}
		reversals[paymentID] = append(reversals[paymentID], reversal)
	}
	if err := reversalRows.Err(); err != nil {
		reversalRows.Close()
		return err
	}
	reversalRows.Close()

	proofs := map[string][]domain.PaymentProof{}
	proofRows, err := q.Query(`SELECT id,payment_id,original_filename,storage_path,mime_type,size_bytes,sha256,uploaded_at FROM payment_proofs ORDER BY uploaded_at,rowid`)
	if err != nil {
		return err
	}
	for proofRows.Next() {
		var proof domain.PaymentProof
		if err := proofRows.Scan(&proof.ID, &proof.PaymentID, &proof.OriginalFilename, &proof.StoragePath, &proof.MimeType, &proof.SizeBytes, &proof.SHA256, &proof.UploadedAt); err != nil {
			proofRows.Close()
			return err
		}
		proofs[proof.PaymentID] = append(proofs[proof.PaymentID], proof)
	}
	if err := proofRows.Err(); err != nil {
		proofRows.Close()
		return err
	}
	proofRows.Close()

	names := map[string]string{}
	crows, err := q.Query(`SELECT id,name FROM clients`)
	if err != nil {
		return err
	}
	for crows.Next() {
		var id, name string
		if err := crows.Scan(&id, &name); err != nil {
			crows.Close()
			return err
		}
		names[id] = name
	}
	crows.Close()

	for i := range docs {
		if p, ok := pay[docs[i].ID]; ok {
			for j := range p {
				p[j].Proofs = proofs[p[j].ID]
				if p[j].Proofs == nil {
					p[j].Proofs = []domain.PaymentProof{}
				}
				p[j].Reversals = reversals[p[j].ID]
				if p[j].Reversals == nil {
					p[j].Reversals = []domain.PaymentReversal{}
				}
				for _, reversal := range p[j].Reversals {
					p[j].ReversedCents += reversal.AmountCents
				}
			}
			docs[i].Payments = p
		}
		if n, ok := names[docs[i].ClientID]; ok {
			f := s.ClientFolder(n)
			docs[i].FolderPath = &f
		}
	}
	return nil
}

func (s *Service) queryDocs(q queryer, where string, args ...any) ([]domain.Doc, error) {
	rows, err := q.Query(`SELECT `+docCols+` FROM documents `+where, args...)
	if err != nil {
		return nil, err
	}
	docs := []domain.Doc{}
	for rows.Next() {
		d, err := scanDoc(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		docs = append(docs, d)
	}
	rows.Close()
	if err := s.attach(q, docs); err != nil {
		return nil, err
	}
	return docs, nil
}

func (s *Service) getDoc(q queryer, id string) (domain.Doc, error) {
	docs, err := s.queryDocs(q, `WHERE id=?`, id)
	if err != nil {
		return domain.Doc{}, err
	}
	if len(docs) == 0 {
		return domain.Doc{}, notFound("Document", id)
	}
	return docs[0], nil
}

func (s *Service) GetDocument(id string) (domain.Doc, error) { return s.getDoc(s.DB, id) }

type DocFilters struct {
	Type, Status, ClientID, Q, From, To string
	Archived                            bool
}

func (s *Service) ListDocuments(f DocFilters) ([]domain.Doc, error) {
	docs, err := s.queryDocs(s.DB, ``)
	if err != nil {
		return nil, err
	}
	today := s.Today()
	q := strings.ToLower(f.Q)
	out := []domain.Doc{}
	for i := range docs {
		d := &docs[i]
		if (d.ArchivedAt != nil) != f.Archived {
			continue
		}
		if f.Type != "" && d.Type != f.Type {
			continue
		}
		if f.Status != "" && domain.DerivedStatus(d, today) != f.Status {
			continue
		}
		if f.ClientID != "" && d.ClientID != f.ClientID {
			continue
		}
		if q != "" {
			hit := (d.Number != nil && strings.Contains(strings.ToLower(*d.Number), q)) ||
				strings.Contains(strings.ToLower(d.Reference), q) || strings.Contains(strings.ToLower(d.Scope), q)
			if !hit {
				continue
			}
		}
		if f.From != "" && d.IssueDate != nil && *d.IssueDate < f.From {
			continue
		}
		if f.To != "" && d.IssueDate != nil && *d.IssueDate > f.To {
			continue
		}
		out = append(out, *d)
	}
	key := func(d domain.Doc) string {
		if d.IssueDate != nil {
			return *d.IssueDate
		}
		return d.CreatedAt
	}
	sort.SliceStable(out, func(i, j int) bool { return key(out[i]) > key(out[j]) })
	return out, nil
}

func (s *Service) ListArchivedDocuments() ([]domain.Doc, error) {
	return s.ListDocuments(DocFilters{Archived: true})
}

func (s *Service) AllDocuments() ([]domain.Doc, error) { return s.queryDocs(s.DB, ``) }

func insertDoc(q queryer, d *domain.Doc) error {
	wi, _ := json.Marshal(d.WorkItems)
	ln, _ := json.Marshal(d.Lines)
	ii, _ := json.Marshal(d.IntakeItems)
	ds, _ := json.Marshal(d.DiagnosticSections)
	auth, _ := json.Marshal(d.Authorization)
	_, err := q.Exec(`INSERT INTO documents(`+docCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		d.ID, d.Type, nullStr(d.Number), d.ClientID, nullStr(d.JobCardID), nullStr(d.QuotationID),
		nullStr(d.IssueDate), nullStr(d.DueDate), nullStr(d.ValidUntil), nullStr(d.FollowUpDate), nullStr(d.ArchivedAt), nullStr(d.RevisionOfQuotationID), d.Reference, d.Scope, string(wi), string(ln),
		string(ii), string(ds), string(auth), d.TaxCents, d.SubtotalCents, d.TotalCents, d.DocumentDiscountBasisPoints, d.DocumentDiscountCents, d.DiscountCents, nullInt(d.DepositCents), d.Status,
		d.Terms, d.Exclusions, d.Turnaround, d.Notes, d.CreatedAt, d.UpdatedAt)
	return err
}

func updateDoc(q queryer, d *domain.Doc) error {
	wi, _ := json.Marshal(d.WorkItems)
	ln, _ := json.Marshal(d.Lines)
	ii, _ := json.Marshal(d.IntakeItems)
	ds, _ := json.Marshal(d.DiagnosticSections)
	auth, _ := json.Marshal(d.Authorization)
	_, err := q.Exec(`UPDATE documents SET number=?,client_id=?,job_card_id=?,quotation_id=?,issue_date=?,due_date=?,valid_until=?,follow_up_date=?,archived_at=?,revision_of_quotation_id=?,
reference=?,scope=?,work_items=?,lines=?,intake_items=?,diagnostic_sections=?,authorization=?,tax_cents=?,subtotal_cents=?,total_cents=?,document_discount_basis_points=?,document_discount_cents=?,discount_cents=?,deposit_cents=?,status=?,
terms=?,exclusions=?,turnaround=?,notes=?,updated_at=? WHERE id=?`,
		nullStr(d.Number), d.ClientID, nullStr(d.JobCardID), nullStr(d.QuotationID),
		nullStr(d.IssueDate), nullStr(d.DueDate), nullStr(d.ValidUntil), nullStr(d.FollowUpDate), nullStr(d.ArchivedAt), nullStr(d.RevisionOfQuotationID),
		d.Reference, d.Scope, string(wi), string(ln), string(ii), string(ds), string(auth), d.TaxCents, d.SubtotalCents, d.TotalCents, d.DocumentDiscountBasisPoints, d.DocumentDiscountCents, d.DiscountCents, nullInt(d.DepositCents), d.Status,
		d.Terms, d.Exclusions, d.Turnaround, d.Notes, d.UpdatedAt, d.ID)
	return err
}

type DraftInput struct {
	IdempotencyKey              string                          `json:"-"`
	Type                        Opt[string]                     `json:"type"`
	ClientID                    Opt[string]                     `json:"clientId"`
	Reference                   Opt[string]                     `json:"reference"`
	Scope                       Opt[string]                     `json:"scope"`
	JobCardID                   Opt[string]                     `json:"jobCardId"`
	QuotationID                 Opt[string]                     `json:"quotationId"`
	WorkItems                   Opt[[]domain.WorkItem]          `json:"workItems"`
	Lines                       Opt[[]domain.Line]              `json:"lines"`
	IntakeItems                 Opt[[]domain.IntakeItem]        `json:"intakeItems"`
	DiagnosticSections          Opt[[]domain.DiagnosticSection] `json:"diagnosticSections"`
	Authorization               Opt[domain.Authorization]       `json:"authorization"`
	DepositCents                Opt[int64]                      `json:"depositCents"`
	DocumentDiscountBasisPoints Opt[int64]                      `json:"documentDiscountBasisPoints"`
	Terms                       Opt[string]                     `json:"terms"`
	Exclusions                  Opt[string]                     `json:"exclusions"`
	Turnaround                  Opt[string]                     `json:"turnaround"`
	Notes                       Opt[string]                     `json:"notes"`
}

func validLines(lines []domain.Line) error {
	const maxInt64 = int64(^uint64(0) >> 1)
	var subtotal int64
	for i, line := range lines {
		if strings.TrimSpace(line.Description) == "" {
			return invalid("Invalid line items", map[string]string{"lines": fmt.Sprintf("Line %d: description is required", i+1)})
		}
		if math.IsNaN(line.Qty) || math.IsInf(line.Qty, 0) || line.Qty <= 0 {
			return invalid("Invalid line items", map[string]string{"lines": fmt.Sprintf("Line %d: qty must be a finite number greater than 0", i+1)})
		}
		if line.DiscountBasisPoints < 0 || line.DiscountBasisPoints > 10000 {
			return invalid("Invalid line items", map[string]string{"lines": fmt.Sprintf("Line %d: discount must be between 0 and 100 percent", i+1)})
		}
		if line.UnitPriceCents < 0 {
			return invalid("Invalid line items", map[string]string{"lines": fmt.Sprintf("Line %d: unit price cannot be negative", i+1)})
		}
		product := line.Qty * float64(line.UnitPriceCents)
		if math.IsNaN(product) || math.IsInf(product, 0) || product >= float64(maxInt64) {
			return invalid("Invalid line items", map[string]string{"lines": fmt.Sprintf("Line %d: line total exceeds the supported monetary range", i+1)})
		}
		lineTotal := domain.LineTotal(line.Qty, line.UnitPriceCents)
		if lineTotal < 0 || subtotal > maxInt64-lineTotal {
			return invalid("Invalid line items", map[string]string{"lines": "Combined line total exceeds the supported monetary range"})
		}
		subtotal += lineTotal
	}
	return nil
}

func validateTaxableTotal(lines []domain.Line, taxRate float64, documentDiscountBasisPoints ...int64) error {
	const maxInt64 = int64(^uint64(0) >> 1)
	var subtotal int64
	for _, line := range lines {
		lineTotal := domain.LineTotal(line.Qty, line.UnitPriceCents)
		if lineTotal < 0 || subtotal > maxInt64-lineTotal {
			return invalid("Document total exceeds the supported monetary range", map[string]string{"lines": "Combined line total is too large"})
		}
		subtotal += lineTotal
	}
	var lineDiscount int64
	for _, line := range lines {
		lineDiscount += domain.PercentOfCents(domain.LineTotal(line.Qty, line.UnitPriceCents), line.DiscountBasisPoints)
	}
	basisPoints := int64(0)
	if len(documentDiscountBasisPoints) > 0 {
		basisPoints = documentDiscountBasisPoints[0]
	}
	if basisPoints < 0 || basisPoints > 10000 {
		return invalid("Document discount must be between zero and 100 percent", map[string]string{"documentDiscountBasisPoints": "Must be between 0 and 10000 basis points"})
	}
	taxable := subtotal - lineDiscount - domain.PercentOfCents(subtotal-lineDiscount, basisPoints)
	taxValue := float64(taxable) * taxRate
	if math.IsNaN(taxValue) || math.IsInf(taxValue, 0) || taxValue >= float64(maxInt64-taxable) {
		return invalid("Document total exceeds the supported monetary range", map[string]string{"lines": "Tax-inclusive total is too large"})
	}
	if domain.Round(taxValue) > maxInt64-taxable {
		return invalid("Document total exceeds the supported monetary range", map[string]string{"lines": "Tax-inclusive total is too large"})
	}
	return nil
}

func validateDeposit(deposit *int64, totalCents int64) error {
	if deposit == nil {
		return nil
	}
	if *deposit < 0 || *deposit > totalCents {
		return invalid("Deposit must be between zero and the document total", map[string]string{
			"depositCents": fmt.Sprintf("Must be between 0 and %d cents", totalCents),
		})
	}
	return nil
}

func (s *Service) checkLink(q queryer, field string, id *string, wantType, clientID string) error {
	if id == nil {
		return nil
	}
	var linkedType, linkedClientID string
	err := q.QueryRow(`SELECT type,client_id FROM documents WHERE id=?`, *id).Scan(&linkedType, &linkedClientID)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && linkedType != wantType) {
		return invalid(field+" must reference an existing "+wantType, map[string]string{field: "Must reference an existing " + wantType})
	}
	if err != nil {
		return err
	}
	if linkedClientID != clientID {
		return invalid(field+" must belong to the same client", map[string]string{field: "Linked document belongs to a different client"})
	}
	return nil
}

func draftRequestFingerprint(in DraftInput) (string, error) {
	in.IdempotencyKey = ""
	payload, err := json.Marshal(in)
	if err != nil {
		return "", fmt.Errorf("encode draft idempotency fingerprint: %w", err)
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func (s *Service) findIdempotentDraft(tx *sql.Tx, key, fingerprint string) (domain.Doc, bool, error) {
	var storedFingerprint, documentID string
	err := tx.QueryRow("SELECT request_fingerprint,document_id FROM document_creation_idempotency WHERE idempotency_key=?", key).
		Scan(&storedFingerprint, &documentID)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Doc{}, false, nil
	}
	if err != nil {
		return domain.Doc{}, false, err
	}
	if storedFingerprint != fingerprint {
		return domain.Doc{}, false, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different document request")
	}
	doc, err := s.getDoc(tx, documentID)
	if err != nil {
		var appError *AppError
		if errors.As(err, &appError) && appError.Status == http.StatusNotFound {
			return domain.Doc{}, false, appErr(http.StatusConflict, "IDEMPOTENCY_TARGET_DELETED", "The document created by this Idempotency-Key no longer exists; use a new key for a new document")
		}
		return domain.Doc{}, false, err
	}
	return doc, true, nil
}

func (s *Service) CreateDraft(in DraftInput) (domain.Doc, error) {
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != "" && (rawKey != key || !validIdempotencyKey(key)) {
		return domain.Doc{}, invalid("Idempotency-Key must be 8-128 ASCII letters, digits, or . _ : - characters", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	if key == "" {
		d, err := createDraft(s, s.DB, in)
		if err != nil {
			return domain.Doc{}, err
		}
		return s.GetDocument(d.ID)
	}

	fingerprint, err := draftRequestFingerprint(in)
	if err != nil {
		return domain.Doc{}, err
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()

	if existing, found, err := s.findIdempotentDraft(tx, key, fingerprint); err != nil {
		return domain.Doc{}, err
	} else if found {
		if err := tx.Commit(); err != nil {
			return domain.Doc{}, err
		}
		return existing, nil
	}

	d, err := createDraft(s, tx, in)
	if err != nil {
		return domain.Doc{}, err
	}
	if _, err := tx.Exec("INSERT INTO document_creation_idempotency(idempotency_key,request_fingerprint,document_id,created_at) VALUES(?,?,?,?)",
		key, fingerprint, d.ID, nowISO()); err != nil {
		return domain.Doc{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Doc{}, err
	}
	return s.GetDocument(d.ID)
}

func draftWithClientRequestFingerprint(in DraftInput, clientInput ClientInput) (string, error) {
	in.IdempotencyKey = ""
	clientInput.IdempotencyKey = ""
	payload, err := json.Marshal(struct {
		Draft  DraftInput  `json:"draft"`
		Client ClientInput `json:"client"`
	}{Draft: in, Client: clientInput})
	if err != nil {
		return "", fmt.Errorf("encode draft-with-client idempotency fingerprint: %w", err)
	}
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:]), nil
}

func (s *Service) CreateDraftWithClient(in DraftInput, clientInput ClientInput) (domain.Doc, error) {
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != key || !validIdempotencyKey(key) {
		return domain.Doc{}, invalid("A valid Idempotency-Key is required for draft creation with a new client", map[string]string{"idempotencyKey": "Required; use 8-128 ASCII letters, digits, or . _ : -"})
	}
	fingerprint, err := draftWithClientRequestFingerprint(in, clientInput)
	if err != nil {
		return domain.Doc{}, err
	}

	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()

	if existing, found, err := s.findIdempotentDraft(tx, key, fingerprint); err != nil {
		return domain.Doc{}, err
	} else if found {
		if err := tx.Commit(); err != nil {
			return domain.Doc{}, err
		}
		return existing, nil
	}

	client, err := createClient(tx, clientInput)
	if err != nil {
		return domain.Doc{}, err
	}
	in.ClientID = Opt[string]{Set: true, Val: &client.ID}
	doc, err := createDraft(s, tx, in)
	if err != nil {
		return domain.Doc{}, err
	}
	if _, err := tx.Exec("INSERT INTO document_creation_idempotency(idempotency_key,request_fingerprint,document_id,created_at) VALUES(?,?,?,?)",
		key, fingerprint, doc.ID, nowISO()); err != nil {
		return domain.Doc{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Doc{}, err
	}
	return s.GetDocument(doc.ID)
}

func createDraft(s *Service, q queryer, in DraftInput) (domain.Doc, error) {
	typ := in.Type.Or("")
	ref := strings.TrimSpace(in.Reference.Or(""))
	cid := in.ClientID.Or("")
	f := map[string]string{}
	if typ != "invoice" && typ != "quotation" && typ != "jobcard" {
		f["type"] = "Must be quotation, invoice or jobcard"
	}
	if cid == "" {
		f["clientId"] = "Client is required"
	}
	if ref == "" {
		f["reference"] = "Reference is required"
	}
	if len(f) > 0 {
		return domain.Doc{}, invalid("type, clientId and reference are required", f)
	}
	if _, err := getActiveClient(q, cid); err != nil {
		var ae *AppError
		if errors.As(err, &ae) && ae.Status == 404 {
			return domain.Doc{}, invalid("Client not found", map[string]string{"clientId": "Client not found"})
		}
		return domain.Doc{}, err
	}
	var jc, qu *string
	if in.JobCardID.Val != nil {
		jc = in.JobCardID.Val
	}
	if in.QuotationID.Val != nil {
		qu = in.QuotationID.Val
	}
	if typ == "jobcard" && jc != nil {
		return domain.Doc{}, invalid("Job cards cannot link to another job card", map[string]string{"jobCardId": "Not allowed on a job card"})
	}
	if typ != "invoice" && qu != nil {
		return domain.Doc{}, invalid("Only invoices can link to a quotation", map[string]string{"quotationId": "Only allowed on an invoice"})
	}
	if err := s.checkLink(q, "jobCardId", jc, "jobcard", cid); err != nil {
		return domain.Doc{}, err
	}
	if err := s.checkLink(q, "quotationId", qu, "quotation", cid); err != nil {
		return domain.Doc{}, err
	}
	lines := in.Lines.Or(nil)
	documentDiscountBasisPoints := in.DocumentDiscountBasisPoints.Or(0)
	if err := validLines(lines); err != nil {
		return domain.Doc{}, err
	}
	lines = domain.NormalizeLines(lines)
	st, err := getSettings(q)
	if err != nil {
		return domain.Doc{}, err
	}
	if err := validateTaxableTotal(lines, st.TaxRate, documentDiscountBasisPoints); err != nil {
		return domain.Doc{}, err
	}
	t := domain.CalcTotals(lines, st.TaxRate, nil, documentDiscountBasisPoints)
	if err := validateDeposit(in.DepositCents.Val, t.Total); err != nil {
		return domain.Doc{}, err
	}
	now := nowISO()
	d := domain.Doc{
		ID: newID("doc"), Type: typ, ClientID: cid, JobCardID: jc, QuotationID: qu,
		Reference: ref, Scope: strings.TrimSpace(in.Scope.Or("")),
		WorkItems: in.WorkItems.Or([]domain.WorkItem{}), Lines: lines,
		IntakeItems:        in.IntakeItems.Or([]domain.IntakeItem{}),
		DiagnosticSections: in.DiagnosticSections.Or([]domain.DiagnosticSection{}),
		Authorization:      in.Authorization.Or(domain.Authorization{}),
		TaxCents:           t.Tax, SubtotalCents: t.Subtotal, TotalCents: t.Total, DocumentDiscountBasisPoints: documentDiscountBasisPoints, DocumentDiscountCents: t.DocumentDiscount, DiscountCents: t.Discount, DepositCents: in.DepositCents.Val,
		Payments: []domain.Payment{}, Status: "draft",
		Terms: in.Terms.Or(""), Exclusions: in.Exclusions.Or(""), Turnaround: in.Turnaround.Or(""), Notes: in.Notes.Or(""),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := insertDoc(q, &d); err != nil {
		return domain.Doc{}, err
	}
	return d, nil
}

func (s *Service) UpdateDraft(id string, in DraftInput) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Number != nil {
		return d, appErr(http.StatusConflict, "CANNOT_EDIT_ISSUED", "Cannot edit an already issued document")
	}
	if d.ArchivedAt != nil || d.Status != "draft" {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "Restore the draft before editing it")
	}
	if err := s.updateDocumentFields(tx, &d, in); err != nil {
		return d, err
	}
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return s.GetDocument(id)
}

func (s *Service) updateDocumentFields(tx *sql.Tx, d *domain.Doc, in DraftInput) error {
	if in.ClientID.Set {
		cid := in.ClientID.Or("")
		checkClient := getActiveClient
		if cid == d.ClientID {
			checkClient = getClient
		}
		if _, err := checkClient(tx, cid); err != nil {
			return invalid("Client not found", map[string]string{"clientId": "Client not found"})
		}
		d.ClientID = cid
	}
	if in.Reference.Set {
		r := strings.TrimSpace(in.Reference.Or(""))
		if r == "" {
			return invalid("Reference is required", map[string]string{"reference": "Reference is required"})
		}
		d.Reference = r
	}
	if in.JobCardID.Set {
		d.JobCardID = in.JobCardID.Val
	}
	if in.QuotationID.Set {
		d.QuotationID = in.QuotationID.Val
	}
	if d.Type == "jobcard" && d.JobCardID != nil {
		return invalid("Job cards cannot link to another job card", map[string]string{"jobCardId": "Not allowed on a job card"})
	}
	if d.Type != "invoice" && d.QuotationID != nil {
		return invalid("Only invoices can link to a quotation", map[string]string{"quotationId": "Only allowed on an invoice"})
	}
	if (d.JobCardID != nil && *d.JobCardID == d.ID) ||
		(d.QuotationID != nil && *d.QuotationID == d.ID) ||
		(d.RevisionOfQuotationID != nil && *d.RevisionOfQuotationID == d.ID) {
		return invalid("A document cannot link to itself", map[string]string{"links": "Self-references are not allowed"})
	}
	// Validate all retained and newly supplied links after the client has been updated.
	if err := s.checkLink(tx, "jobCardId", d.JobCardID, "jobcard", d.ClientID); err != nil {
		return err
	}
	if err := s.checkLink(tx, "quotationId", d.QuotationID, "quotation", d.ClientID); err != nil {
		return err
	}
	if err := s.checkLink(tx, "revisionOfQuotationId", d.RevisionOfQuotationID, "quotation", d.ClientID); err != nil {
		return err
	}
	var mismatchedLinkedDocuments int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM documents
		WHERE (job_card_id=? OR quotation_id=? OR revision_of_quotation_id=?) AND client_id<>?`,
		d.ID, d.ID, d.ID, d.ClientID).Scan(&mismatchedLinkedDocuments); err != nil {
		return err
	}
	if mismatchedLinkedDocuments > 0 {
		return invalid("Client cannot be changed while linked documents belong to another client",
			map[string]string{"clientId": "Existing linked documents must remain with the same client"})
	}
	var mismatchedStockAllocations int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM stock_allocations WHERE invoice_id=? AND client_id<>?`,
		d.ID, d.ClientID).Scan(&mismatchedStockAllocations); err != nil {
		return err
	}
	if mismatchedStockAllocations > 0 {
		return invalid("Invoice client cannot be changed while stock allocations are attached",
			map[string]string{"clientId": "Stock allocations belong to the original client"})
	}
	d.Scope = strings.TrimSpace(in.Scope.Or(d.Scope))
	d.WorkItems = in.WorkItems.Or(d.WorkItems)
	d.IntakeItems = in.IntakeItems.Or(d.IntakeItems)
	d.DiagnosticSections = in.DiagnosticSections.Or(d.DiagnosticSections)
	d.Authorization = in.Authorization.Or(d.Authorization)
	if in.DepositCents.Set {
		d.DepositCents = in.DepositCents.Val
	}
	if in.DocumentDiscountBasisPoints.Set {
		d.DocumentDiscountBasisPoints = in.DocumentDiscountBasisPoints.Or(0)
	}
	d.Terms, d.Exclusions = in.Terms.Or(d.Terms), in.Exclusions.Or(d.Exclusions)
	d.Turnaround, d.Notes = in.Turnaround.Or(d.Turnaround), in.Notes.Or(d.Notes)
	if in.Lines.Set {
		var allocations int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM stock_allocations WHERE invoice_id=?`, d.ID).Scan(&allocations); err != nil {
			return err
		}
		if allocations > 0 {
			return appErr(http.StatusConflict, "STOCK_ALLOCATIONS_ATTACHED", "Invoice lines cannot be replaced while stock allocations are attached")
		}
		lines := in.Lines.Or(nil)
		if err := validLines(lines); err != nil {
			return err
		}
		d.Lines = domain.NormalizeLines(lines)
	}
	st, err := getSettings(tx)
	if err != nil {
		return err
	}
	if err := validateTaxableTotal(d.Lines, st.TaxRate, d.DocumentDiscountBasisPoints); err != nil {
		return err
	}
	t := domain.CalcTotals(d.Lines, st.TaxRate, nil, d.DocumentDiscountBasisPoints)
	if err := validateDeposit(d.DepositCents, t.Total); err != nil {
		return err
	}
	d.SubtotalCents, d.TaxCents, d.TotalCents = t.Subtotal, t.Tax, t.Total
	d.DocumentDiscountCents = t.DocumentDiscount
	d.DiscountCents = t.Discount
	d.UpdatedAt = nowISO()
	return nil
}

func hasDocumentChanges(in DraftInput) bool {
	return in.ClientID.Set || in.Reference.Set || in.Scope.Set || in.JobCardID.Set || in.QuotationID.Set ||
		in.WorkItems.Set || in.Lines.Set || in.IntakeItems.Set || in.DiagnosticSections.Set ||
		in.Authorization.Set || in.DepositCents.Set || in.DocumentDiscountBasisPoints.Set || in.Terms.Set || in.Exclusions.Set ||
		in.Turnaround.Set || in.Notes.Set
}

func (s *Service) UpdateIssuedQuotation(id string, in DraftInput, confirm bool) (domain.Doc, error) {
	if !confirm {
		return domain.Doc{}, appErr(http.StatusBadRequest, "CONFIRMATION_REQUIRED",
			"Explicit confirmation is required to revise an issued quotation")
	}
	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != "" && (rawKey != key || !validIdempotencyKey(key)) {
		return domain.Doc{}, invalid("Idempotency-Key must be 8-128 ASCII letters, digits, or . _ : - characters", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	if !hasDocumentChanges(in) {
		return domain.Doc{}, invalid("At least one quotation field must be provided", map[string]string{"body": "No changes provided"})
	}
	fingerprint := ""
	var err error
	if key != "" {
		fingerprint, err = draftRequestFingerprint(in)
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
		var storedFingerprint, storedDocumentID, resultSnapshot string
		err := tx.QueryRow("SELECT request_fingerprint,document_id,result_snapshot FROM quotation_revision_idempotency WHERE idempotency_key=?", key).
			Scan(&storedFingerprint, &storedDocumentID, &resultSnapshot)
		if err == nil {
			if storedFingerprint != fingerprint || storedDocumentID != id {
				return domain.Doc{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different quotation revision request")
			}
			var result domain.Doc
			if err := json.Unmarshal([]byte(resultSnapshot), &result); err != nil {
				return domain.Doc{}, fmt.Errorf("decode quotation revision idempotency result: %w", err)
			}
			if err := tx.Commit(); err != nil {
				return domain.Doc{}, err
			}
			return result, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return domain.Doc{}, err
		}
	}

	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Type != "quotation" || d.Number == nil || d.Status != "sent" || d.ArchivedAt != nil {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "Only an open, issued quotation can be revised in place")
	}
	snapshot, err := json.Marshal(d)
	if err != nil {
		return d, fmt.Errorf("encode quotation revision snapshot: %w", err)
	}
	recordedAt := nowISO()
	if _, err := tx.Exec(`INSERT INTO document_revisions(id,document_id,recorded_at,snapshot) VALUES(?,?,?,?)`,
		newID("rev"), d.ID, recordedAt, string(snapshot)); err != nil {
		return d, err
	}
	if err := s.updateDocumentFields(tx, &d, in); err != nil {
		return d, err
	}
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	var revisionResult domain.Doc
	if key != "" {
		revisionResult, err = s.getDoc(tx, id)
		if err != nil {
			return domain.Doc{}, err
		}
		resultSnapshot, err := json.Marshal(revisionResult)
		if err != nil {
			return domain.Doc{}, fmt.Errorf("encode quotation revision idempotency result: %w", err)
		}
		if _, err := tx.Exec("INSERT INTO quotation_revision_idempotency(idempotency_key,request_fingerprint,document_id,result_snapshot,created_at) VALUES(?,?,?,?,?)",
			key, fingerprint, id, string(resultSnapshot), nowISO()); err != nil {
			return domain.Doc{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	if key != "" {
		return revisionResult, nil
	}
	return s.GetDocument(id)
}

func (s *Service) ListQuotationRevisions(id string) ([]domain.DocumentRevision, error) {
	d, err := s.GetDocument(id)
	if err != nil {
		return nil, err
	}
	if d.Type != "quotation" {
		return nil, appErr(http.StatusConflict, "INVALID_STATE", "Revision history is available only for quotations")
	}
	rows, err := s.DB.Query(`SELECT id,document_id,recorded_at,snapshot FROM document_revisions WHERE document_id=? ORDER BY rowid DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	revisions := []domain.DocumentRevision{}
	for rows.Next() {
		var revision domain.DocumentRevision
		var snapshot string
		if err := rows.Scan(&revision.ID, &revision.DocumentID, &revision.RecordedAt, &snapshot); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(snapshot), &revision.Snapshot); err != nil {
			return nil, fmt.Errorf("decode quotation revision snapshot: %w", err)
		}
		revisions = append(revisions, revision)
	}
	return revisions, rows.Err()
}

func (s *Service) setDraftArchived(id string, archived bool) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Number != nil || d.Status != "draft" {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "Only an unissued draft can be archived or restored")
	}
	if (archived && d.ArchivedAt != nil) || (!archived && d.ArchivedAt == nil) {
		if err := tx.Commit(); err != nil {
			return d, err
		}
		return d, nil
	}
	if archived {
		var allocations int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM stock_allocations WHERE invoice_id=?`, d.ID).Scan(&allocations); err != nil {
			return d, err
		}
		if allocations > 0 {
			return d, appErr(http.StatusConflict, "STOCK_ALLOCATIONS_ATTACHED", "An invoice with allocated stock cannot be archived; issue it or resolve the stock allocation first")
		}
		timestamp := nowISO()
		d.ArchivedAt = &timestamp
	} else {
		d.ArchivedAt = nil
	}
	d.UpdatedAt = nowISO()
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return s.GetDocument(id)
}

func (s *Service) ArchiveDraft(id string) (domain.Doc, error) {
	return s.setDraftArchived(id, true)
}

func (s *Service) RestoreDraft(id string) (domain.Doc, error) {
	return s.setDraftArchived(id, false)
}

func (s *Service) DeleteDraft(id string) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Number != nil || d.Status != "draft" {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "Only an unissued draft can be permanently deleted")
	}
	var references, payments, stockAllocations int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM documents WHERE quotation_id=? OR job_card_id=? OR revision_of_quotation_id=?`,
		id, id, id).Scan(&references); err != nil {
		return d, err
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM payments WHERE document_id=?`, id).Scan(&payments); err != nil {
		return d, err
	}
	if err := tx.QueryRow(`SELECT COUNT(*) FROM stock_allocations WHERE invoice_id=?`, id).Scan(&stockAllocations); err != nil {
		return d, err
	}
	if references > 0 || payments > 0 {
		return d, appErr(http.StatusConflict, "DOCUMENT_IN_USE", "A linked document or payment prevents this draft from being deleted")
	}
	if stockAllocations > 0 {
		return d, appErr(http.StatusConflict, "STOCK_ALLOCATIONS_ATTACHED", "A draft invoice with allocated stock cannot be deleted; issue it or resolve the stock allocation first")
	}
	if _, err := tx.Exec(`DELETE FROM documents WHERE id=?`, id); err != nil {
		return d, err
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return d, nil
}

func (s *Service) CreateReplacementQuotation(id string) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	source, err := s.getDoc(tx, id)
	if err != nil {
		return domain.Doc{}, err
	}
	if source.Type != "quotation" || source.Number == nil || source.Status != "sent" || source.ArchivedAt != nil {
		return domain.Doc{}, appErr(http.StatusConflict, "INVALID_STATE", "Only an open, issued quotation can be replaced")
	}
	if err := s.checkLink(tx, "jobCardId", source.JobCardID, "jobcard", source.ClientID); err != nil {
		return domain.Doc{}, err
	}
	if err := s.checkLink(tx, "quotationId", source.QuotationID, "quotation", source.ClientID); err != nil {
		return domain.Doc{}, err
	}
	// A retry after an uncertain response must return the existing active
	// replacement instead of creating a second draft for the same source.
	var existingReplacementID string
	err = tx.QueryRow(`SELECT id FROM documents
		WHERE revision_of_quotation_id=? AND number IS NULL
		  AND archived_at IS NULL AND status='draft'
		ORDER BY created_at DESC LIMIT 1`, source.ID).Scan(&existingReplacementID)
	if err == nil {
		existing, err := s.getDoc(tx, existingReplacementID)
		if err != nil {
			return domain.Doc{}, err
		}
		if err := tx.Commit(); err != nil {
			return domain.Doc{}, err
		}
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return domain.Doc{}, err
	}
	now := nowISO()
	revisionOf := source.ID
	replacement := domain.Doc{
		ID: newID("doc"), Type: "quotation", ClientID: source.ClientID,
		JobCardID: source.JobCardID, RevisionOfQuotationID: &revisionOf,
		Reference: source.Reference, Scope: source.Scope,
		WorkItems:          append([]domain.WorkItem{}, source.WorkItems...),
		IntakeItems:        append([]domain.IntakeItem{}, source.IntakeItems...),
		DiagnosticSections: append([]domain.DiagnosticSection{}, source.DiagnosticSections...),
		Authorization:      source.Authorization, Lines: append([]domain.Line{}, source.Lines...),
		TaxCents: source.TaxCents, SubtotalCents: source.SubtotalCents, TotalCents: source.TotalCents,
		DepositCents: source.DepositCents, Payments: []domain.Payment{}, Status: "draft",
		Terms: source.Terms, Exclusions: source.Exclusions, Turnaround: source.Turnaround, Notes: source.Notes,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := insertDoc(tx, &replacement); err != nil {
		return domain.Doc{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Doc{}, err
	}
	return s.GetDocument(replacement.ID)
}

func (s *Service) SetFollowUpDate(id string, followUpDate *string) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()

	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Type != "invoice" {
		return d, appErr(http.StatusBadRequest, "INVALID_DOCUMENT_TYPE", "Follow-up dates only apply to invoices")
	}
	if d.Number == nil || d.Status == "cancelled" {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "Follow-up dates require an issued, non-cancelled invoice")
	}
	if followUpDate != nil && !domain.ValidDate(*followUpDate) {
		return d, invalid("followUpDate must be YYYY-MM-DD or null", map[string]string{"followUpDate": "Must be YYYY-MM-DD or null"})
	}

	d.FollowUpDate = followUpDate
	d.UpdatedAt = nowISO()
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return s.GetDocument(id)
}

func nextNumber(q queryer, docType string, year int) (string, error) {
	prefix := fmt.Sprintf("%s-%d-", domain.Prefix(docType), year)
	rows, err := q.Query(`SELECT id,type,number,status,archived_at FROM documents WHERE type=? AND number LIKE ?`, docType, prefix+"%")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var docs []domain.Doc
	for rows.Next() {
		var d domain.Doc
		var n, archivedAt sql.NullString
		if err := rows.Scan(&d.ID, &d.Type, &n, &d.Status, &archivedAt); err != nil {
			return "", err
		}
		d.Number = strPtr(n)
		d.ArchivedAt = strPtr(archivedAt)
		docs = append(docs, d)
	}
	return domain.NextNumber(docs, docType, year), rows.Err()
}

func numberAlreadyAssigned(docs []domain.Doc, docType, number, excludeID string) bool {
	for _, d := range docs {
		if d.ID == excludeID || d.Type != docType || d.Number == nil || *d.Number != number {
			continue
		}
		if d.ArchivedAt == nil && d.Status != "cancelled" {
			return true
		}
	}
	return false
}

// IssueDocument assigns the next number (per type and year), sets dates and moves draft -> sent/open.
func (s *Service) IssueDocument(id, issueDate string) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Number != nil {
		if d.Status == "cancelled" || d.Status == "converted" || d.Status == "declined" {
			return d, appErr(http.StatusConflict, "ALREADY_ISSUED", fmt.Sprintf("Document %s was already issued and is now %s", id, d.Status))
		}
		if issueDate != "" {
			if !domain.ValidDate(issueDate) {
				return d, invalid("issueDate must be YYYY-MM-DD", map[string]string{"issueDate": "Must be YYYY-MM-DD"})
			}
			if d.IssueDate == nil || *d.IssueDate != issueDate {
				return d, appErr(http.StatusConflict, "ALREADY_ISSUED", fmt.Sprintf("Document %s has already been issued with number %s", id, *d.Number))
			}
		}
		// A retry after an uncertain response returns the persisted issued
		// document instead of reporting a false failure or allocating again.
		return d, nil
	}
	if err := s.checkLink(tx, "jobCardId", d.JobCardID, "jobcard", d.ClientID); err != nil {
		return d, err
	}
	if err := s.checkLink(tx, "quotationId", d.QuotationID, "quotation", d.ClientID); err != nil {
		return d, err
	}
	var replacementSource *domain.Doc
	if d.RevisionOfQuotationID != nil {
		source, err := s.getDoc(tx, *d.RevisionOfQuotationID)
		if err != nil {
			return d, err
		}
		if source.Type != "quotation" || source.ClientID != d.ClientID || source.Number == nil || source.Status != "sent" || source.ArchivedAt != nil {
			return d, appErr(http.StatusConflict, "INVALID_STATE", "The source quotation is no longer open or no longer belongs to the same client; the replacement cannot be issued")
		}
		replacementSource = &source
	}
	if issueDate == "" {
		issueDate = s.Today()
	}
	if !domain.ValidDate(issueDate) {
		return d, invalid("issueDate must be YYYY-MM-DD", map[string]string{"issueDate": "Must be YYYY-MM-DD"})
	}
	if d.Status == "cancelled" {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "A cancelled document cannot be issued")
	}
	if (d.Type == "invoice" || d.Type == "quotation") && len(d.Lines) == 0 {
		return d, invalid("At least one line item is required before issuing", map[string]string{"lines": "At least one line item is required"})
	}
	if d.Type == "invoice" {
		for _, l := range d.Lines {
			if l.PriceBasis == "from" {
				return d, appErr(http.StatusConflict, "SERVICE_PRICE_UNCONFIRMED",
					fmt.Sprintf("Confirm the price of %q before issuing: it is still an indicative \"from\" price. Set the line price basis to fixed once the price is agreed", l.Description))
			}
		}
	}
	st, err := getSettings(tx)
	if err != nil {
		return d, err
	}
	t, _ := domain.ParseDate(issueDate)
	num, err := nextNumber(tx, d.Type, t.Year())
	if err != nil {
		return d, err
	}
	activeDocs, err := s.queryDocs(tx, `WHERE type=? AND archived_at IS NULL AND status != 'cancelled'`, d.Type)
	if err != nil {
		return d, err
	}
	if numberAlreadyAssigned(activeDocs, d.Type, num, d.ID) {
		return d, appErr(http.StatusConflict, "NUMBER_ALREADY_ASSIGNED", fmt.Sprintf("%s %s is already active for this document type", domain.Prefix(d.Type), num))
	}
	d.Number, d.IssueDate = &num, &issueDate
	if strings.TrimSpace(d.Authorization.TechnicianSignature) == "" {
		d.Authorization.TechnicianSignature = strings.TrimSpace(st.Person)
	}
	if strings.TrimSpace(d.Authorization.TechnicianDate) == "" {
		d.Authorization.TechnicianDate = issueDate
	}
	switch d.Type {
	case "invoice":
		due := domain.AddDays(issueDate, st.DefaultTermsDays)
		d.DueDate = &due
		d.Status = "sent"
	case "quotation":
		vu := domain.AddDays(issueDate, st.QuoteValidityDays)
		d.ValidUntil = &vu
		d.Status = "sent"
	default:
		d.Status = "open"
	}
	d.UpdatedAt = nowISO()
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	if replacementSource != nil {
		replacementSource.Status = "cancelled"
		replacementSource.UpdatedAt = d.UpdatedAt
		if err := updateDoc(tx, replacementSource); err != nil {
			return d, err
		}
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return s.GetDocument(id)
}

type PaymentInput struct {
	Date           string `json:"date"`
	AmountCents    int64  `json:"amountCents"`
	Method         string `json:"method"`
	Reference      string `json:"reference"`
	IdempotencyKey string `json:"-"`
}

func validIdempotencyKey(key string) bool {
	if len(key) < 8 || len(key) > 128 {
		return false
	}
	for _, char := range key {
		if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') || strings.ContainsRune("._:-", char)) {
			return false
		}
	}
	return true
}

func (s *Service) AddPayment(id string, in PaymentInput) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()

	rawKey := in.IdempotencyKey
	key := strings.TrimSpace(rawKey)
	if rawKey != "" && (rawKey != key || !validIdempotencyKey(key)) {
		return domain.Doc{}, invalid("Idempotency-Key must be 8-128 ASCII letters, digits, or . _ : - characters", map[string]string{"idempotencyKey": "Invalid idempotency key"})
	}
	method := strings.TrimSpace(in.Method)
	if method == "" {
		method = "EFT"
	}
	switch method {
	case "Cash", "EFT", "Card", "SnapScan", "Zapper", "Other":
	default:
		return domain.Doc{}, invalid("Unsupported payment method", map[string]string{"method": "Choose Cash, EFT, Card, SnapScan, Zapper or Other"})
	}
	if key != "" {
		var existingDocumentID, existingDate, existingMethod, existingReference string
		var existingAmount int64
		err := tx.QueryRow("SELECT document_id,date,amount_cents,method,reference FROM payments WHERE idempotency_key=?", key).
			Scan(&existingDocumentID, &existingDate, &existingAmount, &existingMethod, &existingReference)
		if err == nil {
			if existingDocumentID != id || existingDate != in.Date || existingAmount != in.AmountCents ||
				existingMethod != method || existingReference != in.Reference {
				return domain.Doc{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different payment request")
			}
			d, err := s.getDoc(tx, id)
			if err != nil {
				return domain.Doc{}, err
			}
			if err := tx.Commit(); err != nil {
				return domain.Doc{}, err
			}
			return d, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return domain.Doc{}, err
		}
	}

	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if d.Type != "invoice" {
		return d, appErr(http.StatusBadRequest, "INVALID_DOCUMENT_TYPE", "Payments can only be added to invoices")
	}
	f := map[string]string{}
	if !domain.ValidDate(in.Date) {
		f["date"] = "Must be YYYY-MM-DD"
	}
	if in.AmountCents <= 0 {
		f["amountCents"] = "Must be greater than 0"
	}
	if len(f) > 0 {
		return d, invalid("Valid payment date and positive amount in cents are required", f)
	}
	if d.Number == nil || d.Status == "cancelled" {
		return d, appErr(http.StatusConflict, "INVALID_STATE", "Payments can only be recorded against issued, non-cancelled invoices")
	}
	balance := d.TotalCents - domain.PaidSum(d.Payments)
	if in.AmountCents > balance {
		return d, appErr(http.StatusUnprocessableEntity, "OVERPAYMENT_REJECTED",
			fmt.Sprintf("Payment of %d cents exceeds outstanding balance of %d cents", in.AmountCents, balance))
	}
	var idempotencyKey any
	if key != "" {
		idempotencyKey = key
	}
	if _, err := tx.Exec(`INSERT INTO payments(id,document_id,date,amount_cents,method,reference,idempotency_key) VALUES(?,?,?,?,?,?,?)`,
		newID("pay"), id, in.Date, in.AmountCents, method, in.Reference, idempotencyKey); err != nil {
		return d, err
	}
	if in.AmountCents == balance {
		d.Status = "paid"
	} else {
		d.Status = "partially_paid"
	}
	d.UpdatedAt = nowISO()
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return s.GetDocument(id)
}

type PaymentReversalInput struct {
	Date           string `json:"date"`
	AmountCents    int64  `json:"amountCents"`
	Reason         string `json:"reason"`
	IdempotencyKey string `json:"-"`
}

func (s *Service) ReversePayment(documentID, paymentID string, in PaymentReversalInput) (domain.Doc, error) {
	documentID = strings.TrimSpace(documentID)
	paymentID = strings.TrimSpace(paymentID)
	in.Date = strings.TrimSpace(in.Date)
	in.Reason = strings.TrimSpace(in.Reason)
	key := strings.TrimSpace(in.IdempotencyKey)
	if documentID == "" || paymentID == "" || !domain.ValidDate(in.Date) || in.Date > s.Today() || in.AmountCents <= 0 || in.Reason == "" || len(in.Reason) > 1000 || key == "" || key != in.IdempotencyKey || !validIdempotencyKey(key) {
		return domain.Doc{}, invalid("A valid reversal date, positive amount, reason and Idempotency-Key are required", map[string]string{"date": "Must be a valid date no later than today", "amountCents": "Must be greater than zero", "reason": "Required; maximum 1,000 characters", "idempotencyKey": "Invalid"})
	}
	payload, _ := json.Marshal(struct {
		DocumentID  string `json:"documentId"`
		PaymentID   string `json:"paymentId"`
		Date        string `json:"date"`
		AmountCents int64  `json:"amountCents"`
		Reason      string `json:"reason"`
	}{documentID, paymentID, in.Date, in.AmountCents, in.Reason})
	sum := sha256.Sum256(payload)
	fingerprint := hex.EncodeToString(sum[:])
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	var existingFingerprint, existingDocumentID string
	err = tx.QueryRow("SELECT request_fingerprint,document_id FROM payment_reversals WHERE idempotency_key=?", key).Scan(&existingFingerprint, &existingDocumentID)
	if err == nil {
		if existingFingerprint != fingerprint || existingDocumentID != documentID {
			return domain.Doc{}, appErr(http.StatusConflict, "IDEMPOTENCY_KEY_REUSED", "This Idempotency-Key was already used for a different payment reversal")
		}
		doc, err := s.getDoc(tx, documentID)
		if err != nil {
			return domain.Doc{}, err
		}
		if err := tx.Commit(); err != nil {
			return domain.Doc{}, err
		}
		return doc, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return domain.Doc{}, err
	}
	doc, err := s.getDoc(tx, documentID)
	if err != nil {
		return domain.Doc{}, err
	}
	if doc.Type != "invoice" || doc.Number == nil || doc.Status == "cancelled" {
		return domain.Doc{}, appErr(http.StatusConflict, "INVALID_STATE", "Refunds can only be recorded against issued, non-cancelled invoices")
	}
	var payment *domain.Payment
	for i := range doc.Payments {
		if doc.Payments[i].ID == paymentID {
			payment = &doc.Payments[i]
			break
		}
	}
	if payment == nil {
		return domain.Doc{}, notFound("Invoice payment", paymentID)
	}
	if in.Date < payment.Date {
		return domain.Doc{}, invalid("A refund cannot be dated before its original payment", map[string]string{"date": "Cannot precede the original payment date"})
	}
	remaining := payment.AmountCents - payment.ReversedCents
	if in.AmountCents > remaining {
		return domain.Doc{}, appErr(http.StatusUnprocessableEntity, "REVERSAL_EXCEEDS_PAYMENT", fmt.Sprintf("Refund of %d cents exceeds the unreversed payment balance of %d cents", in.AmountCents, remaining))
	}
	now := nowISO()
	reversalID := newID("pay-reversal")
	if _, err := tx.Exec("INSERT INTO payment_reversals(id,payment_id,document_id,date,amount_cents,reason,idempotency_key,request_fingerprint,created_at) VALUES(?,?,?,?,?,?,?,?,?)", reversalID, paymentID, documentID, in.Date, in.AmountCents, in.Reason, key, fingerprint, now); err != nil {
		return domain.Doc{}, err
	}
	netPaid := domain.PaidSum(doc.Payments) - in.AmountCents
	if netPaid <= 0 {
		doc.Status = "sent"
	} else if netPaid >= doc.TotalCents {
		doc.Status = "paid"
	} else {
		doc.Status = "partially_paid"
	}
	doc.UpdatedAt = now
	if err := updateDoc(tx, &doc); err != nil {
		return domain.Doc{}, err
	}
	detail, _ := json.Marshal(map[string]any{"paymentId": paymentID, "amountCents": in.AmountCents, "date": in.Date, "reason": in.Reason})
	if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", now, "api", "client_payment_reversed", reversalID, string(detail)); err != nil {
		return domain.Doc{}, err
	}
	if err := tx.Commit(); err != nil {
		return domain.Doc{}, err
	}
	return s.GetDocument(documentID)
}

func (s *Service) SetStatus(id, status string) (domain.Doc, error) {
	reason := ""
	if status == "cancelled" {
		reason = "Cancelled by internal service operation"
	}
	return s.SetStatusWithReason(id, status, reason)
}

func (s *Service) SetStatusWithReason(id, status, reason string) (domain.Doc, error) {
	reason = strings.TrimSpace(reason)
	if status == "cancelled" && reason == "" {
		return domain.Doc{}, invalid("A cancellation reason is required", map[string]string{"reason": "Required"})
	}
	if len(reason) > 1000 {
		return domain.Doc{}, invalid("Cancellation reason must be 1,000 characters or fewer", map[string]string{"reason": "Too long"})
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	d, err := s.getDoc(tx, id)
	if err != nil {
		return d, err
	}
	if !domain.TransitionAllowed(d.Type, d.Status, status) || (d.Type == "invoice" && status == "cancelled" && len(d.Payments) > 0) {
		return d, invalid(fmt.Sprintf("Unsupported status transition from %s to %s", d.Status, status),
			map[string]string{"status": "Unsupported transition"})
	}
	if d.Type == "invoice" && status == "cancelled" {
		var allocations int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM stock_allocations WHERE invoice_id=?`, d.ID).Scan(&allocations); err != nil {
			return d, err
		}
		if allocations > 0 {
			return d, appErr(http.StatusConflict, "STOCK_ALLOCATIONS_ATTACHED", "An invoice with allocated stock cannot be cancelled; resolve or invoice the allocation first")
		}
	}
	previousStatus := d.Status
	d.Status = status
	d.UpdatedAt = nowISO()
	if err := updateDoc(tx, &d); err != nil {
		return d, err
	}
	if status == "cancelled" {
		detail, err := json.Marshal(map[string]any{"fromStatus": previousStatus, "toStatus": status, "reason": reason})
		if err != nil {
			return d, err
		}
		if _, err := tx.Exec("INSERT INTO audit_log(ts,source,action,target,detail) VALUES(?,?,?,?,?)", d.UpdatedAt, "api", "document_cancelled", d.ID, string(detail)); err != nil {
			return d, err
		}
	}
	if err := tx.Commit(); err != nil {
		return d, err
	}
	return s.GetDocument(id)
}

// ConvertQuotation creates a draft invoice from an issued quotation and marks the quotation converted.
func (s *Service) ConvertQuotation(id string) (domain.Doc, error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return domain.Doc{}, err
	}
	defer tx.Rollback()
	q, err := s.getDoc(tx, id)
	if err != nil {
		return q, err
	}
	if q.Type != "quotation" {
		return q, appErr(http.StatusConflict, "INVALID_STATE", "Only quotations can be converted to invoices")
	}
	if q.Status == "converted" {
		var invoiceID string
		err := tx.QueryRow("SELECT id FROM documents WHERE type='invoice' AND quotation_id=? ORDER BY created_at,id LIMIT 1", q.ID).Scan(&invoiceID)
		if err == nil {
			invoice, err := s.getDoc(tx, invoiceID)
			if err != nil {
				return domain.Doc{}, err
			}
			if err := tx.Commit(); err != nil {
				return domain.Doc{}, err
			}
			return invoice, nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return domain.Doc{}, err
		}
		return q, appErr(http.StatusConflict, "INVALID_STATE", "Quotation is already converted but its linked invoice could not be found")
	}
	if q.Number == nil || q.Status == "draft" || q.Status == "declined" || q.Status == "cancelled" {
		return q, appErr(http.StatusConflict, "INVALID_STATE", "Only an issued, open quotation can be converted")
	}
	if err := s.checkLink(tx, "jobCardId", q.JobCardID, "jobcard", q.ClientID); err != nil {
		return q, err
	}
	if err := s.checkLink(tx, "quotationId", q.QuotationID, "quotation", q.ClientID); err != nil {
		return q, err
	}
	now := nowISO()
	qid := q.ID
	inv := domain.Doc{
		ID: newID("doc"), Type: "invoice", ClientID: q.ClientID, JobCardID: q.JobCardID, QuotationID: &qid,
		Reference: q.Reference, Scope: q.Scope,
		WorkItems:          append([]domain.WorkItem{}, q.WorkItems...),
		IntakeItems:        append([]domain.IntakeItem{}, q.IntakeItems...),
		DiagnosticSections: append([]domain.DiagnosticSection{}, q.DiagnosticSections...),
		Authorization:      q.Authorization,
		Lines:              append([]domain.Line{}, q.Lines...),
		TaxCents:           q.TaxCents, SubtotalCents: q.SubtotalCents, TotalCents: q.TotalCents,
		DocumentDiscountBasisPoints: q.DocumentDiscountBasisPoints,
		DocumentDiscountCents:       q.DocumentDiscountCents,
		DiscountCents:               q.DiscountCents,
		Payments:                    []domain.Payment{}, Status: "draft",
		Terms: q.Terms, Exclusions: q.Exclusions, Turnaround: q.Turnaround, Notes: q.Notes,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := insertDoc(tx, &inv); err != nil {
		return inv, err
	}
	q.Status, q.UpdatedAt = "converted", now
	if err := updateDoc(tx, &q); err != nil {
		return inv, err
	}
	if err := tx.Commit(); err != nil {
		return inv, err
	}
	return s.GetDocument(inv.ID)
}

// ---------- dashboard / storage ----------

func (s *Service) Dashboard(year int) (domain.Dashboard, error) {
	docs, err := s.ListDocuments(DocFilters{})
	if err != nil {
		return domain.Dashboard{}, err
	}
	today := s.Today()
	if year == 0 {
		t, _ := domain.ParseDate(today)
		year = t.Year()
	}
	return domain.BuildDashboard(docs, year, today), nil
}

func (s *Service) Storage() domain.Storage {
	return domain.Storage{DataDir: s.DataDir, DBPath: s.DBPath, ClientsDir: s.ClientsDir}
}
