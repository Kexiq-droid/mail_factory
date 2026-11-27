package api

import (
	"net/http"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title      string `json:"title"`
		Notes      string `json:"notes"`
		DueAt      string `json:"due_at"`
		ContactID  *int64 `json:"contact_id"`
		CampaignID *int64 `json:"campaign_id"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if in.Title == "" {
		writeError(w, http.StatusBadRequest, "title_required", "Укажите название задачи.")
		return
	}
	res, err := s.deps.Store.Exec(r.Context(), `INSERT INTO user_tasks(title,notes,due_at,contact_id,campaign_id)
		VALUES(?,?,NULLIF(?,''),?,?)`, in.Title, in.Notes, in.DueAt, in.ContactID, in.CampaignID)
	if err != nil {
		writeInternal(w, err)
		return
	}
	id, _ := res.LastInsertId()
	s.deps.Store.Audit(r.Context(), "task.created", "task", id, "{}")
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (s *Server) handleUpdateTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in struct {
		Status string `json:"status"`
		Title  string `json:"title"`
		Notes  string `json:"notes"`
		DueAt  string `json:"due_at"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if in.Status != "" {
		if in.Status != "open" && in.Status != "done" && in.Status != "cancelled" {
			writeError(w, http.StatusBadRequest, "invalid_status", "Некорректный статус задачи.")
			return
		}
		_, err = s.deps.Store.Exec(r.Context(), `UPDATE user_tasks SET status=?,completed_at=CASE WHEN ?='done' THEN ? ELSE NULL END WHERE id=?`,
			in.Status, in.Status, store.NowUTC(), id)
	} else {
		_, err = s.deps.Store.Exec(r.Context(), `UPDATE user_tasks SET title=COALESCE(NULLIF(?,''),title),notes=COALESCE(NULLIF(?,''),notes),
			due_at=COALESCE(NULLIF(?,''),due_at) WHERE id=?`, in.Title, in.Notes, in.DueAt, id)
	}
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteTask(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if _, err := s.deps.Store.Exec(r.Context(), `DELETE FROM user_tasks WHERE id=?`, id); err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
