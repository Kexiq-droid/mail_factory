package backup

import (
	"archive/zip"
	"context"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func TestCreateBackupStripsSecrets(t *testing.T) {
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
	_, err = st.CreateEmailAccount(ctx, store.EmailAccountInput{
		Email: "test@example.ru", Provider: "smtp", AuthType: "password", Secret: "super-secret",
		Username: "test@example.ru", SMTPHost: "smtp.example.ru", SMTPPort: 465, SMTPSecurity: "tls",
		IMAPHost: "imap.example.ru", IMAPPort: 993, IMAPSecurity: "tls", DailyLimit: 10, HourlyLimit: 5,
		WorkDays: []int{1, 2, 3, 4, 5}, WorkStart: "09:00", WorkEnd: "18:00", Timezone: "Europe/Moscow", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	svc := New(db, dirs, st)
	entry, err := svc.Create(ctx, "manual")
	if err != nil {
		t.Fatal(err)
	}
	if entry.Size == 0 || entry.Checksum == "" {
		t.Fatalf("unexpected backup entry %+v", entry)
	}
	zr, err := zip.OpenReader(entry.FilePath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var dbFile *zip.File
	for _, file := range zr.File {
		if file.Name == "mailpilot.db" {
			dbFile = file
		}
	}
	if dbFile == nil {
		t.Fatal("database file not found in archive")
	}
	reader, err := dbFile.Open()
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(t.TempDir(), "restored.db")
	out, err := os.Create(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, reader); err != nil {
		t.Fatal(err)
	}
	_ = out.Close()
	_ = reader.Close()
	check, err := sql.Open("sqlite", "file:"+filepath.ToSlash(tmp)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer check.Close()
	var secret sql.NullString
	if err := check.QueryRow(`SELECT secret_ref FROM email_accounts LIMIT 1`).Scan(&secret); err != nil {
		t.Fatal(err)
	}
	if secret.Valid && secret.String != "" {
		t.Fatal("backup contains an encrypted account secret")
	}
	if _, err := os.Stat(filepath.Join(dirs.Attachments)); err != nil {
		t.Fatalf("attachments dir missing: %v", err)
	}
}
