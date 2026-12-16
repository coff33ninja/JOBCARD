package core

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

const (
	sqliteCrashHelperEnv = "JOBCARD_SQLITE_CRASH_HELPER"
	sqliteCrashModeEnv   = "JOBCARD_SQLITE_CRASH_MODE"
	sqliteCrashDBEnv     = "JOBCARD_SQLITE_CRASH_DB"
	sqliteCrashReadyEnv  = "JOBCARD_SQLITE_CRASH_READY"
)

// TestSQLiteCrashRecoveryHelper is run only by the isolated subprocess below.
func TestSQLiteCrashRecoveryHelper(t *testing.T) {
	if os.Getenv(sqliteCrashHelperEnv) != "1" {
		return
	}

	dbPath := os.Getenv(sqliteCrashDBEnv)
	readyPath := os.Getenv(sqliteCrashReadyEnv)
	mode := os.Getenv(sqliteCrashModeEnv)
	if dbPath == "" || readyPath == "" || (mode != "commit" && mode != "rollback") {
		t.Fatal("crash helper requires a database, ready marker and valid mode")
	}

	db, err := openCrashTestDB(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO crash_parents(id, label) VALUES(2, 'child')"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec("INSERT INTO crash_children(id, parent_id, label) VALUES(2, 2, 'child row')"); err != nil {
		t.Fatal(err)
	}
	if mode == "commit" {
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	// In rollback mode both writes remain uncommitted while the parent kills us.

	if err := os.WriteFile(readyPath, []byte(mode), 0o600); err != nil {
		t.Fatal(err)
	}
	for {
		time.Sleep(time.Second)
	}
}

func TestSQLiteWALRecoversCommittedAndUncommittedTransactionsAfterProcessTermination(t *testing.T) {
	for _, mode := range []string{"rollback", "commit"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			dbPath := filepath.Join(root, "crash-recovery.sqlite")
			readyPath := filepath.Join(root, "ready.marker")

			db, err := openCrashTestDB(dbPath)
			if err != nil {
				t.Fatal(err)
			}
			_, err = db.Exec("CREATE TABLE crash_parents(id INTEGER PRIMARY KEY, label TEXT NOT NULL); " +
				"CREATE TABLE crash_children(id INTEGER PRIMARY KEY, parent_id INTEGER NOT NULL REFERENCES crash_parents(id), label TEXT NOT NULL); " +
				"INSERT INTO crash_parents(id, label) VALUES(1, 'committed seed')")
			if err != nil {
				db.Close()
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}

			cmd := exec.Command(os.Args[0], "-test.run=^TestSQLiteCrashRecoveryHelper$")
			cmd.Env = append(os.Environ(),
				sqliteCrashHelperEnv+"=1",
				sqliteCrashModeEnv+"="+mode,
				sqliteCrashDBEnv+"="+dbPath,
				sqliteCrashReadyEnv+"="+readyPath,
			)
			if err := cmd.Start(); err != nil {
				t.Fatalf("start crash helper: %v", err)
			}
			t.Cleanup(func() {
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
					_, _ = cmd.Process.Wait()
				}
			})

			deadline := time.Now().Add(10 * time.Second)
			for {
				if _, err := os.Stat(readyPath); err == nil {
					break
				} else if !os.IsNotExist(err) {
					t.Fatalf("inspect helper marker: %v", err)
				}
				if time.Now().After(deadline) {
					t.Fatal("crash helper did not reach the transaction checkpoint")
				}
				time.Sleep(20 * time.Millisecond)
			}

			if err := cmd.Process.Kill(); err != nil {
				t.Fatalf("terminate crash helper: %v", err)
			}
			_ = cmd.Wait() // Forced termination is expected.

			recovered, err := openCrashTestDB(dbPath)
			if err != nil {
				t.Fatalf("reopen database after process termination: %v", err)
			}
			defer recovered.Close()

			var parents, children int
			if err := recovered.QueryRow("SELECT COUNT(*) FROM crash_parents").Scan(&parents); err != nil {
				t.Fatal(err)
			}
			if err := recovered.QueryRow("SELECT COUNT(*) FROM crash_children").Scan(&children); err != nil {
				t.Fatal(err)
			}
			wantParents, wantChildren := 1, 0
			if mode == "commit" {
				wantParents, wantChildren = 2, 1
			}
			if parents != wantParents || children != wantChildren {
				t.Fatalf("%s recovery left parents=%d children=%d; want parents=%d children=%d",
					mode, parents, children, wantParents, wantChildren)
			}
			var seed string
			if err := recovered.QueryRow("SELECT label FROM crash_parents WHERE id=1").Scan(&seed); err != nil || seed != "committed seed" {
				t.Fatalf("pre-crash committed row = %q, err %v", seed, err)
			}
			if mode == "commit" {
				var parentLabel, childLabel string
				if err := recovered.QueryRow("SELECT label FROM crash_parents WHERE id=2").Scan(&parentLabel); err != nil {
					t.Fatal(err)
				}
				if err := recovered.QueryRow("SELECT label FROM crash_children WHERE id=2").Scan(&childLabel); err != nil {
					t.Fatal(err)
				}
				if parentLabel != "child" || childLabel != "child row" {
					t.Fatalf("committed rows after recovery = %q / %q", parentLabel, childLabel)
				}
			}
		})
	}
}

func openCrashTestDB(path string) (*sql.DB, error) {
	dsn := "file:" + filepath.ToSlash(path) + "?_txlock=immediate&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}
