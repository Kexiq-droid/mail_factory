package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/mailpilot-app/mailpilot/internal/oauth"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

type googleOAuthStart struct {
	Email         string `json:"email"`
	DisplayName   string `json:"display_name"`
	Signature     string `json:"signature"`
	DailyLimit    int    `json:"daily_limit"`
	HourlyLimit   int    `json:"hourly_limit"`
	WorkDays      []int  `json:"work_days"`
	WorkStart     string `json:"work_start"`
	WorkEnd       string `json:"work_end"`
	Timezone      string `json:"timezone"`
	WarmupEnabled bool   `json:"warmup_enabled"`
}

func (s *Server) handleGoogleOAuthConfig(w http.ResponseWriter, r *http.Request) {
	info, _, err := s.deps.Store.GoogleOAuthClient(r.Context())
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "redirect_uri": s.oauthRedirectURI(r)})
		return
	}
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured": true, "client_id": info.ClientID, "has_secret": info.HasSecret,
		"updated_at": info.UpdatedAt, "redirect_uri": s.oauthRedirectURI(r),
	})
}

func (s *Server) handleSaveGoogleOAuthConfig(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := s.deps.Store.SetGoogleOAuthClient(r.Context(), in.ClientID, in.ClientSecret); err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "oauth.google.configured", "oauth_client", 0, "{}")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "redirect_uri": s.oauthRedirectURI(r)})
}

func (s *Server) handleGoogleOAuthStart(w http.ResponseWriter, r *http.Request) {
	info, _, err := s.deps.Store.GoogleOAuthClient(r.Context())
	if err != nil {
		writeError(w, http.StatusConflict, "oauth_not_configured", "Сначала укажите Google OAuth Client ID и Client Secret.")
		return
	}
	var in googleOAuthStart
	if err := decodeJSON(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	email, err := store.NormalizeEmail(in.Email)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_email", "Укажите email Google-аккаунта.")
		return
	}
	in.Email = email
	if in.Timezone == "" {
		in.Timezone = "Europe/Moscow"
	}
	if in.WorkDays == nil {
		in.WorkDays = []int{1, 2, 3, 4, 5}
	}
	if in.DailyLimit == 0 {
		in.DailyLimit = 100
	}
	if in.HourlyLimit == 0 {
		in.HourlyLimit = 20
	}
	if in.WorkStart == "" {
		in.WorkStart = "09:00"
	}
	if in.WorkEnd == "" {
		in.WorkEnd = "18:00"
	}
	state, err := security.RandomToken(32)
	if err != nil {
		writeInternal(w, err)
		return
	}
	verifier, err := oauth.RandomVerifier()
	if err != nil {
		writeInternal(w, err)
		return
	}
	payload, _ := json.Marshal(in)
	redirectURI := s.oauthRedirectURI(r)
	if err := s.deps.Store.CreateOAuthState(r.Context(), state, verifier, redirectURI, string(payload)); err != nil {
		writeInternal(w, err)
		return
	}
	authURL := oauth.AuthURL(s.deps.Store.OAuthEndpoints, info.ClientID, redirectURI, state, verifier)
	writeJSON(w, http.StatusOK, map[string]any{"auth_url": authURL, "redirect_uri": redirectURI, "expires_in": 600})
}

