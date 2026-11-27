package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/oauth"
	"github.com/mailpilot-app/mailpilot/internal/security"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
	ErrInvalid  = errors.New("invalid input")
)

type Store struct {
	DB             *database.DB
	Vault          *security.Vault
	DataDir        string
	OAuthEndpoints oauth.Endpoints
	oauthMu        sync.Mutex
}

func New(db *database.DB, vault *security.Vault, dataDir string) *Store {
	return &Store{DB: db, Vault: vault, DataDir: dataDir, OAuthEndpoints: oauth.GoogleEndpoints}
}

func auditTx(ctx context.Context, tx *sql.Tx, action, entityType string, entityID int64, details string) {
	if details == "" {
		details = "{}"
	}
	_, _ = tx.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json) VALUES(?,?,?,?)`,
		action, entityType, entityID, details)
}

func (s *Store) Audit(ctx context.Context, action, entityType string, entityID int64, details string) {
	if details == "" {
		details = "{}"
	}
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json) VALUES(?,?,?,?)`,
		action, entityType, entityID, details)
}

func (s *Store) RecordEvent(ctx context.Context, action, entityType string, entityID int64, details string) error {
	if details == "" {
		details = "{}"
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json) VALUES(?,?,?,?)`,
		action, entityType, entityID, details)
	return err
}

func nullString(v sql.NullString) string {
	if v.Valid {
		return v.String
	}
	return ""
}

func nullInt64(v sql.NullInt64) string {
	if v.Valid {
		return fmt.Sprintf("%d", v.Int64)
	}
	return ""
}

func ftsQuery(q string) string {
	parts := strings.Fields(q)
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len([]rune(p)) > 80 {
			p = string([]rune(p)[:80])
		}
		p = strings.ReplaceAll(p, `"`, `""`)
		out = append(out, `"`+p+`"*`)
	}
	return strings.Join(out, " AND ")
}

func normalizePage(page, size int) (int, int) {
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 50
	}
	if size > 200 {
		size = 200
	}
	return page, size
}

func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	return s.DB.GetSetting(ctx, key)
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	return s.DB.SetSetting(ctx, key, value)
}

func (s *Store) LogAudit(ctx context.Context, action, entityType string, entityID int64, details string) {
	s.Audit(ctx, action, entityType, entityID, details)
}

func (s *Store) MarkOnboarding(ctx context.Context, completed bool) error {
	value := "false"
	if completed {
		value = "true"
	}
	return s.DB.SetSetting(ctx, "onboarding.completed", value)
}

func (s *Store) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return s.DB.QueryRowContext(ctx, query, args...)
}

func (s *Store) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return s.DB.ExecContext(ctx, query, args...)
}

func (s *Store) Begin(ctx context.Context) (*sql.Tx, error) {
	return s.DB.BeginTx(ctx, nil)
}

func timeNow() time.Time { return time.Now() }
