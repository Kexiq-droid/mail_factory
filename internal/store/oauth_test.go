package store

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/oauth"
	"github.com/mailpilot-app/mailpilot/internal/security"
)

func TestAccountSecretRefreshesExpiredGoogleToken(t *testing.T) {
	ctx := context.Background()
	dirs, err := config.EnsureDirs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	vault, err := security.NewVault(dirs.Root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(ctx, dirs.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := New(db, vault, dirs.Root)
	refreshes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		refreshes++
		_ = r.ParseForm()
		if r.Form.Get("refresh_token") != "refresh-old" {
			http.Error(w, "bad refresh token", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "access-new", "expires_in": 3600, "token_type": "Bearer"})
	}))
	defer server.Close()
	st.OAuthEndpoints = oauth.Endpoints{TokenURL: server.URL + "/token"}
	if err := st.SetGoogleOAuthClient(ctx, "client-id", "client-secret"); err != nil {
		t.Fatal(err)
	}
	expired, _ := oauth.EncodeToken(oauth.Token{
		AccessToken: "access-old", RefreshToken: "refresh-old",
		Expiry: time.Now().Add(-time.Hour).UTC(),
	})
	account, err := st.CreateEmailAccount(ctx, EmailAccountInput{
		Email: "oauth@example.ru", DisplayName: "OAuth", Provider: "gmail", AuthType: "oauth_google",
		OAuthToken: expired, Username: "oauth@example.ru", SMTPHost: "smtp.gmail.com", SMTPPort: 587,
		SMTPSecurity: "starttls", IMAPHost: "imap.gmail.com", IMAPPort: 993, IMAPSecurity: "tls",
		DailyLimit: 100, HourlyLimit: 20, WorkDays: []int{1, 2, 3, 4, 5}, WorkStart: "09:00",
		WorkEnd: "18:00", Timezone: "Europe/Moscow", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := st.AccountSecret(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if secret != "access-new" {
		t.Fatalf("unexpected access token %q", secret)
	}
	if refreshes != 1 {
		t.Fatalf("expected one refresh, got %d", refreshes)
	}
	token, err := st.LoadOAuthToken(ctx, account.ID)
	if err != nil {
		t.Fatal(err)
	}
	if token.AccessToken != "access-new" || token.RefreshToken != "refresh-old" {
		t.Fatalf("token was not persisted: %+v", token)
	}
	// A second call within the valid window must not refresh again.
	if _, err := st.AccountSecret(ctx, account.ID); err != nil {
		t.Fatal(err)
	}
	if refreshes != 1 {
		t.Fatalf("unexpected second refresh (%d)", refreshes)
	}
}

func TestOAuthStateIsOneTime(t *testing.T) {
	ctx := context.Background()
	dirs, err := config.EnsureDirs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	vault, err := security.NewVault(dirs.Root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(ctx, dirs.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := New(db, vault, dirs.Root)
	if err := st.CreateOAuthState(ctx, "state-1", "verifier", "http://127.0.0.1/cb", `{"email":"a@b.ru"}`); err != nil {
		t.Fatal(err)
	}
	verifier, redirect, payload, err := st.ConsumeOAuthState(ctx, "state-1")
	if err != nil {
		t.Fatal(err)
	}
	if verifier != "verifier" || redirect != "http://127.0.0.1/cb" || payload == "" {
		t.Fatalf("unexpected state data %q %q %q", verifier, redirect, payload)
	}
	if _, _, _, err := st.ConsumeOAuthState(ctx, "state-1"); err == nil {
		t.Fatal("OAuth state was reusable")
	}
}
