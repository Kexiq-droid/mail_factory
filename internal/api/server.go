package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/ai"
	"github.com/mailpilot-app/mailpilot/internal/backup"
	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/mailservice"
	"github.com/mailpilot-app/mailpilot/internal/notify"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
	"github.com/mailpilot-app/mailpilot/internal/web"
)

type QueueController interface {
	Pause(reason string)
	Resume() error
	State() map[string]any
}

type Dependencies struct {
	Store       *store.Store
	Auth        *security.Auth
	Presence    *security.Presence
	Hub         *Hub
	DataDir     string
	Dirs        config.Dirs
	Host        string
	Version     string
	Commit      string
	Demo        bool
	Queue       QueueController
	Mail        *mailservice.Service
	AI          *ai.Service
	Backups     *backup.Service
	Notify      *notify.Service
	Limiter     *security.RateLimiter
	OnShutdown  func()
	OnHeartbeat func()
}

type Server struct {
	deps         Dependencies
	webFS        http.Handler
	start        time.Time
	shutdownOnce bool
}

func New(deps Dependencies) (*Server, error) {
	fsys, err := web.FS()
	if err != nil {
		return nil, fmt.Errorf("open embedded web assets: %w", err)
	}
	s := &Server{deps: deps, start: time.Now()}
	if s.deps.Limiter == nil {
		s.deps.Limiter = security.NewRateLimiter(120, time.Minute)
	}
	s.webFS = http.FileServer(http.FS(fsys))
	return s, nil
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /launch", s.handleLaunch)
	mux.HandleFunc("GET /api/bootstrap", s.authed(s.handleBootstrap))
	mux.HandleFunc("POST /api/presence/heartbeat", s.authed(s.handleHeartbeat))
	mux.HandleFunc("GET /api/events", s.authed(s.handleSSE))
	mux.HandleFunc("POST /api/system/shutdown", s.authed(s.handleShutdown))
	mux.HandleFunc("GET /api/system/info", s.authed(s.handleSystemInfo))
	mux.HandleFunc("POST /api/sending/resume", s.authed(s.handleResumeSending))
	mux.HandleFunc("POST /api/sending/pause", s.authed(s.handlePauseSending))
	mux.HandleFunc("POST /api/onboarding/complete", s.authed(s.handleOnboardingComplete))
	mux.HandleFunc("POST /api/onboarding/reset", s.authed(s.handleOnboardingReset))

	mux.HandleFunc("GET /api/settings", s.authed(s.handleSettings))
	mux.HandleFunc("PUT /api/settings", s.authed(s.handleSaveSettings))
	mux.HandleFunc("GET /api/audit", s.authed(s.handleAudit))

	mux.HandleFunc("GET /u/{token}", s.handleUnsubscribePage)
	mux.HandleFunc("POST /u/{token}", s.handleUnsubscribePage)
	mux.HandleFunc("GET /t/o/{token}", s.handleTrackingOpen)
	mux.HandleFunc("GET /t/c/{token}", s.handleTrackingClick)

	mux.HandleFunc("GET /api/dashboard", s.authed(s.handleDashboard))
	mux.HandleFunc("GET /api/analytics", s.authed(s.handleAnalytics))
	mux.HandleFunc("GET /api/analytics/export", s.authed(s.handleAnalyticsExport))
	mux.HandleFunc("GET /api/options", s.authed(s.handleOptions))

	mux.HandleFunc("GET /api/contacts", s.authed(s.handleContacts))
	mux.HandleFunc("POST /api/contacts", s.authed(s.handleCreateContact))
	mux.HandleFunc("GET /api/contacts/{id}", s.authed(s.handleContact))
	mux.HandleFunc("PUT /api/contacts/{id}", s.authed(s.handleUpdateContact))
	mux.HandleFunc("DELETE /api/contacts/{id}", s.authed(s.handleDeleteContact))
	mux.HandleFunc("POST /api/contacts/{id}/archive", s.authed(s.handleArchiveContact))
	mux.HandleFunc("GET /api/contacts/{id}/timeline", s.authed(s.handleContactTimeline))
	mux.HandleFunc("POST /api/contacts/bulk", s.authed(s.handleBulkContacts))
	mux.HandleFunc("GET /api/contacts/export", s.authed(s.handleExportContacts))
	mux.HandleFunc("POST /api/imports", s.authed(s.handleImportUpload))
	mux.HandleFunc("GET /api/imports/{id}", s.authed(s.handleImportGet))
	mux.HandleFunc("POST /api/imports/{id}/commit", s.authed(s.handleImportCommit))

	mux.HandleFunc("GET /api/workflows", s.authed(s.handleWorkflows))
	mux.HandleFunc("POST /api/workflows", s.authed(s.handleCreateWorkflow))
	mux.HandleFunc("GET /api/workflows/{id}", s.authed(s.handleWorkflow))
	mux.HandleFunc("PUT /api/workflows/{id}", s.authed(s.handleUpdateWorkflow))
	mux.HandleFunc("DELETE /api/workflows/{id}", s.authed(s.handleDeleteWorkflow))

	mux.HandleFunc("GET /api/campaigns", s.authed(s.handleCampaigns))
	mux.HandleFunc("POST /api/campaigns", s.authed(s.handleCreateCampaign))
	mux.HandleFunc("GET /api/campaigns/{id}", s.authed(s.handleCampaign))
	mux.HandleFunc("PUT /api/campaigns/{id}", s.authed(s.handleUpdateCampaign))
	mux.HandleFunc("POST /api/campaigns/{id}/start", s.authed(s.handleStartCampaign))
	mux.HandleFunc("POST /api/campaigns/{id}/pause", s.authed(s.handlePauseCampaign))
	mux.HandleFunc("POST /api/campaigns/{id}/resume", s.authed(s.handleResumeCampaign))
	mux.HandleFunc("POST /api/campaigns/{id}/cancel", s.authed(s.handleCancelCampaign))
	mux.HandleFunc("POST /api/campaigns/{id}/duplicate", s.authed(s.handleDuplicateCampaign))
	mux.HandleFunc("DELETE /api/campaigns/{id}", s.authed(s.handleDeleteCampaign))

	mux.HandleFunc("GET /api/outbound", s.authed(s.handleOutbound))
	mux.HandleFunc("POST /api/outbound/{id}/resolve", s.authed(s.handleResolveOutbound))
	mux.HandleFunc("GET /api/queue/state", s.authed(s.handleQueueState))
	mux.HandleFunc("GET /api/scheduler", s.authed(s.handleScheduler))
	mux.HandleFunc("POST /api/tasks", s.authed(s.handleCreateTask))
	mux.HandleFunc("PUT /api/tasks/{id}", s.authed(s.handleUpdateTask))
	mux.HandleFunc("DELETE /api/tasks/{id}", s.authed(s.handleDeleteTask))

	mux.HandleFunc("POST /api/mail/sync", s.authed(s.handleMailSync))
	mux.HandleFunc("GET /api/mail/inbox", s.authed(s.handleMailInbox))
	mux.HandleFunc("GET /api/mail/messages/{id}", s.authed(s.handleMailMessage))
	mux.HandleFunc("POST /api/mail/messages/{id}/read", s.authed(s.handleMailRead))
	mux.HandleFunc("POST /api/mail/messages/{id}/archive", s.authed(s.handleMailArchive))
	mux.HandleFunc("POST /api/mail/messages/{id}/delete", s.authed(s.handleMailDelete))
	mux.HandleFunc("POST /api/mail/messages/{id}/classify", s.authed(s.handleMailClassify))
	mux.HandleFunc("GET /api/mail/attachments/{id}", s.authed(s.handleMailAttachment))
	mux.HandleFunc("POST /api/mail/reply", s.authed(s.handleMailReply))
	mux.HandleFunc("POST /api/mail/attachments", s.authed(s.handleUploadComposeAttachment))
	mux.HandleFunc("DELETE /api/mail/attachments/{attachmentID}", s.authed(s.handleDeleteComposeAttachment))
	mux.HandleFunc("POST /api/mail/compose", s.authed(s.handleMailCompose))

	mux.HandleFunc("GET /api/oauth/google/config", s.authed(s.handleGoogleOAuthConfig))
	mux.HandleFunc("PUT /api/oauth/google/config", s.authed(s.handleSaveGoogleOAuthConfig))
	mux.HandleFunc("POST /api/oauth/google/start", s.authed(s.handleGoogleOAuthStart))
	mux.HandleFunc("GET /oauth/google/callback", s.handleGoogleOAuthCallback)

	mux.HandleFunc("GET /api/deliverability", s.authed(s.handleDeliverability))
	mux.HandleFunc("POST /api/accounts/{id}/health", s.authed(s.handleAccountHealth))
	mux.HandleFunc("GET /api/deliverability/domain", s.authed(s.handleDomainCheck))

	mux.HandleFunc("GET /api/ai/providers", s.authed(s.handleAIProviders))
	mux.HandleFunc("POST /api/ai/providers", s.authed(s.handleCreateAIProvider))
	mux.HandleFunc("PUT /api/ai/providers/{id}", s.authed(s.handleUpdateAIProvider))
	mux.HandleFunc("DELETE /api/ai/providers/{id}", s.authed(s.handleDeleteAIProvider))
	mux.HandleFunc("POST /api/ai/providers/{id}/test", s.authed(s.handleTestAIProvider))
	mux.HandleFunc("GET /api/ai/prompts", s.authed(s.handleAIPrompts))
	mux.HandleFunc("POST /api/ai/prompts", s.authed(s.handleCreateAIPrompt))
	mux.HandleFunc("PUT /api/ai/prompts/{id}", s.authed(s.handleUpdateAIPrompt))
	mux.HandleFunc("DELETE /api/ai/prompts/{id}", s.authed(s.handleDeleteAIPrompt))
	mux.HandleFunc("GET /api/ai/knowledge", s.authed(s.handleKnowledge))
	mux.HandleFunc("POST /api/ai/knowledge", s.authed(s.handleCreateKnowledge))
	mux.HandleFunc("PUT /api/ai/knowledge/{id}", s.authed(s.handleUpdateKnowledge))
	mux.HandleFunc("DELETE /api/ai/knowledge/{id}", s.authed(s.handleDeleteKnowledge))
	mux.HandleFunc("POST /api/ai/generate", s.authed(s.handleAIGenerate))

	mux.HandleFunc("GET /api/backups", s.authed(s.handleBackups))
	mux.HandleFunc("POST /api/backups", s.authed(s.handleCreateBackup))
	mux.HandleFunc("POST /api/backups/{id}/restore", s.authed(s.handleRestoreBackup))
	mux.HandleFunc("DELETE /api/backups/{id}", s.authed(s.handleDeleteBackup))
	mux.HandleFunc("GET /api/backups/{id}/download", s.authed(s.handleDownloadBackup))

	mux.HandleFunc("GET /api/companies", s.authed(s.handleCompanies))
	mux.HandleFunc("POST /api/companies", s.authed(s.handleCreateCompany))
	mux.HandleFunc("GET /api/companies/{id}", s.authed(s.handleCompany))
	mux.HandleFunc("PUT /api/companies/{id}", s.authed(s.handleUpdateCompany))
	mux.HandleFunc("DELETE /api/companies/{id}", s.authed(s.handleDeleteCompany))
	mux.HandleFunc("POST /api/companies/{id}/archive", s.authed(s.handleArchiveCompany))

	mux.HandleFunc("GET /api/meta/statuses", s.authed(s.handleStatuses))
	mux.HandleFunc("POST /api/meta/statuses", s.authed(s.handleCreateStatus))
	mux.HandleFunc("PUT /api/meta/statuses/{id}", s.authed(s.handleUpdateStatus))
	mux.HandleFunc("DELETE /api/meta/statuses/{id}", s.authed(s.handleDeleteStatus))
	mux.HandleFunc("GET /api/meta/tags", s.authed(s.handleTags))
	mux.HandleFunc("POST /api/meta/tags", s.authed(s.handleCreateTag))
	mux.HandleFunc("DELETE /api/meta/tags/{id}", s.authed(s.handleDeleteTag))
	mux.HandleFunc("GET /api/meta/custom-fields", s.authed(s.handleCustomFields))
	mux.HandleFunc("POST /api/meta/custom-fields", s.authed(s.handleCreateCustomField))
	mux.HandleFunc("PUT /api/meta/custom-fields/{id}", s.authed(s.handleUpdateCustomField))
	mux.HandleFunc("DELETE /api/meta/custom-fields/{id}", s.authed(s.handleDeleteCustomField))
	mux.HandleFunc("GET /api/meta/views", s.authed(s.handleSavedViews))
	mux.HandleFunc("POST /api/meta/views", s.authed(s.handleCreateSavedView))
	mux.HandleFunc("DELETE /api/meta/views/{id}", s.authed(s.handleDeleteSavedView))

	mux.HandleFunc("GET /api/suppression", s.authed(s.handleSuppression))
	mux.HandleFunc("POST /api/suppression", s.authed(s.handleAddSuppression))
	mux.HandleFunc("DELETE /api/suppression/{id}", s.authed(s.handleDeleteSuppression))

	mux.HandleFunc("GET /api/accounts", s.authed(s.handleAccounts))
	mux.HandleFunc("POST /api/accounts", s.authed(s.handleCreateAccount))
	mux.HandleFunc("GET /api/accounts/{id}", s.authed(s.handleAccount))
	mux.HandleFunc("PUT /api/accounts/{id}", s.authed(s.handleUpdateAccount))
	mux.HandleFunc("DELETE /api/accounts/{id}", s.authed(s.handleDeleteAccount))
	mux.HandleFunc("POST /api/accounts/{id}/test", s.authed(s.handleTestAccount))
	mux.HandleFunc("POST /api/accounts/{id}/pause", s.authed(s.handlePauseAccount))
	mux.HandleFunc("POST /api/accounts/{id}/test-message", s.authed(s.handleTestMessage))

	mux.HandleFunc("GET /api/templates", s.authed(s.handleTemplates))
	mux.HandleFunc("POST /api/templates", s.authed(s.handleCreateTemplate))
	mux.HandleFunc("GET /api/templates/{id}", s.authed(s.handleTemplate))
	mux.HandleFunc("PUT /api/templates/{id}", s.authed(s.handleUpdateTemplate))
	mux.HandleFunc("DELETE /api/templates/{id}", s.authed(s.handleDeleteTemplate))
	mux.HandleFunc("POST /api/templates/{id}/duplicate", s.authed(s.handleDuplicateTemplate))
	mux.HandleFunc("GET /api/templates/{id}/versions", s.authed(s.handleTemplateVersions))
	mux.HandleFunc("POST /api/templates/{id}/preview", s.authed(s.handlePreviewTemplate))
	mux.HandleFunc("GET /api/campaigns/{id}/ai-drafts", s.authed(s.handleCampaignAIDrafts))
	mux.HandleFunc("POST /api/campaigns/{id}/ai-drafts/approve-all", s.authed(s.handleApproveAllAIDrafts))
	mux.HandleFunc("POST /api/campaigns/{id}/ai-drafts/reject-all", s.authed(s.handleRejectAllAIDrafts))
	mux.HandleFunc("POST /api/campaigns/{id}/ai-drafts/{draftID}/approve", s.authed(s.handleApproveAIDraft))
	mux.HandleFunc("POST /api/campaigns/{id}/ai-drafts/{draftID}/reject", s.authed(s.handleRejectAIDraft))

	mux.HandleFunc("GET /api/attachments/library", s.authed(s.handleAttachmentLibrary))
	mux.HandleFunc("GET /api/templates/{id}/attachments", s.authed(s.handleTemplateAttachments))
	mux.HandleFunc("POST /api/templates/{id}/attachments", s.authed(s.handleUploadTemplateAttachment))
	mux.HandleFunc("DELETE /api/templates/{id}/attachments/{attachmentID}", s.authed(s.handleDeleteTemplateAttachment))
	mux.HandleFunc("GET /api/templates/{id}/attachments/{attachmentID}/download", s.authed(s.handleDownloadTemplateAttachment))

	mux.HandleFunc("GET /api/notifications", s.authed(s.handleNotifications))
	mux.HandleFunc("POST /api/notifications/read", s.authed(s.handleReadNotifications))
	mux.HandleFunc("GET /api/notification-channels", s.authed(s.handleNotificationChannels))
	mux.HandleFunc("POST /api/notification-channels/telegram", s.authed(s.handleSaveTelegram))
	mux.HandleFunc("POST /api/notification-channels/email", s.authed(s.handleSaveEmailChannel))
	mux.HandleFunc("POST /api/notification-channels/{id}/test", s.authed(s.handleTestNotificationChannel))
	mux.HandleFunc("DELETE /api/notification-channels/{id}", s.authed(s.handleDeleteNotificationChannel))

	mux.HandleFunc("GET /assets/", s.publicStatic)
	mux.HandleFunc("GET /favicon.svg", s.publicStatic)
	mux.HandleFunc("GET /manifest.webmanifest", s.publicStatic)
	mux.HandleFunc("GET /", s.spa)

	return s.middleware(mux)
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		security.SetSecurityHeaders(w)
		if !security.IsLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "loopback only", http.StatusForbidden)
			return
		}
		publicUnsubscribe := strings.HasPrefix(r.URL.Path, "/u/") || strings.HasPrefix(r.URL.Path, "/t/")
		if publicUnsubscribe && s.deps.Limiter != nil {
			key := r.RemoteAddr
			if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
				key = host
			}
			// Tunneled traffic can share one proxy IP. Limit each capability token
			// instead of all recipients behind the same tunnel.
			parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
			if len(parts) >= 2 && (parts[0] == "u" || (parts[0] == "t" && len(parts) >= 3)) {
				token := parts[len(parts)-1]
				if len(token) >= 16 {
					key = "token:" + token
				}
			}
			if !s.deps.Limiter.Allow(key) {
				http.Error(w, "rate limited", http.StatusTooManyRequests)
				return
			}
		}
		if !publicUnsubscribe && !security.ValidateHost(r, s.deps.Host) {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		// ValidateHost is also used to reject DNS-rebinding names. The exact
		// expected host is checked below through the configured listener.
		if !publicUnsubscribe && r.URL.Path != "/oauth/google/callback" && !strings.HasPrefix(r.URL.Path, "/api/") && !security.ValidateOrigin(r) {
			http.Error(w, "invalid origin", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !security.ValidateOrigin(r) {
			writeError(w, http.StatusForbidden, "origin_rejected", "Запрос с постороннего origin отклонён.")
			return
		}
		cookie, err := r.Cookie(security.SessionCookieName)
		if err != nil || cookie.Value == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Сессия не найдена. Откройте приложение заново.")
			return
		}
		session, ok := s.deps.Auth.Get(cookie.Value)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", "Сессия истекла. Откройте приложение заново.")
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if !s.deps.Auth.CSRFValid(cookie.Value, r.Header.Get("X-CSRF-Token")) {
				writeError(w, http.StatusForbidden, "csrf", "CSRF-токен недействителен.")
				return
			}
		}
		ctx := context.WithValue(r.Context(), sessionContextKey{}, session)
		next(w, r.WithContext(ctx))
	}
}

