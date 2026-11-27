package engine

import (
	"context"
	"testing"

	"github.com/mailpilot-app/mailpilot/internal/ai"
	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/mailer"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

type fakeAI struct{ calls int }

func (f *fakeAI) Generate(context.Context, ai.GenerateRequest) (*ai.GenerateResult, error) {
	f.calls++
	return &ai.GenerateResult{Text: "Subject: AI subject\n\nAI body for the contact.", Provider: "fake", Model: "fake-1"}, nil
}

func TestAIDraftApprovalFlow(t *testing.T) {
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
		Email: "ai-sender@example.com", DisplayName: "AI Sender", Provider: "smtp", AuthType: "password",
		Secret: "secret", Username: "ai-sender@example.com", SMTPHost: "127.0.0.1", SMTPPort: 2525,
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
		FirstName: "AI", LastName: "Client", Email: "ai-client@example.ru",
		PermissionStatus: "granted", PermissionBasis: "test", Source: "test",
	})
	if err != nil {
		t.Fatal(err)
	}
	workflow, err := st.CreateWorkflow(ctx, store.WorkflowInput{
		Name: "AI flow", Status: "active",
		Nodes: []store.WorkflowNode{
			{Key: "start", Type: "start", ConfigJSON: "{}"},
			{Key: "ai", Type: "ai_generate", ConfigJSON: `{"prompt_id":1}`},
			{Key: "send", Type: "send_email", ConfigJSON: `{"use_ai_draft":true}`},
			{Key: "end", Type: "end", ConfigJSON: "{}"},
		},
		Edges: []store.WorkflowEdge{
			{Key: "e1", Source: "start", Target: "ai", ConditionJSON: "{}"},
			{Key: "e2", Source: "ai", Target: "send", ConditionJSON: "{}"},
			{Key: "e3", Source: "send", Target: "end", ConditionJSON: "{}"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	campaign, err := st.CreateCampaign(ctx, store.CampaignInput{
		Name: "AI campaign", WorkflowID: &workflow.ID, ContactIDs: []int64{contact.ID},
		AccountIDs: []int64{account.ID}, Timezone: "UTC",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.StartCampaign(ctx, campaign.ID); err != nil {
		t.Fatal(err)
	}
	e := New(st, noopPublisher{})
	e.ctx = ctx
	e.paused.Store(false)
	aiFake := &fakeAI{}
	e.AI = aiFake
	sendCalls := 0
	e.SendFunc = func(_ context.Context, _ mailer.Account, msg mailer.Message) mailer.Result {
		sendCalls++
		if msg.Subject != "AI subject" || msg.Text == "" {
			t.Errorf("unexpected AI message subject=%q text=%q", msg.Subject, msg.Text)
		}
		return mailer.Result{Accepted: true, Code: 250}
	}
	e.tick()
	e.tick()
	drafts, err := st.CampaignAIDrafts(ctx, campaign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 1 || drafts[0].Status != "draft" || aiFake.calls != 1 {
		t.Fatalf("unexpected drafts=%+v calls=%d", drafts, aiFake.calls)
	}
	approved, err := st.ApproveAllAIDrafts(ctx, campaign.ID)
	if err != nil {
		t.Fatal(err)
	}
	if approved != 1 {
		t.Fatalf("expected one approved draft, got %d", approved)
	}
	for i := 0; i < 4; i++ {
		e.tick()
	}
	var state, currentNode string
	_ = db.QueryRowContext(ctx, `SELECT state,COALESCE(current_node_key,'') FROM campaign_contacts WHERE campaign_id=? AND contact_id=?`, campaign.ID, contact.ID).Scan(&state, &currentNode)
	var draftStatus string
	_ = db.QueryRowContext(ctx, `SELECT status FROM campaign_ai_drafts WHERE campaign_id=?`, campaign.ID).Scan(&draftStatus)
	t.Logf("state=%s node=%s draft=%s sends=%d", state, currentNode, draftStatus, sendCalls)
	if sendCalls != 1 {
		t.Fatalf("expected one AI send, got %d", sendCalls)
	}
	var status string
	if err := db.QueryRowContext(ctx, `SELECT status FROM outbound_messages WHERE campaign_id=?`, campaign.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "accepted" {
		t.Fatalf("outbound status = %q", status)
	}
}
