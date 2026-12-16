package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Schedule struct {
	Enabled        bool
	Directory      string
	IntervalDays   int
	RetentionCount int
}

type Status struct {
	Enabled       bool       `json:"enabled"`
	Running       bool       `json:"running"`
	LastAttemptAt *time.Time `json:"lastAttemptAt,omitempty"`
	LastSuccessAt *time.Time `json:"lastSuccessAt,omitempty"`
	NextRunAt     *time.Time `json:"nextRunAt,omitempty"`
	LastBackup    string     `json:"lastBackup,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
	RetainedCount int        `json:"retainedCount"`
}

type Provider func() (Options, Schedule, error)

type Manager struct {
	provider   Provider
	statusPath string
	mu         sync.Mutex
	persistMu  sync.Mutex
	runMu      sync.Mutex
	wg         sync.WaitGroup
	status     Status
}

func NewManager(provider Provider, statusPath string) (*Manager, error) {
	if provider == nil || strings.TrimSpace(statusPath) == "" {
		return nil, errors.New("backup settings provider and status path are required")
	}
	m := &Manager{provider: provider, statusPath: statusPath}
	if data, err := os.ReadFile(statusPath); err == nil {
		if err := json.Unmarshal(data, &m.status); err != nil {
			log.Printf("event=backup_status_read_failed error_type=%T", err)
			m.status.LastError = "Saved backup status could not be read. A fresh backup may be scheduled."
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read backup status: %w", err)
	}
	m.status.Running = false
	return m, nil
}

func (m *Manager) Start(ctx context.Context) {
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		m.checkAndRun(ctx)
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.checkAndRun(ctx)
			}
		}
	}()
}

// Wait blocks until all scheduled backup work has stopped. Call it after
// cancelling the context passed to Start when shutting down the application.
func (m *Manager) Wait() {
	m.wg.Wait()
}

func (m *Manager) checkAndRun(ctx context.Context) {
	_, schedule, err := m.provider()
	if err != nil {
		m.setError("Could not read backup settings.")
		return
	}
	m.mu.Lock()
	m.status.Enabled = schedule.Enabled
	lastSuccess := m.status.LastSuccessAt
	lastAttempt := m.status.LastAttemptAt
	m.mu.Unlock()
	if !schedule.Enabled {
		return
	}
	if strings.TrimSpace(schedule.Directory) == "" || schedule.IntervalDays < 1 || schedule.RetentionCount < 1 {
		m.setError("Automatic backup settings are incomplete or invalid.")
		return
	}
	due := false
	if lastAttempt != nil && (lastSuccess == nil || lastAttempt.After(*lastSuccess)) {
		// A failed attempt should be retried after a bounded delay rather than
		// waiting another full backup interval from the previous success.
		due = time.Since(*lastAttempt) >= time.Hour
	} else if lastSuccess == nil {
		due = true
	} else {
		due = time.Since(*lastSuccess) >= time.Duration(schedule.IntervalDays)*24*time.Hour
	}
	if due {
		if _, err := m.RunNow(ctx); err != nil {
			log.Printf("event=scheduled_backup_failed error_type=%T", err)
		}
	}
}

func (m *Manager) RunNow(ctx context.Context) (manifest Manifest, runErr error) {
	m.runMu.Lock()
	defer m.runMu.Unlock()
	options, schedule, err := m.provider()
	if err != nil {
		m.setError("Could not read backup settings.")
		return Manifest{}, err
	}
	if strings.TrimSpace(schedule.Directory) == "" {
		err := errors.New("choose a backup directory before creating a backup")
		m.setError(err.Error())
		return Manifest{}, err
	}
	if schedule.RetentionCount < 1 || schedule.RetentionCount > 100 {
		err := errors.New("backup retention must be between 1 and 100 archives")
		m.setError(err.Error())
		return Manifest{}, err
	}
	if schedule.IntervalDays < 1 || schedule.IntervalDays > 365 {
		err := errors.New("backup interval must be between 1 and 365 days")
		m.setError(err.Error())
		return Manifest{}, err
	}
	now := time.Now().UTC()
	m.mu.Lock()
	m.status.Running = true
	m.status.LastAttemptAt = &now
	m.status.LastError = ""
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.status.Running = false
		m.mu.Unlock()
		if persistErr := m.persist(); persistErr != nil {
			m.recordPersistenceFailure(persistErr)
			if runErr == nil {
				runErr = fmt.Errorf("backup completed but status could not be saved: %w", persistErr)
			}
		}
	}()

	if err := os.MkdirAll(schedule.Directory, 0700); err != nil {
		m.setError("Could not create the backup directory.")
		return Manifest{}, err
	}
	options.OutputPath = filepath.Join(schedule.Directory, "jobcard-"+now.Format("20060102-150405.000000000")+".zip")
	manifest, err = Create(ctx, options)
	if err != nil {
		m.setError("Backup creation failed. Check the application log and available disk space.")
		return Manifest{}, err
	}
	if _, err := Verify(ctx, options.OutputPath); err != nil {
		_ = os.Remove(options.OutputPath)
		m.setError("The new backup did not pass verification and was not retained.")
		return Manifest{}, fmt.Errorf("verify newly created backup: %w", err)
	}
	success := time.Now().UTC()
	next := success.Add(time.Duration(schedule.IntervalDays) * 24 * time.Hour)
	m.mu.Lock()
	m.status.Enabled = schedule.Enabled
	m.status.LastSuccessAt = &success
	m.status.LastBackup = filepath.Base(options.OutputPath)
	m.status.NextRunAt = &next
	m.status.LastError = ""
	m.status.RetainedCount = countArchives(schedule.Directory)
	m.mu.Unlock()
	if err := prune(schedule.Directory, schedule.RetentionCount, options.OutputPath); err != nil {
		m.setError("Backup succeeded, but old backup retention could not be completed.")
		return manifest, err
	}
	m.mu.Lock()
	m.status.RetainedCount = countArchives(schedule.Directory)
	m.mu.Unlock()
	return manifest, nil
}

func (m *Manager) Status() Status {
	_, schedule, err := m.provider()
	m.mu.Lock()
	defer m.mu.Unlock()
	result := m.status
	result.Enabled = err == nil && schedule.Enabled
	result.Running = m.status.Running
	if !result.Enabled {
		result.NextRunAt = nil
	} else if result.LastAttemptAt != nil && (result.LastSuccessAt == nil || result.LastAttemptAt.After(*result.LastSuccessAt)) {
		next := result.LastAttemptAt.Add(time.Hour)
		result.NextRunAt = &next
	} else if result.LastSuccessAt != nil && schedule.IntervalDays > 0 {
		next := result.LastSuccessAt.Add(time.Duration(schedule.IntervalDays) * 24 * time.Hour)
		result.NextRunAt = &next
	} else {
		next := time.Now().UTC()
		result.NextRunAt = &next
	}
	if err != nil {
		result.LastError = "Could not read backup settings."
	}
	return result
}

func (m *Manager) setError(message string) {
	m.mu.Lock()
	m.status.LastError = message
	m.mu.Unlock()
	if err := m.persist(); err != nil {
		m.recordPersistenceFailure(err)
	}
}

func (m *Manager) recordPersistenceFailure(err error) {
	log.Printf("event=backup_status_persist_failed error_type=%T", err)
	m.mu.Lock()
	m.status.LastError = "Backup status could not be saved. Check the application log and backup status-folder permissions."
	m.mu.Unlock()
}

func (m *Manager) persist() error {
	m.persistMu.Lock()
	defer m.persistMu.Unlock()
	m.mu.Lock()
	data, err := json.MarshalIndent(m.status, "", "  ")
	m.mu.Unlock()
	if err != nil {
		return fmt.Errorf("marshal backup status: %w", err)
	}
	directory := filepath.Dir(m.statusPath)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return fmt.Errorf("create backup status directory: %w", err)
	}
	tmp, err := os.CreateTemp(directory, ".backup-status-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary backup status: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("secure temporary backup status: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write backup status: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync backup status: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close backup status: %w", err)
	}
	if err := os.Rename(tmpPath, m.statusPath); err != nil {
		return fmt.Errorf("replace backup status: %w", err)
	}
	return nil
}

func prune(directory string, keep int, newest string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	type candidate struct {
		path string
		mod  time.Time
	}
	var archives []candidate
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "jobcard-") || !strings.HasSuffix(strings.ToLower(entry.Name()), ".zip") {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if _, err := Verify(context.Background(), path); err != nil {
			continue // never delete an archive we cannot independently verify
		}
		archives = append(archives, candidate{path: path, mod: info.ModTime()})
	}
	sort.Slice(archives, func(i, j int) bool { return archives[i].mod.After(archives[j].mod) })
	retained := 0
	for _, archive := range archives {
		if samePath(archive.path, newest) {
			retained++
			continue
		}
		retained++
		if retained > keep {
			if err := os.Remove(archive.path); err != nil {
				return fmt.Errorf("remove expired verified backup: %w", err)
			}
		}
	}
	return nil
}

func countArchives(directory string) int {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "jobcard-") && strings.HasSuffix(strings.ToLower(entry.Name()), ".zip") {
			if _, err := Verify(context.Background(), filepath.Join(directory, entry.Name())); err == nil {
				count++
			}
		}
	}
	return count
}
