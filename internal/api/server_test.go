package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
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
