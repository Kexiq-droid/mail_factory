package importer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

// TestLoadImport10k is opt-in: set MAILPILOT_LOAD_TEST=1. It is intentionally
// not part of the default unit suite because it creates 10,000 contacts and is
// a measurement, not a fast regression test.
func TestLoadImport10k(t *testing.T) {
	if os.Getenv("MAILPILOT_LOAD_TEST") != "1" {
		t.Skip("set MAILPILOT_LOAD_TEST=1 to run the import load test")
	}
	count := 10000
	if raw := os.Getenv("MAILPILOT_LOAD_N"); raw != "" {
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

	var csv strings.Builder
	csv.WriteString("Email;Имя;Фамилия;Компания\n")
	for i := 0; i < count; i++ {
		csv.WriteString(fmt.Sprintf("load%05d@example.ru;Имя%d;Фамилия%d;Компания%d\n", i, i, i, i%500))
	}
	path := filepath.Join(dirs.Temp, "load.csv")
	if err := os.WriteFile(path, []byte(csv.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	parseStart := time.Now()
	data, err := Parse(path, "load.csv")
	if err != nil {
		t.Fatal(err)
	}
	preview := PreviewSheet(data.Sheets[0])
	batch, err := st.CreateImportBatch(ctx, "load.csv", "CSV", `{"path":"`+path+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	parseDuration := time.Since(parseStart)

	importStart := time.Now()
	report, err := Commit(ctx, st, CommitRequest{
		Batch: batch, Filename: "load.csv", Data: data, Sheet: "CSV", HeaderRow: preview.Header,
		Mapping: preview.Mapping, DuplicateMode: "skip", CreateCustomFields: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	importDuration := time.Since(importStart)
	if report.Imported != count || report.Errors != 0 {
		t.Fatalf("unexpected report imported=%d errors=%d", report.Imported, report.Errors)
	}

	listStart := time.Now()
	page, err := st.Contacts(ctx, store.ContactFilter{Page: 1, PageSize: 100})
	if err != nil {
		t.Fatal(err)
	}
	listDuration := time.Since(listStart)
	if page.Total != count {
		t.Fatalf("contacts total = %d, want %d", page.Total, count)
	}
	searchStart := time.Now()
	found, err := st.Contacts(ctx, store.ContactFilter{Query: "load09999", Page: 1, PageSize: 20})
	if err != nil {
		t.Fatal(err)
	}
	searchDuration := time.Since(searchStart)

	t.Logf("rows=%d parse=%s import=%s list_first_100=%s fts_search=%s total=%d",
		count, parseDuration.Round(time.Millisecond), importDuration.Round(time.Millisecond),
		listDuration.Round(time.Millisecond), searchDuration.Round(time.Millisecond), found.Total)
}
