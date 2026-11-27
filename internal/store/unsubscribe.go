package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/mailpilot-app/mailpilot/internal/security"
)

type UnsubscribeToken struct {
	Token      string
	Email      string
	CampaignID *int64
	ContactID  *int64
	Used       bool
}

func (s *Store) CreateUnsubscribeToken(ctx context.Context, email string, campaignID, contactID *int64) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return "", errors.New("email is required")
	}
	token, err := security.RandomToken(32)
	if err != nil {
		return "", err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO unsubscribe_tokens(token,email,campaign_id,contact_id) VALUES(?,?,?,?)`,
		token, email, campaignID, contactID)
	return token, err
}

func (s *Store) UnsubscribeToken(ctx context.Context, token string) (*UnsubscribeToken, error) {
	var info UnsubscribeToken
	var campaign, contact sql.NullInt64
	var used sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT token,email,campaign_id,contact_id,used_at FROM unsubscribe_tokens WHERE token=?`, token).
		Scan(&info.Token, &info.Email, &campaign, &contact, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if campaign.Valid {
		v := campaign.Int64
		info.CampaignID = &v
	}
	if contact.Valid {
		v := contact.Int64
		info.ContactID = &v
	}
	info.Used = used.Valid && used.String != ""
	return &info, nil
}

// UseUnsubscribeToken applies the opt-out exactly once. It returns the token
// info and whether this call performed the unsubscribe (false means it was
// already used).
func (s *Store) UseUnsubscribeToken(ctx context.Context, token string) (*UnsubscribeToken, bool, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	var info UnsubscribeToken
	var campaign, contact sql.NullInt64
	var used sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT token,email,campaign_id,contact_id,used_at FROM unsubscribe_tokens WHERE token=?`, token).
		Scan(&info.Token, &info.Email, &campaign, &contact, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, ErrNotFound
	}
	if err != nil {
		return nil, false, err
	}
	if campaign.Valid {
		v := campaign.Int64
		info.CampaignID = &v
	}
	if contact.Valid {
		v := contact.Int64
		info.ContactID = &v
	}
	info.Used = used.Valid && used.String != ""
	if info.Used {
		return &info, false, nil
	}
	now := NowUTC()
	if _, err := tx.ExecContext(ctx, `UPDATE unsubscribe_tokens SET used_at=? WHERE token=?`, now, token); err != nil {
		return nil, false, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO suppression_list(kind,value,reason,source,note)
		VALUES('email',?,'unsubscribe','public_link','Отписка по ссылке')
		ON CONFLICT(kind,value) DO UPDATE SET reason=excluded.reason,source=excluded.source,note=excluded.note`,
		info.Email); err != nil {
		return nil, false, err
	}
	if info.ContactID != nil {
		_, _ = tx.ExecContext(ctx, `UPDATE contacts SET permission_status='withdrawn',updated_at=?
			WHERE id=? AND permission_status<>'withdrawn'`, now, *info.ContactID)
		if info.CampaignID != nil {
			_, _ = tx.ExecContext(ctx, `UPDATE campaign_contacts SET state='stopped',updated_at=?
				WHERE campaign_id=? AND contact_id=?`, now, *info.CampaignID, *info.ContactID)
			_, _ = tx.ExecContext(ctx, `UPDATE outbound_messages SET status='cancelled',last_error='Получатель отписался',updated_at=?
				WHERE campaign_id=? AND contact_id=? AND status IN ('pending','scheduled','deferred','ready')`,
				now, *info.CampaignID, *info.ContactID)
		}
	}
	auditTx(ctx, tx, "contact.unsubscribed", "contact", func() int64 {
		if info.ContactID != nil {
			return *info.ContactID
		}
		return 0
	}(), `{"source":"public_link"}`)
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return &info, true, nil
}

func (s *Store) UnsubscribeBaseURL(ctx context.Context) string {
	value, _ := s.Setting(ctx, "unsubscribe.public_base_url")
	return strings.TrimRight(strings.TrimSpace(value), "/")
}
