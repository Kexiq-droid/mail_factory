package engine

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/mailer"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

type noopPublisher struct{}

func (noopPublisher) Publish(string, any) {}

func TestCampaignEndToEndWithFakeSender(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	dirs, err := config.EnsureDirs(root)
	if err != nil {
		t.Fatal(err)
	}
	vaultStart := time.Now()
	vault, err := security.NewVault(dirs.Root)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("vault init took %s", time.Since(vaultStart))
	dbStart := time.Now()
	db, err := database.Open(ctx, dirs.Database)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("database open took %s", time.Since(dbStart))
	defer func() {
		start := time.Now()
		_ = db.Close()
		t.Logf("database close took %s", time.Since(start))
	}()
	st := store.New(db, vault, dirs.Root)
	_ = st.SetSetting(ctx, "profile.company", "MailPilot Test")
	_ = st.SetSetting(ctx, "unsubscribe.public_base_url", "https://mail.example.com")
	_ = st.SetSetting(ctx, "tracking.enabled", "true")
	_ = st.SetSetting(ctx, "tracking.public_base_url", "https://mail.example.com")
	account, err := st.CreateEmailAccount(ctx, store.EmailAccountInput{
		Email: "sender@example.com", DisplayName: "Sender", Provider: "smtp", AuthType: "password",
		Secret: "secret", Username: "sender@example.com", SMTPHost: "127.0.0.1", SMTPPort: 2525,
		SMTPSecurity: "starttls", IMAPHost: "127.0.0.1", IMAPPort: 1993, IMAPSecurity: "tls",
		DailyLimit: 100, HourlyLimit: 20, WorkDays: []int{1, 2, 3, 4, 5, 6, 7},
		WorkStart: "00:00", WorkEnd: "23:59", Timezone: "UTC", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateAccountCheck(ctx, account.ID, true, ""); err != nil {
		t.Fatal(err)
	}
	contact, err := st.CreateContact(ctx, store.ContactInput{
		FirstName: "Иван", LastName: "Петров", Email: "client@example.ru",
		PermissionStatus: "granted", PermissionBasis: "явная заявка", Source: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	template, err := st.CreateTemplate(ctx, store.TemplateInput{
		Name: "Письмо", Category: "test", Subject: "Привет, {{first_name}}",
		BodyHTML: "<p>Здравствуйте, {{first_name}}! Это тест.</p>", BodyText: "Здравствуйте, {{first_name}}! Это тест.",
		Format: "multipart",
	})
	if err != nil {
		t.Fatal(err)
	}
	versionID, err := st.CurrentTemplateVersionID(ctx, template.ID)
	if err != nil {
		t.Fatal(err)
	}
	attachmentRel := filepath.ToSlash(filepath.Join("attachments", "outbound", "test", "report.txt"))
	attachmentAbs, _ := dirs.SafeJoin(dirs.Root, attachmentRel)
	_ = os.MkdirAll(filepath.Dir(attachmentAbs), 0o700)
	if err := os.WriteFile(attachmentAbs, []byte("attachment body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddTemplateAttachment(ctx, store.TemplateAttachmentInput{
		TemplateID: template.ID, TemplateVersionID: versionID, Filename: "report.txt",
		ContentType: "text/plain", Size: 15, SHA256: "test", StoragePath: attachmentRel,
	}); err != nil {
		t.Fatal(err)
	}
	workflow, err := st.CreateWorkflow(ctx, store.WorkflowInput{
		Name: "Test flow", Status: "active",
		Nodes: []store.WorkflowNode{
			{Key: "start", Type: "start", ConfigJSON: "{}", X: 0, Y: 0},
			{Key: "send", Type: "send_email", ConfigJSON: `{"template_id":` + itoa(template.ID) + `}`, X: 100, Y: 0},
			{Key: "end", Type: "end", ConfigJSON: "{}", X: 200, Y: 0},
		},
		Edges: []store.WorkflowEdge{
			{Key: "e1", Source: "start", Target: "send", ConditionJSON: "{}"},
			{Key: "e2", Source: "send", Target: "end", ConditionJSON: "{}"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	campaign, err := st.CreateCampaign(ctx, store.CampaignInput{
		Name: "Test campaign", WorkflowID: &workflow.ID, TemplateID: &template.ID,
		ContactIDs: []int64{contact.ID}, AccountIDs: []int64{account.ID}, Timezone: "UTC",
	})
	if err != nil {
		t.Fatal(err)
	}
	started, err := st.StartCampaign(ctx, campaign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != "running" {
		t.Fatalf("unexpected campaign status %q", started.Status)
	}
	e := New(st, noopPublisher{})
	e.ctx = ctx
	e.paused.Store(false)
	sendCalls := 0
	e.SendFunc = func(_ context.Context, _ mailer.Account, msg mailer.Message) mailer.Result {
		sendCalls++
		if msg.To != "client@example.ru" {
			t.Errorf("unexpected recipient %q", msg.To)
		}
		if msg.Subject != "Привет, Иван" {
			t.Errorf("unexpected subject %q", msg.Subject)
		}
		if len(msg.Attachments) != 1 || msg.Attachments[0].Filename != "report.txt" || string(msg.Attachments[0].Data) != "attachment body" {
			t.Errorf("attachment was not delivered: %+v", msg.Attachments)
		}
		if !strings.HasPrefix(msg.Headers["List-Unsubscribe"], "<https://mail.example.com/u/") || msg.Headers["List-Unsubscribe-Post"] != "List-Unsubscribe=One-Click" {
			t.Errorf("unsubscribe headers missing: %+v", msg.Headers)
		}
		if !strings.Contains(msg.HTML, "https://mail.example.com/t/o/") {
			t.Errorf("tracking pixel missing: %s", msg.HTML)
		}
		return mailer.Result{Accepted: true, Code: 250}
	}
	for i := 0; i < 4; i++ {
		e.tick()
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM outbound_messages WHERE campaign_id=?`, campaign.ID).Scan(&status); err != nil {
		if err == sql.ErrNoRows {
			t.Fatal("no outbound message was created")
		}
		t.Fatal(err)
	}
	if status != "accepted" {
		t.Fatalf("outbound status = %q", status)
	}
	if sendCalls != 1 {
		t.Fatalf("expected one send, got %d", sendCalls)
	}
	var count int
	_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_messages WHERE campaign_id=?`, campaign.ID).Scan(&count)
	if count != 1 {
		t.Fatalf("expected one outbound message, got %d", count)
	}
	var contactState string
	_ = db.QueryRowContext(ctx, `SELECT state FROM campaign_contacts WHERE campaign_id=? AND contact_id=?`, campaign.ID, contact.ID).Scan(&contactState)
	if contactState != "completed" {
		t.Fatalf("campaign contact state = %q", contactState)
	}
	var finalStatus string
	_ = db.QueryRowContext(ctx, `SELECT status FROM campaigns WHERE id=?`, campaign.ID).Scan(&finalStatus)
	if finalStatus != "completed" {
		t.Fatalf("campaign final status = %q", finalStatus)
	}
}

func itoa(v int64) string {
	return strconv.FormatInt(v, 10)
}
