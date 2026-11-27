package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const GoogleMailScope = "openid email https://mail.google.com/"

type Endpoints struct {
	AuthURL     string
	TokenURL    string
	UserInfoURL string
}

var GoogleEndpoints = Endpoints{
	AuthURL:     "https://accounts.google.com/o/oauth2/v2/auth",
	TokenURL:    "https://oauth2.googleapis.com/token",
	UserInfoURL: "https://openidconnect.googleapis.com/v1/userinfo",
}

type Token struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token,omitempty"`
	TokenType    string    `json:"token_type,omitempty"`
	Scope        string    `json:"scope,omitempty"`
	Expiry       time.Time `json:"expiry"`
}

func (t Token) Expired(now time.Time, skew time.Duration) bool {
	if t.AccessToken == "" {
		return true
	}
	if t.Expiry.IsZero() {
		return false
	}
	return !t.Expiry.After(now.Add(skew))
}

type UserInfo struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	Picture       string `json:"picture"`
}

func RandomVerifier() (string, error) {
	b := make([]byte, 48)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func AuthURL(endpoints Endpoints, clientID, redirectURI, state, verifier string) string {
	values := url.Values{}
	values.Set("client_id", clientID)
	values.Set("redirect_uri", redirectURI)
	values.Set("response_type", "code")
	values.Set("scope", GoogleMailScope)
	values.Set("access_type", "offline")
	values.Set("prompt", "consent")
	values.Set("state", state)
	values.Set("code_challenge", Challenge(verifier))
	values.Set("code_challenge_method", "S256")
	return endpoints.AuthURL + "?" + values.Encode()
}

func Exchange(ctx context.Context, endpoints Endpoints, clientID, clientSecret, code, verifier, redirectURI string) (*Token, error) {
	values := url.Values{}
	values.Set("client_id", clientID)
	if clientSecret != "" {
		values.Set("client_secret", clientSecret)
	}
	values.Set("code", code)
	values.Set("code_verifier", verifier)
	values.Set("redirect_uri", redirectURI)
	values.Set("grant_type", "authorization_code")
	return tokenRequest(ctx, endpoints.TokenURL, values)
}

func Refresh(ctx context.Context, endpoints Endpoints, clientID, clientSecret, refreshToken string) (*Token, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return nil, errors.New("OAuth refresh token is missing; reconnect the account")
	}
	values := url.Values{}
	values.Set("client_id", clientID)
	if clientSecret != "" {
		values.Set("client_secret", clientSecret)
	}
	values.Set("refresh_token", refreshToken)
	values.Set("grant_type", "refresh_token")
	return tokenRequest(ctx, endpoints.TokenURL, values)
}

func tokenRequest(ctx context.Context, endpoint string, values url.Values) (*Token, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(values.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := (&http.Client{Timeout: 25 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("OAuth token endpoint returned %d: %s", resp.StatusCode, truncate(string(body), 600))
	}
	var raw struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		TokenType    string `json:"token_type"`
		Scope        string `json:"scope"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("invalid OAuth token response: %w", err)
	}
	if raw.AccessToken == "" {
		return nil, errors.New("OAuth token response did not contain an access token")
	}
	token := &Token{
		AccessToken: raw.AccessToken, RefreshToken: raw.RefreshToken, TokenType: raw.TokenType, Scope: raw.Scope,
		Expiry: time.Now().UTC().Add(time.Duration(raw.ExpiresIn) * time.Second),
	}
	if raw.ExpiresIn <= 0 {
		token.Expiry = time.Time{}
	}
	return token, nil
}

func FetchUserInfo(ctx context.Context, endpoints Endpoints, accessToken string) (*UserInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoints.UserInfoURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Google userinfo returned %d: %s", resp.StatusCode, truncate(string(body), 400))
	}
	var info UserInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("invalid Google userinfo: %w", err)
	}
	if info.Email == "" || !info.EmailVerified {
		return nil, errors.New("Google account email is missing or not verified")
	}
	return &info, nil
}

func EncodeToken(token Token) (string, error) {
	raw, err := json.Marshal(token)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func DecodeToken(value string) (*Token, error) {
	var token Token
	if err := json.Unmarshal([]byte(value), &token); err != nil {
		return nil, errors.New("invalid stored OAuth token bundle")
	}
	return &token, nil
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}
