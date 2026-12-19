package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"jobcard/internal/core"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type RestoreResult struct {
	Destination  string    `json:"destination"`
	DataDir      string    `json:"dataDir"`
	ClientsDir   string    `json:"clientsDir"`
	TemplatesDir string    `json:"templatesDir"`
	RestoredAt   time.Time `json:"restoredAt"`
}

// Restore extracts a verified backup into a brand-new directory. It never
// overwrites the current installation or changes the user's launcher config.
func Restore(ctx context.Context, archivePath, destination string) (RestoreResult, error) {
	var result RestoreResult
	if strings.TrimSpace(archivePath) == "" || strings.TrimSpace(destination) == "" {
		return result, errors.New("backup archive and new destination directory are required")
	}
	manifest, err := Verify(ctx, archivePath)
	if err != nil {
		return result, fmt.Errorf("refuse to restore an unverified backup: %w", err)
	}
	target, err := filepath.Abs(filepath.Clean(destination))
	if err != nil {
		return result, fmt.Errorf("resolve restore destination: %w", err)
	}
	if err := rejectRestoreOverlap(target, manifest.Root); err != nil {
		return result, err
	}
	if _, err := os.Lstat(target); err == nil {
		return result, fmt.Errorf("restore destination already exists; choose a new, unused directory: %s", target)
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, fmt.Errorf("check restore destination: %w", err)
	}
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return result, fmt.Errorf("create restore parent: %w", err)
	}
	stage, err := os.MkdirTemp(parent, "."+filepath.Base(target)+"-restore-*")
	if err != nil {
		return result, fmt.Errorf("create restore staging directory: %w", err)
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
			return result, fmt.Errorf("prepare restore folder: %w", err)
		}
	}
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return result, fmt.Errorf("open verified backup: %w", err)
	}
	defer zr.Close()
	archiveFiles := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		archiveFiles[f.Name] = f
	}
	for _, entry := range manifest.Entries {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		f := archiveFiles[entry.Path]
		if f == nil {
			return result, fmt.Errorf("verified archive entry disappeared: %s", entry.Path)
		}
		var relative string
		switch {
		case entry.Path == databaseEntry:
			relative = filepath.Join("data", "jobcard.sqlite")
		case strings.HasPrefix(entry.Path, "data/"):
			relative = filepath.Join("data", filepath.FromSlash(strings.TrimPrefix(entry.Path, "data/")))
		case strings.HasPrefix(entry.Path, "clients/"):
			relative = filepath.Join("clients", filepath.FromSlash(strings.TrimPrefix(entry.Path, "clients/")))
		case strings.HasPrefix(entry.Path, "templates/"):
			relative = filepath.Join("templates", filepath.FromSlash(strings.TrimPrefix(entry.Path, "templates/")))
		default:
			return result, fmt.Errorf("unsupported backup entry root: %s", entry.Path)
		}
		clean := filepath.Clean(relative)
		if clean == "." || filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return result, fmt.Errorf("unsafe restore path: %s", entry.Path)
		}
		output := filepath.Join(stage, clean)
		if err := os.MkdirAll(filepath.Dir(output), 0700); err != nil {
			return result, fmt.Errorf("create restore subfolder: %w", err)
		}
		if err := extractVerifiedFile(ctx, f, output, entry); err != nil {
			return result, err
		}
	}
	databasePath := filepath.Join(dataDir, "jobcard.sqlite")
	if err := requireJobCardDatabase(ctx, databasePath); err != nil {
		return result, fmt.Errorf("restored file is not a JobCard database: %w", err)
	}
	if err := core.MigrateDatabaseFile(databasePath); err != nil {
		return result, fmt.Errorf("restored database migration failed: %w", err)
	}
	if err := checkDatabase(ctx, databasePath); err != nil {
		return result, fmt.Errorf("restored database failed integrity checks: %w", err)
	}
	stagedResult := RestoreResult{
		Destination:  target,
		DataDir:      filepath.Join(target, "data"),
		ClientsDir:   filepath.Join(target, "clients"),
		TemplatesDir: filepath.Join(target, "templates"),
		RestoredAt:   time.Now().UTC(),
	}
	report, err := json.MarshalIndent(stagedResult, "", "  ")
	if err != nil {
		return result, err
	}
	if err := os.WriteFile(filepath.Join(stage, "restore-config.json"), append(report, 10), 0600); err != nil {
		return result, fmt.Errorf("write restore instructions: %w", err)
	}
	if err := os.Rename(stage, target); err != nil {
		return result, fmt.Errorf("publish restored data directory: %w", err)
	}
	published = true
	return stagedResult, nil
}

func extractVerifiedFile(ctx context.Context, source *zip.File, destination string, entry Entry) error {
	in, err := source.Open()
	if err != nil {
		return fmt.Errorf("open restore entry %s: %w", entry.Path, err)
	}
	defer in.Close()
	out, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("create restored file %s: %w", entry.Path, err)
	}
	hash := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(out, hash), &contextReader{ctx: ctx, reader: in})
	syncErr := out.Sync()
	closeErr := out.Close()
	if copyErr != nil {
		return fmt.Errorf("extract %s: %w", entry.Path, copyErr)
	}
	if syncErr != nil {
		return fmt.Errorf("flush restored file %s: %w", entry.Path, syncErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close restored file %s: %w", entry.Path, closeErr)
	}
	if n != entry.Size || hex.EncodeToString(hash.Sum(nil)) != entry.SHA256 {
		return fmt.Errorf("restored file %s failed size or SHA-256 verification", entry.Path)
	}
	return nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func rejectRestoreOverlap(target string, root Root) error {
	for _, source := range []string{root.DataDir, root.ClientsDir, root.TemplatesDir, root.DatabasePath} {
		if strings.TrimSpace(source) == "" {
			continue
		}
		sourceAbs, err := filepath.Abs(filepath.Clean(source))
		if err != nil {
			return fmt.Errorf("resolve original backup path: %w", err)
		}
		if pathContains(target, sourceAbs) || pathContains(sourceAbs, target) {
			return fmt.Errorf("restore destination must be separate from the original backup folders: %s", sourceAbs)
		}
	}
	return nil
}

func pathContains(parent, child string) bool {
	rel, err := filepath.Rel(parent, child)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}
