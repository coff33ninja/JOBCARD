package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPrivateDirectoryAndFilePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows permissions are inherited from NTFS ACLs")
	}
	root := t.TempDir()
	dir := filepath.Join(root, "private")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := EnsurePrivateDir(dir); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Fatalf("directory permissions = %o, want 700", got)
	}
	file := filepath.Join(dir, "client-export.pdf")
	if err := os.WriteFile(file, []byte("private"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RestrictFilePermissions(file); err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("file permissions = %o, want 600", got)
	}
}

func TestNewServiceRestrictsDatabaseAndClientDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows permissions are inherited from NTFS ACLs")
	}
	root := t.TempDir()
	dataDir := filepath.Join(root, "data")
	clientsDir := filepath.Join(root, "clients")
	s, err := NewService(dataDir, clientsDir, func() string { return "2026-12-16" })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for path, want := range map[string]os.FileMode{dataDir: 0o700, clientsDir: 0o700, s.DBPath: 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s permissions = %o, want %o", path, got, want)
		}
	}
}
