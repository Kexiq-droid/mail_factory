package store

import (
	"context"
	"testing"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/security"
)

func TestTemplateAttachmentVersionSnapshot(t *testing.T) {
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
	template, err := st.CreateTemplate(ctx, TemplateInput{Name: "Attachment snapshot", Subject: "Hi", BodyHTML: "<p>Hi</p>", BodyText: "Hi", Format: "multipart"})
	if err != nil {
		t.Fatal(err)
	}
	versionID, err := st.CurrentTemplateVersionID(ctx, template.ID)
	if err != nil {
		t.Fatal(err)
	}
	rel := "attachments/outbound/test/report.txt"
	if _, err := st.AddTemplateAttachment(ctx, TemplateAttachmentInput{
		TemplateID: template.ID, TemplateVersionID: versionID, Filename: "report.txt",
		ContentType: "text/plain", Size: 3, SHA256: "abc", StoragePath: rel,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpdateTemplate(ctx, template.ID, TemplateInput{
		Name: "Attachment snapshot", Subject: "Hi v2", BodyHTML: "<p>Hi v2</p>", BodyText: "Hi v2", Format: "multipart",
	}); err != nil {
		t.Fatal(err)
	}
	newVersionID, err := st.CurrentTemplateVersionID(ctx, template.ID)
	if err != nil {
		t.Fatal(err)
	}
	if newVersionID == versionID {
		t.Fatal("template version did not advance")
	}
	items, err := st.TemplateAttachments(ctx, template.ID, newVersionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Filename != "report.txt" || items[0].StoragePath != rel {
		t.Fatalf("attachment was not frozen into new version: %+v", items)
	}
}
