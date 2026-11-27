package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type CampaignInput struct {
	Name               string  `json:"name"`
	WorkflowID         *int64  `json:"workflow_id"`
	TemplateID         *int64  `json:"template_id"`
	ContactIDs         []int64 `json:"contact_ids"`
	AccountIDs         []int64 `json:"account_ids"`
	SelectAllAvailable bool    `json:"select_all_available"`
	SegmentJSON        string  `json:"segment_json"`
	SettingsJSON       string  `json:"settings_json"`
	Timezone           string  `json:"timezone"`
	StartAt            string  `json:"start_at"`
	EndAt              string  `json:"end_at"`
}

type CampaignDetail struct {
	Campaign
	Contacts []CampaignContact `json:"contacts"`
	Accounts []EmailAccount    `json:"accounts"`
}

type CampaignSnapshot struct {
	WorkflowID         int64            `json:"workflow_id"`
	WorkflowVersion    int              `json:"workflow_version"`
	Nodes              []WorkflowNode   `json:"nodes"`
	Edges              []WorkflowEdge   `json:"edges"`
	TemplateVersions   map[string]int64 `json:"template_versions"`
	ABTemplateVersions map[string]int64 `json:"ab_template_versions,omitempty"`
	Settings           string           `json:"settings"`
}

const campaignSelect = `SELECT c.id,c.name,c.status,c.workflow_id,c.template_id,c.segment_json,c.settings_json,
	c.timezone,COALESCE(c.start_at,''),COALESCE(c.end_at,''),COALESCE(c.paused_reason,''),c.current_version,
	c.created_at,c.updated_at,COALESCE(c.completed_at,''),
	(SELECT COUNT(*) FROM campaign_contacts cc WHERE cc.campaign_id=c.id),
	(SELECT COUNT(*) FROM campaign_accounts ca WHERE ca.campaign_id=c.id),
	(SELECT COUNT(*) FROM outbound_messages o WHERE o.campaign_id=c.id AND o.status='accepted'),
	(SELECT COUNT(DISTINCT i.contact_id) FROM inbound_messages i WHERE i.campaign_id=c.id AND i.is_auto_reply=0 AND i.is_bounce=0)
	FROM campaigns c`

func scanCampaign(scanner interface{ Scan(...any) error }) (Campaign, error) {
	var c Campaign
	var workflow, template sql.NullInt64
	err := scanner.Scan(&c.ID, &c.Name, &c.Status, &workflow, &template, &c.SegmentJSON, &c.SettingsJSON,
		&c.Timezone, &c.StartAt, &c.EndAt, &c.PausedReason, &c.CurrentVersion, &c.CreatedAt, &c.UpdatedAt,
		&c.CompletedAt, &c.ContactCount, &c.AccountCount, &c.SentCount, &c.ReplyCount)
	if workflow.Valid {
		v := workflow.Int64
		c.WorkflowID = &v
	}
	if template.Valid {
		v := template.Int64
		c.TemplateID = &v
	}
	return c, err
}

