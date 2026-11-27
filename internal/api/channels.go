package api

import (
	"net/http"

	"github.com/mailpilot-app/mailpilot/internal/notify"
)

func (s *Server) handleNotificationChannels(w http.ResponseWriter, r *http.Request) {
	if s.deps.Notify == nil {
		writeError(w, http.StatusServiceUnavailable, "notifications_unavailable", "Сервис уведомлений не инициализирован.")
		return
	}
	channels, err := s.deps.Notify.Channels(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, channels)
}

func (s *Server) handleSaveTelegram(w http.ResponseWriter, r *http.Request) {
	if s.deps.Notify == nil {
		writeError(w, http.StatusServiceUnavailable, "notifications_unavailable", "Сервис уведомлений не инициализирован.")
		return
	}
	var in struct {
		Name   string   `json:"name"`
		Token  string   `json:"bot_token"`
		ChatID string   `json:"chat_id"`
		Events []string `json:"events"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	channel, err := s.deps.Notify.UpsertTelegram(r.Context(), in.Name, in.Token, in.ChatID, in.Events)
	if err != nil {
		writeError(w, http.StatusBadGateway, "telegram_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, channel)
}

func (s *Server) handleSaveEmailChannel(w http.ResponseWriter, r *http.Request) {
	if s.deps.Notify == nil {
		writeError(w, http.StatusServiceUnavailable, "notifications_unavailable", "Сервис уведомлений не инициализирован.")
		return
	}
	var in struct {
		Name      string   `json:"name"`
		AccountID int64    `json:"account_id"`
		To        string   `json:"to"`
		Events    []string `json:"events"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	channel, err := s.deps.Notify.UpsertEmail(r.Context(), in.Name, in.AccountID, in.To, in.Events)
	if err != nil {
		writeError(w, http.StatusBadGateway, "email_channel_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, channel)
}

func (s *Server) handleTestNotificationChannel(w http.ResponseWriter, r *http.Request) {
	if s.deps.Notify == nil {
		writeError(w, http.StatusServiceUnavailable, "notifications_unavailable", "Сервис уведомлений не инициализирован.")
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Notify.Test(r.Context(), id); err != nil {
		writeError(w, http.StatusBadGateway, "test_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteNotificationChannel(w http.ResponseWriter, r *http.Request) {
	if s.deps.Notify == nil {
		writeError(w, http.StatusServiceUnavailable, "notifications_unavailable", "Сервис уведомлений не инициализирован.")
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Notify.Delete(r.Context(), id); err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

var _ = notify.Channel{}
