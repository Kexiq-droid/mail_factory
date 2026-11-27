package importer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func TestCommitCSVImport(t *testing.T) {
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
	path := filepath.Join(dirs.Temp, "import.csv")
	content := "Email;Имя;Фамилия;Компания;Теги\nclient1@example.ru;Иван;Петров;Ромашка;b2b, закупки\nclient2@example.ru;Анна;Смирнова;Логистика Плюс;b2b\nbad-email;Ошибка;Строка;—;\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := Parse(path, "import.csv")
	if err != nil {
		t.Fatal(err)
	}
	preview := PreviewSheet(data.Sheets[0])
	batch, err := st.CreateImportBatch(ctx, "import.csv", "CSV", `{"path":"`+path+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Commit(ctx, st, CommitRequest{
		Batch: batch, Filename: "import.csv", Data: data, Sheet: "CSV", HeaderRow: preview.Header,
		Mapping: preview.Mapping, DuplicateMode: "skip", CreateCustomFields: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Imported != 2 || report.Errors != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	page, err := st.Contacts(ctx, store.ContactFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 {
		t.Fatalf("expected 2 contacts, got %d", page.Total)
	}
	for _, contact := range page.Items {
		if contact.PermissionStatus != "unknown" {
			t.Fatalf("import must not grant permission, got %q", contact.PermissionStatus)
		}
	}
	// Re-import in update mode must not create duplicates.
	report, err = Commit(ctx, st, CommitRequest{
		Batch: batch, Filename: "import.csv", Data: data, Sheet: "CSV", HeaderRow: preview.Header,
		Mapping: preview.Mapping, DuplicateMode: "update", CreateCustomFields: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if report.Imported != 0 || report.Updated != 2 {
		t.Fatalf("unexpected second report: %+v", report)
	}
	page, _ = st.Contacts(ctx, store.ContactFilter{Page: 1, PageSize: 10})
	if page.Total != 2 {
		t.Fatalf("duplicate import created %d contacts", page.Total)
	}
	found, err := st.Contacts(ctx, store.ContactFilter{Query: "client1", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if found.Total != 1 || found.Items[0].Email != "client1@example.ru" {
		t.Fatalf("FTS search did not find imported contact: %+v", found)
	}
}
