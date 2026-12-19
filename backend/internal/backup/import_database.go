package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"jobcard/internal/core"
	_ "modernc.org/sqlite"
)

type DatabaseImportResult struct {
	Destination   string    `json:"destination"`
	DatabasePath  string    `json:"databasePath"`
	SourceVersion int       `json:"sourceVersion"`
	TargetVersion int       `json:"targetVersion"`
	ImportedAt    time.Time `json:"importedAt"`
}

// ImportDatabase migrates an existing JobCard SQLite database in a new,
// isolated profile. The source file is never modified.
func ImportDatabase(ctx context.Context, sourcePath, destination string) (DatabaseImportResult, error) {
	var result DatabaseImportResult
	if sourcePath == "" || destination == "" {
		return result, errors.New("source database and new destination directory are required")
	}
	source, err := filepath.Abs(sourcePath)
	if err != nil {
		return result, err
	}
	target, err := filepath.Abs(filepath.Clean(destination))
	if err != nil {
		return result, err
	}
	if samePath(source, target) || pathContains(source, target) || pathContains(target, source) {
		return result, errors.New("import destination must be separate from the source database")
	}
	if _, err := os.Stat(target); err == nil {
		return result, fmt.Errorf("import destination already exists: %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, fmt.Errorf("inspect import destination: %w", err)
	}
	info, err := os.Stat(source)
	if err != nil {
		return result, fmt.Errorf("inspect source database: %w", err)
	}
	if !info.Mode().IsRegular() {
		return result, errors.New("source database is not a regular file")
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		sidecar := source + suffix
		if sidecarInfo, sidecarErr := os.Stat(sidecar); sidecarErr == nil && sidecarInfo.Size() > 0 {
			return result, fmt.Errorf("source database has a non-empty SQLite %s sidecar; close the old JobCard version cleanly and retry so SQLite can checkpoint its WAL", suffix)
		} else if sidecarErr != nil && !errors.Is(sidecarErr, os.ErrNotExist) {
			return result, fmt.Errorf("inspect SQLite %s sidecar: %w", suffix, sidecarErr)
		}
	}
	if err := ctx.Err(); err != nil {
		return result, err
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return result, err
	}
	stage, err := os.MkdirTemp(parent, "."+filepath.Base(target)+"-import-*")
	if err != nil {
		return result, err
	}
	published := false
	defer func() {
		if !published {
			_ = os.RemoveAll(stage)
		}
	}()
	dataDir := filepath.Join(stage, "data")
	clientsDir := filepath.Join(stage, "clients")
	templatesDir := filepath.Join(stage, "templates")
	for _, dir := range []string{dataDir, clientsDir, templatesDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			return result, err
		}
	}
	stagedDB := filepath.Join(dataDir, "jobcard.sqlite")
	if err := copyImportFile(source, stagedDB); err != nil {
		return result, fmt.Errorf("stage source database: %w", err)
	}
	if err := requireJobCardDatabase(ctx, stagedDB); err != nil {
		return result, err
	}
	sourceVersion, err := databaseVersion(ctx, stagedDB)
	if err != nil {
		return result, err
	}
	if err := core.MigrateDatabaseFile(stagedDB); err != nil {
		return result, err
	}
	if err := checkDatabase(ctx, stagedDB); err != nil {
		return result, fmt.Errorf("migrated database integrity check failed: %w", err)
	}
	targetVersion, err := databaseVersion(ctx, stagedDB)
	if err != nil {
		return result, err
	}
	if sourceVersion > targetVersion {
		return result, errors.New("database schema downgrade is not supported")
	}
	report := RestoreResult{Destination: target, DataDir: filepath.Join(target, "data"), ClientsDir: filepath.Join(target, "clients"), TemplatesDir: filepath.Join(target, "templates"), RestoredAt: time.Now().UTC()}
	if err := writeRestoreConfig(stage, report); err != nil {
		return result, err
	}
	if err := os.Rename(stage, target); err != nil {
		return result, fmt.Errorf("publish imported profile: %w", err)
	}
	published = true
	return DatabaseImportResult{Destination: target, DatabasePath: filepath.Join(target, "data", "jobcard.sqlite"), SourceVersion: sourceVersion, TargetVersion: targetVersion, ImportedAt: time.Now().UTC()}, nil
}

func databaseVersion(ctx context.Context, path string) (int, error) {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return 0, err
	}
	defer db.Close()
	var exists int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'").Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, nil
	}
	var version int
	err = db.QueryRowContext(ctx, "SELECT COALESCE(MAX(version),0) FROM schema_migrations").Scan(&version)
	return version, err
}

func writeRestoreConfig(stage string, report RestoreResult) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(stage, "restore-config.json"), append(data, '\n'), 0600)
}

func copyImportFile(source, destination string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

func requireJobCardDatabase(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var clients, documents int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='clients'").Scan(&clients); err != nil {
		return fmt.Errorf("source is not a readable JobCard database: %w", err)
	}
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='documents'").Scan(&documents); err != nil {
		return fmt.Errorf("source is not a readable JobCard database: %w", err)
	}
	if clients != 1 || documents != 1 {
		return errors.New("selected SQLite file does not contain the expected JobCard clients and documents tables")
	}
	return nil
}
