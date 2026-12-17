package core

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// writeFileAtomically writes a complete private file beside its destination and
// renames it into place only after the contents have been flushed and secured.
// A failed write leaves any previous destination untouched.
func writeFileAtomically(path string, data []byte) error {
	dir := filepath.Dir(path)
	temp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary export: %w", err)
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)

	n, err := temp.Write(data)
	if err != nil {
		_ = temp.Close()
		return fmt.Errorf("write temporary export: %w", err)
	}
	if n != len(data) {
		_ = temp.Close()
		return io.ErrShortWrite
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return fmt.Errorf("flush temporary export: %w", err)
	}
	if err := temp.Close(); err != nil {
		return fmt.Errorf("close temporary export: %w", err)
	}
	if err := RestrictFilePermissions(tempPath); err != nil {
		return fmt.Errorf("secure temporary export: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		return fmt.Errorf("replace export: %w", err)
	}
	return nil
}
