package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/mailpilot-app/mailpilot/internal/security"
)

type TrackingToken struct {
	Token     string
	MessageID int64
	Kind      string
	TargetURL string
}

func (s *Store) TrackingBaseURL(ctx context.Context) string {
	value, _ := s.Setting(ctx, "tracking.public_base_url")
	return strings.TrimRight(strings.TrimSpace(value), "/")
}

func (s *Store) TrackingEnabled(ctx context.Context) bool {
	value, _ := s.Setting(ctx, "tracking.enabled")
	return value == "true"
}

func (s *Store) CreateTrackingToken(ctx context.Context, messageID int64, kind, targetURL string) (string, error) {
	token, err := security.RandomToken(24)
	if err != nil {
		return "", err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO tracking_tokens(token,message_id,kind,target_url) VALUES(?,?,?,?)`,
		token, messageID, kind, targetURL)
	return token, err
}

func (s *Store) TrackingToken(ctx context.Context, token string) (*TrackingToken, error) {
	var t TrackingToken
	err := s.DB.QueryRowContext(ctx, `SELECT token,message_id,kind,target_url FROM tracking_tokens WHERE token=?`, token).
		Scan(&t.Token, &t.MessageID, &t.Kind, &t.TargetURL)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (s *Store) RecordTrackingEvent(ctx context.Context, token string, bot bool) error {
	_, err := s.DB.ExecContext(ctx, `INSERT INTO tracking_events(message_id,event_type,is_probably_bot)
		SELECT message_id,kind,? FROM tracking_tokens WHERE token=?`, bot, token)
	return err
}

func (s *Store) UpdateOutboundBody(ctx context.Context, messageID int64, bodyHTML string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE outbound_messages SET body_html=?,updated_at=? WHERE id=?`,
		bodyHTML, NowUTC(), messageID)
	return err
}

type TrackingTotals struct {
	Opens, Clicks, BotOpens, BotClicks int
}

func (s *Store) TrackingTotals(ctx context.Context, from, to string) TrackingTotals {
	var out TrackingTotals
	_ = s.DB.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN event_type='open' AND is_probably_bot=0 THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN event_type='click' AND is_probably_bot=0 THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN event_type='open' AND is_probably_bot=1 THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN event_type='click' AND is_probably_bot=1 THEN 1 ELSE 0 END),0)
		FROM tracking_events WHERE created_at>=? AND created_at<?`, from, to).
		Scan(&out.Opens, &out.Clicks, &out.BotOpens, &out.BotClicks)
	return out
}
