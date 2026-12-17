package core

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWriteFileAtomicallyReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "invoice.pdf")
	if err := os.WriteFile(path, []byte("previous complete export"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomically(path, []byte("new complete export")); err != nil {
		t.Fatalf("atomic replacement failed: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "new complete export" {
		t.Fatalf("destination contents = %q", got)
	}
	temps, err := filepath.Glob(filepath.Join(dir, ".invoice.pdf.tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 0 {
		t.Fatalf("temporary exports remain after success: %v", temps)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != 0o600 {
			t.Fatalf("export permissions = %o, want 600", got)
		}
	}
}

func TestWriteFileAtomicallyPreservesDestinationWhenReplacementFails(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "invoice.pdf")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(path, "keep.txt")
	if err := os.WriteFile(marker, []byte("preserve"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomically(path, []byte("must not replace a directory")); err == nil {
		t.Fatal("replacement over a directory unexpectedly succeeded")
	}
	got, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "preserve" {
		t.Fatalf("existing destination contents changed: %q", got)
	}
	temps, err := filepath.Glob(filepath.Join(dir, ".invoice.pdf.tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temps) != 0 {
		t.Fatalf("temporary exports remain after failure: %v", temps)
	}
}
