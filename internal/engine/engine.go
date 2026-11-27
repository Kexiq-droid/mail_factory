package engine

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/ai"
	"github.com/mailpilot-app/mailpilot/internal/mailer"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

type Publisher interface {
	Publish(eventType string, data any)
}

type Engine struct {
	store     *store.Store
	publisher Publisher
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	paused    atomic.Bool
	stopped   atomic.Bool
	mu        sync.Mutex
	lastError string
	SendFunc  func(context.Context, mailer.Account, mailer.Message) mailer.Result
	AI        AIGenerator
}

type AIGenerator interface {
	Generate(context.Context, ai.GenerateRequest) (*ai.GenerateResult, error)
}

func New(st *store.Store, publisher Publisher) *Engine {
	e := &Engine{store: st, publisher: publisher}
	e.paused.Store(true)
	return e
}

func (e *Engine) Start(ctx context.Context) {
	e.ctx, e.cancel = context.WithCancel(ctx)
	if paused, _ := e.store.Setting(context.Background(), "sending.resume_required"); paused == "true" {
		e.paused.Store(true)
	} else {
		e.paused.Store(false)
	}
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		e.tick()
		for {
			select {
			case <-e.ctx.Done():
				return
			case <-ticker.C:
				e.tick()
			}
		}
	}()
}

func (e *Engine) Stop() {
	e.stopped.Store(true)
	e.paused.Store(true)
	if e.cancel != nil {
		e.cancel()
	}
	e.wg.Wait()
}

func (e *Engine) Pause(reason string) {
	e.paused.Store(true)
	_ = e.store.SetSetting(context.Background(), "sending.resume_required", "true")
	_ = e.store.SetSetting(context.Background(), "sending.paused_by_presence", "true")
	e.publisher.Publish("queue", e.State())
	slog.Warn("sending paused", "reason", reason)
}

func (e *Engine) Resume() error {
	enabled, _ := e.store.Setting(context.Background(), "sending.enabled")
	if enabled == "false" {
		return errors.New("отправка отключена в настройках")
	}
	e.paused.Store(false)
	_ = e.store.SetSetting(context.Background(), "sending.resume_required", "false")
	_ = e.store.SetSetting(context.Background(), "sending.paused_by_presence", "false")
	e.publisher.Publish("queue", e.State())
	return nil
}

func (e *Engine) Paused() bool { return e.paused.Load() }

func (e *Engine) State() map[string]any {
	q, err := e.store.QueueSummary(context.Background())
	if err != nil {
		q = store.QueueSummary{}
	}
	state := map[string]any{
		"paused": e.paused.Load(), "resume_required": q.ResumeRequired, "pending": q.Pending,
		"scheduled": q.Scheduled, "sending": q.Sending, "deferred": q.Deferred, "failed": q.Failed,
		"unknown": q.Unknown,
	}
	if e.lastError != "" {
		state["last_error"] = e.lastError
	}
	return state
}

func (e *Engine) tick() {
	if e.stopped.Load() || e.ctx == nil || e.ctx.Err() != nil {
		return
	}
	ctx, cancel := context.WithTimeout(e.ctx, 90*time.Second)
	defer cancel()
	if err := e.store.PromoteScheduledCampaigns(ctx); err != nil {
		e.setError(err)
	}
	e.advanceCampaigns(ctx, 80)
	if e.paused.Load() {
		return
	}
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.sendNext(ctx)
		}()
	}
	wg.Wait()
}

func (e *Engine) setError(err error) {
	e.mu.Lock()
	e.lastError = err.Error()
	e.mu.Unlock()
	slog.Error("engine error", "error", err)
}

func (e *Engine) advanceCampaigns(ctx context.Context, limit int) {
	due, err := e.store.DueCampaignContacts(ctx, limit)
	if err != nil {
		e.setError(err)
		return
	}
	snapshots := map[int64]*store.CampaignSnapshot{}
	for _, item := range due {
		snapshot := snapshots[item.CampaignID]
		if snapshot == nil {
			campaign, err := e.store.Campaign(ctx, item.CampaignID)
			if err != nil {
				continue
			}
			if campaign.Status == "scheduled" {
				if campaign.StartAt != "" {
					if start, err := time.Parse(time.RFC3339Nano, campaign.StartAt); err == nil && start.After(time.Now()) {
						continue
					}
				}
			}
			if campaign.Status != "running" && campaign.Status != "scheduled" && campaign.Status != "waiting" {
				continue
			}
			snapshot, err = e.store.CampaignSnapshot(ctx, item.CampaignID)
			if err != nil {
				e.setError(err)
				continue
			}
			snapshots[item.CampaignID] = snapshot
		}
		e.advanceContact(ctx, item, snapshot)
	}
}

func nodeByKey(nodes []store.WorkflowNode, key string) (store.WorkflowNode, bool) {
	for _, node := range nodes {
		if node.Key == key {
			return node, true
		}
	}
	return store.WorkflowNode{}, false
}

