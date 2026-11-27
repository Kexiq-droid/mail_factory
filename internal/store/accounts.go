package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

type EmailAccount struct {
	ID              int64  `json:"id"`
	Email           string `json:"email"`
	DisplayName     string `json:"display_name"`
	Signature       string `json:"signature"`
	Provider        string `json:"provider"`
	AuthType        string `json:"auth_type"`
	Username        string `json:"username"`
	SMTPHost        string `json:"smtp_host"`
	SMTPPort        int    `json:"smtp_port"`
	SMTPSecurity    string `json:"smtp_security"`
	IMAPHost        string `json:"imap_host"`
	IMAPPort        int    `json:"imap_port"`
	IMAPSecurity    string `json:"imap_security"`
	DailyLimit      int    `json:"daily_limit"`
	HourlyLimit     int    `json:"hourly_limit"`
	WorkDays        []int  `json:"work_days"`
	WorkStart       string `json:"work_start"`
	WorkEnd         string `json:"work_end"`
	Timezone        string `json:"timezone"`
	Status          string `json:"status"`
	PausedReason    string `json:"paused_reason"`
	Enabled         bool   `json:"enabled"`
	WarmupEnabled   bool   `json:"warmup_enabled"`
	WarmupStage     int    `json:"warmup_stage"`
	WarmupStartedAt string `json:"warmup_started_at"`
	LastSyncAt      string `json:"last_sync_at"`
	LastError       string `json:"last_error"`
	LastCheckedAt   string `json:"last_checked_at"`
	CreatedAt       string `json:"created_at"`
	UpdatedAt       string `json:"updated_at"`
	HasSecret       bool   `json:"has_secret"`
	HealthScore     *int   `json:"health_score"`
	HealthState     string `json:"health_state"`
	HealthFactors   string `json:"health_factors"`
	SentToday       int    `json:"sent_today"`
	SentThisHour    int    `json:"sent_this_hour"`
	InboundToday    int    `json:"inbound_today"`
}

type EmailAccountInput struct {
	Email         string `json:"email"`
	DisplayName   string `json:"display_name"`
	Signature     string `json:"signature"`
	Provider      string `json:"provider"`
	AuthType      string `json:"auth_type"`
	Username      string `json:"username"`
	Secret        string `json:"secret"`
	OAuthToken    string `json:"oauth_token"`
	SMTPHost      string `json:"smtp_host"`
	SMTPPort      int    `json:"smtp_port"`
	SMTPSecurity  string `json:"smtp_security"`
	IMAPHost      string `json:"imap_host"`
	IMAPPort      int    `json:"imap_port"`
	IMAPSecurity  string `json:"imap_security"`
	DailyLimit    int    `json:"daily_limit"`
	HourlyLimit   int    `json:"hourly_limit"`
	WorkDays      []int  `json:"work_days"`
	WorkStart     string `json:"work_start"`
	WorkEnd       string `json:"work_end"`
	Timezone      string `json:"timezone"`
	Enabled       bool   `json:"enabled"`
	WarmupEnabled bool   `json:"warmup_enabled"`
}

func providerDefaults(provider string) (smtpHost string, smtpPort int, smtpSec, imapHost string, imapPort int, imapSec string) {
	switch provider {
	case "gmail":
		return "smtp.gmail.com", 587, "starttls", "imap.gmail.com", 993, "tls"
	case "yandex":
		return "smtp.yandex.ru", 465, "tls", "imap.yandex.ru", 993, "tls"
	case "mailru":
		return "smtp.mail.ru", 465, "tls", "imap.mail.ru", 993, "tls"
	default:
		return "", 587, "starttls", "", 993, "tls"
	}
}

