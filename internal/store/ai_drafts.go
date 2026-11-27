package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type AIDraft struct {
	ID           int64  `json:"id"`
	CampaignID   int64  `json:"campaign_id"`
	ContactID    int64  `json:"contact_id"`
	NodeKey      string `json:"node_key"`
	Subject      string `json:"subject"`
	BodyText     string `json:"body_text"`
	BodyHTML     string `json:"body_html"`
	Status       string `json:"status"`
	Provider     string `json:"provider"`
	Model        string `json:"model"`
	GenerationID int64  `json:"generation_id"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

func scanAIDraft(scanner interface{ Scan(...any) error }) (AIDraft, error) {
	var d AIDraft
	err := scanner.Scan(&d.ID, &d.CampaignID, &d.ContactID, &d.NodeKey, &d.Subject, &d.BodyText,
		&d.BodyHTML, &d.Status, &d.Provider, &d.Model, &d.GenerationID, &d.CreatedAt, &d.UpdatedAt)
	return d, err
}

const aiDraftSelect = `SELECT id,campaign_id,contact_id,node_key,subject,body_text,body_html,status,
	provider,model,COALESCE(generation_id,0),created_at,updated_at FROM campaign_ai_drafts`

func (s *Store) AIDraftFor(ctx context.Context, campaignID, contactID int64, nodeKey string) (*AIDraft, error) {
	d, err := scanAIDraft(s.DB.QueryRowContext(ctx, aiDraftSelect+` WHERE campaign_id=? AND contact_id=? AND node_key=?`,
		campaignID, contactID, nodeKey))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Store) CampaignAIDrafts(ctx context.Context, campaignID int64) ([]AIDraft, error) {
	rows, err := s.DB.QueryContext(ctx, aiDraftSelect+` WHERE campaign_id=? ORDER BY id DESC`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AIDraft, 0)
	for rows.Next() {
		d, err := scanAIDraft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) SaveAIDraft(ctx context.Context, d AIDraft) (*AIDraft, error) {
	if d.CampaignID == 0 || d.ContactID == 0 || d.NodeKey == "" {
		return nil, fmt.Errorf("%w: incomplete AI draft", ErrInvalid)
	}
	var generation any
	if d.GenerationID > 0 {
		generation = d.GenerationID
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO campaign_ai_drafts
		(campaign_id,contact_id,node_key,subject,body_text,body_html,status,provider,model,generation_id)
		VALUES(?,?,?,?,?,?, 'draft',?,?,?)
		ON CONFLICT(campaign_id,contact_id,node_key) DO UPDATE SET
		subject=excluded.subject,body_text=excluded.body_text,body_html=excluded.body_html,
		status='draft',provider=excluded.provider,model=excluded.model,generation_id=excluded.generation_id,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now')`,
		d.CampaignID, d.ContactID, d.NodeKey, d.Subject, d.BodyText, d.BodyHTML, d.Provider, d.Model, generation)
	if err != nil {
		return nil, err
	}
	_ = res
	var id int64
	if err := s.DB.QueryRowContext(ctx, `SELECT id FROM campaign_ai_drafts WHERE campaign_id=? AND contact_id=? AND node_key=?`,
		d.CampaignID, d.ContactID, d.NodeKey).Scan(&id); err != nil {
		return nil, err
	}
	return s.AIDraftByID(ctx, id)
}

func (s *Store) AIDraftByID(ctx context.Context, id int64) (*AIDraft, error) {
	d, err := scanAIDraft(s.DB.QueryRowContext(ctx, aiDraftSelect+` WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *Store) ApproveAIDraft(ctx context.Context, campaignID, id int64) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var draftCampaign, contactID int64
	var nodeKey, status string
	if err := tx.QueryRowContext(ctx, `SELECT campaign_id,contact_id,node_key,status FROM campaign_ai_drafts WHERE id=?`, id).
		Scan(&draftCampaign, &contactID, &nodeKey, &status); err != nil {
		return ErrNotFound
	}
	if draftCampaign != campaignID {
		return ErrNotFound
	}
	if status != "draft" && status != "rejected" {
		return fmt.Errorf("%w: draft is not pending approval", ErrInvalid)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE campaign_ai_drafts SET status='approved',updated_at=? WHERE id=?`, NowUTC(), id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE campaign_contacts SET state='active',next_run_at=?,updated_at=?
		WHERE campaign_id=? AND contact_id=?`, NowUTC(), NowUTC(), campaignID, contactID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) RejectAIDraft(ctx context.Context, campaignID, id int64) error {
	res, err := s.DB.ExecContext(ctx, `UPDATE campaign_ai_drafts SET status='rejected',updated_at=?
		WHERE id=? AND campaign_id=? AND status IN ('draft','approved')`, NowUTC(), id, campaignID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE campaign_contacts SET state='stopped',updated_at=?
		WHERE campaign_id=? AND contact_id=(SELECT contact_id FROM campaign_ai_drafts WHERE id=?)`,
		NowUTC(), campaignID, id)
	return err
}

func (s *Store) MarkAIDraftUsed(ctx context.Context, id int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE campaign_ai_drafts SET status='used',updated_at=? WHERE id=?`, NowUTC(), id)
	return err
}
func (s *Store) LatestApprovedAIDraft(ctx context.Context, campaignID, contactID int64) (*AIDraft, error) {
	d, err := scanAIDraft(s.DB.QueryRowContext(ctx, aiDraftSelect+` WHERE campaign_id=? AND contact_id=? AND status='approved' ORDER BY id DESC LIMIT 1`,
		campaignID, contactID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}