func (e *Engine) advanceContact(ctx context.Context, item store.DueCampaignContact, snap *store.CampaignSnapshot) {
	campaign, err := e.store.Campaign(ctx, item.CampaignID)
	if err != nil || campaign.Status == "paused" || campaign.Status == "cancelled" {
		return
	}
	if item.CurrentNode == "" {
		start, ok := store.StartNode(snap.Nodes)
		if !ok {
			return
		}
		next, ok := store.NextNode(snap.Nodes, snap.Edges, start.Key, "")
		if !ok {
			return
		}
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "active", next, "", "", "")
		return
	}
	var steps int
	_ = e.store.QueryRow(ctx, `SELECT COUNT(*) FROM workflow_step_executions WHERE campaign_id=? AND contact_id=?`, item.CampaignID, item.ContactID).Scan(&steps)
	if steps > 120 {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", item.CurrentNode, "", "", "")
		e.notify(ctx, "campaign_failed", "Кампания остановлена для контакта", "Превышен предел шагов сценария. Проверьте граф на циклы.", "campaign", item.CampaignID)
		return
	}
	node, ok := nodeByKey(snap.Nodes, item.CurrentNode)
	if !ok {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", "", "", "", "")
		return
	}
	if !(node.Type == "send_email" && item.State == "waiting_send") {
		_, _ = e.store.Exec(ctx, `INSERT INTO workflow_step_executions(execution_id,campaign_id,contact_id,node_key,node_type,status)
			SELECT id,?,?,?,?,'started' FROM workflow_executions WHERE campaign_id=? ORDER BY id DESC LIMIT 1`,
			item.CampaignID, item.ContactID, node.Key, node.Type, item.CampaignID)
	}
	switch node.Type {
	case "start":
		e.moveNext(ctx, item, snap, node, "")
	case "send_email":
		e.executeSend(ctx, item, snap, node, campaign)
	case "wait":
		e.executeWait(ctx, item, snap, node)
	case "check_reply":
		replied, _ := e.contactReplied(ctx, item.CampaignID, item.ContactID)
		if replied {
			_ = e.store.CancelPendingForContact(ctx, item.CampaignID, item.ContactID)
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "stopped", node.Key, "", "", "")
			return
		}
		e.moveNext(ctx, item, snap, node, "")
	case "condition":
		e.executeCondition(ctx, item, snap, node)
	case "change_status":
		var config struct {
			StatusID   int64  `json:"status_id"`
			StatusSlug string `json:"status_slug"`
		}
		_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
		if config.StatusID > 0 {
			_, _ = e.store.Exec(ctx, `UPDATE contacts SET status_id=?,updated_at=? WHERE id=?`, config.StatusID, store.NowUTC(), item.ContactID)
		} else if config.StatusSlug != "" {
			_, _ = e.store.Exec(ctx, `UPDATE contacts SET status_id=(SELECT id FROM contact_statuses WHERE slug=?),updated_at=? WHERE id=?`, config.StatusSlug, store.NowUTC(), item.ContactID)
		}
		e.moveNext(ctx, item, snap, node, "")
	case "add_tag":
		var config struct {
			Tag string `json:"tag"`
		}
		_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
		if strings.TrimSpace(config.Tag) != "" {
			_, _ = e.store.Exec(ctx, `INSERT INTO tags(name) VALUES(?) ON CONFLICT(name) DO NOTHING`, config.Tag)
			_, _ = e.store.Exec(ctx, `INSERT OR IGNORE INTO contact_tags(contact_id,tag_id) SELECT ?,id FROM tags WHERE name=? COLLATE NOCASE`, item.ContactID, config.Tag)
		}
		e.moveNext(ctx, item, snap, node, "")
	case "notify":
		var config struct {
			Title string `json:"title"`
			Body  string `json:"body"`
		}
		_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
		if config.Title == "" {
			config.Title = "Сценарий: уведомление"
		}
		e.notify(ctx, "workflow", config.Title, config.Body, "campaign", item.CampaignID)
		e.moveNext(ctx, item, snap, node, "")
	case "manual_approval":
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "manual_review", node.Key, "", "", "")
		e.notify(ctx, "manual_review", "Требуется ручное согласование", "Сценарий остановлен на шаге согласования.", "campaign", item.CampaignID)
	case "ai_generate":
		e.executeAIGenerate(ctx, item, snap, node)
	case "end":
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "completed", node.Key, "", "", "")
		e.checkCampaignComplete(ctx, item.CampaignID)
	default:
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
	}
}

func splitAIDraft(text string) (subject, body, bodyHTML string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "Письмо", "", "<p></p>"
	}
	lines := strings.Split(text, "\n")
	subject = strings.TrimSpace(lines[0])
	body = strings.TrimSpace(strings.Join(lines[1:], "\n"))
	lower := strings.ToLower(subject)
	for _, prefix := range []string{"subject:", "тема:", "тема письма:"} {
		if strings.HasPrefix(lower, prefix) {
			subject = strings.TrimSpace(subject[len(prefix):])
			break
		}
	}
	if subject == "" {
		subject = "Письмо"
	}
	if len([]rune(subject)) > 200 {
		subject = string([]rune(subject)[:200])
	}
	if body == "" {
		body = text
	}
	bodyHTML = "<p>" + strings.ReplaceAll(html.EscapeString(body), "\n", "<br>") + "</p>"
	return subject, body, bodyHTML
}

