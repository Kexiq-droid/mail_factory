package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type ImportBatch struct {
	ID           int64  `json:"id"`
	Filename     string `json:"filename"`
	Sheet        string `json:"sheet"`
	Status       string `json:"status"`
	TotalRows    int    `json:"total_rows"`
	ImportedRows int    `json:"imported_rows"`
	SkippedRows  int    `json:"skipped_rows"`
	UpdatedRows  int    `json:"updated_rows"`
	ErrorRows    int    `json:"error_rows"`
	MappingJSON  string `json:"mapping_json"`
	OptionsJSON  string `json:"options_json"`
	CreatedAt    string `json:"created_at"`
	CompletedAt  string `json:"completed_at"`
}

type ImportError struct {
	Row     int    `json:"row"`
	Email   string `json:"email"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (s *Store) CreateImportBatch(ctx context.Context, filename, sheet, options string) (*ImportBatch, error) {
	if options == "" {
		options = "{}"
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO import_batches(filename,sheet,status,mapping_json,options_json)
		VALUES(?,?,'preview','{}',?)`, filename, sheet, options)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.ImportBatch(ctx, id)
}

func (s *Store) ImportBatch(ctx context.Context, id int64) (*ImportBatch, error) {
	var b ImportBatch
	err := s.DB.QueryRowContext(ctx, `SELECT id,filename,COALESCE(sheet,''),status,total_rows,imported_rows,skipped_rows,
		updated_rows,error_rows,mapping_json,options_json,created_at,COALESCE(completed_at,'')
		FROM import_batches WHERE id=?`, id).Scan(&b.ID, &b.Filename, &b.Sheet, &b.Status, &b.TotalRows, &b.ImportedRows,
		&b.SkippedRows, &b.UpdatedRows, &b.ErrorRows, &b.MappingJSON, &b.OptionsJSON, &b.CreatedAt, &b.CompletedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &b, err
}

func (s *Store) UpdateImportBatch(ctx context.Context, id int64, total, imported, skipped, updated, errRows int, status, mapping string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE import_batches SET total_rows=?,imported_rows=?,skipped_rows=?,updated_rows=?,
		error_rows=?,status=?,mapping_json=?,completed_at=CASE WHEN ? IN ('completed','failed') THEN ? ELSE completed_at END
		WHERE id=?`, total, imported, skipped, updated, errRows, status, mapping, status, NowUTC(), id)
	return err
}

func (s *Store) RecordImportError(ctx context.Context, batchID int64, row int, email, code, message, raw string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO import_errors(batch_id,row_number,email,code,message,raw_json)
		VALUES(?,?,?,?,?,?)`, batchID, row, email, code, message, raw)
	return err
}

func (s *Store) ImportErrors(ctx context.Context, batchID int64, limit int) ([]ImportError, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(row_number,0),COALESCE(email,''),code,message
		FROM import_errors WHERE batch_id=? ORDER BY id LIMIT ?`, batchID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ImportError, 0)
	for rows.Next() {
		var e ImportError
		if err := rows.Scan(&e.Row, &e.Email, &e.Code, &e.Message); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ContactByEmail(ctx context.Context, email string) (*Contact, error) {
	normalized, err := NormalizeEmail(email)
	if err != nil {
		return nil, ErrInvalid
	}
	var id int64
	err = s.DB.QueryRowContext(ctx, `SELECT id FROM contacts WHERE email=? COLLATE NOCASE`, normalized).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.Contact(ctx, id)
}

func (s *Store) CompanyByName(ctx context.Context, name string) (*Company, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, ErrNotFound
	}
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM companies WHERE name=? COLLATE NOCASE AND archived_at IS NULL LIMIT 1`, name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.Company(ctx, id)
}

func (s *Store) BatchSuppressed(ctx context.Context, emails []string) (map[string]bool, error) {
	out := map[string]bool{}
	if len(emails) == 0 {
		return out, nil
	}
	normalized := make([]string, 0, len(emails))
	for _, email := range emails {
		if value, err := NormalizeEmail(email); err == nil {
			normalized = append(normalized, value)
		}
	}
	for start := 0; start < len(normalized); start += 400 {
		end := start + 400
		if end > len(normalized) {
			end = len(normalized)
		}
		batch := normalized[start:end]
		args := make([]any, 0, len(batch)*2)
		placeholders := make([]string, 0, len(batch))
		domains := map[string]bool{}
		for _, email := range batch {
			placeholders = append(placeholders, "(kind='email' AND value=?)")
			args = append(args, email)
			domain := EmailDomain(email)
			if !domains[domain] && domain != "" {
				domains[domain] = true
				placeholders = append(placeholders, "(kind='domain' AND value=?)")
				args = append(args, domain)
			}
		}
		rows, err := s.DB.QueryContext(ctx, `SELECT kind,value FROM suppression_list WHERE `+strings.Join(placeholders, " OR "), args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var kind, value string
			if err := rows.Scan(&kind, &value); err != nil {
				rows.Close()
				return nil, err
			}
			if kind == "email" {
				out[value] = true
			} else {
				for _, email := range batch {
					if EmailDomain(email) == value {
						out[email] = true
					}
				}
			}
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) ImportBatchOptions(batch *ImportBatch) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal([]byte(ensureSecureJSON(batch.OptionsJSON)), &out)
	return out
}

func ImportSummary(b *ImportBatch) string {
	return fmt.Sprintf("imported=%d updated=%d skipped=%d errors=%d", b.ImportedRows, b.UpdatedRows, b.SkippedRows, b.ErrorRows)
}
