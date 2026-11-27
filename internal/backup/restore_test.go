package backup

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
)

func TestApplyPendingReplacesAttachments(t *testing.T) {
	ctx := context.Background()
	dirs, err := config.EnsureDirs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(ctx, dirs.Database)
	if err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	stage := filepath.Join(dirs.Root, "restore-staging")
	if err := os.MkdirAll(filepath.Join(stage, "attachments"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "attachments", "new.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "mailpilot.db"), []byte(""), 0o600); err != nil {
		t.Fatal(err)
	}
	// Use a valid SQLite snapshot from the current database.
	data, err := os.ReadFile(dirs.Database)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "mailpilot.db"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirs.Attachments, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Attachments, "old.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirs.Root, "restore.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ApplyPending(dirs); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dirs.Attachments, "old.txt")); !os.IsNotExist(err) {
		t.Fatal("old attachment survived restore")
	}
	if body, err := os.ReadFile(filepath.Join(dirs.Attachments, "new.txt")); err != nil || string(body) != "new" {
		t.Fatalf("new attachment missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dirs.Root, "restore.json")); !os.IsNotExist(err) {
		t.Fatal("restore marker survived")
	}
}