func scanAccount(scanner interface{ Scan(...any) error }) (EmailAccount, error) {
	var a EmailAccount
	var workDays string
	var hasSecret bool
	var score sql.NullInt64
	var state, factors sql.NullString
	err := scanner.Scan(&a.ID, &a.Email, &a.DisplayName, &a.Signature, &a.Provider, &a.AuthType, &a.Username,
		&a.SMTPHost, &a.SMTPPort, &a.SMTPSecurity, &a.IMAPHost, &a.IMAPPort, &a.IMAPSecurity,
		&a.DailyLimit, &a.HourlyLimit, &workDays, &a.WorkStart, &a.WorkEnd, &a.Timezone,
		&a.Status, &a.PausedReason, &a.Enabled, &a.WarmupEnabled, &a.WarmupStage, &a.WarmupStartedAt,
		&a.LastSyncAt, &a.LastError, &a.LastCheckedAt, &a.CreatedAt, &a.UpdatedAt, &hasSecret,
		&score, &state, &factors)
	if err != nil {
		return a, err
	}
	a.HasSecret = hasSecret
	_ = json.Unmarshal([]byte(workDays), &a.WorkDays)
	if len(a.WorkDays) == 0 {
		a.WorkDays = []int{1, 2, 3, 4, 5}
	}
	if score.Valid {
		v := int(score.Int64)
		a.HealthScore = &v
	}
	a.HealthState = nullString(state)
	if a.HealthState == "" {
		a.HealthState = "insufficient"
	}
	a.HealthFactors = nullString(factors)
	return a, nil
}

const accountSelect = `SELECT a.id,a.email,a.display_name,COALESCE(a.signature,''),a.provider,a.auth_type,
	COALESCE(a.username,''),COALESCE(a.smtp_host,''),a.smtp_port,a.smtp_security,COALESCE(a.imap_host,''),a.imap_port,a.imap_security,
	a.daily_limit,a.hourly_limit,a.work_days_json,a.work_start,a.work_end,a.timezone,a.status,COALESCE(a.paused_reason,''),
	a.enabled,a.warmup_enabled,a.warmup_stage,COALESCE(a.warmup_started_at,''),COALESCE(a.last_sync_at,''),
	COALESCE(a.last_error,''),COALESCE(a.last_checked_at,''),a.created_at,a.updated_at,
	CASE WHEN a.secret_ref IS NULL OR a.secret_ref='' THEN 0 ELSE 1 END,
	(SELECT score FROM account_health_snapshots h WHERE h.account_id=a.id ORDER BY h.id DESC LIMIT 1),
	(SELECT data_state FROM account_health_snapshots h WHERE h.account_id=a.id ORDER BY h.id DESC LIMIT 1),
	(SELECT factors_json FROM account_health_snapshots h WHERE h.account_id=a.id ORDER BY h.id DESC LIMIT 1)
	FROM email_accounts a`

func (s *Store) EmailAccounts(ctx context.Context) ([]EmailAccount, error) {
	rows, err := s.DB.QueryContext(ctx, accountSelect+` ORDER BY a.enabled DESC, a.email`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]EmailAccount, 0)
	now := time.Now()
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		a.SentToday, a.SentThisHour, a.InboundToday = s.accountUsage(ctx, a)
		out = append(out, a)
	}
	_ = now
	return out, rows.Err()
}

func (s *Store) accountUsage(ctx context.Context, a EmailAccount) (int, int, int) {
	loc, err := time.LoadLocation(a.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().In(loc)
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	hourStart := now.Truncate(time.Hour)
	var sentToday, sentHour, inbound int
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_messages WHERE account_id=? AND status='accepted'
		AND actual_at>=?`, a.ID, dayStart.UTC().Format(time.RFC3339Nano)).Scan(&sentToday)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_messages WHERE account_id=? AND status='accepted'
		AND actual_at>=?`, a.ID, hourStart.UTC().Format(time.RFC3339Nano)).Scan(&sentHour)
	_ = s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM inbound_messages WHERE account_id=? AND received_at>=?`,
		a.ID, dayStart.UTC().Format(time.RFC3339Nano)).Scan(&inbound)
	return sentToday, sentHour, inbound
}

func (s *Store) EmailAccount(ctx context.Context, id int64) (*EmailAccount, error) {
	a, err := scanAccount(s.DB.QueryRowContext(ctx, accountSelect+` WHERE a.id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	a.SentToday, a.SentThisHour, a.InboundToday = s.accountUsage(ctx, a)
	return &a, nil
}

