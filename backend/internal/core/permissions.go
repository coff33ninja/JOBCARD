package core

import (
	"os"
	"runtime"
)

// EnsurePrivateDir creates a directory with owner-only permissions on Unix-like systems.
// On Windows, access control is inherited from the parent directory; the default AppData
// location is protected by the user's profile ACL.
func EnsurePrivateDir(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		return os.Chmod(path, 0o700)
	}
	return nil
}

// RestrictFilePermissions protects client, financial and database files on Unix-like systems.
func RestrictFilePermissions(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	return os.Chmod(path, 0o600)
}
