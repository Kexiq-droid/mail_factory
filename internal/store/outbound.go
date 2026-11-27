package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type EnqueueMessage struct {
	IdempotencyKey    string
	CampaignID        *int64
	ContactID         *int64
	AccountID         int64
	WorkflowStepID    *int64
	TemplateVersionID *int64
	Kind              string
	ToEmail           string
	FromEmail         string
	Subject           string
	BodyHTML          string
	BodyText          string
	AttachmentsJSON   string
	Variant           string
	HeadersJSON       string
	InReplyTo         string
	ReferencesJSON    string
	ScheduledAt       string
}

func (s *Store) EnqueueOutbound(ctx context.Context, msg EnqueueMessage) (int64, string, error) {
	if msg.IdempotencyKey == "" {
		return 0, "", fmt.Errorf("%w: idempotency key is required", ErrInvalid)
	}
	if msg.Kind == "" {
		msg.Kind = "campaign"
	}
	if msg.AttachmentsJSON == "" {
		msg.AttachmentsJSON = "[]"
	}
	if msg.HeadersJSON == "" {
		msg.HeadersJSON = "{}"
	}
	if msg.ReferencesJSON == "" {
		msg.ReferencesJSON = "[]"
	}
	if msg.ScheduledAt == "" {
		msg.ScheduledAt = NowUTC()
	}
	messageID := fmt.Sprintf("<%s@mailpilot.local>", uuid.NewString())
	res, err := s.DB.ExecContext(ctx, `INSERT INTO outbound_messages(
		idempotency_key,campaign_id,contact_id,account_id,workflow_step_id,template_version_id,kind,to_email,from_email,
		subject,body_html,body_text,attachments_json,variant,headers_json,message_id,in_reply_to,references_json,status,scheduled_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'scheduled',?)
		ON CONFLICT(idempotency_key) DO NOTHING`,
		msg.IdempotencyKey, msg.CampaignID, msg.ContactID, msg.AccountID, msg.WorkflowStepID, msg.TemplateVersionID,
		msg.Kind, msg.ToEmail, msg.FromEmail, msg.Subject, msg.BodyHTML, msg.BodyText, msg.AttachmentsJSON,
		msg.Variant, msg.HeadersJSON, messageID, msg.InReplyTo, msg.ReferencesJSON, msg.ScheduledAt)
	if err != nil {
		return 0, "", err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		var id int64
		var status string
		if err := s.DB.QueryRowContext(ctx, `SELECT id,status FROM outbound_messages WHERE idempotency_key=?`, msg.IdempotencyKey).Scan(&id, &status); err != nil {
			return 0, "", err
		}
		return id, status, nil
	}
	id, _ := res.LastInsertId()
	if msg.CampaignID != nil && msg.ContactID != nil {
		_, _ = s.DB.ExecContext(ctx, `UPDATE campaign_contacts SET state='waiting_send',current_node_key=COALESCE(current_node_key,''),
			last_outbound_id=?,next_run_at=NULL,updated_at=? WHERE campaign_id=? AND contact_id=?`,
			id, NowUTC(), *msg.CampaignID, *msg.ContactID)
	}
	return id, "scheduled", nil
}

type ClaimedMessage struct {
	ID              int64
	CampaignID      *int64
	ContactID       *int64
	AccountID       int64
	ToEmail         string
	FromEmail       string
	Subject         string
	BodyHTML        string
	BodyText        string
	AttachmentsJSON string
	HeadersJSON     string
	MessageID       string
	InReplyTo       string
	ReferencesJSON  string
	IdempotencyKey  string
	Attempts        int
}