type sessionContextKey struct{}

func sessionFrom(ctx context.Context) *security.Session {
	s, _ := ctx.Value(sessionContextKey{}).(*security.Session)
	return s
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok", "app": "MailPilot", "version": s.deps.Version,
		"uptime_seconds": int(time.Since(s.start).Seconds()),
	})
}

func (s *Server) handleLaunch(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	session, err := s.deps.Auth.ConsumeLaunch(token)
	if err != nil {
		s.renderLaunchError(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     security.SessionCookieName,
		Value:    session.ID,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(security.SessionTTL.Seconds()),
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) renderLaunchError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = io.WriteString(w, `<!doctype html><html lang="ru"><head><meta charset="utf-8"><title>MailPilot</title>
<style>body{font-family:system-ui,sans-serif;background:#0b0d10;color:#e7e9ee;display:grid;place-items:center;min-height:100vh;margin:0}
main{max-width:460px;padding:32px;border:1px solid #2a2e37;border-radius:14px;background:#12151b}h1{font-size:18px;margin:0 0 10px}
p{color:#9aa1ad;line-height:1.5}code{color:#c8cdd6}</style></head><body><main>
<h1>Ссылка запуска недоступна</h1><p>`+html.EscapeString(err.Error())+`</p>
<p>Закройте это окно и запустите MailPilot снова. Ссылка запуска одноразовая и действует несколько минут.</p>
</main></body></html>`)
}

func htmlEscape(s string) string { return html.EscapeString(s) }

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	session := sessionFrom(r.Context())
	settings, err := s.deps.Store.DB.Settings(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: security.SessionCookieName, Value: session.ID, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(security.SessionTTL.Seconds()),
	})
	writeJSON(w, http.StatusOK, map[string]any{
		"csrf_token": session.CSRF,
		"version":    s.deps.Version,
		"commit":     s.deps.Commit,
		"demo":       s.deps.Demo,
		"settings":   settings,
		"platform":   map[string]string{"os": configOS(), "arch": configArch()},
		"capabilities": map[string]bool{
			"ai": s.deps.Store != nil, "telegram": true, "tracking": false,
			"smtp": true, "imap": true, "backup": true,
		},
	})
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	var body struct {
		TabID string `json:"tab_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if len(body.TabID) < 8 || len(body.TabID) > 80 {
		writeError(w, http.StatusBadRequest, "invalid_tab", "Некорректный идентификатор вкладки.")
		return
	}
	s.deps.Presence.Heartbeat(body.TabID)
	s.deps.Hub.Publish("presence", map[string]any{"tabs": s.deps.Presence.Count()})
	state := map[string]any{}
	if s.deps.Queue != nil {
		state = s.deps.Queue.State()
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "active_tabs": s.deps.Presence.Count(), "queue": state})
}

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "stream_unsupported", "SSE не поддерживается сервером.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := s.deps.Hub.Subscribe()
	defer s.deps.Hub.Unsubscribe(ch)
	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			_, _ = io.WriteString(w, ": keepalive\n\n")
			flusher.Flush()
		case e, ok := <-ch:
			if !ok {
				return
			}
			_, _ = io.WriteString(w, "event: "+e.Type+"\n")
			_, _ = io.WriteString(w, "data: "+string(encodeEvent(e))+"\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleShutdown(w http.ResponseWriter, r *http.Request) {
	if s.deps.Queue != nil {
		s.deps.Queue.Pause("Приложение завершает работу")
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	go func() {
		time.Sleep(250 * time.Millisecond)
		if s.deps.OnShutdown != nil {
			s.deps.OnShutdown()
		}
	}()
}

func (s *Server) handleSystemInfo(w http.ResponseWriter, r *http.Request) {
	info := map[string]any{
		"version": s.deps.Version, "commit": s.deps.Commit, "data_dir": s.deps.DataDir,
		"demo": s.deps.Demo, "uptime_seconds": int(time.Since(s.start).Seconds()),
		"tabs": s.deps.Presence.Count(), "sse_clients": s.deps.Hub.Count(),
		"os": configOS(), "arch": configArch(),
	}
	if s.deps.Queue != nil {
		info["queue"] = s.deps.Queue.State()
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleResumeSending(w http.ResponseWriter, r *http.Request) {
	if s.deps.Queue != nil {
		if err := s.deps.Queue.Resume(); err != nil {
			writeError(w, http.StatusConflict, "resume_failed", err.Error())
			return
		}
	} else {
		_ = s.deps.Store.SetSetting(r.Context(), "sending.paused_by_presence", "false")
	}
	s.deps.Hub.Publish("queue", map[string]any{"state": "resumed"})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handlePauseSending(w http.ResponseWriter, r *http.Request) {
	if s.deps.Queue != nil {
		s.deps.Queue.Pause("Пауза включена пользователем")
	}
	s.deps.Hub.Publish("queue", map[string]any{"state": "paused"})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOnboardingComplete(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Store.MarkOnboarding(r.Context(), true); err != nil {
		writeInternal(w, err)
		return
	}
	_ = s.deps.Store.SetSetting(r.Context(), "onboarding.step", "done")
	s.deps.Store.Audit(r.Context(), "onboarding.completed", "settings", 0, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleOnboardingReset(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Store.MarkOnboarding(r.Context(), false); err != nil {
		writeInternal(w, err)
		return
	}
	_ = s.deps.Store.SetSetting(r.Context(), "onboarding.step", "welcome")
	s.deps.Store.Audit(r.Context(), "onboarding.reset", "settings", 0, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.deps.Store.DB.Settings(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request) {
	var values map[string]string
	if err := decodeJSON(r, &values); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	allowed := []string{"profile.", "ui.", "limits.", "notifications.", "ai.", "security.", "backup.", "tracking.", "unsubscribe.", "onboarding.step"}
	for k := range values {
		ok := false
		for _, prefix := range allowed {
			if strings.HasPrefix(k, prefix) {
				ok = true
				break
			}
		}
		if !ok {
			writeError(w, http.StatusBadRequest, "setting_not_allowed", "Настройка не может быть изменена через этот endpoint: "+k)
			return
		}
		if (k == "unsubscribe.public_base_url" || k == "tracking.public_base_url") && strings.TrimSpace(values[k]) != "" {
			u, err := url.Parse(strings.TrimSpace(values[k]))
			if err != nil {
				writeError(w, http.StatusBadRequest, "invalid_public_url", "Некорректный публичный URL отписки.")
				return
			}
			loopback := u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost"
			if u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && loopback)) {
				writeError(w, http.StatusBadRequest, "invalid_public_url",
					"Публичный URL отписки должен быть HTTPS (HTTP разрешён только для loopback-тестов).")
				return
			}
			if u.RawQuery != "" || u.Fragment != "" {
				writeError(w, http.StatusBadRequest, "invalid_public_url", "Публичный URL не должен содержать query/fragment.")
				return
			}
			values[k] = strings.TrimRight(u.String(), "/")
		}
	}
	if err := s.deps.Store.DB.SetSettings(r.Context(), values); err != nil {
		writeInternal(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "settings.updated", "settings", 0, "{}")
	s.deps.Hub.Publish("settings", values)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAudit(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("page_size"))
	if page < 1 {
		page = 1
	}
	if size <= 0 || size > 200 {
		size = 50
	}
	rows, err := s.deps.Store.DB.QueryContext(r.Context(), `SELECT id,action,COALESCE(entity_type,''),COALESCE(entity_id,0),
		details_json,created_at FROM audit_log ORDER BY id DESC LIMIT ? OFFSET ?`, size, (page-1)*size)
	if err != nil {
		writeInternal(w, err)
		return
	}
	defer rows.Close()
	items := make([]store.AuditEntry, 0)
	for rows.Next() {
		var e store.AuditEntry
		if err := rows.Scan(&e.ID, &e.Action, &e.Entity, &e.EntityID, &e.Details, &e.CreatedAt); err != nil {
			writeInternal(w, err)
			return
		}
		items = append(items, e)
	}
	var total int
	_ = s.deps.Store.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM audit_log`).Scan(&total)
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "page": page, "page_size": size})
}