func (s *Store) CreateEmailAccount(ctx context.Context, in EmailAccountInput) (*EmailAccount, error) {
	if in.Provider == "" {
		in.Provider = "smtp"
	}
	email, err := NormalizeEmail(in.Email)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
	}
	if in.AuthType == "" {
		in.AuthType = "password"
	}
	if in.AuthType == "password" && in.Secret == "" {
		return nil, fmt.Errorf("%w: пароль приложения обязателен", ErrInvalid)
	}
	if in.AuthType == "oauth_google" && in.OAuthToken == "" {
		return nil, fmt.Errorf("%w: OAuth refresh token обязателен", ErrInvalid)
	}
	defSMTPHost, defSMTPPort, defSMTPSec, defIMAPHost, defIMAPPort, defIMAPSec := providerDefaults(in.Provider)
	if in.SMTPHost == "" {
		in.SMTPHost = defSMTPHost
	}
	if in.SMTPPort == 0 {
		in.SMTPPort = defSMTPPort
	}
	if in.SMTPSecurity == "" {
		in.SMTPSecurity = defSMTPSec
	}
	if in.IMAPHost == "" {
		in.IMAPHost = defIMAPHost
	}
	if in.IMAPPort == 0 {
		in.IMAPPort = defIMAPPort
	}
	if in.IMAPSecurity == "" {
		in.IMAPSecurity = defIMAPSec
	}
	if err := validateAccountInput(&in); err != nil {
		return nil, err
	}
	if in.DisplayName == "" {
		in.DisplayName = email
	}
	if in.Username == "" {
		in.Username = email
	}
	if len(in.WorkDays) == 0 {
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
	if in.Timezone == "" {
		in.Timezone = "Europe/Moscow"
	}
	secret, err := s.Vault.Encrypt(in.Secret)
	if err != nil {
		return nil, err
	}
	if in.AuthType == "oauth_google" {
		secret, err = s.Vault.Encrypt(in.OAuthToken)
		if err != nil {
			return nil, err
		}
	}
	workDays, _ := json.Marshal(in.WorkDays)
	res, err := s.DB.ExecContext(ctx, `INSERT INTO email_accounts(email,display_name,signature,provider,auth_type,username,secret_ref,
		smtp_host,smtp_port,smtp_security,imap_host,imap_port,imap_security,daily_limit,hourly_limit,work_days_json,work_start,work_end,
		timezone,enabled,warmup_enabled,status)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,'unverified')`,
		email, CleanString(in.DisplayName, 160), CleanString(in.Signature, 5000), in.Provider, in.AuthType, in.Username, secret,
		in.SMTPHost, in.SMTPPort, in.SMTPSecurity, in.IMAPHost, in.IMAPPort, in.IMAPSecurity, in.DailyLimit, in.HourlyLimit,
		string(workDays), in.WorkStart, in.WorkEnd, in.Timezone, in.Enabled, in.WarmupEnabled)
	if err != nil {
		if isUniqueErr(err) {
			return nil, fmt.Errorf("%w: аккаунт с таким email уже подключён", ErrConflict)
		}
		return nil, err
	}
	id, _ := res.LastInsertId()
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO email_account_policies(account_id,max_daily,max_hourly) VALUES(?,?,?)`,
		id, in.DailyLimit, in.HourlyLimit)
	s.Audit(ctx, "account.created", "email_account", id, fmt.Sprintf(`{"email":%q,"provider":%q}`, email, in.Provider))
	return s.EmailAccount(ctx, id)
}

func validateAccountInput(in *EmailAccountInput) error {
	if in.SMTPHost == "" || in.SMTPPort <= 0 || in.SMTPPort > 65535 {
		return fmt.Errorf("%w: укажите SMTP-сервер и порт", ErrInvalid)
	}
	if in.IMAPHost == "" || in.IMAPPort <= 0 || in.IMAPPort > 65535 {
		return fmt.Errorf("%w: укажите IMAP-сервер и порт", ErrInvalid)
	}
	if in.SMTPSecurity != "starttls" && in.SMTPSecurity != "tls" {
		return fmt.Errorf("%w: SMTP без TLS запрещён", ErrInvalid)
	}
	if in.IMAPSecurity != "tls" && in.IMAPSecurity != "starttls" {
		return fmt.Errorf("%w: IMAP без TLS запрещён", ErrInvalid)
	}
	if in.SMTPPort == 587 && in.SMTPSecurity != "starttls" {
		return fmt.Errorf("%w: для порта 587 обязателен STARTTLS", ErrInvalid)
	}
	if in.DailyLimit < 0 || in.DailyLimit > 500 {
		return fmt.Errorf("%w: дневной лимит должен быть от 1 до 500", ErrInvalid)
	}
	if in.HourlyLimit < 0 || in.HourlyLimit > in.DailyLimit {
		return fmt.Errorf("%w: часовой лимит не может превышать дневной", ErrInvalid)
	}
	if in.WorkStart != "" && !validClock(in.WorkStart) {
		return fmt.Errorf("%w: некорректное время начала", ErrInvalid)
	}
	if in.WorkEnd != "" && !validClock(in.WorkEnd) {
		return fmt.Errorf("%w: некорректное время окончания", ErrInvalid)
	}
	if in.Timezone != "" {
		if _, err := time.LoadLocation(in.Timezone); err != nil {
			return fmt.Errorf("%w: неизвестный часовой пояс", ErrInvalid)
		}
	}
	if len(in.WorkDays) > 0 {
		for _, d := range in.WorkDays {
			if d < 1 || d > 7 {
				return fmt.Errorf("%w: день недели должен быть от 1 до 7", ErrInvalid)
			}
		}
	}
	return nil
}

func validClock(s string) bool {
	_, err := time.Parse("15:04", s)
	return err == nil
}

func (s *Store) UpdateEmailAccount(ctx context.Context, id int64, in EmailAccountInput) (*EmailAccount, error) {
	current, err := s.EmailAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	email := current.Email
	if in.Email != "" {
		email, err = NormalizeEmail(in.Email)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalid, err)
		}
	}
	if in.Provider == "" {
		in.Provider = current.Provider
	}
	if in.AuthType == "" {
		in.AuthType = current.AuthType
	}
	if in.SMTPHost == "" {
		in.SMTPHost = current.SMTPHost
	}
	if in.SMTPPort == 0 {
		in.SMTPPort = current.SMTPPort
	}
	if in.SMTPSecurity == "" {
		in.SMTPSecurity = current.SMTPSecurity
	}
	if in.IMAPHost == "" {
		in.IMAPHost = current.IMAPHost
	}
	if in.IMAPPort == 0 {
		in.IMAPPort = current.IMAPPort
	}
	if in.IMAPSecurity == "" {
		in.IMAPSecurity = current.IMAPSecurity
	}
	if in.Username == "" {
		in.Username = current.Username
	}
	if in.DailyLimit == 0 {
		in.DailyLimit = current.DailyLimit
	}
	if in.HourlyLimit == 0 {
		in.HourlyLimit = current.HourlyLimit
	}
	if in.WorkDays == nil {
		in.WorkDays = current.WorkDays
	}
	if in.WorkStart == "" {
		in.WorkStart = current.WorkStart
	}
	if in.WorkEnd == "" {
		in.WorkEnd = current.WorkEnd
	}
	if in.Timezone == "" {
		in.Timezone = current.Timezone
	}
	if in.DisplayName == "" {
		in.DisplayName = current.DisplayName
	}
	if err := validateAccountInput(&in); err != nil {
		return nil, err
	}
	workDays, _ := json.Marshal(in.WorkDays)
	var secretArg any
	if in.Secret != "" || in.OAuthToken != "" {
		value := in.Secret
		if in.AuthType == "oauth_google" && in.OAuthToken != "" {
			value = in.OAuthToken
		}
		enc, err := s.Vault.Encrypt(value)
		if err != nil {
			return nil, err
		}
		secretArg = enc
	}
	query := `UPDATE email_accounts SET email=?,display_name=?,signature=?,provider=?,auth_type=?,username=?,
		secret_ref=COALESCE(?,secret_ref),smtp_host=?,smtp_port=?,smtp_security=?,imap_host=?,imap_port=?,imap_security=?,
		daily_limit=?,hourly_limit=?,work_days_json=?,work_start=?,work_end=?,timezone=?,enabled=?,warmup_enabled=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`
	qargs := []any{email, CleanString(in.DisplayName, 160), CleanString(in.Signature, 5000), in.Provider, in.AuthType,
		in.Username, secretArg, in.SMTPHost, in.SMTPPort, in.SMTPSecurity, in.IMAPHost, in.IMAPPort, in.IMAPSecurity,
		in.DailyLimit, in.HourlyLimit, string(workDays), in.WorkStart, in.WorkEnd, in.Timezone, in.Enabled, in.WarmupEnabled, id}
	if _, err := s.DB.ExecContext(ctx, query, qargs...); err != nil {
		if isUniqueErr(err) {
			return nil, fmt.Errorf("%w: аккаунт с таким email уже подключён", ErrConflict)
		}
		return nil, err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE email_account_policies SET max_daily=?,max_hourly=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE account_id=?`, in.DailyLimit, in.HourlyLimit, id)
	s.Audit(ctx, "account.updated", "email_account", id, `{}`)
	return s.EmailAccount(ctx, id)
}

