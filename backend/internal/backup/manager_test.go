package backup

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestManagerCreatesVerifiesRetainsAndPersistsStatus(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	clientsDir := filepath.Join(root, "clients")
	templatesDir := filepath.Join(root, "templates")
	backupDir := filepath.Join(root, "backups")
	for _, dir := range []string{dataDir, clientsDir, templatesDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?_pragma=journal_mode(WAL)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY, value TEXT)"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO records(value) VALUES ('backup fixture')"); err != nil {
		t.Fatal(err)
	}

	provider := func() (Options, Schedule, error) {
		return Options{DB: db, DatabasePath: dbPath, DataDir: dataDir, ClientsDir: clientsDir, TemplatesDir: templatesDir},
			Schedule{Enabled: true, Directory: backupDir, IntervalDays: 1, RetentionCount: 1}, nil
	}
	statusPath := filepath.Join(root, "config", "backup-status.json")
	manager, err := NewManager(provider, statusPath)
	if err != nil {
		t.Fatal(err)
	}
	first, err := manager.RunNow(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Entries) != 1 {
		t.Fatalf("first backup entries = %d, want database only", len(first.Entries))
	}
	if _, err := manager.RunNow(context.Background()); err != nil {
		t.Fatal(err)
	}
	status := manager.Status()
	if status.LastSuccessAt == nil || status.LastBackup == "" {
		t.Fatalf("success status not recorded: %+v", status)
	}
	if status.RetainedCount != 1 {
		t.Fatalf("retained count = %d, want 1", status.RetainedCount)
	}
	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatal(err)
	}
	archiveCount := 0
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".zip" {
			archiveCount++
			if _, err := Verify(context.Background(), filepath.Join(backupDir, entry.Name())); err != nil {
				t.Fatalf("retained archive failed verification: %v", err)
			}
		}
	}
	if archiveCount != 1 {
		t.Fatalf("archive count = %d, want 1", archiveCount)
	}

	reloaded, err := NewManager(provider, statusPath)
	if err != nil {
		t.Fatal(err)
	}
	reloadedStatus := reloaded.Status()
	if reloadedStatus.LastSuccessAt == nil || reloadedStatus.LastBackup == "" {
		t.Fatalf("persisted backup status was not restored: %+v", reloadedStatus)
	}
	if reloadedStatus.LastBackup != status.LastBackup || reloadedStatus.RetainedCount != status.RetainedCount {
		t.Fatalf("latest backup status was not atomically replaced on disk: persisted=%+v in_memory=%+v", reloadedStatus, status)
	}
}

