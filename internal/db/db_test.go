package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func TestOpenReadWriteInitializesSchemaV20AndWAL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "flashflow.sqlite")
	database, err := OpenReadWrite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()

	var version int
	if err := database.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 20 {
		t.Fatalf("expected schema version 20, got %d", version)
	}

	var cycle string
	if err := database.QueryRow("SELECT value FROM application_metadata WHERE key='orders_cycle'").Scan(&cycle); err != nil {
		t.Fatal(err)
	}
	if cycle != "0" {
		t.Fatalf("expected orders_cycle=0, got %q", cycle)
	}

	var mode string
	if err := database.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("expected wal mode, got %q (%v)", mode, err)
	}

	// Reopening an already-migrated database succeeds idempotently.
	database.Close()
	reopened, err := OpenReadWrite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	reopened.Close()
}

func TestOpenReadWriteRejectsIncompatibleForeignDatabaseWithoutMutation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "foreign.sqlite")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec("CREATE TABLE foreign_data (id TEXT PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	if _, err := OpenReadWrite(context.Background(), path); err == nil {
		t.Fatal("expected incompatible foreign database to fail")
	}

	check, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var count int
	if err := check.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE name='schema_migrations'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("foreign database was mutated (schema_migrations count=%d, err=%v)", count, err)
	}
}

func TestUpgradePreservesExistingInputsWithoutInventingHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	database, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec("CREATE TABLE schema_migrations(version INTEGER PRIMARY KEY) STRICT"); err != nil {
		t.Fatal(err)
	}
	for _, migration := range migrations[:18] {
		if _, err := database.Exec(migration.sql); err != nil {
			t.Fatal(err)
		}
		if _, err := database.Exec("INSERT INTO schema_migrations(version) VALUES(?)", migration.version); err != nil {
			t.Fatal(err)
		}
	}
	_, err = database.Exec(`INSERT INTO clients(id,extension_id,public_key,fingerprint) VALUES('client','flow-browser','{}','fp');
 INSERT INTO queue_tasks(id,client_id,task_key,input,input_hash,state,attempt_count,max_attempts,created_at,updated_at,next_attempt_at)
 VALUES('task','client','key','{"product":"historical"}','original-hash','failed',1,1,1,2,1);
 INSERT INTO queue_attempts(id,task_id,number,connection_id,started_at,state) VALUES('attempt','task',1,'conn',1,'failed');`)
	if err != nil {
		t.Fatal(err)
	}
	database.Close()
	upgraded, err := OpenReadWrite(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer upgraded.Close()
	var raw, hash string
	if err := upgraded.QueryRow("SELECT input,input_hash FROM queue_current_tasks WHERE id='task'").Scan(&raw, &hash); err != nil {
		t.Fatal(err)
	}
	if raw != `{"product":"historical"}` || hash != "original-hash" {
		t.Fatal(raw, hash)
	}
	var attemptInput sql.NullString
	if err := upgraded.QueryRow("SELECT input FROM queue_attempts WHERE id='attempt'").Scan(&attemptInput); err != nil {
		t.Fatal(err)
	}
	if attemptInput.Valid {
		t.Fatal("invented historical snapshot")
	}
}
