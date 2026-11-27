package oauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestAuthURLUsesPKCES256(t *testing.T) {
	verifier, err := RandomVerifier()
	if err != nil {
		t.Fatal(err)
	}
	if len(verifier) < 40 {
		t.Fatalf("verifier too short: %d", len(verifier))
	}
	u, err := url.Parse(AuthURL(GoogleEndpoints, "client-id", "http://127.0.0.1:8080/oauth/google/callback", "state-1", verifier))
	if err != nil {
		t.Fatal(err)
	}
	values := u.Query()
	if values.Get("code_challenge_method") != "S256" || values.Get("code_challenge") != Challenge(verifier) {
		t.Fatal("PKCE S256 parameters are missing")
	}
	if values.Get("access_type") != "offline" || values.Get("prompt") != "consent" {
		t.Fatal("offline consent parameters are missing")
	}
	if !strings.Contains(values.Get("scope"), "https://mail.google.com/") {
		t.Fatalf("mail scope missing: %s", values.Get("scope"))
	}
}

func TestExchangeRefreshAndUserInfo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			if r.Form.Get("code_verifier") == "" && r.Form.Get("grant_type") == "authorization_code" {
				http.Error(w, "missing verifier", http.StatusBadRequest)
				return
			}
			if r.Form.Get("client_id") != "client" || r.Form.Get("client_secret") != "secret" {
				http.Error(w, "bad client", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "access-2", "refresh_token": "refresh-2", "token_type": "Bearer",
				"scope": "openid email", "expires_in": 3600,
			})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer access-2" {
				http.Error(w, "missing token", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"email": "user@example.com", "email_verified": true, "name": "User"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	endpoints := Endpoints{AuthURL: server.URL, TokenURL: server.URL + "/token", UserInfoURL: server.URL + "/userinfo"}
	token, err := Exchange(context.Background(), endpoints, "client", "secret", "code", "verifier", "http://127.0.0.1/cb")
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "access-2" || token.RefreshToken != "refresh-2" || token.Expiry.Before(time.Now()) {
		t.Fatalf("unexpected token %+v", token)
	}
	refreshed, err := Refresh(context.Background(), endpoints, "client", "secret", token.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if refreshed.AccessToken != "access-2" {
		t.Fatalf("unexpected refreshed token %+v", refreshed)
	}
	info, err := FetchUserInfo(context.Background(), endpoints, refreshed.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if info.Email != "user@example.com" || !info.EmailVerified {
		t.Fatalf("unexpected user info %+v", info)
	}
}

func TestDecodeTokenRejectsInvalid(t *testing.T) {
	if _, err := DecodeToken("not-json"); err == nil {
		t.Fatal("invalid token accepted")
	}
}
