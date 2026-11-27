package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/oauth"
)

type OAuthClientInfo struct {
	Provider  string `json:"provider"`
	ClientID  string `json:"client_id"`
	HasSecret bool   `json:"has_secret"`
	UpdatedAt string `json:"updated_at"`
}

func (s *Store) SetGoogleOAuthClient(ctx context.Context, clientID, clientSecret string) error {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return fmt.Errorf("%w: client ID is required", ErrInvalid)
	}
	var secretRef any
	if clientSecret != "" {
		enc, err := s.Vault.Encrypt(clientSecret)
		if err != nil {
			return err
		}
		secretRef = enc
	}
	_, err := s.DB.ExecContext(ctx, `INSERT INTO oauth_clients(provider,client_id,client_secret_ref)
		VALUES('google',?,?)
		ON CONFLICT(provider) DO UPDATE SET client_id=excluded.client_id,
		client_secret_ref=COALESCE(excluded.client_secret_ref,oauth_clients.client_secret_ref),
		updated_at=strftime('%Y-%m-%dT%H:%M:%fZ','now')`, clientID, secretRef)
	return err
}

func (s *Store) GoogleOAuthClient(ctx context.Context) (*OAuthClientInfo, string, error) {
	var clientID string
	var secret sql.NullString
	var updated string
	err := s.DB.QueryRowContext(ctx, `SELECT client_id,client_secret_ref,updated_at FROM oauth_clients WHERE provider='google'`).
		Scan(&clientID, &secret, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", ErrNotFound
	}
	if err != nil {
		return nil, "", err
	}
	info := &OAuthClientInfo{Provider: "google", ClientID: clientID, HasSecret: secret.Valid && secret.String != "", UpdatedAt: updated}
	if !secret.Valid || secret.String == "" {
		return info, "", nil
	}
	decrypted, err := s.Vault.Decrypt(secret.String)
	if err != nil {
		return nil, "", err
	}
	return info, decrypted, nil
}

func (s *Store) CreateOAuthState(ctx context.Context, state, verifier, redirectURI, payload string) error {
	if state == "" || verifier == "" || redirectURI == "" {
		return fmt.Errorf("%w: incomplete OAuth state", ErrInvalid)
	}
	if payload == "" {
		payload = "{}"
	}
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM oauth_states WHERE expires_at < ?`, NowUTC())
	_, err := s.DB.ExecContext(ctx, `INSERT INTO oauth_states(state,provider,code_verifier,redirect_uri,payload_json,expires_at)
		VALUES(?, 'google', ?, ?, ?, ?)`, state, verifier, redirectURI, payload,
		time.Now().Add(10*time.Minute).UTC().Format("2006-01-02T15:04:05.000Z"))
	return err
}

func (s *Store) ConsumeOAuthState(ctx context.Context, state string) (verifier, redirectURI, payload string, err error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", "", "", err
	}
	defer func() { _ = tx.Rollback() }()
	var expires string
	err = tx.QueryRowContext(ctx, `SELECT code_verifier,redirect_uri,payload_json,expires_at FROM oauth_states WHERE state=? AND provider='google'`, state).
		Scan(&verifier, &redirectURI, &payload, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", fmt.Errorf("%w: unknown OAuth state", ErrInvalid)
	}
	if err != nil {
		return "", "", "", err
	}
	expiry, parseErr := time.Parse(time.RFC3339Nano, expires)
	if parseErr != nil || time.Now().After(expiry) {
		_, _ = tx.ExecContext(ctx, `DELETE FROM oauth_states WHERE state=?`, state)
		_ = tx.Commit()
		return "", "", "", fmt.Errorf("%w: OAuth state has expired", ErrInvalid)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM oauth_states WHERE state=?`, state); err != nil {
		return "", "", "", err
	}
	if err := tx.Commit(); err != nil {
		return "", "", "", err
	}
	return verifier, redirectURI, payload, nil
}

func (s *Store) SaveOAuthToken(ctx context.Context, accountID int64, token oauth.Token) error {
	encoded, err := oauth.EncodeToken(token)
	if err != nil {
		return err
	}
	enc, err := s.Vault.Encrypt(encoded)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE email_accounts SET secret_ref=?,auth_type='oauth_google',updated_at=? WHERE id=?`,
		enc, NowUTC(), accountID)
	return err
}

func (s *Store) LoadOAuthToken(ctx context.Context, accountID int64) (*oauth.Token, error) {
	var enc string
	if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(secret_ref,'') FROM email_accounts WHERE id=?`, accountID).Scan(&enc); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	if enc == "" {
		return nil, fmt.Errorf("%w: account has no OAuth token", ErrInvalid)
	}
	raw, err := s.Vault.Decrypt(enc)
	if err != nil {
		return nil, err
	}
	return oauth.DecodeToken(raw)
}

// oauthAccessToken returns a valid Google access token, refreshing it when
// necessary. The refresh token and client secret remain encrypted at rest.
func (s *Store) oauthAccessToken(ctx context.Context, accountID int64) (string, error) {
	s.oauthMu.Lock()
	defer s.oauthMu.Unlock()
	token, err := s.LoadOAuthToken(ctx, accountID)
	if err != nil {
		return "", err
	}
	if !token.Expired(time.Now().UTC(), 2*time.Minute) {
		return token.AccessToken, nil
	}
	info, clientSecret, err := s.GoogleOAuthClient(ctx)
	if err != nil {
		return "", fmt.Errorf("OAuth client is not configured: %w", err)
	}
	refreshed, err := oauth.Refresh(ctx, s.OAuthEndpoints, info.ClientID, clientSecret, token.RefreshToken)
	if err != nil {
		return "", err
	}
	if refreshed.RefreshToken == "" {
		refreshed.RefreshToken = token.RefreshToken
	}
	if refreshed.Scope == "" {
		refreshed.Scope = token.Scope
	}
	if err := s.SaveOAuthToken(ctx, accountID, *refreshed); err != nil {
		return "", err
	}
	return refreshed.AccessToken, nil
}