func (s *Server) handleOptions(w http.ResponseWriter, r *http.Request) {
	opts, err := s.deps.Store.ContactOptions(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	accounts, _ := s.deps.Store.EmailAccounts(r.Context())
	opts["accounts"] = accounts
	opts["templates"], _ = s.deps.Store.Templates(r.Context())
	opts["settings"], _ = s.deps.Store.DB.Settings(r.Context())
	writeJSON(w, http.StatusOK, opts)
}

func (s *Server) publicStatic(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/favicon.svg" || r.URL.Path == "/manifest.webmanifest" {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	}
	if strings.HasPrefix(r.URL.Path, "/assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	s.webFS.ServeHTTP(w, r)
}

func (s *Server) spa(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/launch" {
		s.handleLaunch(w, r)
		return
	}
	cookie, err := r.Cookie(security.SessionCookieName)
	if err != nil || cookie.Value == "" {
		s.renderSessionRequired(w)
		return
	}
	if _, ok := s.deps.Auth.Get(cookie.Value); !ok {
		s.renderSessionRequired(w)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.serveIndex(w, r)
}

func (s *Server) renderSessionRequired(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(w, `<!doctype html><html lang="ru"><head><meta charset="utf-8"><title>MailPilot</title>
<style>body{font-family:system-ui,sans-serif;background:#0b0d10;color:#e7e9ee;display:grid;place-items:center;min-height:100vh;margin:0}
main{max-width:500px;padding:32px;border:1px solid #2a2e37;border-radius:14px;background:#12151b}h1{font-size:19px;margin:0 0 10px}
p{color:#9aa1ad;line-height:1.6;margin:8px 0}</style></head><body><main>
<h1>Требуется запуск через MailPilot</h1>
<p>Это локальное приложение. Для доступа откройте его ярлыком или заново запустите <strong>MailPilot</strong>.</p>
<p>Прямой переход по адресу без одноразовой ссылки запуска заблокирован.</p>
</main></body></html>`)
}

func (s *Server) serveIndex(w http.ResponseWriter, r *http.Request) {
	b, err := web.ReadIndex()
	if err != nil {
		slog.Error("embedded frontend missing", "error", err)
		http.Error(w, "Frontend не собран. Выполните scripts/build.ps1.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(b)
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 8<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("пустое тело запроса")
		}
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{"error": message, "code": code})
}

func writeInternal(w http.ResponseWriter, err error) {
	slog.Error("api internal error", "error", err)
	writeError(w, http.StatusInternalServerError, "internal", "Внутренняя ошибка. Подробности записаны в журнал.")
}

func configOS() string   { return runtime.GOOS }
func configArch() string { return runtime.GOARCH }

var _ = context.Background
var _ = fmt.Sprintf
var _ = bytes.MinRead
var _ = strconv.Itoa
