package backup

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/mailpilot-app/mailpilot/internal/config"
	"github.com/mailpilot-app/mailpilot/internal/database"
)

type Service struct {
	db    *database.DB
	dirs  config.Dirs
	store interface {
		Setting(context.Context, string) (string, error)
		SetSetting(context.Context, string, string) error
	}
}

type Entry struct {
	ID        int64  `json:"id"`
	FilePath  string `json:"file_path"`
	Size      int64  `json:"size"`
	Checksum  string `json:"checksum"`
	Status    string `json:"status"`
	Kind      string `json:"kind"`
	Error     string `json:"error"`
	CreatedAt string `json:"created_at"`
	Name      string `json:"name"`
}

type Manifest struct {
	App        string `json:"app"`
	Version    int    `json:"version"`
	CreatedAt  string `json:"created_at"`
	Database   string `json:"database"`
	AppVersion string `json:"app_version"`
}

const manifestVersion = 1

func New(db *database.DB, dirs config.Dirs, st interface {
	Setting(context.Context, string) (string, error)
	SetSetting(context.Context, string, string) error
}) *Service {
	return &Service{db: db, dirs: dirs, store: st}
}

func (s *Service) Create(ctx context.Context, kind string) (*Entry, error) {
	if kind == "" {
		kind = "manual"
	}
	dir := s.backupDir(ctx)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	name := "MailPilot-backup-" + time.Now().Format("20060102-150405") + ".zip"
	target := filepath.Join(dir, name)
	if _, err := os.Stat(target); err == nil {
		target = filepath.Join(dir, "MailPilot-backup-"+time.Now().Format("20060102-150405")+"-"+uuid.NewString()[:6]+".zip")
	}
	tmp, err := os.MkdirTemp(s.dirs.Temp, "backup-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	snapshot := filepath.Join(tmp, "mailpilot.db")
	if err := s.db.BackupTo(ctx, snapshot); err != nil {
		return nil, err
	}
	if err := sanitizeSnapshot(snapshot); err != nil {
		return nil, err
	}
	manifest := Manifest{App: "MailPilot", Version: manifestVersion, CreatedAt: time.Now().UTC().Format(time.RFC3339), Database: "mailpilot.db", AppVersion: config.Version}
	manifestJSON, _ := json.MarshalIndent(manifest, "", "  ")
	file, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	hash := sha256.New()
	multi := io.MultiWriter(file, hash)
	zw := zip.NewWriter(multi)
	if err := addBytes(zw, "manifest.json", manifestJSON); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := addFile(zw, snapshot, "mailpilot.db"); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := addDir(zw, s.dirs.Attachments, "attachments"); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := zw.Close(); err != nil {
		_ = file.Close()
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	info, _ := os.Stat(target)
	sum := hex.EncodeToString(hash.Sum(nil))
	res, err := s.db.ExecContext(ctx, `INSERT INTO backup_history(file_path,size,checksum,status,kind,error)
		VALUES(?,?,?,'created',?,'')`, target, info.Size(), sum, kind)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	s.Audit(ctx, "backup.created", id)
	s.cleanup(ctx, dir)
	return &Entry{ID: id, FilePath: target, Size: info.Size(), Checksum: sum, Status: "created", Kind: kind, CreatedAt: time.Now().UTC().Format(time.RFC3339), Name: name}, nil
}

func sanitizeSnapshot(path string) error {
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=rw")
	if err != nil {
		return err
	}
	defer db.Close()
	// Ordinary backups must not contain even encrypted credentials. The user
	// reauthorizes accounts after a restore.
	for _, statement := range []string{
		`UPDATE email_accounts SET secret_ref=NULL`,
		`UPDATE ai_providers SET api_key_ref=NULL`,
		`UPDATE notification_channels SET secret_ref=NULL`,
		`UPDATE oauth_clients SET client_secret_ref=NULL`,
		`UPDATE oauth_states SET code_verifier=''`,
	} {
		if _, err := db.Exec(statement); err != nil {
			return fmt.Errorf("sanitize backup: %w", err)
		}
	}
	var check string
	if err := db.QueryRow(`PRAGMA quick_check`).Scan(&check); err != nil || !strings.EqualFold(check, "ok") {
		return errors.New("backup snapshot integrity check failed")
	}
	return nil
}

func (s *Service) List(ctx context.Context) ([]Entry, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,file_path,size,COALESCE(checksum,''),status,kind,COALESCE(error,''),created_at
		FROM backup_history ORDER BY id DESC LIMIT 200`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.FilePath, &e.Size, &e.Checksum, &e.Status, &e.Kind, &e.Error, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.Name = filepath.Base(e.FilePath)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Service) StageRestore(ctx context.Context, id int64) error {
	var path string
	if err := s.db.QueryRowContext(ctx, `SELECT file_path FROM backup_history WHERE id=? AND status='created'`, id).Scan(&path); err != nil {
		return err
	}
	abs, _ := filepath.Abs(path)
	allowed, _ := filepath.Abs(s.backupDir(ctx))
	if !strings.HasPrefix(abs, allowed+string(filepath.Separator)) {
		return errors.New("backup path is outside the backup directory")
	}
	stage := filepath.Join(s.dirs.Root, "restore-staging")
	_ = os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return err
	}
	zr, err := zip.OpenReader(abs)
	if err != nil {
		return err
	}
	defer zr.Close()
	var manifest Manifest
	total := int64(0)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		if strings.Contains(f.Name, "..") || filepath.IsAbs(f.Name) {
			return errors.New("invalid path in backup archive")
		}
		total += int64(f.UncompressedSize64)
		if total > 2<<30 {
			return errors.New("backup archive is too large")
		}
		if f.Name == "manifest.json" {
			reader, err := f.Open()
			if err != nil {
				return err
			}
			_ = json.NewDecoder(io.LimitReader(reader, 1<<20)).Decode(&manifest)
			_ = reader.Close()
		}
		target := filepath.Join(stage, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(filepath.Clean(target), filepath.Clean(stage)+string(filepath.Separator)) {
			return errors.New("invalid path in backup archive")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, err = io.Copy(out, io.LimitReader(rc, 100<<20))
		_ = out.Close()
		_ = rc.Close()
		if err != nil {
			return err
		}
	}
	if manifest.App != "MailPilot" || manifest.Version != manifestVersion {
		return errors.New("backup version is not compatible with this application")
	}
	dbPath := filepath.Join(stage, "mailpilot.db")
	checkDB, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dbPath)+"?mode=ro")
	if err != nil {
		return err
	}
	var check string
	err = checkDB.QueryRow(`PRAGMA quick_check`).Scan(&check)
	_ = checkDB.Close()
	if err != nil || !strings.EqualFold(check, "ok") {
		return errors.New("backup database failed the integrity check")
	}
	marker, _ := json.Marshal(map[string]any{"staged_at": time.Now().UTC().Format(time.RFC3339), "backup_id": id})
	if err := os.WriteFile(filepath.Join(s.dirs.Root, "restore.json"), marker, 0o600); err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE backup_history SET status='staged' WHERE id=?`, id)
	s.Audit(ctx, "backup.restore_staged", id)
	return nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	var path string
	if err := s.db.QueryRowContext(ctx, `SELECT file_path FROM backup_history WHERE id=?`, id).Scan(&path); err != nil {
		return err
	}
	_ = os.Remove(path)
	_, err := s.db.ExecContext(ctx, `DELETE FROM backup_history WHERE id=?`, id)
	return err
}

func (s *Service) Auto(ctx context.Context) {
	enabled, _ := s.store.Setting(ctx, "backup.auto_enabled")
	if enabled == "false" {
		return
	}
	var last string
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(created_at),'') FROM backup_history WHERE status='created' AND kind='auto'`).Scan(&last)
	hours := 24
	if value, _ := s.store.Setting(ctx, "backup.interval_hours"); value != "" {
		if parsed, err := time.ParseDuration(value + "h"); err == nil {
			hours = int(parsed.Hours())
		}
	}
	if hours < 1 {
		hours = 24
	}
	if last != "" {
		if t, err := time.Parse(time.RFC3339Nano, last); err == nil && time.Since(t) < time.Duration(hours)*time.Hour {
			return
		}
	}
	if _, err := s.Create(ctx, "auto"); err != nil {
		_, _ = s.db.ExecContext(ctx, `INSERT INTO notifications(type,title,body,entity_type,entity_id) VALUES('backup_error','Ошибка резервного копирования',?,'backup',0)`, err.Error())
	}
}

func (s *Service) backupDir(ctx context.Context) string {
	if configured, _ := s.store.Setting(ctx, "backup.directory"); strings.TrimSpace(configured) != "" {
		return configured
	}
	return s.dirs.Backups
}

func (s *Service) cleanup(ctx context.Context, dir string) {
	days := 30
	if value, _ := s.store.Setting(ctx, "backup.retention_days"); value != "" {
		if parsed, err := strconv.Atoi(value); err == nil {
			days = parsed
		}
	}
	if days < 1 {
		days = 30
	}
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "MailPilot-backup-") {
			continue
		}
		info, err := entry.Info()
		if err == nil && time.Since(info.ModTime()) > time.Duration(days)*24*time.Hour {
			_ = os.Remove(filepath.Join(dir, entry.Name()))
		}
	}
}

func (s *Service) Audit(ctx context.Context, action string, id int64) {
	_, _ = s.db.ExecContext(ctx, `INSERT INTO audit_log(action,entity_type,entity_id,details_json) VALUES(?,'backup',?,'{}')`, action, id)
}

// ApplyPending is called before opening the database. It swaps a staged
// restore into place, then forces sending to remain paused until the user
// verifies permissions and suppressed addresses.
func ApplyPending(dirs config.Dirs) error {
	marker := filepath.Join(dirs.Root, "restore.json")
	if _, err := os.Stat(marker); err != nil {
		return nil
	}
	stage := filepath.Join(dirs.Root, "restore-staging")
	dbPath := filepath.Join(stage, "mailpilot.db")
	if _, err := os.Stat(dbPath); err != nil {
		return errors.New("restore marker exists but staged database is missing")
	}
	backupOld := filepath.Join(dirs.Root, "pre-restore-"+time.Now().Format("20060102-150405")+".db")
	if _, err := os.Stat(dirs.Database); err == nil {
		_ = copyFile(dirs.Database, backupOld)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		_ = os.Remove(dirs.Database + suffix)
	}
	if err := copyFile(dbPath, dirs.Database); err != nil {
		return err
	}
	attachments := filepath.Join(stage, "attachments")
	oldAttachments := filepath.Join(dirs.Root, "pre-restore-attachments-"+time.Now().Format("20060102-150405"))
	hadOldAttachments := false
	if _, err := os.Stat(dirs.Attachments); err == nil {
		if err := os.Rename(dirs.Attachments, oldAttachments); err != nil {
			return err
		}
		hadOldAttachments = true
	}
	restoreAttachments := func() error {
		if info, err := os.Stat(attachments); err == nil && info.IsDir() {
			return os.Rename(attachments, dirs.Attachments)
		}
		return os.MkdirAll(dirs.Attachments, 0o700)
	}
	if err := restoreAttachments(); err != nil {
		if hadOldAttachments {
			_ = os.Rename(oldAttachments, dirs.Attachments)
		}
		return err
	}
	_ = os.Remove(marker)
	_ = os.RemoveAll(stage)
	if hadOldAttachments {
		_ = os.RemoveAll(oldAttachments)
	}
	// A restored database may be older than the mail state it replaces.
	// Force the operator to verify suppression and permissions before sending.
	restored, err := sql.Open("sqlite", "file:"+filepath.ToSlash(dirs.Database)+"?mode=rw")
	if err == nil {
		_, _ = restored.Exec(`UPDATE app_settings SET value='true' WHERE key IN ('sending.resume_required','sending.paused_by_presence')`)
		_, _ = restored.Exec(`UPDATE app_settings SET value='false' WHERE key='sending.enabled'`)
		_ = restored.Close()
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func copyTree(src, dst string) error {
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if info.Mode().IsRegular() {
		return copyFile(src, dst)
	}
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	for _, entry := range entries {
		if err := copyTree(filepath.Join(src, entry.Name()), filepath.Join(dst, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func addBytes(zw *zip.Writer, name string, data []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func addFile(zw *zip.Writer, path, name string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	header.Method = zip.Deflate
	w, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(w, f)
	return err
}

func addDir(zw *zip.Writer, root, prefix string) error {
	entries, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		name := filepath.ToSlash(filepath.Join(prefix, entry.Name()))
		if entry.IsDir() {
			if err := addDir(zw, path, name); err != nil {
				return err
			}
			continue
		}
		if err := addFile(zw, path, name); err != nil {
			return err
		}
	}
	return nil
}
