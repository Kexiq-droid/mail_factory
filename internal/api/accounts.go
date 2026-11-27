package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/imapsync"
	"github.com/mailpilot-app/mailpilot/internal/mailer"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleAccounts(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Store.EmailAccounts(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateAccount(w http.ResponseWriter, r *http.Request) {
	var in store.EmailAccountInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	a, err := s.deps.Store.CreateEmailAccount(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("accounts", map[string]any{"action": "created", "id": a.ID})
	writeJSON(w, http.StatusCreated, a)
}

func (s *Server) handleAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	a, err := s.deps.Store.EmailAccount(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleUpdateAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in store.EmailAccountInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	a, err := s.deps.Store.UpdateEmailAccount(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("accounts", map[string]any{"action": "updated", "id": a.ID})
	writeJSON(w, http.StatusOK, a)
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Store.DeleteEmailAccount(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePauseAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in struct {
		Paused bool   `json:"paused"`
		Reason string `json:"reason"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := s.deps.Store.SetAccountPaused(r.Context(), id, in.Paused, in.Reason); err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("accounts", map[string]any{"action": "paused", "id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleTestAccount(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	account, secret, err := s.deps.Store.AccountForSend(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 35*time.Second)
	defer cancel()
	smtpAccount := mailer.Account{
		Email: account.Email, DisplayName: account.DisplayName, Username: account.Username,
		AuthType: account.AuthType, SMTPHost: account.SMTPHost, SMTPPort: account.SMTPPort,
		Security: account.SMTPSecurity, Timeout: 20 * time.Second,
	}
	imapConfig := imapsync.Config{
		Host: account.IMAPHost, Port: account.IMAPPort, Security: account.IMAPSecurity,
		Username: account.Username, AuthType: account.AuthType, Timeout: 20 * time.Second,
	}
	if account.AuthType == "oauth_google" {
		smtpAccount.OAuthToken = secret
		imapConfig.OAuthToken = secret
	} else {
		smtpAccount.Password = secret
		imapConfig.Password = secret
	}
	smtpCheck := smtpAccount.Check(ctx)
	imapCheck := imapConfig.Check(ctx)
	ok := smtpCheck.OK && imapCheck.OK
	message := "SMTP и IMAP работают"
	if !ok {
		parts := []string{}
		if !smtpCheck.OK {
			parts = append(parts, "SMTP: "+smtpCheck.Message)
		}
		if !imapCheck.OK {
			parts = append(parts, "IMAP: "+imapCheck.Message)
		}
		message = strings.Join(parts, "; ")
	}
	_ = s.deps.Store.UpdateAccountCheck(r.Context(), id, ok, message)
	s.deps.Hub.Publish("accounts", map[string]any{"action": "checked", "id": id, "ok": ok})
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": ok, "message": message, "smtp": smtpCheck, "imap": imapCheck, "checked_at": store.NowUTC(),
	})
}

func (s *Server) handleTestMessage(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
		Text    string `json:"text"`
		Confirm bool   `json:"confirm"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if !in.Confirm {
		writeError(w, http.StatusBadRequest, "confirm_required", "Тестовое письмо отправляется только после явного подтверждения.")
		return
	}
	email, err := store.NormalizeEmail(in.To)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_email", err.Error())
		return
	}
	account, secret, err := s.deps.Store.AccountForSend(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if strings.TrimSpace(in.Subject) == "" {
		in.Subject = "MailPilot: проверка подключения"
	}
	if strings.TrimSpace(in.Text) == "" {
		in.Text = "Это тестовое письмо MailPilot. Подключение SMTP работает."
	}
	msg := mailer.Message{
		From: account.Email, FromName: account.DisplayName, To: email, Subject: in.Subject,
		Text: in.Text, HTML: "<p>" + htmlEscape(in.Text) + "</p>",
		MessageID: fmt.Sprintf("<test-%d-%d@mailpilot.local>", id, time.Now().UnixNano()),
	}
	sender := mailer.Account{
		Email: account.Email, DisplayName: account.DisplayName, Username: account.Username,
		AuthType: account.AuthType, SMTPHost: account.SMTPHost, SMTPPort: account.SMTPPort,
		Security: account.SMTPSecurity, Timeout: 25 * time.Second,
	}
	if account.AuthType == "oauth_google" {
		sender.OAuthToken = secret
	} else {
		sender.Password = secret
	}
	result := sender.Send(r.Context(), msg)
	if result.Err != nil {
		writeError(w, http.StatusBadGateway, "smtp_error", result.Err.Error())
		return
	}
	s.deps.Store.IncrementUsage(r.Context(), id, "outbound")
	s.deps.Store.Audit(r.Context(), "account.test_message", "email_account", id, fmt.Sprintf(`{"to":%q}`, email))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "accepted": result.Accepted, "smtp_code": result.Code})
}

func (s *Server) handleTemplates(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Store.Templates(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateTemplate(w http.ResponseWriter, r *http.Request) {
	var in store.TemplateInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	t, err := s.deps.Store.CreateTemplate(r.Context(), in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("templates", map[string]any{"action": "created", "id": t.ID})
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	t, err := s.deps.Store.Template(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	versions, _ := s.deps.Store.TemplateVersions(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"template": t, "versions": versions})
}

func (s *Server) handleUpdateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in store.TemplateInput
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	t, err := s.deps.Store.UpdateTemplate(r.Context(), id, in)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("templates", map[string]any{"action": "updated", "id": t.ID})
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handleDeleteTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Store.DeleteTemplate(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDuplicateTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	t, err := s.deps.Store.DuplicateTemplate(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}

func (s *Server) handleTemplateVersions(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	items, err := s.deps.Store.TemplateVersions(r.Context(), id)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handlePreviewTemplate(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var in struct {
		ContactIDs []int64 `json:"contact_ids"`
	}
	if r.ContentLength > 0 {
		if err := decodeJSON(r, &in); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
			return
		}
	}
	items, err := s.deps.Store.PreviewTemplate(r.Context(), id, in.ContactIDs)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

var _ = json.Marshal
