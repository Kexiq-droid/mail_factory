package store

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/security"
)

// TestLoad100kEvents is opt-in with MAILPILOT_LOAD_TEST=1. It measures a
// 100,000-message / 100,000-event dataset in a temporary database.
func TestLoad100kEvents(t *testing.T) {
	if os.Getenv("MAILPILOT_LOAD_TEST") != "1" {
		t.Skip("set MAILPILOT_LOAD_TEST=1 to run the 100k event load test")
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
	st := New(db, vault, dirs.Root)
	account, err := st.CreateEmailAccount(ctx, EmailAccountInput{
		Email: "load@example.ru", DisplayName: "Load", Provider: "smtp", AuthType: "password",
		Secret: "secret", Username: "load@example.ru", SMTPHost: "127.0.0.1", SMTPPort: 2525,
		SMTPSecurity: "starttls", IMAPHost: "127.0.0.1", IMAPPort: 1993, IMAPSecurity: "tls",
		DailyLimit: 500, HourlyLimit: 100, WorkDays: []int{1, 2, 3, 4, 5, 6, 7},
		WorkStart: "00:00", WorkEnd: "23:59", Timezone: "UTC", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	msgStmt, err := tx.PrepareContext(ctx, `INSERT INTO outbound_messages(
		idempotency_key,account_id,kind,to_email,from_email,subject,body_html,body_text,message_id,status,actual_at,scheduled_at)
		VALUES(?,?, 'campaign', ?, ?, 'Load test', '<p>Load</p>', 'Load', ?, 'accepted', ?, ?)`)
	if err != nil {
		t.Fatal(err)
	}
	defer msgStmt.Close()
	eventStmt, err := tx.PrepareContext(ctx, `INSERT INTO delivery_events(message_id,event_type,payload_json) VALUES(?,'accepted','{}')`)
	if err != nil {
		t.Fatal(err)
	}
	defer eventStmt.Close()
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	insertStart := time.Now()
	for i := 0; i < count; i++ {
		res, err := msgStmt.ExecContext(ctx, fmt.Sprintf("load-msg-%d", i), account.ID,
			fmt.Sprintf("load%06d@example.ru", i), account.Email,
			fmt.Sprintf("<load-%d@mailpilot.local>", i), now, now)
		if err != nil {
			t.Fatal(err)
		}
		msgID, err := res.LastInsertId()
		if err != nil {
			t.Fatal(err)
		}
		if i < count {
			if _, err := eventStmt.ExecContext(ctx, msgID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	insertDuration := time.Since(insertStart)

	queryStart := time.Now()
	var messages, events int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_messages WHERE account_id=?`, account.ID).Scan(&messages); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM delivery_events WHERE message_id IN
		(SELECT id FROM outbound_messages WHERE account_id=?)`, account.ID).Scan(&events); err != nil {
		t.Fatal(err)
	}
	queryDuration := time.Since(queryStart)
	t.Logf("messages=%d events=%d insert=%s counts=%s", messages, events,
		insertDuration.Round(time.Millisecond), queryDuration.Round(time.Millisecond))
}