func (e *Engine) executeAIGenerate(ctx context.Context, item store.DueCampaignContact, snap *store.CampaignSnapshot, node store.WorkflowNode) {
	var config struct {
		PromptID     int64   `json:"prompt_id"`
		KnowledgeIDs []int64 `json:"knowledge_ids"`
	}
	_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
	if existing, err := e.store.AIDraftFor(ctx, item.CampaignID, item.ContactID, node.Key); err == nil {
		switch existing.Status {
		case "approved":
			e.moveNext(ctx, item, snap, node, "")
			return
		case "rejected", "used":
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "stopped", node.Key, "", "", "")
			return
		default:
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "manual_review", node.Key, "", "", "")
			return
		}
	}
	if config.PromptID == 0 || e.AI == nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "manual_review", node.Key, "", "", "")
		e.notify(ctx, "ai_generation", "ИИ-узел не настроен", "Укажите prompt_id в узле и подключите AI-провайдера.", "campaign", item.CampaignID)
		return
	}
	contact, err := e.store.Contact(ctx, item.ContactID)
	if err != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		return
	}
	result, err := e.AI.Generate(ctx, ai.GenerateRequest{
		PromptID: config.PromptID, ContactID: &item.ContactID, CampaignID: &item.CampaignID,
		KnowledgeIDs: config.KnowledgeIDs, Variables: map[string]string{"campaign": fmt.Sprint(item.CampaignID), "contact": contact.Email},
	})
	if err != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		e.notify(ctx, "ai_failed", "ИИ не смог подготовить черновик", err.Error(), "campaign", item.CampaignID)
		return
	}
	subject, body, bodyHTML := splitAIDraft(result.Text)
	draft, err := e.store.SaveAIDraft(ctx, store.AIDraft{
		CampaignID: item.CampaignID, ContactID: item.ContactID, NodeKey: node.Key,
		Subject: subject, BodyText: body, BodyHTML: bodyHTML, Provider: result.Provider,
		Model: result.Model, GenerationID: result.GenerationID,
	})
	if err != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		return
	}
	_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "manual_review", node.Key, "", "", "")
	e.notify(ctx, "ai_generation", "ИИ-черновик готов к согласованию", fmt.Sprintf("Черновик #%d: %s", draft.ID, subject), "campaign", item.CampaignID)
}

func (e *Engine) executeWait(ctx context.Context, item store.DueCampaignContact, snap *store.CampaignSnapshot, node store.WorkflowNode) {
	var config struct {
		Days    int `json:"days"`
		Hours   int `json:"hours"`
		Minutes int `json:"minutes"`
	}
	_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
	duration := time.Duration(config.Days)*24*time.Hour + time.Duration(config.Hours)*time.Hour + time.Duration(config.Minutes)*time.Minute
	if duration <= 0 {
		duration = 24 * time.Hour
	}
	next, ok := store.NextNode(snap.Nodes, snap.Edges, node.Key, "")
	if !ok {
		return
	}
	runAt := time.Now().Add(duration).UTC().Format("2006-01-02T15:04:05.000Z")
	_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "waiting", next, runAt, "", "")
	_, _ = e.store.Exec(ctx, `UPDATE campaign_contacts SET updated_at=? WHERE campaign_id=? AND contact_id=?`, store.NowUTC(), item.CampaignID, item.ContactID)
}

