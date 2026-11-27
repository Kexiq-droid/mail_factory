package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

func (s *Store) SuppressionList(ctx context.Context, query string, page, size int) (Page[SuppressionEntry], error) {
	page, size = normalizePage(page, size)
	where := ""
	args := []any{}
	if strings.TrimSpace(query) != "" {
		where = " WHERE value LIKE ? OR reason LIKE ? OR note LIKE ?"
		like := "%" + strings.TrimSpace(query) + "%"
		args = append(args, like, like, like)
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM suppression_list`+where, args...).Scan(&total); err != nil {
		return Page[SuppressionEntry]{}, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,kind,value,reason,COALESCE(source,''),COALESCE(note,''),created_at
		FROM suppression_list`+where+` ORDER BY created_at DESC LIMIT ? OFFSET ?`, append(args, size, (page-1)*size)...)
	if err != nil {
		return Page[SuppressionEntry]{}, err
	}
	defer rows.Close()
	items := make([]SuppressionEntry, 0)
	for rows.Next() {
		var e SuppressionEntry
		if err := rows.Scan(&e.ID, &e.Kind, &e.Value, &e.Reason, &e.Source, &e.Note, &e.CreatedAt); err != nil {
			return Page[SuppressionEntry]{}, err
		}
		items = append(items, e)
	}
	return Page[SuppressionEntry]{Items: items, Total: total, Page: page, PageSize: size}, rows.Err()
}

func (s *Store) AddSuppression(ctx context.Context, in SuppressionInput) (*SuppressionEntry, error) {
	kind := in.Kind
	if kind == "" {
		kind = "email"
	}
	if kind != "email" && kind != "domain" {
		return nil, fmt.Errorf("%w: suppression kind must be email or domain", ErrInvalid)
	}
	value := strings.TrimSpace(strings.ToLower(in.Value))
	if kind == "email" {
		normalized, err := NormalizeEmail(value)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
		value = normalized
	} else {
		value = strings.TrimPrefix(value, "@")
		if value == "" || !strings.Contains(value, ".") || strings.ContainsAny(value, " /@") {
			return nil, fmt.Errorf("%w: invalid domain", ErrInvalid)
		}
	}
	reason := CleanString(in.Reason, 80)
	if reason == "" {
		return nil, fmt.Errorf("%w: suppression reason is required", ErrInvalid)
	}
	source := CleanString(in.Source, 80)
	if source == "" {
		source = "manual"
	}
	note := CleanString(in.Note, 1000)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO suppression_list(kind,value,reason,source,note)
		VALUES(?,?,?,?,?)
		ON CONFLICT(kind,value) DO UPDATE SET reason=excluded.reason,source=excluded.source,note=excluded.note`,
		kind, value, reason, source, note)
	if err != nil {
		return nil, err
	}
	_ = res
	var id int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM suppression_list WHERE kind=? AND value=?`, kind, value).Scan(&id); err != nil {
		return nil, err
	}
	s.Audit(ctx, "suppression.added", "suppression", id, fmt.Sprintf(`{"kind":%q,"value":%q,"reason":%q}`, kind, value, reason))
	return &SuppressionEntry{ID: id, Kind: kind, Value: value, Reason: reason, Source: source, Note: note, CreatedAt: NowUTC()}, nil
}

func (s *Store) DeleteSuppression(ctx context.Context, id int64, note string) error {
	var kind, value string
	if err := s.DB.QueryRowContext(ctx, `SELECT kind,value FROM suppression_list WHERE id=?`, id).Scan(&kind, &value); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	if strings.TrimSpace(note) == "" {
		return fmt.Errorf("%w: a documented reason is required to remove a suppression", ErrInvalid)
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM suppression_list WHERE id=?`, id); err != nil {
		return err
	}
	s.Audit(ctx, "suppression.removed", "suppression", id, fmt.Sprintf(`{"kind":%q,"value":%q,"note":%q}`, kind, value, note))
	return nil
}

// Suppressed returns the matching suppression row, preferring an exact address.
func (s *Store) Suppressed(ctx context.Context, email string) (*SuppressionEntry, error) {
	normalized, err := NormalizeEmail(email)
	if err != nil {
		return nil, err
	}
	domain := EmailDomain(normalized)
	var e SuppressionEntry
	err = s.DB.QueryRowContext(ctx, `SELECT id,kind,value,reason,COALESCE(source,''),COALESCE(note,''),created_at
		FROM suppression_list WHERE (kind='email' AND value=?) OR (kind='domain' AND value=?)
		ORDER BY CASE kind WHEN 'email' THEN 0 ELSE 1 END LIMIT 1`, normalized, domain).
		Scan(&e.ID, &e.Kind, &e.Value, &e.Reason, &e.Source, &e.Note, &e.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (s *Store) AddUnsubscribe(ctx context.Context, email, campaignInfo string) (*SuppressionEntry, error) {
	return s.AddSuppression(ctx, SuppressionInput{
		Kind:   "email",
		Value:  email,
		Reason: "unsubscribe",
		Source: "recipient",
		Note:   campaignInfo,
	})
}

func (s *Store) UnsubscribeFromLink(ctx context.Context, token string) error {
	// The public unsubscribe service is intentionally not implemented in the
	// local-only build. This method exists for the future signed-link endpoint
	// and must never be backed by a fake localhost link.
	return fmt.Errorf("%w: public unsubscribe service is not configured", ErrInvalid)
}

func SuppressionHTTPStatus(err error) int {
	switch {
	case errors.Is(err, ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusBadRequest
	}
}
