package demo

import (
	"context"
	"testing"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func TestSeedIfEmptyIsIdempotent(t *testing.T) {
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
	if err := SeedIfEmpty(ctx, st); err != nil {
		t.Fatal(err)
	}
	if err := SeedIfEmpty(ctx, st); err != nil {
		t.Fatal(err)
	}
	var contacts, companies, templates, campaigns int
	for query, dest := range map[string]*int{
		`SELECT COUNT(*) FROM contacts`:  &contacts,
		`SELECT COUNT(*) FROM companies`: &companies,
		`SELECT COUNT(*) FROM templates`: &templates,
		`SELECT COUNT(*) FROM campaigns`: &campaigns,
	} {
		if err := db.QueryRowContext(ctx, query).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	if contacts != 3 || companies != 1 || templates != 1 || campaigns != 1 {
		t.Fatalf("unexpected demo counts contacts=%d companies=%d templates=%d campaigns=%d", contacts, companies, templates, campaigns)
	}
	page, err := st.Contacts(ctx, store.ContactFilter{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, contact := range page.Items {
		if contact.PermissionStatus != "unknown" {
			t.Fatalf("demo contacts must not have consent: %s", contact.PermissionStatus)
		}
	}
}