func (e *Engine) executeSend(ctx context.Context, item store.DueCampaignContact, snap *store.CampaignSnapshot, node store.WorkflowNode, campaign *store.Campaign) {
	if item.State == "waiting_send" {
		outbound, err := e.store.OutboundForStep(ctx, item.CampaignID, item.ContactID)
		if errors.Is(err, store.ErrNotFound) {
			// Fall through and enqueue a replacement only if no attempt exists.
		} else if err != nil {
			return
		} else {
			switch outbound.Status {
			case "accepted":
				_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "active", "", "", outbound.MessageID, "")
				e.moveNext(ctx, item, snap, node, "")
				return
			case "failed", "delivery_unknown", "bounced", "suppressed", "cancelled":
				_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", outbound.MessageID, "")
				e.notify(ctx, "send_failed", "Не удалось отправить письмо", outbound.LastError, "outbound", outbound.ID)
				return
			default:
				return
			}
		}
	}
	contact, err := e.store.Contact(ctx, item.ContactID)
	if err != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		return
	}
	if contact.PermissionStatus != "granted" {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "stopped", node.Key, "", "", "")
		e.notify(ctx, "permission_blocked", "Контакт исключён из кампании", "Нет подтверждённого разрешения на коммуникацию: "+contact.Email, "contact", contact.ID)
		return
	}
	if contact.IsSuppressed {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "stopped", node.Key, "", "", "")
		return
	}
	var sendCfg struct {
		UseAIDraft bool `json:"use_ai_draft"`
	}
	_ = json.Unmarshal([]byte(node.ConfigJSON), &sendCfg)
	if sendCfg.UseAIDraft {
		e.sendAIDraft(ctx, item, node, campaign, contact)
		return
	}
	versionID := snap.TemplateVersions[node.Key]
	variant := ""
	if abVersionID := snap.ABTemplateVersions[node.Key]; abVersionID > 0 {
		split := 50
		var abConfig struct {
			ABSplit int `json:"ab_split"`
		}
		_ = json.Unmarshal([]byte(node.ConfigJSON), &abConfig)
		if abConfig.ABSplit >= 1 && abConfig.ABSplit <= 99 {
			split = abConfig.ABSplit
		}
		variant = chooseVariant(item.CampaignID, item.ContactID, node.Key, split)
		if variant == "B" {
			versionID = abVersionID
		}
	}
	var version *store.TemplateVersion
	if versionID > 0 {
		version, err = e.store.TemplateVersion(ctx, versionID)
		if err != nil {
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
			e.notify(ctx, "template_failed", "Шаблон недоступен", err.Error(), "campaign", item.CampaignID)
			return
		}
	} else {
		var config struct {
			TemplateID int64 `json:"template_id"`
		}
		_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
		templateID := config.TemplateID
		if templateID == 0 && campaign.TemplateID != nil {
			templateID = *campaign.TemplateID
		}
		if templateID == 0 {
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
			return
		}
		r, err := e.store.RenderTemplateFor(ctx, templateID, contact.ID)
		if err != nil {
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
			e.notify(ctx, "template_failed", "Не удалось подготовить письмо", err.Error(), "campaign", item.CampaignID)
			return
		}
		account, err := e.chooseAccount(ctx, item.CampaignID)
		if err != nil {
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
			e.notify(ctx, "account_missing", "Нет доступного аккаунта", err.Error(), "campaign", item.CampaignID)
			return
		}
		currentVersion, _ := e.store.CurrentTemplateVersionID(ctx, templateID)
		attachmentsJSON, attErr := e.attachmentsJSON(ctx, templateID, currentVersion)
		if attErr != nil {
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
			e.notify(ctx, "attachment_failed", "Вложения недоступны", attErr.Error(), "campaign", item.CampaignID)
			return
		}
		headersJSON, headerErr := e.unsubscribeHeaders(ctx, campaign, contact)
		if headerErr != nil {
			_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
			e.notify(ctx, "unsubscribe_failed", "Не удалось создать ссылку отписки", headerErr.Error(), "campaign", item.CampaignID)
			return
		}
		idempotency := fmt.Sprintf("campaign:%d:contact:%d:node:%s:v%d", item.CampaignID, item.ContactID, node.Key, campaign.CurrentVersion)
		msgID, _, err := e.store.EnqueueOutbound(ctx, store.EnqueueMessage{
			IdempotencyKey: idempotency, CampaignID: &item.CampaignID, ContactID: &item.ContactID,
			AccountID: account.ID, Kind: "campaign", ToEmail: contact.Email, FromEmail: account.Email,
			Subject: r.Subject, BodyHTML: r.HTML, BodyText: r.Text, AttachmentsJSON: attachmentsJSON, HeadersJSON: headersJSON, ScheduledAt: store.NowUTC(),
		})
		if err != nil {
			e.setError(err)
			return
		}
		_ = e.applyTracking(ctx, msgID, r.HTML)
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "waiting_send", node.Key, "", "", strconv.FormatInt(msgID, 10))
		return
	}
	rendered, err := e.store.RenderVersionFor(ctx, version, contact.ID)
	if err != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		e.notify(ctx, "template_failed", "Не удалось заполнить переменные", err.Error(), "contact", contact.ID)
		return
	}
	account, err := e.chooseAccount(ctx, item.CampaignID)
	if err != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		e.notify(ctx, "account_missing", "Нет доступного аккаунта", err.Error(), "campaign", item.CampaignID)
		return
	}
	attachmentsJSON, attErr := e.attachmentsJSON(ctx, version.TemplateID, version.ID)
	if attErr != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		e.notify(ctx, "attachment_failed", "Вложения недоступны", attErr.Error(), "campaign", item.CampaignID)
		return
	}
	headersJSON, headerErr := e.unsubscribeHeaders(ctx, campaign, contact)
	if headerErr != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		e.notify(ctx, "unsubscribe_failed", "Не удалось создать ссылку отписки", headerErr.Error(), "campaign", item.CampaignID)
		return
	}
	idempotency := fmt.Sprintf("campaign:%d:contact:%d:node:%s:v%d", item.CampaignID, item.ContactID, node.Key, campaign.CurrentVersion)
	msgID, _, err := e.store.EnqueueOutbound(ctx, store.EnqueueMessage{
		IdempotencyKey: idempotency, CampaignID: &item.CampaignID, ContactID: &item.ContactID,
		AccountID: account.ID, TemplateVersionID: &version.ID, Kind: "campaign",
		ToEmail: contact.Email, FromEmail: account.Email, Subject: rendered.Subject,
		BodyHTML: rendered.HTML, BodyText: rendered.Text, AttachmentsJSON: attachmentsJSON, HeadersJSON: headersJSON, Variant: variant, ScheduledAt: store.NowUTC(),
	})
	if err != nil {
		e.setError(err)
		return
	}
	_ = e.applyTracking(ctx, msgID, rendered.HTML)
	_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "waiting_send", node.Key, "", "", strconv.FormatInt(msgID, 10))
}

func chooseVariant(campaignID, contactID int64, nodeKey string, split int) string {
	if split < 1 {
		split = 1
	}
	if split > 99 {
		split = 99
	}
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%d:%s", campaignID, contactID, nodeKey)))
	bucket := int(sum[0]) % 100
	if bucket < split {
		return "A"
	}
	return "B"
}

type queuedAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	StoragePath string `json:"storage_path"`
}

