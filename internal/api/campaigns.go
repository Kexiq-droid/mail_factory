package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleWorkflows(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Store.Workflows(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	var in store.WorkflowInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	wf, err := s.deps.Store.CreateWorkflow(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "workflow_created", "id": wf.ID})
	writeJSON(w, http.StatusCreated, wf)
}

func (s *Server) handleWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	wf, err := s.deps.Store.Workflow(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, wf)
}

func (s *Server) handleUpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in store.WorkflowInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	wf, err := s.deps.Store.UpdateWorkflow(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "workflow_updated", "id": id})
	writeJSON(w, http.StatusOK, wf)
}

func (s *Server) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Store.DeleteWorkflow(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleCampaigns(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Store.Campaigns(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateCampaign(w http.ResponseWriter, r *http.Request) {
	var in store.CampaignInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.deps.Store.CreateCampaign(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "created", "id": c.ID})
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	detail, err := s.deps.Store.CampaignDetail(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	completed, total, _ := s.deps.Store.CampaignProgress(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"campaign": detail, "progress": map[string]int{"completed": completed, "total": total}})
}

func (s *Server) handleUpdateCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in store.CampaignInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.deps.Store.UpdateCampaign(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleStartCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	c, err := s.deps.Store.StartCampaign(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "started", "id": id, "status": c.Status})
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handlePauseCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		_ = decodeJSON(r, &in)
	}
	if in.Reason == "" {
		in.Reason = "Приостановлено пользователем"
	}
	if err := s.deps.Store.SetCampaignStatus(r.Context(), id, "paused", in.Reason); err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "paused", "id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleResumeCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	c, err := s.deps.Store.StartCampaign(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "resumed", "id": id, "status": c.Status})
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleCancelCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Store.SetCampaignStatus(r.Context(), id, "cancelled", "Отменено пользователем"); err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "cancelled", "id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDuplicateCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	c, err := s.deps.Store.DuplicateCampaign(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleDeleteCampaign(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Store.SetCampaignStatus(r.Context(), id, "archived", "Архивировано"); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOutbound(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	where := []string{"1=1"}
	args := []any{}
	if status := r.URL.Query().Get("status"); status != "" {
		where = append(where, "o.status=?")
		args = append(args, status)
	}
	if campaign := r.URL.Query().Get("campaign_id"); campaign != "" {
		where = append(where, "o.campaign_id=?")
		args = append(args, campaign)
	}
	if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" {
		where = append(where, "(o.subject LIKE ? OR o.to_email LIKE ?)")
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	clause := strings.Join(where, " AND ")
	var total int
	if err := s.deps.Store.QueryRow(r.Context(), `SELECT COUNT(*) FROM outbound_messages o WHERE `+clause, args...).Scan(&total); err != nil {
		writeInternal(w, err)
		return
	}
	rows, err := s.deps.Store.DB.QueryContext(r.Context(), `SELECT o.id,o.campaign_id,o.contact_id,o.account_id,o.to_email,o.subject,o.status,
		COALESCE(o.scheduled_at,''),COALESCE(o.actual_at,''),o.attempts,COALESCE(o.last_error,''),o.message_id
		FROM outbound_messages o WHERE `+clause+` ORDER BY o.id DESC LIMIT ? OFFSET ?`, append(args, size, (page-1)*size)...)
	if err != nil {
		writeInternal(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id, accountID int64
		var campaign, contact sql.NullInt64
		var to, subject, status, scheduled, actual, lastError, messageID string
		var attempts int
		if err := rows.Scan(&id, &campaign, &contact, &accountID, &to, &subject, &status, &scheduled, &actual, &attempts, &lastError, &messageID); err != nil {
			writeInternal(w, err)
			return
		}
		items = append(items, map[string]any{
			"id": id, "campaign_id": campaign, "contact_id": contact, "account_id": accountID,
			"to_email": to, "subject": subject, "status": status, "scheduled_at": scheduled,
			"actual_at": actual, "attempts": attempts, "last_error": lastError, "message_id": messageID,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "page_size": size})
}

func (s *Server) handleResolveOutbound(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in struct {
		Action string `json:"action"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	msg, err := s.deps.Store.OutboundByID(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if msg.Status != "delivery_unknown" {
		writeError(w, http.StatusConflict, "invalid_state", "Ручное решение требуется только для DeliveryUnknown.")
		return
	}
	switch in.Action {
	case "accept":
		_, err = s.deps.Store.Exec(r.Context(), `UPDATE outbound_messages SET status='accepted',actual_at=?,last_error='Пользователь подтвердил принятие',updated_at=? WHERE id=?`, store.NowUTC(), store.NowUTC(), id)
	case "retry":
		_, err = s.deps.Store.Exec(r.Context(), `UPDATE outbound_messages SET status='scheduled',scheduled_at=?,attempts=0,last_error='Ручной повтор после DeliveryUnknown',updated_at=? WHERE id=?`, store.NowUTC(), store.NowUTC(), id)
	case "cancel":
		_, err = s.deps.Store.Exec(r.Context(), `UPDATE outbound_messages SET status='cancelled',last_error='Отменено пользователем после DeliveryUnknown',updated_at=? WHERE id=?`, store.NowUTC(), id)
	default:
		writeError(w, http.StatusBadRequest, "invalid_action", "Допустимо: accept, retry, cancel.")
		return
	}
	if err != nil {
		writeInternal(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "outbound.resolved."+in.Action, "outbound", id, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleQueueState(w http.ResponseWriter, r *http.Request) {
	q, err := s.deps.Store.QueueSummary(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	state := map[string]any{"queue": q}
	if s.deps.Queue != nil {
		state["engine"] = s.deps.Queue.State()
	}
	writeJSON(w, http.StatusOK, state)
}

func (s *Server) handleScheduler(w http.ResponseWriter, r *http.Request) {
	from := r.URL.Query().Get("from")
	to := r.URL.Query().Get("to")
	if from == "" {
		from = time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	}
	if to == "" {
		to = time.Now().UTC().AddDate(0, 0, 14).Format("2006-01-02")
	}
	rows, err := s.deps.Store.DB.QueryContext(r.Context(), `SELECT o.id,COALESCE(c.name,''),o.subject,o.to_email,o.scheduled_at,o.status
		FROM outbound_messages o LEFT JOIN campaigns c ON c.id=o.campaign_id
		WHERE o.status IN ('pending','scheduled','ready','deferred','delivery_unknown','failed')
		AND o.scheduled_at>=? AND o.scheduled_at<? ORDER BY o.scheduled_at LIMIT 2000`, from, to)
	if err != nil {
		writeInternal(w, err)
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var id int64
		var campaign, subject, toEmail, scheduled, status string
		if err := rows.Scan(&id, &campaign, &subject, &toEmail, &scheduled, &status); err != nil {
			writeInternal(w, err)
			return
		}
		items = append(items, map[string]any{"id": id, "campaign": campaign, "subject": subject, "to_email": toEmail,
			"scheduled_at": scheduled, "status": status, "kind": "outbound"})
	}
	tasks, _ := s.userTasks(r, from, to)
	writeJSON(w, http.StatusOK, map[string]any{"from": from, "to": to, "outbound": items, "tasks": tasks})
}

func (s *Server) userTasks(r *http.Request, from, to string) ([]map[string]any, error) {
	rows, err := s.deps.Store.DB.QueryContext(r.Context(), `SELECT id,title,COALESCE(notes,''),COALESCE(due_at,''),status
		FROM user_tasks WHERE status='open' AND (due_at IS NULL OR (due_at>=? AND due_at<?)) ORDER BY due_at LIMIT 500`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id int64
		var title, notes, due, status string
		if err := rows.Scan(&id, &title, &notes, &due, &status); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "title": title, "notes": notes, "due_at": due, "status": status})
	}
	return out, rows.Err()
}

var _ = json.Marshal
var _ = fmt.Sprint