func (s *Store) Campaigns(ctx context.Context, status string) ([]Campaign, error) {
	query := campaignSelect
	args := []any{}
	if status != "" && status != "all" {
		query += ` WHERE c.status=?`
		args = append(args, status)
	} else {
		query += ` WHERE c.status <> 'archived'`
	}
	query += ` ORDER BY c.updated_at DESC`
	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Campaign, 0)
	for rows.Next() {
		c, err := scanCampaign(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Campaign(ctx context.Context, id int64) (*Campaign, error) {
	c, err := scanCampaign(s.DB.QueryRowContext(ctx, campaignSelect+` WHERE c.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (s *Store) CampaignDetail(ctx context.Context, id int64) (*CampaignDetail, error) {
	c, err := s.Campaign(ctx, id)
	if err != nil {
		return nil, err
	}
	detail := &CampaignDetail{Campaign: *c}
	rows, err := s.DB.QueryContext(ctx, `SELECT cc.contact_id,COALESCE(ct.first_name||' '||ct.last_name,''),ct.email,
		COALESCE(co.name,''),cc.state,COALESCE(cc.current_node_key,''),COALESCE(cc.next_run_at,''),COALESCE(cc.last_message_id,''),COALESCE(cc.variant,'')
		FROM campaign_contacts cc JOIN contacts ct ON ct.id=cc.contact_id LEFT JOIN companies co ON co.id=ct.company_id
		WHERE cc.campaign_id=? ORDER BY ct.email LIMIT 10000`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var cc CampaignContact
		if err := rows.Scan(&cc.ContactID, &cc.FullName, &cc.Email, &cc.Company, &cc.State, &cc.CurrentNode, &cc.NextRunAt, &cc.LastMessageID, &cc.Variant); err != nil {
			return nil, err
		}
		detail.Contacts = append(detail.Contacts, cc)
	}
	accountRows, err := s.DB.QueryContext(ctx, `SELECT account_id FROM campaign_accounts WHERE campaign_id=?`, id)
	if err != nil {
		return nil, err
	}
	for accountRows.Next() {
		var accountID int64
		if err := accountRows.Scan(&accountID); err != nil {
			accountRows.Close()
			return nil, err
		}
		if account, err := s.EmailAccount(ctx, accountID); err == nil {
			detail.Accounts = append(detail.Accounts, *account)
		}
	}
	_ = accountRows.Close()
	return detail, nil
}

func (s *Store) CreateCampaign(ctx context.Context, in CampaignInput) (*Campaign, error) {
	name := CleanString(in.Name, 200)
	if name == "" {
		return nil, fmt.Errorf("%w: campaign name is required", ErrInvalid)
	}
	if in.WorkflowID != nil {
		if _, err := s.Workflow(ctx, *in.WorkflowID); err != nil {
			return nil, fmt.Errorf("%w: workflow not found", ErrInvalid)
		}
	}
	if in.Timezone == "" {
		in.Timezone = "Europe/Moscow"
	}
	if _, err := time.LoadLocation(in.Timezone); err != nil {
		return nil, fmt.Errorf("%w: invalid timezone", ErrInvalid)
	}
	if in.SegmentJSON == "" {
		in.SegmentJSON = "{}"
	}
	if in.SettingsJSON == "" {
		in.SettingsJSON = "{}"
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `INSERT INTO campaigns(name,status,workflow_id,template_id,segment_json,settings_json,timezone,start_at,end_at)
		VALUES(?,'draft',?,?,?,?,?,NULLIF(?,''),NULLIF(?,''))`,
		name, in.WorkflowID, in.TemplateID, in.SegmentJSON, in.SettingsJSON, in.Timezone, in.StartAt, in.EndAt)
	if err != nil {
		return nil, err
	}
	campaignID, _ := res.LastInsertId()
	if in.SelectAllAvailable {
		rows, err := tx.QueryContext(ctx, `SELECT c.id FROM contacts c WHERE c.archived_at IS NULL AND c.permission_status='granted'
			AND NOT EXISTS(SELECT 1 FROM suppression_list sl WHERE (sl.kind='email' AND sl.value=c.email)
			OR (sl.kind='domain' AND sl.value=substr(c.email,instr(c.email,'@')+1))) LIMIT 10000`)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var contactID int64
			if err := rows.Scan(&contactID); err != nil {
				rows.Close()
				return nil, err
			}
			in.ContactIDs = append(in.ContactIDs, contactID)
		}
		_ = rows.Close()
	}
	excluded, err := addCampaignContactsTx(ctx, tx, campaignID, in.ContactIDs)
	if err != nil {
		return nil, err
	}
	_ = excluded
	for _, accountID := range uniqueInt64(in.AccountIDs) {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO campaign_accounts(campaign_id,account_id) VALUES(?,?)`, campaignID, accountID); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO campaign_versions(campaign_id,version,snapshot_json) VALUES(?,1,'{}')`, campaignID); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "campaign.created", "campaign", campaignID, "{}")
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Campaign(ctx, campaignID)
}

func addCampaignContactsTx(ctx context.Context, tx *sql.Tx, campaignID int64, contactIDs []int64) ([]int64, error) {
	if len(contactIDs) == 0 {
		return nil, nil
	}
	excluded := []int64{}
	for _, contactID := range uniqueInt64(contactIDs) {
		var conflict int
		err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM campaign_contacts cc JOIN campaigns c ON c.id=cc.campaign_id
			WHERE cc.contact_id=? AND cc.campaign_id<>? AND c.status IN ('running','scheduled','waiting','paused')`, contactID, campaignID).Scan(&conflict)
		if err != nil {
			return nil, err
		}
		if conflict > 0 {
			excluded = append(excluded, contactID)
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO campaign_contacts(campaign_id,contact_id,state) VALUES(?,?,'active')
			ON CONFLICT(campaign_id,contact_id) DO NOTHING`, campaignID, contactID); err != nil {
			return nil, err
		}
	}
	return excluded, nil
}

func uniqueInt64(values []int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(values))
	for _, v := range values {
		if v > 0 && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func (s *Store) UpdateCampaign(ctx context.Context, id int64, in CampaignInput) (*Campaign, error) {
	c, err := s.Campaign(ctx, id)
	if err != nil {
		return nil, err
	}
	if c.Status != "draft" && c.Status != "paused" {
		return nil, fmt.Errorf("%w: campaign can only be edited in draft or paused state", ErrConflict)
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = c.Name
	}
	if in.Timezone == "" {
		in.Timezone = c.Timezone
	}
	if in.WorkflowID == nil {
		in.WorkflowID = c.WorkflowID
	}
	if in.TemplateID == nil {
		in.TemplateID = c.TemplateID
	}
	if in.SettingsJSON == "" {
		in.SettingsJSON = c.SettingsJSON
	}
	if in.SegmentJSON == "" {
		in.SegmentJSON = c.SegmentJSON
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE campaigns SET name=?,workflow_id=?,template_id=?,segment_json=?,settings_json=?,
		timezone=?,start_at=NULLIF(?,''),end_at=NULLIF(?,''),updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		in.Name, in.WorkflowID, in.TemplateID, in.SegmentJSON, in.SettingsJSON, in.Timezone, in.StartAt, in.EndAt, id); err != nil {
		return nil, err
	}
	if in.ContactIDs != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM campaign_contacts WHERE campaign_id=?`, id); err != nil {
			return nil, err
		}
		if in.SelectAllAvailable {
			rows, err := tx.QueryContext(ctx, `SELECT c.id FROM contacts c WHERE c.archived_at IS NULL AND c.permission_status='granted'
				AND NOT EXISTS(SELECT 1 FROM suppression_list sl WHERE (sl.kind='email' AND sl.value=c.email)
				OR (sl.kind='domain' AND sl.value=substr(c.email,instr(c.email,'@')+1))) LIMIT 10000`)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var contactID int64
				if err := rows.Scan(&contactID); err != nil {
					rows.Close()
					return nil, err
				}
				in.ContactIDs = append(in.ContactIDs, contactID)
			}
			_ = rows.Close()
		}
		if _, err := addCampaignContactsTx(ctx, tx, id, in.ContactIDs); err != nil {
			return nil, err
		}
	}
	if in.AccountIDs != nil {
		if _, err := tx.ExecContext(ctx, `DELETE FROM campaign_accounts WHERE campaign_id=?`, id); err != nil {
			return nil, err
		}
		for _, accountID := range uniqueInt64(in.AccountIDs) {
			if _, err := tx.ExecContext(ctx, `INSERT INTO campaign_accounts(campaign_id,account_id) VALUES(?,?)`, id, accountID); err != nil {
				return nil, err
			}
		}
	}
	auditTx(ctx, tx, "campaign.updated", "campaign", id, "{}")
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Campaign(ctx, id)
}