func (e *Engine) attachmentsJSON(ctx context.Context, templateID, versionID int64) (string, error) {
	if versionID == 0 {
		return "[]", nil
	}
	items, err := e.store.TemplateAttachments(ctx, templateID, versionID)
	if err != nil {
		return "", err
	}
	out := make([]queuedAttachment, 0, len(items))
	for _, item := range items {
		out = append(out, queuedAttachment{Filename: item.Filename, ContentType: item.ContentType, StoragePath: item.StoragePath})
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func loadQueuedAttachments(dataDir, raw string) ([]mailer.Attachment, error) {
	var refs []queuedAttachment
	if strings.TrimSpace(raw) == "" || raw == "[]" {
		return nil, nil
	}
	if err := json.Unmarshal([]byte(raw), &refs); err != nil {
		return nil, errors.New("invalid queued attachment metadata")
	}
	root, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	root = filepath.Clean(root) + string(os.PathSeparator)
	out := make([]mailer.Attachment, 0, len(refs))
	var total int64
	for _, ref := range refs {
		abs, err := filepath.Abs(filepath.Join(dataDir, filepath.FromSlash(ref.StoragePath)))
		if err != nil || !strings.HasPrefix(abs, root) {
			return nil, errors.New("invalid queued attachment path")
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("attachment %q is missing", ref.Filename)
		}
		if info.IsDir() || info.Size() > 25<<20 {
			return nil, fmt.Errorf("attachment %q is invalid or too large", ref.Filename)
		}
		total += info.Size()
		if total > 40<<20 {
			return nil, errors.New("outbound attachments exceed 40 MB")
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		out = append(out, mailer.Attachment{Filename: ref.Filename, ContentType: ref.ContentType, Data: data})
	}
	return out, nil
}

var trackingHrefRe = regexp.MustCompile(`href="(https?://[^"]+)"`)

func (e *Engine) applyTracking(ctx context.Context, messageID int64, body string) string {
	if !e.store.TrackingEnabled(ctx) {
		return body
	}
	base := e.store.TrackingBaseURL(ctx)
	if base == "" || (!strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://127.0.0.1") && !strings.HasPrefix(base, "http://localhost")) {
		return body
	}
	openToken, err := e.store.CreateTrackingToken(ctx, messageID, "open", "")
	if err != nil {
		return body
	}
	body = trackingHrefRe.ReplaceAllStringFunc(body, func(match string) string {
		parts := trackingHrefRe.FindStringSubmatch(match)
		if len(parts) < 2 {
			return match
		}
		target := parts[1]
		if strings.Contains(target, "/u/") || strings.Contains(target, "/t/") || len(target) > 2000 {
			return match
		}
		clickToken, err := e.store.CreateTrackingToken(ctx, messageID, "click", target)
		if err != nil {
			return match
		}
		return `href="` + base + "/t/c/" + clickToken + `"`
	})
	body += `<img src="` + base + "/t/o/" + openToken + `" width="1" height="1" alt="" style="display:block;width:1px;height:1px;border:0" />`
	if err := e.store.UpdateOutboundBody(ctx, messageID, body); err != nil {
		return body
	}
	return body
}

func (e *Engine) unsubscribeHeaders(ctx context.Context, campaign *store.Campaign, contact *store.Contact) (string, error) {
	base := e.store.UnsubscribeBaseURL(ctx)
	if base == "" {
		return "{}", nil
	}
	if !strings.HasPrefix(base, "https://") && !strings.HasPrefix(base, "http://127.0.0.1") && !strings.HasPrefix(base, "http://localhost") {
		return "", errors.New("unsubscribe public URL must use HTTPS (or loopback HTTP for testing)")
	}
	var campaignID *int64
	if campaign != nil {
		campaignID = &campaign.ID
	}
	token, err := e.store.CreateUnsubscribeToken(ctx, contact.Email, campaignID, &contact.ID)
	if err != nil {
		return "", err
	}
	headers := map[string]string{
		"List-Unsubscribe":      "<" + base + "/u/" + token + ">",
		"List-Unsubscribe-Post": "List-Unsubscribe=One-Click",
	}
	raw, err := json.Marshal(headers)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (e *Engine) sendAIDraft(ctx context.Context, item store.DueCampaignContact, node store.WorkflowNode, campaign *store.Campaign, contact *store.Contact) {
	draft, err := e.store.LatestApprovedAIDraft(ctx, item.CampaignID, item.ContactID)
	if err != nil || draft.Status != "approved" {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "manual_review", node.Key, "", "", "")
		e.notify(ctx, "ai_review", "ИИ-черновик не согласован", "Откройте кампанию и согласуйте черновик перед отправкой.", "campaign", item.CampaignID)
		return
	}
	account, err := e.chooseAccount(ctx, item.CampaignID)
	if err != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		e.notify(ctx, "account_missing", "Нет доступного аккаунта", err.Error(), "campaign", item.CampaignID)
		return
	}
	bodyText := draft.BodyText
	bodyHTML := draft.BodyHTML
	if bodyHTML == "" {
		bodyHTML = "<p>" + strings.ReplaceAll(html.EscapeString(bodyText), "\n", "<br>") + "</p>"
	}
	headersJSON, headerErr := e.unsubscribeHeaders(ctx, campaign, contact)
	if headerErr != nil {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		e.notify(ctx, "unsubscribe_failed", "Не удалось создать ссылку отписки", headerErr.Error(), "campaign", item.CampaignID)
		return
	}
	idempotency := fmt.Sprintf("campaign:%d:contact:%d:node:%s:v%d", item.CampaignID, item.ContactID, node.Key, campaign.CurrentVersion)
	msgID, _, err := e.store.EnqueueOutbound(ctx, store.EnqueueMessage{
		IdempotencyKey: idempotency, CampaignID: &item.CampaignID, ContactID: &item.ContactID,
		AccountID: account.ID, Kind: "campaign", ToEmail: contact.Email, FromEmail: account.Email,
		Subject: draft.Subject, BodyHTML: bodyHTML, BodyText: bodyText, HeadersJSON: headersJSON, ScheduledAt: store.NowUTC(),
	})
	if err != nil {
		e.setError(err)
		return
	}
	bodyHTML = e.applyTracking(ctx, msgID, bodyHTML)
	_ = e.store.MarkAIDraftUsed(ctx, draft.ID)
	_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "waiting_send", node.Key, "", "", strconv.FormatInt(msgID, 10))
}

func (e *Engine) executeCondition(ctx context.Context, item store.DueCampaignContact, snap *store.CampaignSnapshot, node store.WorkflowNode) {
	var config struct {
		Field    string `json:"field"`
		Operator string `json:"operator"`
		Value    string `json:"value"`
	}
	_ = json.Unmarshal([]byte(node.ConfigJSON), &config)
	contact, err := e.store.Contact(ctx, item.ContactID)
	if err != nil {
		return
	}
	actual := ""
	switch config.Field {
	case "status":
		if contact.Status != nil {
			actual = contact.Status.Slug
		}
	case "permission":
		actual = contact.PermissionStatus
	case "company":
		if contact.Company != nil {
			actual = contact.Company.Name
		}
	case "tag":
		for _, tag := range contact.Tags {
			if tag.Name == config.Value {
				actual = config.Value
				break
			}
		}
	default:
		actual = contact.Email
	}
	ok := compare(actual, config.Operator, config.Value)
	branch := "false"
	if ok {
		branch = "true"
	}
	e.moveNext(ctx, item, snap, node, branch)
}

func compare(actual, operator, expected string) bool {
	switch operator {
	case "equals", "":
		return strings.EqualFold(actual, expected)
	case "not_equals":
		return !strings.EqualFold(actual, expected)
	case "contains":
		return strings.Contains(strings.ToLower(actual), strings.ToLower(expected))
	case "not_empty":
		return strings.TrimSpace(actual) != ""
	default:
		return strings.EqualFold(actual, expected)
	}
}

func (e *Engine) moveNext(ctx context.Context, item store.DueCampaignContact, snap *store.CampaignSnapshot, node store.WorkflowNode, branch string) {
	next, ok := store.NextNode(snap.Nodes, snap.Edges, node.Key, branch)
	if !ok && branch != "" {
		next, ok = store.NextNode(snap.Nodes, snap.Edges, node.Key, "")
	}
	if !ok {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "failed", node.Key, "", "", "")
		return
	}
	_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "active", next, "", "", "")
	if nextNode, ok := nodeByKey(snap.Nodes, next); ok && nextNode.Type == "end" {
		_ = e.store.SetCampaignContactState(ctx, item.CampaignID, item.ContactID, "completed", next, "", "", "")
		e.checkCampaignComplete(ctx, item.CampaignID)
	}
}

