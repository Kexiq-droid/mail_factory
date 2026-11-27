package notify

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/mailer"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

type Channel struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	ConfigJSON    string `json:"config_json"`
	Enabled       bool   `json:"enabled"`
	EventsJSON    string `json:"events_json"`
	LastCheckedAt string `json:"last_checked_at"`
	LastError     string `json:"last_error"`
	HasSecret     bool   `json:"has_secret"`
}

type Service struct {
	store *store.Store
}

func New(st *store.Store) *Service { return &Service{store: st} }

func (s *Service) Channels(ctx context.Context) ([]Channel, error) {
	rows, err := s.store.DB.QueryContext(ctx, `SELECT id,kind,name,config_json,enabled,events_json,
		COALESCE(last_checked_at,''),COALESCE(last_error,''),
		CASE WHEN secret_ref IS NULL OR secret_ref='' THEN 0 ELSE 1 END
		FROM notification_channels ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Channel{}
	for rows.Next() {
		var c Channel
		if err := rows.Scan(&c.ID, &c.Kind, &c.Name, &c.ConfigJSON, &c.Enabled, &c.EventsJSON, &c.LastCheckedAt, &c.LastError, &c.HasSecret); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) UpsertTelegram(ctx context.Context, name, token, chatID string, events []string) (*Channel, error) {
	if strings.TrimSpace(token) == "" || strings.TrimSpace(chatID) == "" {
		return nil, errors.New("bot token and chat id are required")
	}
	if err := telegramGetMe(ctx, token); err != nil {
		return nil, err
	}
	enc, err := s.store.Vault.Encrypt(token)
	if err != nil {
		return nil, err
	}
	config, _ := json.Marshal(map[string]string{"chat_id": chatID})
	eventsJSON, _ := json.Marshal(events)
	if name == "" {
		name = "Telegram"
	}
	_, err = s.store.DB.ExecContext(ctx, `INSERT INTO notification_channels(kind,name,config_json,secret_ref,enabled,events_json,last_checked_at,last_error)
		VALUES('telegram',?,?,?,1,?,?,'')`, name, string(config), enc, string(eventsJSON), store.NowUTC())
	if err != nil {
		return nil, err
	}
	channels, _ := s.Channels(ctx)
	for _, channel := range channels {
		if channel.Kind == "telegram" {
			return &channel, nil
		}
	}
	return nil, errors.New("channel not created")
}

func (s *Service) UpsertEmail(ctx context.Context, name string, accountID int64, to string, events []string) (*Channel, error) {
	to = strings.ToLower(strings.TrimSpace(to))
	if !strings.Contains(to, "@") {
		return nil, errors.New("valid recipient email is required")
	}
	if _, err := s.store.EmailAccount(ctx, accountID); err != nil {
		return nil, err
	}
	config, _ := json.Marshal(map[string]any{"account_id": accountID, "to": to})
	eventsJSON, _ := json.Marshal(events)
	if name == "" {
		name = "Email"
	}
	_, err := s.store.DB.ExecContext(ctx, `INSERT INTO notification_channels(kind,name,config_json,enabled,events_json,last_checked_at,last_error)
		VALUES('email',?,?,1,?,?,'')`, name, string(config), string(eventsJSON), store.NowUTC())
	if err != nil {
		return nil, err
	}
	channels, _ := s.Channels(ctx)
	for _, channel := range channels {
		if channel.Kind == "email" {
			return &channel, nil
		}
	}
	return nil, errors.New("channel not created")
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	_, err := s.store.DB.ExecContext(ctx, `DELETE FROM notification_channels WHERE id=?`, id)
	return err
}

func (s *Service) Test(ctx context.Context, id int64) error {
	var kind, configJSON, secret string
	err := s.store.DB.QueryRowContext(ctx, `SELECT kind,config_json,secret_ref FROM notification_channels WHERE id=?`, id).Scan(&kind, &configJSON, &secret)
	if err != nil {
		return err
	}
	switch kind {
	case "telegram":
		token, err := s.store.Vault.Decrypt(secret)
		if err != nil {
			return err
		}
		var cfg struct {
			ChatID string `json:"chat_id"`
		}
		_ = json.Unmarshal([]byte(configJSON), &cfg)
		err = telegramSend(ctx, token, cfg.ChatID, "MailPilot: проверка уведомлений.\nКанал Telegram работает.")
		if err != nil {
			return err
		}
		_, _ = s.store.DB.ExecContext(ctx, `UPDATE notification_channels SET last_checked_at=?,last_error='' WHERE id=?`, store.NowUTC(), id)
		return nil
	case "email":
		var cfg struct {
			AccountID int64  `json:"account_id"`
			To        string `json:"to"`
		}
		_ = json.Unmarshal([]byte(configJSON), &cfg)
		account, password, err := s.store.AccountForSend(ctx, cfg.AccountID)
		if err != nil {
			return err
		}
		if account.AuthType == "oauth_google" {
			return errors.New("OAuth email notifications are not configured")
		}
		result := mailer.Account{Email: account.Email, DisplayName: account.DisplayName, Username: account.Username,
			Password: password, AuthType: account.AuthType, SMTPHost: account.SMTPHost, SMTPPort: account.SMTPPort,
			Security: account.SMTPSecurity, Timeout: 25 * time.Second}.Send(ctx, mailer.Message{
			From: account.Email, FromName: account.DisplayName, To: cfg.To, Subject: "MailPilot: проверка уведомлений",
			Text: "Канал email-уведомлений работает.", HTML: "<p>Канал email-уведомлений работает.</p>",
			MessageID: fmt.Sprintf("<notify-test-%d@mailpilot.local>", time.Now().UnixNano()),
		})
		if result.Err != nil {
			return result.Err
		}
		s.store.IncrementUsage(ctx, cfg.AccountID, "outbound")
		_, _ = s.store.DB.ExecContext(ctx, `UPDATE notification_channels SET last_checked_at=?,last_error='' WHERE id=?`, store.NowUTC(), id)
		return nil
	default:
		return errors.New("unsupported notification channel")
	}
}

// Run dispatches new in-app notifications to configured channels. It only
// sends titles and short summaries, never full email bodies or secrets.
func (s *Service) Run(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.dispatch(ctx)
		}
	}
}

func (s *Service) dispatch(ctx context.Context) {
	channels, err := s.Channels(ctx)
	if err != nil {
		return
	}
	for _, channel := range channels {
		if !channel.Enabled {
			continue
		}
		if channel.Kind == "telegram" && !channel.HasSecret {
			continue
		}
		var events []string
		_ = json.Unmarshal([]byte(channel.EventsJSON), &events)
		rows, err := s.store.DB.QueryContext(ctx, `SELECT n.id,n.type,n.title,COALESCE(n.body,'')
			FROM notifications n
			WHERE n.created_at>=? AND NOT EXISTS(SELECT 1 FROM notification_attempts a WHERE a.notification_id=n.id AND a.channel_id=? AND a.status IN ('sent','skipped'))
			AND (SELECT COUNT(*) FROM notification_attempts a WHERE a.notification_id=n.id AND a.channel_id=?) < 4
			ORDER BY n.id LIMIT 20`, time.Now().AddDate(0, 0, -7).UTC().Format(time.RFC3339Nano), channel.ID, channel.ID)
		if err != nil {
			continue
		}
		type pending struct {
			id    int64
			typ   string
			title string
			body  string
		}
		items := []pending{}
		for rows.Next() {
			var item pending
			if rows.Scan(&item.id, &item.typ, &item.title, &item.body) == nil {
				items = append(items, item)
			}
		}
		_ = rows.Close()
		for _, item := range items {
			if len(events) > 0 && !contains(events, item.typ) {
				_, _ = s.store.DB.ExecContext(ctx, `INSERT INTO notification_attempts(notification_id,channel_id,status,attempts) VALUES(?,?,'skipped',0)`, item.id, channel.ID)
				continue
			}
			if err := s.send(ctx, channel, item.title, truncate(item.body, 300)); err != nil {
				_, _ = s.store.DB.ExecContext(ctx, `INSERT INTO notification_attempts(notification_id,channel_id,status,attempts,error) VALUES(?,?,'failed',1,?)`, item.id, channel.ID, err.Error())
				_, _ = s.store.DB.ExecContext(ctx, `UPDATE notification_channels SET last_error=? WHERE id=?`, err.Error(), channel.ID)
				slog.Warn("notification delivery failed", "channel", channel.ID, "error", err)
				continue
			}
			_, _ = s.store.DB.ExecContext(ctx, `INSERT INTO notification_attempts(notification_id,channel_id,status,attempts) VALUES(?,?,'sent',1)`, item.id, channel.ID)
			_, _ = s.store.DB.ExecContext(ctx, `UPDATE notification_channels SET last_error='' WHERE id=?`, channel.ID)
		}
	}
}

func (s *Service) send(ctx context.Context, channel Channel, title, body string) error {
	switch channel.Kind {
	case "telegram":
		token, err := s.store.Vault.Decrypt(secretOf(ctx, s.store, channel.ID))
		if err != nil {
			return err
		}
		var cfg struct {
			ChatID string `json:"chat_id"`
		}
		_ = json.Unmarshal([]byte(channel.ConfigJSON), &cfg)
		return telegramSend(ctx, token, cfg.ChatID, title+"\n"+body)
	case "email":
		var cfg struct {
			AccountID int64  `json:"account_id"`
			To        string `json:"to"`
		}
		_ = json.Unmarshal([]byte(channel.ConfigJSON), &cfg)
		account, password, err := s.store.AccountForSend(ctx, cfg.AccountID)
		if err != nil {
			return err
		}
		if account.AuthType == "oauth_google" {
			return errors.New("OAuth email channel unsupported")
		}
		result := mailer.Account{Email: account.Email, DisplayName: account.DisplayName, Username: account.Username,
			Password: password, AuthType: account.AuthType, SMTPHost: account.SMTPHost, SMTPPort: account.SMTPPort,
			Security: account.SMTPSecurity, Timeout: 25 * time.Second}.Send(ctx, mailer.Message{
			From: account.Email, FromName: account.DisplayName, To: cfg.To, Subject: "MailPilot: " + title,
			Text: body, HTML: "<p>" + htmlEscape(body) + "</p>",
			MessageID: fmt.Sprintf("<notify-%d@mailpilot.local>", time.Now().UnixNano()),
		})
		if result.Err != nil {
			return result.Err
		}
		s.store.IncrementUsage(ctx, cfg.AccountID, "outbound")
		return nil
	}
	return errors.New("unsupported channel")
}

func secretOf(ctx context.Context, st *store.Store, channelID int64) string {
	var secret string
	_ = st.DB.QueryRowContext(ctx, `SELECT COALESCE(secret_ref,'') FROM notification_channels WHERE id=?`, channelID).Scan(&secret)
	return secret
}

func telegramGetMe(ctx context.Context, token string) error {
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := telegramCall(ctx, token, "getMe", map[string]any{}, &result); err != nil {
		return err
	}
	if !result.OK {
		return errors.New(result.Description)
	}
	return nil
}

func telegramSend(ctx context.Context, token, chatID, text string) error {
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	err := telegramCall(ctx, token, "sendMessage", map[string]any{
		"chat_id": chatID, "text": text, "disable_web_page_preview": true,
	}, &result)
	if err != nil {
		return err
	}
	if !result.OK {
		return errors.New(result.Description)
	}
	return nil
}

func telegramCall(ctx context.Context, token, method string, payload map[string]any, out any) error {
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.telegram.org/bot"+token+"/"+method, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("telegram returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, out)
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

func contains(items []string, value string) bool {
	for _, item := range items {
		if item == value {
			return true
		}
	}
	return false
}

func htmlEscape(value string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\"", "&quot;")
	return replacer.Replace(value)
}

var _ = sql.ErrNoRows
var _ = strconv.Itoa