func (s *Store) StartCampaign(ctx context.Context, id int64) (*Campaign, error) {
	c, err := s.Campaign(ctx, id)
	if err != nil {
		return nil, err
	}
	if c.Status == "running" {
		return c, nil
	}
	if c.Status != "draft" && c.Status != "paused" && c.Status != "scheduled" && c.Status != "failed" {
		return nil, fmt.Errorf("%w: campaign cannot be started from status %s", ErrConflict, c.Status)
	}
	if c.ContactCount == 0 {
		return nil, fmt.Errorf("%w: campaign has no contacts", ErrInvalid)
	}
	if c.AccountCount == 0 {
		return nil, fmt.Errorf("%w: campaign has no sending accounts", ErrInvalid)
	}
	if c.WorkflowID == nil {
		return nil, fmt.Errorf("%w: campaign has no workflow", ErrInvalid)
	}
	workflow, err := s.Workflow(ctx, *c.WorkflowID)
	if err != nil {
		return nil, err
	}
	if err := ValidateWorkflow(workflow.Nodes, workflow.Edges); err != nil {
		return nil, err
	}
	snapshot := CampaignSnapshot{
		WorkflowID: *c.WorkflowID, WorkflowVersion: workflow.CurrentVersion,
		Nodes: workflow.Nodes, Edges: workflow.Edges, TemplateVersions: map[string]int64{},
		ABTemplateVersions: map[string]int64{}, Settings: c.SettingsJSON,
	}
	// Freeze the template version for every send node.
	for _, node := range workflow.Nodes {
		if node.Type != "send_email" {
			continue
		}
		templateID := c.TemplateID
		var config struct {
			TemplateID   *int64 `json:"template_id"`
			ABTemplateID *int64 `json:"ab_template_id"`
			ABSplit      int    `json:"ab_split"`
			UseAIDraft   bool   `json:"use_ai_draft"`
		}
		_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
		if config.UseAIDraft {
			continue
		}
		if config.TemplateID != nil {
			templateID = config.TemplateID
		}
		if templateID == nil {
			return nil, fmt.Errorf("%w: node %s has no template", ErrInvalid, node.Key)
		}
		var versionID int64
		if err := s.DB.QueryRowContext(ctx, `SELECT id FROM template_versions WHERE template_id=? ORDER BY version DESC LIMIT 1`, *templateID).Scan(&versionID); err != nil {
			return nil, fmt.Errorf("%w: template for node %s has no version", ErrInvalid, node.Key)
		}
		snapshot.TemplateVersions[node.Key] = versionID
		if node.Type == "send_email" && config.ABTemplateID != nil && *config.ABTemplateID > 0 {
			if *config.ABTemplateID == *templateID {
				return nil, fmt.Errorf("%w: A/B templates must differ for node %s", ErrInvalid, node.Key)
			}
			if config.ABSplit < 1 || config.ABSplit > 99 {
				return nil, fmt.Errorf("%w: A/B split must be 1..99 for node %s", ErrInvalid, node.Key)
			}
			var abVersionID int64
			if err := s.DB.QueryRowContext(ctx, `SELECT id FROM template_versions WHERE template_id=? ORDER BY version DESC LIMIT 1`, *config.ABTemplateID).Scan(&abVersionID); err != nil {
				return nil, fmt.Errorf("%w: A/B template for node %s has no version", ErrInvalid, node.Key)
			}
			snapshot.ABTemplateVersions[node.Key] = abVersionID
		}
	}
	snapshotJSON, _ := json.Marshal(snapshot)
	nextVersion := c.CurrentVersion + 1
	status := "running"
	if c.StartAt != "" {
		if start, err := time.Parse(time.RFC3339Nano, c.StartAt); err == nil && start.After(time.Now()) {
			status = "scheduled"
		}
	}
	for _, accountID := range s.campaignAccountIDs(ctx, id) {
		account, err := s.EmailAccount(ctx, accountID)
		if err != nil || !account.Enabled || account.Status == "paused" || account.Status == "error" {
			status = "paused"
			break
		}
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO campaign_versions(campaign_id,version,snapshot_json) VALUES(?,?,?)`,
		id, nextVersion, string(snapshotJSON)); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE campaigns SET status=?,current_version=?,paused_reason=CASE WHEN ?='paused' THEN 'Аккаунт недоступен' ELSE '' END,
		start_at=COALESCE(NULLIF(start_at,''),?),updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`,
		status, nextVersion, status, NowUTC(), id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM workflow_executions WHERE campaign_id=?`, id); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO workflow_executions(campaign_id,workflow_id,workflow_version,status)
		VALUES(?,?,?,'running')`, id, *c.WorkflowID, workflow.CurrentVersion); err != nil {
		return nil, err
	}
	if c.Status != "paused" {
		if _, err := tx.ExecContext(ctx, `UPDATE campaign_contacts SET state='active',current_node_key=NULL,next_run_at=NULL,
			updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE campaign_id=? AND state='failed'`, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE outbound_messages SET scheduled_at=?,updated_at=?
		WHERE campaign_id=? AND status IN ('scheduled','deferred','pending')`, NowUTC(), NowUTC(), id); err != nil {
		return nil, err
	}
	auditTx(ctx, tx, "campaign.started", "campaign", id, fmt.Sprintf(`{"version":%d}`, nextVersion))
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.Campaign(ctx, id)
}

func (s *Store) campaignAccountIDs(ctx context.Context, id int64) []int64 {
	rows, err := s.DB.QueryContext(ctx, `SELECT account_id FROM campaign_accounts WHERE campaign_id=?`, id)
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := []int64{}
	for rows.Next() {
		var v int64
		if rows.Scan(&v) == nil {
			out = append(out, v)
		}
	}
	return out
}

func (s *Store) SetCampaignStatus(ctx context.Context, id int64, status, reason string) error {
	allowed := map[string]bool{"paused": true, "running": true, "cancelled": true, "archived": true, "completed": true}
	if !allowed[status] {
		return fmt.Errorf("%w: invalid campaign status", ErrInvalid)
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE campaigns SET status=?,paused_reason=?,updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now'),
		completed_at=CASE WHEN ? IN ('completed','cancelled') THEN ? ELSE completed_at END WHERE id=?`,
		status, reason, status, NowUTC(), id)
	if err == nil {
		if status == "cancelled" {
			_, _ = s.DB.ExecContext(ctx, `UPDATE outbound_messages SET status='cancelled',updated_at=? WHERE campaign_id=? AND status IN ('pending','scheduled','ready','deferred')`, NowUTC(), id)
			_, _ = s.DB.ExecContext(ctx, `UPDATE campaign_contacts SET state='stopped',updated_at=? WHERE campaign_id=? AND state IN ('active','waiting','waiting_send','paused')`, NowUTC(), id)
		}
		s.Audit(ctx, "campaign."+status, "campaign", id, fmt.Sprintf(`{"reason":%q}`, reason))
	}
	return err
}

func (s *Store) DuplicateCampaign(ctx context.Context, id int64) (*Campaign, error) {
	detail, err := s.CampaignDetail(ctx, id)
	if err != nil {
		return nil, err
	}
	contactIDs := make([]int64, 0, len(detail.Contacts))
	for _, contact := range detail.Contacts {
		contactIDs = append(contactIDs, contact.ContactID)
	}
	accountIDs := make([]int64, 0, len(detail.Accounts))
	for _, account := range detail.Accounts {
		accountIDs = append(accountIDs, account.ID)
	}
	return s.CreateCampaign(ctx, CampaignInput{
		Name: detail.Name + " (копия)", WorkflowID: detail.WorkflowID, TemplateID: detail.TemplateID,
		ContactIDs: contactIDs, AccountIDs: accountIDs, SegmentJSON: detail.SegmentJSON,
		SettingsJSON: detail.SettingsJSON, Timezone: detail.Timezone,
	})
}

func (s *Store) CampaignSnapshot(ctx context.Context, id int64) (*CampaignSnapshot, error) {
	c, err := s.Campaign(ctx, id)
	if err != nil {
		return nil, err
	}
	var raw string
	err = s.DB.QueryRowContext(ctx, `SELECT snapshot_json FROM campaign_versions WHERE campaign_id=? AND version=?`, id, c.CurrentVersion).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("%w: campaign snapshot not found", ErrInvalid)
	}
	if err != nil {
		return nil, err
	}
	var snap CampaignSnapshot
	if err := json.Unmarshal([]byte(raw), &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

type DueCampaignContact struct {
	CampaignID     int64
	ContactID      int64
	State          string
	CurrentNode    string
	NextRunAt      string
	CampaignStatus string
}

func (s *Store) DueCampaignContacts(ctx context.Context, limit int) ([]DueCampaignContact, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT cc.campaign_id,cc.contact_id,cc.state,COALESCE(cc.current_node_key,''),
		COALESCE(cc.next_run_at,''),c.status
		FROM campaign_contacts cc JOIN campaigns c ON c.id=cc.campaign_id
		WHERE c.status IN ('running','scheduled','waiting') AND cc.state IN ('active','waiting','waiting_send')
		AND (cc.next_run_at IS NULL OR cc.next_run_at='' OR cc.next_run_at<=?)
		ORDER BY COALESCE(cc.next_run_at,'') LIMIT ?`, NowUTC(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]DueCampaignContact, 0)
	for rows.Next() {
		var d DueCampaignContact
		if err := rows.Scan(&d.CampaignID, &d.ContactID, &d.State, &d.CurrentNode, &d.NextRunAt, &d.CampaignStatus); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Store) SetCampaignContactState(ctx context.Context, campaignID, contactID int64, state, node, nextRun, messageID, lastOutboundID string) error {
	var outbound any
	if lastOutboundID != "" {
		outbound = lastOutboundID
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE campaign_contacts SET state=?,current_node_key=?,next_run_at=NULLIF(?,''),
		last_message_id=COALESCE(NULLIF(?,''),last_message_id),last_outbound_id=COALESCE(?,last_outbound_id),
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE campaign_id=? AND contact_id=?`,
		state, nullIfEmpty(node), nextRun, messageID, outbound, campaignID, contactID)
	return err
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (s *Store) CampaignContactState(ctx context.Context, campaignID, contactID int64) (string, string, error) {
	var state, node string
	err := s.DB.QueryRowContext(ctx, `SELECT state,COALESCE(current_node_key,'') FROM campaign_contacts WHERE campaign_id=? AND contact_id=?`, campaignID, contactID).Scan(&state, &node)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return state, node, err
}

func (s *Store) CampaignProgress(ctx context.Context, campaignID int64) (int, int, error) {
	var total, completed int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*),COALESCE(SUM(CASE WHEN state IN ('completed','stopped','replied','failed') THEN 1 ELSE 0 END),0)
		FROM campaign_contacts WHERE campaign_id=?`, campaignID).Scan(&total, &completed); err != nil {
		return 0, 0, err
	}
	return completed, total, nil
}