func (e *Engine) chooseAccount(ctx context.Context, campaignID int64) (*store.EmailAccount, error) {
	rows, err := e.store.DB.QueryContext(ctx, `SELECT a.id FROM campaign_accounts ca JOIN email_accounts a ON a.id=ca.account_id
		WHERE ca.campaign_id=? AND a.enabled=1 AND a.status='connected' ORDER BY a.id`, campaignID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, errors.New("в кампании нет подключённых аккаунтов")
	}
	type candidate struct {
		account *store.EmailAccount
		usage   int
	}
	var best *candidate
	for _, id := range ids {
		account, err := e.store.EmailAccount(ctx, id)
		if err != nil || !account.Enabled || account.Status != "connected" || account.PausedReason != "" {
			continue
		}
		if account.SentToday >= account.DailyLimit || account.SentThisHour >= account.HourlyLimit {
			continue
		}
		if best == nil || account.SentToday < best.usage {
			best = &candidate{account: account, usage: account.SentToday}
		}
	}
	if best == nil {
		return nil, errors.New("все аккаунты исчерпали лимиты или недоступны")
	}
	return best.account, nil
}

func (e *Engine) contactReplied(ctx context.Context, campaignID, contactID int64) (bool, error) {
	var state string
	_ = e.store.QueryRow(ctx, `SELECT state FROM campaign_contacts WHERE campaign_id=? AND contact_id=?`, campaignID, contactID).Scan(&state)
	if state == "replied" || state == "stopped" {
		return true, nil
	}
	var count int
	err := e.store.QueryRow(ctx, `SELECT COUNT(*) FROM inbound_messages WHERE campaign_id=? AND contact_id=? AND is_auto_reply=0 AND is_bounce=0`,
		campaignID, contactID).Scan(&count)
	return count > 0, err
}

func (e *Engine) checkCampaignComplete(ctx context.Context, campaignID int64) {
	var total, pending int
	_ = e.store.QueryRow(ctx, `SELECT COUNT(*),SUM(CASE WHEN state IN ('active','waiting','waiting_send','manual_review','paused') THEN 1 ELSE 0 END)
		FROM campaign_contacts WHERE campaign_id=?`, campaignID).Scan(&total, &pending)
	if total > 0 && pending == 0 {
		_ = e.store.SetCampaignStatus(ctx, campaignID, "completed", "Все контакты завершили сценарий")
	}
}

