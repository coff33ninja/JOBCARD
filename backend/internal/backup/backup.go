package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const FormatVersion = 1
const databaseEntry = "database/jobcard.sqlite"

type Root struct {
	DataDir      string "json:\"dataDir\""
	ClientsDir   string "json:\"clientsDir\""
	TemplatesDir string "json:\"templatesDir\""
	DatabasePath string "json:\"databasePath\""
}

type Entry struct {
	Path       string "json:\"path\""
	SourcePath string "json:\"sourcePath,omitempty\""
	Size       int64  "json:\"size\""
	SHA256     string "json:\"sha256\""
}

type Manifest struct {
	FormatVersion int       "json:\"formatVersion\""
	CreatedAt     time.Time "json:\"createdAt\""
	Root          Root      "json:\"root\""
	Entries       []Entry   "json:\"entries\""
}

type Options struct {
	DB           *sql.DB
	DatabasePath string
	DataDir      string
	ClientsDir   string
	TemplatesDir string
	OutputPath   string
}

func Create(ctx context.Context, o Options) (Manifest, error) {
	var empty Manifest
	if o.DB == nil || o.DatabasePath == "" || o.DataDir == "" || o.OutputPath == "" {
		return empty, errors.New("database, database path, data directory and output path are required")
	}
	output, err := filepath.Abs(o.OutputPath)
	if err != nil {
		return empty, fmt.Errorf("resolve backup output: %w", err)
	}
	if samePath(output, o.DatabasePath) {
		return empty, errors.New("backup output cannot overwrite the live database")
	}
	for _, sourceRoot := range []string{o.DataDir, o.ClientsDir, o.TemplatesDir} {
		if strings.TrimSpace(sourceRoot) == "" {
			continue
		}
		sourceAbs, err := filepath.Abs(sourceRoot)
		if err != nil {
			return empty, fmt.Errorf("resolve backup source directory: %w", err)
		}
		if pathContains(sourceAbs, output) {
			return empty, errors.New("backup destination must be outside application data, client files, and templates to prevent recursive backups")
		}
	}
	if err := os.MkdirAll(filepath.Dir(output), 0700); err != nil {
		return empty, fmt.Errorf("create backup destination: %w", err)
	}
	workDir, err := os.MkdirTemp("", "jobcard-backup-*")
	if err != nil {
		return empty, fmt.Errorf("create backup workspace: %w", err)
	}
	defer os.RemoveAll(workDir)

	snapshot := filepath.Join(workDir, "jobcard.sqlite")
	query := "VACUUM INTO '" + strings.ReplaceAll(snapshot, "'", "''") + "'"
	if _, err := o.DB.ExecContext(ctx, query); err != nil {
		return empty, fmt.Errorf("create consistent SQLite snapshot: %w", err)
	}
	if err := checkDatabase(ctx, snapshot); err != nil {
		return empty, fmt.Errorf("verify SQLite snapshot: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(output), ".jobcard-backup-*.tmp")
	if err != nil {
		return empty, fmt.Errorf("create temporary backup: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return empty, fmt.Errorf("restrict backup permissions: %w", err)
	}
	zw := zip.NewWriter(tmp)
	manifest := Manifest{FormatVersion: FormatVersion, CreatedAt: time.Now().UTC(), Root: Root{DataDir: o.DataDir, ClientsDir: o.ClientsDir, TemplatesDir: o.TemplatesDir, DatabasePath: o.DatabasePath}}
	if err := addFile(zw, snapshot, databaseEntry, &manifest); err != nil {
		zw.Close()
		tmp.Close()
		return empty, err
	}

	seen := map[string]bool{canonicalPath(o.DatabasePath): true, canonicalPath(o.DatabasePath + "-wal"): true, canonicalPath(o.DatabasePath + "-shm"): true, canonicalPath(output): true, canonicalPath(tmpPath): true}
	roots := []struct{ name, path string }{{"clients", o.ClientsDir}, {"templates", o.TemplatesDir}, {"data", o.DataDir}}
	for _, root := range roots {
		if strings.TrimSpace(root.path) == "" {
			continue
		}
		err := filepath.WalkDir(root.path, func(path string, d os.DirEntry, walkErr error) error {
			if walkErr != nil {
				return fmt.Errorf("scan %s: %w", path, walkErr)
			}
			if d.Type()&os.ModeSymlink != 0 {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			canonical := canonicalPath(path)
			if seen[canonical] || strings.HasSuffix(strings.ToLower(path), "-wal") || strings.HasSuffix(strings.ToLower(path), "-shm") {
				return nil
			}
			seen[canonical] = true
			rel, err := filepath.Rel(root.path, path)
			if err != nil {
				return err
			}
			return addFile(zw, path, filepath.ToSlash(filepath.Join(root.name, rel)), &manifest)
		})
		if err != nil {
			zw.Close()
			tmp.Close()
			return empty, err
		}
	}
	sort.Slice(manifest.Entries, func(i, j int) bool { return manifest.Entries[i].Path < manifest.Entries[j].Path })
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		zw.Close()
		tmp.Close()
		return empty, err
	}
	mw, err := zw.Create("manifest.json")
	if err != nil {
		zw.Close()
		tmp.Close()
		return empty, err
	}
	if _, err := mw.Write(data); err != nil {
		zw.Close()
		tmp.Close()
		return empty, err
	}
	if err := zw.Close(); err != nil {
		tmp.Close()
		return empty, fmt.Errorf("finalize backup archive: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return empty, fmt.Errorf("flush backup archive: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return empty, err
	}
	if err := os.Rename(tmpPath, output); err != nil {
		return empty, fmt.Errorf("publish backup archive: %w", err)
	}
	return manifest, nil
}

func addFile(zw *zip.Writer, source, archivePath string, m *Manifest) error {
	if strings.Contains(archivePath, "\\") || filepath.IsAbs(archivePath) || strings.HasPrefix(filepath.ToSlash(archivePath), "../") {
		return fmt.Errorf("unsafe archive path %q", archivePath)
	}
	in, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open backup source %s: %w", source, err)
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = filepath.ToSlash(archivePath)
	header.Method = zip.Deflate
	out, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(out, hash), in)
	if err != nil {
		return fmt.Errorf("archive %s: %w", source, err)
	}
	after, err := in.Stat()
	if err != nil {
		return err
	}
	if n != info.Size() || after.Size() != info.Size() || !after.ModTime().Equal(info.ModTime()) {
		return fmt.Errorf("source changed while backup was being created: %s", source)
	}
	m.Entries = append(m.Entries, Entry{Path: header.Name, SourcePath: source, Size: n, SHA256: hex.EncodeToString(hash.Sum(nil))})
	return nil
}

func Verify(ctx context.Context, archivePath string) (Manifest, error) {
	var m Manifest
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return m, fmt.Errorf("open backup: %w", err)
	}
	defer zr.Close()
	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(f.Name)))
		if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "\\") {
			return m, fmt.Errorf("unsafe archive entry %q", f.Name)
		}
		if _, exists := files[f.Name]; exists {
			return m, fmt.Errorf("duplicate archive entry %q", f.Name)
		}
		files[f.Name] = f
	}
	mf := files["manifest.json"]
	if mf == nil {
		return m, errors.New("backup manifest is missing")
	}
	r, err := mf.Open()
	if err != nil {
		return m, err
	}
	data, readErr := io.ReadAll(io.LimitReader(r, 4<<20))
	closeErr := r.Close()
	if readErr != nil {
		return m, readErr
	}
	if closeErr != nil {
		return m, closeErr
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("parse backup manifest: %w", err)
	}
	if m.FormatVersion != FormatVersion {
		return m, fmt.Errorf("unsupported backup format version %d", m.FormatVersion)
	}
	foundDB := false
	listed := map[string]bool{"manifest.json": true}
	for _, entry := range m.Entries {
		clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(entry.Path)))
		if entry.Path == "" || entry.Path == "manifest.json" || clean != entry.Path || strings.HasPrefix(clean, "../") || strings.Contains(entry.Path, "\\") {
			return m, fmt.Errorf("unsafe manifest path %q", entry.Path)
		}
		if listed[entry.Path] {
			return m, fmt.Errorf("duplicate manifest entry %q", entry.Path)
		}
		listed[entry.Path] = true
		f := files[entry.Path]
		if f == nil {
			return m, fmt.Errorf("backup entry %q is missing", entry.Path)
		}
		if entry.Path == databaseEntry {
			foundDB = true
		}
		rc, err := f.Open()
		if err != nil {
			return m, err
		}
		h := sha256.New()
		n, copyErr := io.Copy(h, rc)
		closeErr := rc.Close()
		if copyErr != nil {
			return m, copyErr
		}
		if closeErr != nil {
			return m, closeErr
		}
		if n != entry.Size || hex.EncodeToString(h.Sum(nil)) != entry.SHA256 {
			return m, fmt.Errorf("backup entry %q failed size or SHA-256 verification", entry.Path)
		}
	}
	if !foundDB {
		return m, errors.New("backup database snapshot is missing")
	}
	if len(listed) != len(files) {
		var extra []string
		for name := range files {
			if !listed[name] {
				extra = append(extra, name)
			}
		}
		return m, fmt.Errorf("backup contains unmanifested archive entries: %v", extra)
	}
	dbFile := files[databaseEntry]
	tmp, err := os.CreateTemp("", "jobcard-verify-*.sqlite")
	if err != nil {
		return m, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	rc, err := dbFile.Open()
	if err != nil {
		tmp.Close()
		return m, err
	}
	_, copyErr := io.Copy(tmp, rc)
	rc.Close()
	if copyErr != nil {
		tmp.Close()
		return m, copyErr
	}
	if err := tmp.Close(); err != nil {
		return m, err
	}
	if err := checkDatabase(ctx, tmpPath); err != nil {
		return m, fmt.Errorf("backup database integrity check failed: %w", err)
	}
	return m, nil
}

func checkDatabase(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if err != nil {
		return err
	}
	defer db.Close()
	var result string
	if err := db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check: %s", result)
	}
	rows, err := db.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	if rows.Next() {
		var table, parent string
		var rowID sql.NullInt64
		var fkID int
		if err := rows.Scan(&table, &rowID, &parent, &fkID); err != nil {
			return err
		}
		return fmt.Errorf("foreign_key_check: table %s row %v references %s (constraint %d)", table, rowID, parent, fkID)
	}
	return rows.Err()
}

func canonicalPath(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	return strings.ToLower(filepath.Clean(abs))
}
func samePath(a, b string) bool { return canonicalPath(a) == canonicalPath(b) }