func (s *Server) handleGoogleOAuthCallback(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(security.SessionCookieName)
	if err != nil {
		s.oauthCallbackError(w, r, "Сессия не найдена. Запустите MailPilot заново.")
		return
	}
	if _, ok := s.deps.Auth.Get(cookie.Value); !ok {
		s.oauthCallbackError(w, r, "Сессия истекла. Запустите MailPilot заново.")
		return
	}
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		s.oauthCallbackError(w, r, "Google вернул ошибку: "+errParam)
		return
	}
	code := r.URL.Query().Get("code")
	state := r.URL.Query().Get("state")
	if code == "" || state == "" {
		s.oauthCallbackError(w, r, "Google не вернул code/state.")
		return
	}
	verifier, redirectURI, payload, err := s.deps.Store.ConsumeOAuthState(r.Context(), state)
	if err != nil {
		s.oauthCallbackError(w, r, err.Error())
		return
	}
	info, clientSecret, err := s.deps.Store.GoogleOAuthClient(r.Context())
	if err != nil {
		s.oauthCallbackError(w, r, "OAuth-клиент не настроен.")
		return
	}
	token, err := oauth.Exchange(r.Context(), s.deps.Store.OAuthEndpoints, info.ClientID, clientSecret, code, verifier, redirectURI)
	if err != nil {
		s.oauthCallbackError(w, r, "Не удалось обменять код Google: "+err.Error())
		return
	}
	profile, err := oauth.FetchUserInfo(r.Context(), s.deps.Store.OAuthEndpoints, token.AccessToken)
	if err != nil {
		s.oauthCallbackError(w, r, "Не удалось получить профиль Google: "+err.Error())
		return
	}
	var start googleOAuthStart
	_ = json.Unmarshal([]byte(payload), &start)
	email, err := store.NormalizeEmail(profile.Email)
	if err != nil {
		s.oauthCallbackError(w, r, "Google вернул некорректный email.")
		return
	}
	start.Email = email
	if start.DisplayName == "" {
		start.DisplayName = profile.Name
	}
	if start.DisplayName == "" {
		start.DisplayName = email
	}
	input := store.EmailAccountInput{
		Email: email, DisplayName: start.DisplayName, Signature: start.Signature, Provider: "gmail",
		AuthType: "oauth_google", Username: email,
		SMTPHost: "smtp.gmail.com", SMTPPort: 587, SMTPSecurity: "starttls",
		IMAPHost: "imap.gmail.com", IMAPPort: 993, IMAPSecurity: "tls",
		DailyLimit: start.DailyLimit, HourlyLimit: start.HourlyLimit, WorkDays: start.WorkDays,
		WorkStart: start.WorkStart, WorkEnd: start.WorkEnd, Timezone: start.Timezone,
		Enabled: true, WarmupEnabled: start.WarmupEnabled,
	}
	var existingID int64
	_ = s.deps.Store.QueryRow(r.Context(), `SELECT id FROM email_accounts WHERE email=? COLLATE NOCASE`, email).Scan(&existingID)
	if token.RefreshToken == "" && existingID > 0 {
		if previous, loadErr := s.deps.Store.LoadOAuthToken(r.Context(), existingID); loadErr == nil {
			token.RefreshToken = previous.RefreshToken
		}
	}
	if token.RefreshToken == "" {
		s.oauthCallbackError(w, r, "Google не выдал refresh token. Отзовите доступ приложения в Google и повторите подключение.")
		return
	}
	tokenJSON, encodeErr := oauth.EncodeToken(*token)
	if encodeErr != nil {
		writeInternal(w, encodeErr)
		return
	}
	input.OAuthToken = tokenJSON
	if existingID > 0 {
		current, err := s.deps.Store.EmailAccount(r.Context(), existingID)
		if err != nil {
			s.oauthCallbackError(w, r, err.Error())
			return
		}
		input.Email = current.Email
		input.Username = email
		input.Signature = current.Signature
		input.Provider = "gmail"
		input.SMTPHost = current.SMTPHost
		input.SMTPPort = current.SMTPPort
		input.SMTPSecurity = current.SMTPSecurity
		input.IMAPHost = current.IMAPHost
		input.IMAPPort = current.IMAPPort
		input.IMAPSecurity = current.IMAPSecurity
		input.DailyLimit = current.DailyLimit
		input.HourlyLimit = current.HourlyLimit
		input.WorkDays = current.WorkDays
		input.WorkStart = current.WorkStart
		input.WorkEnd = current.WorkEnd
		input.Timezone = current.Timezone
		input.Enabled = current.Enabled
		input.WarmupEnabled = current.WarmupEnabled
		if _, err := s.deps.Store.UpdateEmailAccount(r.Context(), existingID, input); err != nil {
			s.oauthCallbackError(w, r, "Не удалось обновить OAuth-аккаунт: "+err.Error())
			return
		}
		_, _ = s.deps.Store.Exec(r.Context(), `UPDATE email_accounts SET status='unverified',last_error='OAuth подключён; выполните проверку SMTP/IMAP',updated_at=? WHERE id=?`, store.NowUTC(), existingID)
		s.deps.Store.Audit(r.Context(), "oauth.google.reconnected", "email_account", existingID, "{}")
	} else {
		account, err := s.deps.Store.CreateEmailAccount(r.Context(), input)
		if err != nil {
			s.oauthCallbackError(w, r, "Не удалось создать аккаунт: "+err.Error())
			return
		}
		existingID = account.ID
		s.deps.Store.Audit(r.Context(), "oauth.google.connected", "email_account", existingID, "{}")
	}
	s.deps.Hub.Publish("accounts", map[string]any{"action": "oauth_connected", "id": existingID})
	http.Redirect(w, r, "/accounts?oauth=success", http.StatusSeeOther)
}

func (s *Server) oauthCallbackError(w http.ResponseWriter, r *http.Request, message string) {
	http.Redirect(w, r, "/accounts?oauth=error&message="+url.QueryEscape(message), http.StatusSeeOther)
}

func (s *Server) oauthRedirectURI(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/oauth/google/callback"
}