func (e *Engine) sendNext(ctx context.Context) {
	msg, err := e.store.ClaimOutbound(ctx, 2*time.Minute)
	if err != nil {
		e.setError(err)
		return
	}
	if msg == nil {
		return
	}
	if err := e.sendOne(ctx, msg); err != nil {
		e.setError(err)
	}
}

func (e *Engine) sendOne(ctx context.Context, msg *store.ClaimedMessage) error {
	account, secret, err := e.store.AccountForSend(ctx, msg.AccountID)
	if err != nil {
		_ = e.store.MarkOutboundResult(ctx, msg.ID, "failed", "Аккаунт недоступен: "+err.Error(), 0, "")
		return err
	}
	var contact *store.Contact
	if msg.ContactID != nil {
		contact, err = e.store.Contact(ctx, *msg.ContactID)
		if err != nil {
			_ = e.store.MarkOutboundResult(ctx, msg.ID, "failed", "Контакт не найден", 0, "")
			return err
		}
		if contact.IsSuppressed {
			_ = e.store.MarkOutboundResult(ctx, msg.ID, "suppressed", "Адрес в стоп-листе", 0, "")
			return nil
		}
		if contact.PermissionStatus != "granted" {
			_ = e.store.MarkOutboundResult(ctx, msg.ID, "suppressed", "Нет подтверждённого разрешения", 0, "")
			return nil
		}
	}
	if msg.CampaignID != nil {
		campaign, err := e.store.Campaign(ctx, *msg.CampaignID)
		if err != nil {
			_ = e.store.RescheduleOutbound(ctx, msg.ID, time.Now().Add(10*time.Minute), "Кампания временно недоступна")
			return nil
		}
		switch campaign.Status {
		case "paused":
			_ = e.store.RescheduleOutbound(ctx, msg.ID, time.Now().Add(10*time.Minute), "Кампания приостановлена")
			return nil
		case "cancelled", "completed", "archived":
			_ = e.store.MarkOutboundResult(ctx, msg.ID, "cancelled", "Кампания не активна", 0, "")
			return nil
		}
		if msg.ContactID != nil {
			replied, _ := e.contactReplied(ctx, *msg.CampaignID, *msg.ContactID)
			if replied {
				_ = e.store.MarkOutboundResult(ctx, msg.ID, "cancelled", "Получатель уже ответил", 0, "")
				return nil
			}
		}
	}
	if !account.Enabled || account.Status != "connected" || account.PausedReason != "" {
		_ = e.store.MarkOutboundResult(ctx, msg.ID, "deferred", "Аккаунт недоступен", 0, time.Now().Add(30*time.Minute).UTC().Format(time.RFC3339))
		e.notify(ctx, "account_paused", "Аккаунт недоступен", account.Email+": "+account.PausedReason, "email_account", account.ID)
		return nil
	}
	if allowed, next := workWindow(account, time.Now()); !allowed {
		_ = e.store.RescheduleOutbound(ctx, msg.ID, next, "Вне рабочего окна аккаунта")
		return nil
	}
	if reset, next := e.limitCheck(ctx, account); reset {
		_ = e.store.RescheduleOutbound(ctx, msg.ID, next, "Достигнут лимит отправки")
		return nil
	}
	last, _ := e.store.LastAcceptedAt(ctx, account.ID)
	minInterval, _ := e.store.Setting(ctx, "limits.min_interval_seconds")
	interval, _ := strconv.Atoi(minInterval)
	if interval <= 0 {
		interval = 20
	}
	if !last.IsZero() && time.Since(last) < time.Duration(interval)*time.Second {
		_ = e.store.RescheduleOutbound(ctx, msg.ID, last.Add(time.Duration(interval)*time.Second), "Соблюдение интервала между письмами")
		return nil
	}
	attachments, err := loadQueuedAttachments(e.store.DataDir, msg.AttachmentsJSON)
	if err != nil {
		_ = e.store.MarkOutboundResult(ctx, msg.ID, "failed", "Вложения: "+err.Error(), 0, "")
		return err
	}
	mailMsg := mailer.Message{
		From: account.Email, FromName: account.DisplayName, To: msg.ToEmail, Subject: msg.Subject,
		HTML: msg.BodyHTML, Text: msg.BodyText, MessageID: msg.MessageID, InReplyTo: msg.InReplyTo,
		Attachments: attachments,
	}
	var headers map[string]string
	_ = json.Unmarshal([]byte(msg.HeadersJSON), &headers)
	if len(headers) > 0 {
		mailMsg.Headers = headers
	}
	var refs []string
	_ = json.Unmarshal([]byte(msg.ReferencesJSON), &refs)
	mailMsg.References = refs
	sender := mailer.Account{
		Email: account.Email, DisplayName: account.DisplayName, Username: account.Username,
		AuthType: account.AuthType, SMTPHost: account.SMTPHost, SMTPPort: account.SMTPPort,
		Security: account.SMTPSecurity, Timeout: 30 * time.Second,
	}
	if account.AuthType == "oauth_google" {
		sender.OAuthToken = secret
	} else {
		sender.Password = secret
	}
	send := func(_ context.Context, a mailer.Account, msg mailer.Message) mailer.Result {
		return a.Send(ctx, msg)
	}
	if e.SendFunc != nil {
		send = e.SendFunc
	}
	result := send(ctx, sender, mailMsg)
	switch {
	case result.Accepted:
		_ = e.store.MarkAccepted(ctx, msg.ID, result.Code)
		e.publisher.Publish("outbound", map[string]any{"id": msg.ID, "status": "accepted"})
		return nil
	case result.DeliveryUnknown:
		_ = e.store.MarkOutboundResult(ctx, msg.ID, "delivery_unknown", result.Err.Error(), 0, "")
		e.notify(ctx, "delivery_unknown", "Неизвестный результат отправки", "Соединение оборвалось после возможного принятия письма. Автоматический повтор запрещён; требуется ручное решение.", "outbound", msg.ID)
		return nil
	case result.Deferred:
		if msg.Attempts >= 6 {
			_ = e.store.MarkOutboundResult(ctx, msg.ID, "failed", "Исчерпаны повторные попытки: "+result.Err.Error(), result.Code, "")
			e.notify(ctx, "send_failed", "Письмо не отправлено", "Исчерпаны повторные попытки. Проверьте аккаунт.", "outbound", msg.ID)
			return nil
		}
		backoff := time.Duration(15*(1<<min(msg.Attempts, 4))) * time.Minute
		_ = e.store.MarkOutboundResult(ctx, msg.ID, "deferred", result.Err.Error(), result.Code, time.Now().Add(backoff).UTC().Format(time.RFC3339))
		return nil
	default:
		code := result.Code
		_ = e.store.MarkOutboundResult(ctx, msg.ID, "failed", result.Err.Error(), code, "")
		e.notify(ctx, "send_failed", "Ошибка отправки", result.Err.Error(), "outbound", msg.ID)
		return nil
	}
}

