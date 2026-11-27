package api

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

// TestLoadAnalytics100k is opt-in with MAILPILOT_LOAD_TEST=1.
func TestLoadAnalytics100k(t *testing.T) {
	if os.Getenv("MAILPILOT_LOAD_TEST") != "1" {
		t.Skip("set MAILPILOT_LOAD_TEST=1 to run the analytics load test")
	}
	count := 100000
	if raw := os.Getenv("MAILPILOT_LOAD_EVENTS"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			count = parsed
		}
	}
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
	st := store.New(db, vault, dirs.Root)
	account, err := st.CreateEmailAccount(ctx, store.EmailAccountInput{
		Email: "analytics@example.ru", DisplayName: "Analytics", Provider: "smtp", AuthType: "password",
		Secret: "secret", Username: "analytics@example.ru", SMTPHost: "127.0.0.1", SMTPPort: 2525,
		SMTPSecurity: "starttls", IMAPHost: "127.0.0.1", IMAPPort: 1993, IMAPSecurity: "tls",
		DailyLimit: 500, HourlyLimit: 100, WorkDays: []int{1, 2, 3, 4, 5, 6, 7},
		WorkStart: "00:00", WorkEnd: "23:59", Timezone: "UTC", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	campaign, err := st.CreateCampaign(ctx, store.CampaignInput{Name: "Analytics load", Timezone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	msgStmt, err := tx.PrepareContext(ctx, `INSERT INTO outbound_messages(
		idempotency_key,campaign_id,account_id,kind,to_email,from_email,subject,body_html,body_text,message_id,status,actual_at,scheduled_at)
		VALUES(?,?,?,'campaign',?,'analytics@example.ru','Analytics','<p>x</p>','x',?,'accepted',?,?)`)
	if err != nil {
		t.Fatal(err)
	}
	defer msgStmt.Close()
	eventStmt, err := tx.PrepareContext(ctx, `INSERT INTO tracking_events(message_id,event_type,created_at) VALUES(?,?,?)`)
	if err != nil {
		t.Fatal(err)
	}
	defer eventStmt.Close()
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	for i := 0; i < count; i++ {
		res, err := msgStmt.ExecContext(ctx, fmt.Sprintf("analytics-%d", i), campaign.ID, account.ID,
			fmt.Sprintf("analytics%06d@example.ru", i), fmt.Sprintf("<analytics-%d@mailpilot.local>", i), now, now)
		if err != nil {
			t.Fatal(err)
		}
		msgID, _ := res.LastInsertId()
		eventType := "open"
		if i%2 == 1 {
			eventType = "click"
		}
		if _, err := eventStmt.ExecContext(ctx, msgID, eventType, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	s := &Server{deps: Dependencies{Store: st}}
	req := httptest.NewRequest("GET", "/api/analytics?period=30d", nil)
	start := time.Now()
	data, err := s.analytics(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	duration := time.Since(start)
	if len(data.Campaigns) != 1 {
		t.Fatalf("expected one campaign, got %d", len(data.Campaigns))
	}
	c := data.Campaigns[0]
	if c.Sent != count || c.Opens+c.Clicks != count {
		t.Fatalf("unexpected analytics counts sent=%d opens=%d clicks=%d", c.Sent, c.Opens, c.Clicks)
	}
	runtime.GC()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	t.Logf("messages=%d events=%d analytics=%s sent=%d opens=%d clicks=%d heap_alloc_mb=%.1f sys_mb=%.1f",
		count, count, duration.Round(time.Millisecond), c.Sent, c.Opens, c.Clicks,
		float64(mem.Alloc)/1024/1024, float64(mem.Sys)/1024/1024)
	if os.Getenv("MAILPILOT_SOAK") == "1" {
		runtime.GC()
		runtime.ReadMemStats(&mem)
		before := mem.HeapAlloc
		soakStart := time.Now()
		for i := 0; i < 30; i++ {
			if _, err := s.analytics(ctx, req); err != nil {
				t.Fatal(err)
			}
		}
		runtime.GC()
		runtime.ReadMemStats(&mem)
		t.Logf("soak_queries=30 duration=%s heap_before_mb=%.1f heap_after_mb=%.1f",
			time.Since(soakStart).Round(time.Millisecond), float64(before)/1024/1024, float64(mem.HeapAlloc)/1024/1024)
	}
}
