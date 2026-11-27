package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/oauth"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func TestLaunchAuthCSRFAndHostProtection(t *testing.T) {
	dirs, err := config.EnsureDirs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	vault, err := security.NewVault(dirs.Root)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(context.Background(), dirs.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	st := store.New(db, vault, dirs.Root)
	auth, err := security.NewAuth()
	if err != nil {
		t.Fatal(err)
	}
	presence := security.NewPresence(time.Minute)
	hub := NewHub()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host := ln.Addr().String()
	server, err := New(Dependencies{
		Store: st, Auth: auth, Presence: presence, Hub: hub, DataDir: dirs.Root, Dirs: dirs,
		Host: host, Version: "test", Commit: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := &httptest.Server{Listener: ln, Config: &http.Server{Handler: server.Handler()}}
	httpServer.Start()
	defer httpServer.Close()

	jar, _ := cookiejar.New(nil)
	client := &http.Client{
		Jar: jar,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	base := "http://" + host
	resp, err := client.Get(base + "/launch?token=" + auth.LaunchToken())
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("launch status = %d", resp.StatusCode)
	}
	resp.Body.Close()
	// One-time token cannot be consumed twice.
	resp, err = client.Get(base + "/launch?token=" + auth.LaunchToken())
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("reused launch status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	bootstrap := doJSON(t, client, base+"/api/bootstrap", http.MethodGet, nil, "")
	if bootstrap.StatusCode != http.StatusOK {
		t.Fatalf("bootstrap status = %d", bootstrap.StatusCode)
	}
	var boot struct {
		CSRF string `json:"csrf_token"`
	}
	decodeResponse(t, bootstrap, &boot)
	if boot.CSRF == "" {
		t.Fatal("csrf token is empty")
	}

	// Missing CSRF is rejected.
	body := []byte(`{"email":"client@example.ru","permission_status":"unknown"}`)
	resp = doJSON(t, client, base+"/api/contacts", http.MethodPost, body, "")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("missing csrf status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	resp = doJSON(t, client, base+"/api/contacts", http.MethodPost, body, boot.CSRF)
	if resp.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("create contact status = %d body=%s", resp.StatusCode, data)
	}
	var contact store.Contact
	decodeResponse(t, resp, &contact)
	if contact.ID == 0 || contact.Email != "client@example.ru" {
		t.Fatalf("unexpected contact %+v", contact)
	}

	// A hostile Origin is rejected.
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, base+"/api/contacts", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", boot.CSRF)
	req.Header.Set("Origin", "https://evil.example")
	resp2, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp2.StatusCode != http.StatusForbidden {
		t.Fatalf("evil origin status = %d", resp2.StatusCode)
	}
	resp2.Body.Close()

	// A DNS-rebinding style Host header is rejected.
	req, _ = http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/api/health", nil)
	req.Host = "evil.example"
	resp3, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp3.StatusCode != http.StatusForbidden {
		t.Fatalf("evil host status = %d", resp3.StatusCode)
	}
	resp3.Body.Close()

	// Google OAuth: configure a client, start a flow and complete it against a
	// local fake token/userinfo endpoint.
	fakeGoogle := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_ = r.ParseForm()
			if r.Form.Get("code") != "oauth-code" || r.Form.Get("code_verifier") == "" {
				http.Error(w, "bad code", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"access_token": "google-access", "refresh_token": "google-refresh",
				"token_type": "Bearer", "expires_in": 3600, "scope": oauth.GoogleMailScope,
			})
		case "/userinfo":
			if r.Header.Get("Authorization") != "Bearer google-access" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"email": "google-user@example.ru", "email_verified": true, "name": "Google User",
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer fakeGoogle.Close()
	st.OAuthEndpoints = oauth.Endpoints{
		AuthURL: fakeGoogle.URL + "/auth", TokenURL: fakeGoogle.URL + "/token", UserInfoURL: fakeGoogle.URL + "/userinfo",
	}
	resp = doJSON(t, client, base+"/api/oauth/google/config", http.MethodPut, []byte(`{"client_id":"client-id","client_secret":"client-secret"}`), boot.CSRF)
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("save OAuth config status = %d body=%s", resp.StatusCode, data)
	}
	resp.Body.Close()
	resp = doJSON(t, client, base+"/api/oauth/google/start", http.MethodPost, []byte(`{"email":"google-user@example.ru","display_name":"Google User","timezone":"Europe/Moscow"}`), boot.CSRF)
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("start OAuth status = %d body=%s", resp.StatusCode, data)
	}
	var start struct {
		AuthURL string `json:"auth_url"`
	}
	decodeResponse(t, resp, &start)
	parsed, err := url.Parse(start.AuthURL)
	if err != nil {
		t.Fatal(err)
	}
	state := parsed.Query().Get("state")
	if state == "" || parsed.Query().Get("code_challenge") == "" {
		t.Fatalf("OAuth start URL missing PKCE/state: %s", start.AuthURL)
	}
	callback := base + "/oauth/google/callback?code=oauth-code&state=" + url.QueryEscape(state)
	resp, err = client.Get(callback)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSeeOther {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("OAuth callback status = %d body=%s", resp.StatusCode, data)
	}
	if location := resp.Header.Get("Location"); location != "/accounts?oauth=success" {
		t.Fatalf("OAuth callback location = %q", location)
	}
	resp.Body.Close()
	accountsResp := doJSON(t, client, base+"/api/accounts", http.MethodGet, nil, "")
	if accountsResp.StatusCode != http.StatusOK {
		t.Fatalf("accounts status = %d", accountsResp.StatusCode)
	}
	var accounts []store.EmailAccount
	decodeResponse(t, accountsResp, &accounts)
	found := false
	for _, account := range accounts {
		if account.Email == "google-user@example.ru" && account.AuthType == "oauth_google" {
			found = true
		}
	}
	if !found {
		t.Fatalf("OAuth account was not created: %+v", accounts)
	}

	// Template attachment upload, list, blocked executable and delete.
	resp = doJSON(t, client, base+"/api/templates", http.MethodPost, []byte(`{"name":"Attachment test","subject":"Hi","body_html":"<p>Hi</p>","body_text":"Hi","format":"multipart"}`), boot.CSRF)
	if resp.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("create template status = %d body=%s", resp.StatusCode, data)
	}
	var template store.Template
	decodeResponse(t, resp, &template)
	upload := func(filename string) *http.Response {
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write([]byte("attachment body"))
		_ = writer.Close()
		req, err := http.NewRequest(http.MethodPost, base+"/api/templates/"+strconv.FormatInt(template.ID, 10)+"/attachments", &body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("X-CSRF-Token", boot.CSRF)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	resp = upload("report.pdf")
	if resp.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("upload attachment status = %d body=%s", resp.StatusCode, data)
	}
	var attachment store.TemplateAttachment
	decodeResponse(t, resp, &attachment)
	if attachment.Filename != "report.pdf" || attachment.Size != 15 {
		t.Fatalf("unexpected attachment %+v", attachment)
	}
	resp = doJSON(t, client, base+"/api/templates/"+strconv.FormatInt(template.ID, 10)+"/attachments", http.MethodGet, nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list attachments status = %d", resp.StatusCode)
	}
	var attachments []store.TemplateAttachment
	decodeResponse(t, resp, &attachments)
	if len(attachments) != 1 {
		t.Fatalf("expected one attachment, got %+v", attachments)
	}
	resp = doJSON(t, client, base+"/api/attachments/library", http.MethodGet, nil, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("attachment library status = %d", resp.StatusCode)
	}
	var library []store.AttachmentLibraryItem
	decodeResponse(t, resp, &library)
	if len(library) != 1 || library[0].TemplateName != "Attachment test" {
		t.Fatalf("unexpected attachment library %+v", library)
	}
	token, err := st.CreateUnsubscribeToken(context.Background(), "client@example.ru", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err = client.Get(base + "/u/" + token)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unsubscribe page status = %d", resp.StatusCode)
	}
	pageBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(pageBody), "Отписаться") {
		t.Fatalf("unsubscribe page did not contain form: %s", pageBody)
	}
	resp, err = client.PostForm(base+"/u/"+token, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("unsubscribe POST status = %d", resp.StatusCode)
	}
	resp.Body.Close()
	var suppressed int
	if err := st.QueryRow(context.Background(), `SELECT COUNT(*) FROM suppression_list WHERE kind='email' AND value=?`, "client@example.ru").Scan(&suppressed); err != nil {
		t.Fatal(err)
	}
	if suppressed != 1 {
		t.Fatalf("unsubscribe did not add suppression (%d)", suppressed)
	}
	var accountID int64
	if err := st.QueryRow(context.Background(), `SELECT id FROM email_accounts LIMIT 1`).Scan(&accountID); err != nil {
		t.Fatal(err)
	}
	messageID, _, err := st.EnqueueOutbound(context.Background(), store.EnqueueMessage{
		IdempotencyKey: "tracking-test", AccountID: accountID, Kind: "campaign",
		ToEmail: "client@example.ru", FromEmail: "sender@example.ru", Subject: "Tracking",
		BodyHTML: `<p><a href="https://example.com/page">link</a></p>`,
	})
	if err != nil {
		t.Fatal(err)
	}
	openToken, err := st.CreateTrackingToken(context.Background(), messageID, "open", "")
	if err != nil {
		t.Fatal(err)
	}
	clickToken, err := st.CreateTrackingToken(context.Background(), messageID, "click", "https://example.com/page")
	if err != nil {
		t.Fatal(err)
	}
	resp, err = client.Get(base + "/t/o/" + openToken)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/gif") {
		t.Fatalf("tracking pixel status=%d type=%s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	resp.Body.Close()
	resp, err = client.Get(base + "/t/c/" + clickToken)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "https://example.com/page" {
		t.Fatalf("tracking redirect status=%d location=%s", resp.StatusCode, resp.Header.Get("Location"))
	}
	resp.Body.Close()
	var tracked int
	if err := st.QueryRow(context.Background(), `SELECT COUNT(*) FROM tracking_events WHERE message_id=?`, messageID).Scan(&tracked); err != nil {
		t.Fatal(err)
	}
	if tracked != 2 {
		t.Fatalf("expected two tracking events, got %d", tracked)
	}
	var composeBody bytes.Buffer
	composeWriter := multipart.NewWriter(&composeBody)
	composePart, _ := composeWriter.CreateFormFile("file", "note.txt")
	_, _ = composePart.Write([]byte("compose attachment"))
	_ = composeWriter.Close()
	composeReq, _ := http.NewRequest(http.MethodPost, base+"/api/mail/attachments", &composeBody)
	composeReq.Header.Set("Content-Type", composeWriter.FormDataContentType())
	composeReq.Header.Set("X-CSRF-Token", boot.CSRF)
	resp, err = client.Do(composeReq)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("compose upload status = %d body=%s", resp.StatusCode, data)
	}
	var composeAttachment store.ComposeAttachment
	decodeResponse(t, resp, &composeAttachment)
	if composeAttachment.Filename != "note.txt" {
		t.Fatalf("unexpected compose attachment %+v", composeAttachment)
	}
	resp = doJSON(t, client, base+"/api/mail/attachments/"+strconv.FormatInt(composeAttachment.ID, 10), http.MethodDelete, nil, boot.CSRF)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("compose delete status = %d", resp.StatusCode)
	}
	resp.Body.Close()
	resp = upload("payload.exe")
	if resp.StatusCode != http.StatusUnprocessableEntity {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("executable upload status = %d body=%s", resp.StatusCode, data)
	}
	resp.Body.Close()
	resp = doJSON(t, client, base+"/api/templates/"+strconv.FormatInt(template.ID, 10)+"/attachments/"+strconv.FormatInt(attachment.ID, 10), http.MethodDelete, nil, boot.CSRF)
	if resp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(resp.Body)
		t.Fatalf("delete attachment status = %d body=%s", resp.StatusCode, data)
	}
	resp.Body.Close()
	analyticsResp := doJSON(t, client, base+"/api/analytics?period=30d", http.MethodGet, nil, "")
	if analyticsResp.StatusCode != http.StatusOK {
		data, _ := io.ReadAll(analyticsResp.Body)
		t.Fatalf("analytics status = %d body=%s", analyticsResp.StatusCode, data)
	}
	analyticsResp.Body.Close()
}

func doJSON(t *testing.T, client *http.Client, url, method string, body []byte, csrf string) *http.Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if csrf != "" {
		req.Header.Set("X-CSRF-Token", csrf)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func decodeResponse(t *testing.T, resp *http.Response, dst any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(dst); err != nil {
		t.Fatal(err)
	}
}