func (e *Engine) limitCheck(ctx context.Context, account *store.EmailAccount) (bool, time.Time) {
	loc, err := time.LoadLocation(account.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	hourStart := now.Truncate(time.Hour)
	globalDay, _ := e.store.Setting(ctx, "limits.global_daily")
	globalHour, _ := e.store.Setting(ctx, "limits.global_hourly")
	gd, _ := strconv.Atoi(globalDay)
	gh, _ := strconv.Atoi(globalHour)
	if gd <= 0 {
		gd = 500
	}
	if gh <= 0 {
		gh = 100
	}
	daily := account.DailyLimit
	hourly := account.HourlyLimit
	if account.WarmupEnabled {
		cap := warmupCap(account.WarmupStage)
		if daily > cap {
			daily = cap
		}
		if hourly > max(5, cap/4) {
			hourly = max(5, cap/4)
		}
	}
	if account.SentToday >= daily || account.SentThisHour >= hourly {
		next := hourStart.Add(time.Hour)
		if account.SentToday >= daily {
			next = dayStart.AddDate(0, 0, 1)
		}
		return true, next
	}
	if n, _ := e.store.CountAcceptedSince(ctx, 0, dayStart); n >= gd {
		return true, dayStart.AddDate(0, 0, 1)
	}
	if n, _ := e.store.CountAcceptedSince(ctx, 0, hourStart); n >= gh {
		return true, hourStart.Add(time.Hour)
	}
	return false, time.Time{}
}

func warmupCap(stage int) int {
	switch {
	case stage <= 0:
		return 20
	case stage == 1:
		return 40
	case stage == 2:
		return 80
	case stage == 3:
		return 140
	case stage == 4:
		return 220
	default:
		return 300
	}
}

func workWindow(account *store.EmailAccount, now time.Time) (bool, time.Time) {
	loc, err := time.LoadLocation(account.Timezone)
	if err != nil {
		loc = time.UTC
	}
	local := now.In(loc)
	days := account.WorkDays
	if len(days) == 0 {
		days = []int{1, 2, 3, 4, 5}
	}
	start, err1 := time.Parse("15:04", account.WorkStart)
	end, err2 := time.Parse("15:04", account.WorkEnd)
	if err1 != nil || err2 != nil {
		return true, time.Time{}
	}
	allowedDay := false
	for _, d := range days {
		if int(local.Weekday()) == d%7 {
			allowedDay = true
		}
	}
	startTime := time.Date(local.Year(), local.Month(), local.Day(), start.Hour(), start.Minute(), 0, 0, loc)
	endTime := time.Date(local.Year(), local.Month(), local.Day(), end.Hour(), end.Minute(), 0, 0, loc)
	if allowedDay && !local.Before(startTime) && local.Before(endTime) {
		return true, time.Time{}
	}
	next := startTime
	if !local.Before(startTime) {
		next = startTime.AddDate(0, 0, 1)
	}
	for i := 0; i < 8; i++ {
		allowed := false
		for _, d := range days {
			if int(next.Weekday()) == d%7 {
				allowed = true
			}
		}
		if allowed {
			return false, next
		}
		next = next.AddDate(0, 0, 1)
	}
	return false, next
}

func (e *Engine) notify(ctx context.Context, typ, title, body, entityType string, entityID int64) {
	_, err := e.store.Exec(ctx, `INSERT INTO notifications(type,title,body,entity_type,entity_id) VALUES(?,?,?,?,?)`,
		typ, title, body, entityType, entityID)
	if err == nil {
		e.publisher.Publish("notifications", map[string]any{"type": typ})
	}
}

var _ = sql.ErrNoRows