func (s *Store) ClaimOutbound(ctx context.Context, lease time.Duration) (*ClaimedMessage, error) {
	now := time.Now().UTC()
	leaseUntil := now.Add(lease).Format("2006-01-02T15:04:05.000Z")
	row := s.DB.QueryRowContext(ctx, `UPDATE outbound_messages
		SET status='sending',lease_until=?,attempts=attempts+1,updated_at=?
		WHERE id=(
			SELECT id FROM outbound_messages
			WHERE status IN ('pending','scheduled','deferred')
			  AND (lease_until IS NULL OR lease_until='' OR lease_until<?)
			  AND (scheduled_at IS NULL OR scheduled_at='' OR scheduled_at<=?)
			ORDER BY scheduled_at,id LIMIT 1
		)
		RETURNING id,campaign_id,contact_id,account_id,to_email,COALESCE(from_email,''),subject,body_html,body_text,attachments_json,headers_json,
			message_id,COALESCE(in_reply_to,''),references_json,idempotency_key,attempts`,
		leaseUntil, NowUTC(), now.Format("2006-01-02T15:04:05.000Z"), now.Format("2006-01-02T15:04:05.000Z"))
	var msg ClaimedMessage
	err := row.Scan(&msg.ID, &msg.CampaignID, &msg.ContactID, &msg.AccountID, &msg.ToEmail, &msg.FromEmail, &msg.Subject,
		&msg.BodyHTML, &msg.BodyText, &msg.AttachmentsJSON, &msg.HeadersJSON, &msg.MessageID, &msg.InReplyTo, &msg.ReferencesJSON, &msg.IdempotencyKey, &msg.Attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &msg, nil
}

func (s *Store) MarkAccepted(ctx context.Context, id int64, smtpCode int) error {
	now := NowUTC()
	_, err := s.DB.ExecContext(ctx, `UPDATE outbound_messages SET status='accepted',actual_at=?,smtp_code=?,last_error='',
		lease_until=NULL,updated_at=? WHERE id=?`, now, smtpCode, now, id)
	if err == nil {
		var accountID int64
		_ = s.DB.QueryRowContext(ctx, `SELECT account_id FROM outbound_messages WHERE id=?`, id).Scan(&accountID)
		s.IncrementUsage(ctx, accountID, "outbound")
		_, _ = s.DB.ExecContext(ctx, `INSERT INTO delivery_events(message_id,event_type,payload_json) VALUES(?,'accepted',?)`,
			id, fmt.Sprintf(`{"smtp_code":%d}`, smtpCode))
	}
	return err
}

func (s *Store) MarkOutboundResult(ctx context.Context, id int64, status, lastError string, smtpCode int, retryAt string) error {
	now := NowUTC()
	if retryAt != "" {
		_, err := s.DB.ExecContext(ctx, `UPDATE outbound_messages SET status=?,last_error=?,smtp_code=?,scheduled_at=?,lease_until=NULL,updated_at=? WHERE id=?`,
			status, lastError, smtpCode, retryAt, now, id)
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE outbound_messages SET status=?,last_error=?,smtp_code=?,lease_until=NULL,updated_at=? WHERE id=?`,
		status, lastError, smtpCode, now, id)
	if err == nil {
		_, _ = s.DB.ExecContext(ctx, `INSERT INTO delivery_events(message_id,event_type,payload_json) VALUES(?,?,?)`,
			id, status, fmt.Sprintf(`{"error":%q,"smtp_code":%d}`, lastError, smtpCode))
	}
	return err
}

// RescheduleOutbound returns a claimed message to the queue without consuming
// an attempt. Used for limits, work hours and account pauses.
func (s *Store) RescheduleOutbound(ctx context.Context, id int64, at time.Time, reason string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE outbound_messages SET status='scheduled',scheduled_at=?,last_error=?,
		lease_until=NULL,attempts=CASE WHEN attempts>0 THEN attempts-1 ELSE 0 END,updated_at=? WHERE id=?`,
		at.UTC().Format("2006-01-02T15:04:05.000Z"), reason, NowUTC(), id)
	return err
}

func (s *Store) PromoteScheduledCampaigns(ctx context.Context) error {
	now := NowUTC()
	_, err := s.DB.ExecContext(ctx, `UPDATE campaigns SET status='running',updated_at=?
		WHERE status='scheduled' AND (start_at IS NULL OR start_at='' OR start_at<=?)`, now, now)
	return err
}

func (s *Store) OutboundByID(ctx context.Context, id int64) (*OutboundMessage, error) {
	var m OutboundMessage
	var campaign, contact, step, version, thread sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `SELECT id,idempotency_key,campaign_id,contact_id,account_id,workflow_step_id,
		template_version_id,thread_id,COALESCE(kind,''),to_email,COALESCE(from_email,''),subject,body_html,body_text,
		attachments_json,headers_json,message_id,COALESCE(in_reply_to,''),references_json,status,
		COALESCE(scheduled_at,''),COALESCE(actual_at,''),attempts,COALESCE(last_error,''),COALESCE(smtp_code,0),
		COALESCE(lease_until,''),created_at,updated_at FROM outbound_messages WHERE id=?`, id).
		Scan(&m.ID, &m.IdempotencyKey, &campaign, &contact, &m.AccountID, &step, &version, &thread, &m.Kind, &m.ToEmail,
			&m.FromEmail, &m.Subject, &m.BodyHTML, &m.BodyText, &m.AttachmentsJSON, &m.HeadersJSON, &m.MessageID, &m.InReplyTo,
			&m.ReferencesJSON, &m.Status, &m.ScheduledAt, &m.ActualAt, &m.Attempts, &m.LastError, &m.SMTPCode, &m.LeaseUntil,
			&m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if campaign.Valid {
		v := campaign.Int64
		m.CampaignID = &v
	}
	if contact.Valid {
		v := contact.Int64
		m.ContactID = &v
	}
	if step.Valid {
		v := step.Int64
		m.WorkflowStepID = &v
	}
	if version.Valid {
		v := version.Int64
		m.TemplateVersionID = &v
	}
	if thread.Valid {
		v := thread.Int64
		m.ThreadID = &v
	}
	return &m, nil
}

func (s *Store) QueueSummary(ctx context.Context) (QueueSummary, error) {
	var q QueueSummary
	for _, item := range []struct {
		status string
		dest   *int
	}{
		{"pending", &q.Pending}, {"scheduled", &q.Scheduled}, {"sending", &q.Sending},
		{"deferred", &q.Deferred}, {"failed", &q.Failed}, {"delivery_unknown", &q.Unknown},
	} {
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_messages WHERE status=?`, item.status).Scan(item.dest); err != nil {
			return q, err
		}
	}
	paused, _ := s.Setting(ctx, "sending.paused_by_presence")
	resume, _ := s.Setting(ctx, "sending.resume_required")
	q.Paused = paused == "true"
	q.ResumeRequired = resume == "true"
	return q, nil
}

func (s *Store) CountAcceptedSince(ctx context.Context, accountID int64, since time.Time) (int, error) {
	var n int
	query := `SELECT COUNT(*) FROM outbound_messages WHERE status='accepted' AND actual_at>=?`
	args := []any{since.UTC().Format("2006-01-02T15:04:05.000Z")}
	if accountID > 0 {
		query += ` AND account_id=?`
		args = append(args, accountID)
	}
	err := s.DB.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

func (s *Store) LastAcceptedAt(ctx context.Context, accountID int64) (time.Time, error) {
	var value sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT MAX(actual_at) FROM outbound_messages WHERE account_id=? AND status='accepted'`, accountID).Scan(&value)
	if err != nil || !value.Valid || value.String == "" {
		return time.Time{}, err
	}
	t, _ := time.Parse(time.RFC3339Nano, value.String)
	return t, nil
}

func (s *Store) CancelPendingForContact(ctx context.Context, campaignID, contactID int64) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE outbound_messages SET status='cancelled',updated_at=? WHERE campaign_id=? AND contact_id=?
		AND status IN ('pending','scheduled','ready','deferred')`, NowUTC(), campaignID, contactID)
	return err
}

func (s *Store) OutboundForStep(ctx context.Context, campaignID, contactID int64) (*OutboundMessage, error) {
	var id int64
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM outbound_messages WHERE campaign_id=? AND contact_id=?
		ORDER BY id DESC LIMIT 1`, campaignID, contactID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return s.OutboundByID(ctx, id)
}

func (s *Store) Upcoming(ctx context.Context, limit int) ([]UpcomingSend, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT o.id,o.subject,o.to_email,COALESCE(o.scheduled_at,''),COALESCE(c.name,''),o.status
		FROM outbound_messages o LEFT JOIN campaigns c ON c.id=o.campaign_id
		WHERE o.status IN ('pending','scheduled','ready','deferred') ORDER BY o.scheduled_at LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UpcomingSend{}
	for rows.Next() {
		var u UpcomingSend
		if err := rows.Scan(&u.ID, &u.Subject, &u.ToEmail, &u.ScheduledAt, &u.Campaign, &u.Status); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Store) MessageHeaders(msg *OutboundMessage) map[string]string {
	out := map[string]string{}
	_ = json.Unmarshal([]byte(msg.HeadersJSON), &out)
	return out
}
