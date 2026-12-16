package core

import (
	"path/filepath"
	"testing"
)

func TestBackupSettingsRequireSafeExternalDirectory(t *testing.T) {
	s := newTestService(t)
	settings, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.BackupEnabled = true
	settings.BackupDirectory = "relative-backups"
	if _, err := s.UpdateSettings(settings); err == nil {
		t.Fatal("expected relative backup directory to be rejected")
	}

	settings.BackupDirectory = filepath.Join(s.DataDir, "backups")
	if _, err := s.UpdateSettings(settings); err == nil {
		t.Fatal("expected backup directory inside application data to be rejected")
	}

	settings.BackupDirectory = filepath.Join(s.ClientsDir, "backups")
	if _, err := s.UpdateSettings(settings); err == nil {
		t.Fatal("expected backup directory inside client files to be rejected")
	}

	settings.BackupDirectory = filepath.Join(filepath.Dir(s.DataDir), "jobcard-backups")
	if _, err := s.UpdateSettings(settings); err != nil {
		t.Fatalf("external absolute backup directory should be accepted: %v", err)
	}
}

func TestBackupScheduleBoundsAreValidated(t *testing.T) {
	s := newTestService(t)
	settings, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	settings.BackupIntervalDays = 0
	if _, err := s.UpdateSettings(settings); err == nil {
		t.Fatal("expected zero-day interval to be rejected")
	}
	settings.BackupIntervalDays = 1
	settings.BackupRetentionCount = 101
	if _, err := s.UpdateSettings(settings); err == nil {
		t.Fatal("expected retention above 100 to be rejected")
	}
}