func (s *Store) AccountSecret(ctx context.Context, id int64) (string, error) {
	var authType string
	var enc string
	if err := s.DB.QueryRowContext(ctx, `SELECT auth_type,COALESCE(secret_ref,'') FROM email_accounts WHERE id=?`, id).
		Scan(&authType, &enc); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", err
	}
	if enc == "" {
		return "", fmt.Errorf("%w: у аккаунта нет сохранённого секрета", ErrInvalid)
	}
	if authType == "oauth_google" {
		return s.oauthAccessToken(ctx, id)
	}
	return s.Vault.Decrypt(enc)
}

func (s *Store) UpdateAccountCheck(ctx context.Context, id int64, ok bool, message string) error {
	status := "connected"
	if !ok {
		status = "error"
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE email_accounts SET status=?,last_error=?,last_checked_at=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, status, message, NowUTC(), id)
	if err == nil {
		s.Audit(ctx, "account.checked", "email_account", id, fmt.Sprintf(`{"ok":%v}`, ok))
	}
	return err
}

func (s *Store) SetAccountPaused(ctx context.Context, id int64, paused bool, reason string) error {
	status := "connected"
	if paused {
		status = "paused"
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE email_accounts SET status=?,paused_reason=?,enabled=?,
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now') WHERE id=?`, status, reason, !paused, id)
	return err
}

func (s *Store) DeleteEmailAccount(ctx context.Context, id int64) error {
	var used int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_messages WHERE account_id=?`, id).Scan(&used); err != nil {
		return err
	}
	if used > 0 {
		return fmt.Errorf("%w: аккаунт используется в истории отправлений; отключите его вместо удаления", ErrConflict)
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM email_accounts WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) AccountForSend(ctx context.Context, id int64) (*EmailAccount, string, error) {
	a, err := s.EmailAccount(ctx, id)
	if err != nil {
		return nil, "", err
	}
	secret, err := s.AccountSecret(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return a, secret, nil
}

func (s *Store) SaveHealthSnapshot(ctx context.Context, accountID int64, score *int, dataState string, factors string) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO account_health_snapshots(account_id,score,data_state,factors_json)
		VALUES(?,?,?,?)`, accountID, score, dataState, factors)
	return err
}

