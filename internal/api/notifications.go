package api

import (
	"context"
	"database/sql"
	"net/http"
	"strconv"
)

func (s *Server) handleNotifications(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.deps.Store.DB.QueryContext(r.Context(), `SELECT id,type,title,COALESCE(body,''),
		COALESCE(entity_type,''),COALESCE(entity_id,0),is_read,created_at FROM notifications
		ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		writeInternal(w, err)
		return
	}
	defer rows.Close()
	items := make([]map[string]any, 0)
	unread := 0
	for rows.Next() {
		var id, entityID int64
		var typ, title, body, entityType, createdAt string
		var isRead bool
		if err := rows.Scan(&id, &typ, &title, &body, &entityType, &entityID, &isRead, &createdAt); err != nil {
			writeInternal(w, err)
			return
		}
		if !isRead {
			unread++
		}
		items = append(items, map[string]any{
			"id": id, "type": typ, "title": title, "body": body, "entity_type": entityType,
			"entity_id": entityID, "is_read": isRead, "created_at": createdAt,
		})
	}
	if err := rows.Err(); err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "unread": unread})
}

func (s *Server) handleReadNotifications(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []int64 `json:"ids"`
		All bool    `json:"all"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if in.All {
		if _, err := s.deps.Store.DB.ExecContext(r.Context(), `UPDATE notifications SET is_read=1 WHERE is_read=0`); err != nil {
			writeInternal(w, err)
			return
		}
	} else {
		for _, id := range in.IDs {
			_, _ = s.deps.Store.DB.ExecContext(r.Context(), `UPDATE notifications SET is_read=1 WHERE id=?`, id)
		}
	}
	s.deps.Hub.Publish("notifications", map[string]any{"action": "read"})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) createNotification(ctx context.Context, typ, title, body, entityType string, entityID int64) error {
	_, err := s.deps.Store.DB.ExecContext(ctx, `INSERT INTO notifications(type,title,body,entity_type,entity_id)
		VALUES(?,?,?,?,?)`, typ, title, body, entityType, entityID)
	if err != nil {
		return err
	}
	s.deps.Hub.Publish("notifications", map[string]any{"action": "created"})
	return nil
}

var _ = sql.ErrNoRows