func TestManagerRejectsInvalidRetention(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	provider := func() (Options, Schedule, error) {
		return Options{DB: db, DatabasePath: dbPath, DataDir: dataDir},
			Schedule{Directory: filepath.Join(root, "backups"), IntervalDays: 1, RetentionCount: 0}, nil
	}
	manager, err := NewManager(provider, filepath.Join(root, "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.RunNow(context.Background()); err == nil {
		t.Fatal("expected invalid retention policy to be rejected")
	}
	if manager.Status().LastError == "" {
		t.Fatal("expected a visible failure status")
	}
}

func TestManagerRunsImmediatelyWhenAutomaticScheduleIsEnabled(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	provider := func() (Options, Schedule, error) {
		return Options{DB: db, DatabasePath: dbPath, DataDir: dataDir},
			Schedule{Enabled: true, Directory: filepath.Join(root, "backups"), IntervalDays: 1, RetentionCount: 2}, nil
	}
	manager, err := NewManager(provider, filepath.Join(root, "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer func() {
		cancel()
		manager.Wait()
	}()
	manager.Start(ctx)

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if manager.Status().LastSuccessAt != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("scheduled first backup did not complete: %+v", manager.Status())
}

func TestManagerRetriesFailedBackupAfterOneHourInsteadOfFullInterval(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	provider := func() (Options, Schedule, error) {
		return Options{DB: db, DatabasePath: dbPath, DataDir: dataDir},
			Schedule{Enabled: true, Directory: filepath.Join(root, "backups"), IntervalDays: 7, RetentionCount: 2}, nil
	}
	manager, err := NewManager(provider, filepath.Join(root, "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	oldSuccess := time.Now().Add(-48 * time.Hour)
	recentFailure := time.Now().Add(-30 * time.Minute)
	manager.status.LastSuccessAt = &oldSuccess
	manager.status.LastAttemptAt = &recentFailure

	manager.checkAndRun(context.Background())
	if manager.status.LastSuccessAt == nil || !manager.status.LastSuccessAt.Equal(oldSuccess) {
		t.Fatalf("backup retried before the one-hour failure backoff: %+v", manager.status)
	}

	oldFailure := time.Now().Add(-2 * time.Hour)
	manager.status.LastAttemptAt = &oldFailure
	manager.checkAndRun(context.Background())
	if manager.status.LastSuccessAt == nil || !manager.status.LastSuccessAt.After(oldSuccess) {
		t.Fatalf("backup was not retried after the one-hour failure backoff: %+v", manager.status)
	}
}

func TestManagerStatusShowsFailureRetryTime(t *testing.T) {
	root := t.TempDir()
	provider := func() (Options, Schedule, error) {
		return Options{}, Schedule{Enabled: true, Directory: filepath.Join(root, "backups"), IntervalDays: 7, RetentionCount: 2}, nil
	}
	manager, err := NewManager(provider, filepath.Join(root, "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	lastSuccess := time.Now().Add(-48 * time.Hour)
	lastFailure := time.Now().Add(-20 * time.Minute)
	manager.status.LastSuccessAt = &lastSuccess
	manager.status.LastAttemptAt = &lastFailure

	status := manager.Status()
	want := lastFailure.Add(time.Hour)
	if status.NextRunAt == nil || !status.NextRunAt.Equal(want) {
		t.Fatalf("next run = %v, want failed-attempt retry time %v", status.NextRunAt, want)
	}
}

func TestManagerReportsStatusPersistenceFailureAfterBackup(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		t.Fatal(err)
	}
	dbPath := filepath.Join(dataDir, "jobcard.sqlite")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE TABLE records (id INTEGER PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	backupDir := filepath.Join(root, "backups")
	statusPath := filepath.Join(root, "backup-status.json")
	provider := func() (Options, Schedule, error) {
		return Options{DB: db, DatabasePath: dbPath, DataDir: dataDir},
			Schedule{Enabled: true, Directory: backupDir, IntervalDays: 1, RetentionCount: 2}, nil
	}
	manager, err := NewManager(provider, statusPath)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a status path that becomes unwritable after startup. The backup
	// itself must still complete, but the caller must not be told everything
	// succeeded when its recovery metadata could not be persisted.
	if err := os.Mkdir(statusPath, 0700); err != nil {
		t.Fatal(err)
	}
	manifest, err := manager.RunNow(context.Background())
	if err == nil {
		t.Fatal("expected status persistence failure to be returned")
	}
	if !strings.Contains(err.Error(), "status could not be saved") {
		t.Fatalf("unexpected persistence error: %v", err)
	}
	if len(manifest.Entries) == 0 {
		t.Fatal("backup archive was not created before status persistence failed")
	}
	archive := filepath.Join(backupDir, manager.Status().LastBackup)
	if _, err := os.Stat(archive); err != nil {
		t.Fatalf("successful backup archive missing: %v", err)
	}
	status := manager.Status()
	if status.Running {
		t.Fatalf("manager remained marked running after persistence failure: %+v", status)
	}
	if !strings.Contains(status.LastError, "status could not be saved") {
		t.Fatalf("status does not expose persistence failure: %+v", status)
	}
}

func TestManagerSurfacesCorruptPersistedStatusAndContinues(t *testing.T) {
	root := t.TempDir()
	statusPath := filepath.Join(root, "backup-status.json")
	if err := os.WriteFile(statusPath, []byte("{not valid json"), 0600); err != nil {
		t.Fatal(err)
	}
	provider := func() (Options, Schedule, error) {
		return Options{}, Schedule{Enabled: true, Directory: filepath.Join(root, "backups"), IntervalDays: 1, RetentionCount: 2}, nil
	}
	manager, err := NewManager(provider, statusPath)
	if err != nil {
		t.Fatalf("corrupt status should not prevent application startup: %v", err)
	}
	status := manager.Status()
	if !strings.Contains(status.LastError, "could not be read") {
		t.Fatalf("corrupt status was silently ignored: %+v", status)
	}
	if status.LastSuccessAt != nil {
		t.Fatalf("corrupt status unexpectedly restored a success timestamp: %+v", status)
	}
}