func (s *Store) LatestHealth(ctx context.Context, accountID int64) (*int, string, string, error) {
	var score sql.NullInt64
	var state, factors string
	err := s.DB.QueryRowContext(ctx, `SELECT score,data_state,factors_json FROM account_health_snapshots
		WHERE account_id=? ORDER BY id DESC LIMIT 1`, accountID).Scan(&score, &state, &factors)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "insufficient", "[]", nil
	}
	if err != nil {
		return nil, "", "", err
	}
	if score.Valid {
		v := int(score.Int64)
		return &v, state, factors, nil
	}
	return nil, state, factors, nil
}

func (s *Store) IncrementUsage(ctx context.Context, accountID int64, direction string) {
	day := time.Now().UTC().Format("2006-01-02")
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO account_usage_counters(account_id,day,direction,count)
		VALUES(?,?,?,1) ON CONFLICT(account_id,day,direction) DO UPDATE SET count=count+1`, accountID, day, direction)
	_, _ = s.DB.ExecContext(ctx, `INSERT INTO global_usage_counters(day,sent,received)
		VALUES(?,CASE WHEN ?='outbound' THEN 1 ELSE 0 END,CASE WHEN ?='inbound' THEN 1 ELSE 0 END)
		ON CONFLICT(day) DO UPDATE SET sent=sent+excluded.sent,received=received+excluded.received`,
		day, direction, direction)
}
