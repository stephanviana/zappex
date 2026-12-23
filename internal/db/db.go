package db

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// OpenReadOnly opens an existing SQLite database strictly in read-only mode.
func OpenReadOnly(path string) (*sql.DB, error) {
	address := url.URL{Scheme: "file", Path: SQLitePath(path)}
	query := url.Values{"mode": {"ro"}, "_pragma": {"busy_timeout(5000)", "query_only(1)"}}
	address.RawQuery = query.Encode()
	database, err := sql.Open("sqlite", address.String())
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir o banco local")
	}
	database.SetMaxOpenConns(1)
	return database, nil
}

// OpenReadWrite opens or initializes the schema v19 SQLite database safely.
// Foreign databases with existing tables and no schema_migrations are rejected without modification.
func OpenReadWrite(ctx context.Context, path string) (*sql.DB, error) {
	info, statErr := os.Stat(path)
	if statErr != nil && !os.IsNotExist(statErr) {
		return nil, fmt.Errorf("não foi possível acessar o banco local")
	}
	if statErr == nil && info.Size() > 0 {
		if err := verifyExistingDatabase(ctx, path); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("não foi possível criar a pasta do banco local")
	}
	address := url.URL{Scheme: "file", Path: SQLitePath(path)}
	query := url.Values{
		"_pragma": {
			"busy_timeout(5000)",
			"foreign_keys(1)",
			"journal_mode(WAL)",
			"synchronous(NORMAL)",
			"temp_store(MEMORY)",
		},
	}
	address.RawQuery = query.Encode()
	database, err := sql.Open("sqlite", address.String())
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir o banco local")
	}
	database.SetMaxOpenConns(1)
	if err := ensureReady(ctx, database); err != nil {
		database.Close()
		return nil, err
	}
	return database, nil
}

func verifyExistingDatabase(ctx context.Context, path string) error {
	ro, err := OpenReadOnly(path)
	if err != nil {
		return err
	}
	defer ro.Close()
	var hasMigrations int
	if err := ro.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='schema_migrations'").Scan(&hasMigrations); err != nil {
		return fmt.Errorf("banco local incompatível com esta versão")
	}
	if hasMigrations == 0 {
		var tableCount int
		if err := ro.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&tableCount); err != nil || tableCount > 0 {
			return fmt.Errorf("banco local incompatível com esta versão")
		}
		return nil
	}
	return verifyMigrationPrefix(ctx, ro)
}

func verifyMigrationPrefix(ctx context.Context, database *sql.DB) error {
	rows, err := database.QueryContext(ctx, "SELECT version FROM schema_migrations ORDER BY version")
	if err != nil {
		return fmt.Errorf("histórico de migrações do banco inválido")
	}
	defer rows.Close()
	var applied []int
	for rows.Next() {
		var version int
		if err := rows.Scan(&version); err != nil {
			return fmt.Errorf("histórico de migrações do banco inválido")
		}
		applied = append(applied, version)
	}
	if rows.Err() != nil {
		return fmt.Errorf("histórico de migrações do banco inválido")
	}
	if len(applied) > len(migrations) {
		return fmt.Errorf("banco criado por uma versão mais recente do aplicativo")
	}
	for index, version := range applied {
		if version != migrations[index].version {
			return fmt.Errorf("histórico de migrações do banco incompatível")
		}
	}
	return nil
}

func ensureReady(ctx context.Context, database *sql.DB) error {
	var journalMode string
	if err := database.QueryRowContext(ctx, "PRAGMA journal_mode = WAL").Scan(&journalMode); err != nil || !strings.EqualFold(journalMode, "wal") {
		return fmt.Errorf("modo WAL do SQLite indisponível")
	}
	if _, err := database.ExecContext(ctx, "PRAGMA temp_store = MEMORY"); err != nil {
		return fmt.Errorf("falha ao configurar armazenamento temporário do SQLite")
	}
	return migrate(ctx, database)
}

func migrate(ctx context.Context, database *sql.DB) error {
	if _, err := database.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return fmt.Errorf("não foi possível iniciar transação de migração")
	}
	committed := false
	defer func() {
		if !committed {
			_, _ = database.ExecContext(context.Background(), "ROLLBACK")
		}
	}()
	if _, err := database.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
	) STRICT`); err != nil {
		return fmt.Errorf("não foi possível verificar migrações do banco")
	}
	if err := verifyMigrationPrefix(ctx, database); err != nil {
		return err
	}
	var appliedCount int
	if err := database.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&appliedCount); err != nil {
		return fmt.Errorf("não foi possível consultar migrações aplicadas")
	}
	for _, step := range migrations[appliedCount:] {
		if _, err := database.ExecContext(ctx, step.sql); err != nil {
			return fmt.Errorf("falha na migração %d do banco local: %w", step.version, err)
		}
		if _, err := database.ExecContext(ctx, "INSERT INTO schema_migrations (version) VALUES (?)", step.version); err != nil {
			return fmt.Errorf("falha ao registrar migração %d", step.version)
		}
	}
	if _, err := database.ExecContext(ctx, "COMMIT"); err != nil {
		return fmt.Errorf("falha ao concluir migrações do banco")
	}
	committed = true
	return nil
}

// SQLitePath keeps a Windows drive letter in the URL path instead of the URI authority.
func SQLitePath(path string) string {
	normalized := filepath.ToSlash(path)
	if len(normalized) > 1 && normalized[1] == ':' {
		return "/" + normalized
	}
	return normalized
}
