package store

import (
	"context"
	"fmt"
)

func (s *Store) ApproveAllAIDrafts(ctx context.Context, campaignID int64) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT contact_id FROM campaign_ai_drafts
		WHERE campaign_id=? AND status='draft'`, campaignID)
	if err != nil {
		return 0, err
	}
	var contactIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		contactIDs = append(contactIDs, id)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	if len(contactIDs) == 0 {
		return 0, nil
	}
	res, err := tx.ExecContext(ctx, `UPDATE campaign_ai_drafts SET status='approved',updated_at=?
		WHERE campaign_id=? AND status='draft'`, NowUTC(), campaignID)
	if err != nil {
		return 0, err
	}
	count, _ := res.RowsAffected()
	for _, contactID := range contactIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE campaign_contacts SET state='active',next_run_at=?,updated_at=?
			WHERE campaign_id=? AND contact_id=?`, NowUTC(), NowUTC(), campaignID, contactID); err != nil {
			return 0, err
		}
	}
	auditTx(ctx, tx, "campaign.ai_drafts_approved_all", "campaign", campaignID,
		fmt.Sprintf(`{"count":%d}`, count))
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(count), nil
}

func (s *Store) RejectAllAIDrafts(ctx context.Context, campaignID int64) (int, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE campaign_ai_drafts SET status='rejected',updated_at=?
		WHERE campaign_id=? AND status='draft'`, NowUTC(), campaignID)
	if err != nil {
		return 0, err
	}
	count, _ := res.RowsAffected()
	if _, err := tx.ExecContext(ctx, `UPDATE campaign_contacts SET state='stopped',updated_at=?
		WHERE campaign_id=? AND contact_id IN (SELECT contact_id FROM campaign_ai_drafts WHERE campaign_id=? AND status='rejected')`,
		NowUTC(), campaignID, campaignID); err != nil {
		return 0, err
	}
	auditTx(ctx, tx, "campaign.ai_drafts_rejected_all", "campaign", campaignID,
		fmt.Sprintf(`{"count":%d}`, count))
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return int(count), nil
}
