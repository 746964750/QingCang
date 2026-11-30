package store

import (
	"context"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/sqlite"
)

//go:embed schema.sql
var schemaFS embed.FS

// Store owns the single SQLite connection used by the app.
type Store struct {
	DB  *sqlite.DB
	dir string
}

// Open opens jijin.db under the platform user-data directory.
// It must be called from App.WhenReady (or later), never before App.Run.
func Open(ctx context.Context) (*Store, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return nil, fmt.Errorf("store: user data dir: %w", err)
	}
	return OpenAt(ctx, dir)
}

// OpenAt opens a store at an explicit directory; tests and tools use it.
func OpenAt(ctx context.Context, dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("store: mkdir %s: %w", dir, err)
	}
	db, err := sqlite.Open(ctx, filepath.Join(dir, "jijin.db"), sqlite.OpenOptions{})
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	s := &Store{DB: db, dir: dir}
	if err := s.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.Execute(ctx, "PRAGMA journal_mode=WAL"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: enable WAL: %w", err)
	}
	return s, nil
}

// Dir returns the database directory (used for backups).
func (s *Store) Dir() string { return s.dir }

// Close closes the database.
func (s *Store) Close() error {
	if s == nil || s.DB == nil {
		return nil
	}
	return s.DB.Close()
}

// Migrate applies schema.sql. CREATE TABLE IF NOT EXISTS keeps it idempotent.
func (s *Store) Migrate(ctx context.Context) error {
	body, err := schemaFS.ReadFile("schema.sql")
	if err != nil {
		return fmt.Errorf("store: read schema: %w", err)
	}
	stmts := splitStatements(string(body))
	if len(stmts) == 0 {
		return nil
	}
	batch := make([]sqlite.Statement, 0, len(stmts))
	for _, q := range stmts {
		batch = append(batch, sqlite.Statement{SQL: q})
	}
	if _, err := s.DB.Transaction(ctx, batch); err != nil {
		return fmt.Errorf("store: migrate: %w", err)
	}
	_, err = s.DB.Execute(ctx, "INSERT INTO meta(key,value) VALUES('schema_version','1') ON CONFLICT(key) DO UPDATE SET value=excluded.value")
	if err != nil {
		return fmt.Errorf("store: write schema version: %w", err)
	}
	return nil
}

func splitStatements(sqlText string) []string {
	var b strings.Builder
	for _, line := range strings.Split(sqlText, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	var out []string
	for _, part := range strings.Split(b.String(), ";") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// GetSetting reads a settings row.
func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	rows, err := s.DB.Query(ctx, "SELECT value FROM settings WHERE key = ?", key)
	if err != nil {
		return "", false, err
	}
	if len(rows.Values) == 0 {
		return "", false, nil
	}
	v, _ := rows.Values[0][0].(string)
	return v, true, nil
}

// SetSetting upserts a settings row.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.DB.Execute(ctx, "INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}
