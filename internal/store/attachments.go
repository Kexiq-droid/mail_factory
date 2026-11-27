package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type TemplateAttachment struct {
	ID                int64  `json:"id"`
	TemplateID        int64  `json:"template_id"`
	TemplateVersionID int64  `json:"template_version_id"`
	Filename          string `json:"filename"`
	ContentType       string `json:"content_type"`
	Size              int64  `json:"size"`
	SHA256            string `json:"sha256"`
	StoragePath       string `json:"-"`
	CreatedAt         string `json:"created_at"`
}

type TemplateAttachmentInput struct {
	TemplateID        int64
	TemplateVersionID int64
	Filename          string
	ContentType       string
	Size              int64
	SHA256            string
	StoragePath       string
}

func scanTemplateAttachment(scanner interface{ Scan(...any) error }) (TemplateAttachment, error) {
	var a TemplateAttachment
	err := scanner.Scan(&a.ID, &a.TemplateID, &a.TemplateVersionID, &a.Filename, &a.ContentType, &a.Size,
		&a.SHA256, &a.StoragePath, &a.CreatedAt)
	return a, err
}

func (s *Store) TemplateAttachments(ctx context.Context, templateID, versionID int64) ([]TemplateAttachment, error) {
	if versionID == 0 {
		_ = s.DB.QueryRowContext(ctx, `SELECT v.id FROM template_versions v JOIN templates t ON t.id=v.template_id
			WHERE t.id=? AND v.version=t.current_version`, templateID).Scan(&versionID)
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id,template_id,COALESCE(template_version_id,0),filename,content_type,size,
		COALESCE(sha256,''),storage_path,created_at FROM template_attachments
		WHERE template_id=? AND COALESCE(template_version_id,0)=? ORDER BY id`, templateID, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TemplateAttachment, 0)
	for rows.Next() {
		a, err := scanTemplateAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Store) CurrentTemplateVersionID(ctx context.Context, templateID int64) (int64, error) {
	var id int64
	if err := s.DB.QueryRowContext(ctx, `SELECT v.id FROM template_versions v JOIN templates t ON t.id=v.template_id
		WHERE t.id=? AND v.version=t.current_version`, templateID).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		return 0, err
	}
	return id, nil
}

func (s *Store) TemplateAttachmentByID(ctx context.Context, id int64) (*TemplateAttachment, error) {
	a, err := scanTemplateAttachment(s.DB.QueryRowContext(ctx, `SELECT id,template_id,COALESCE(template_version_id,0),
		filename,content_type,size,COALESCE(sha256,''),storage_path,created_at FROM template_attachments WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) AddTemplateAttachment(ctx context.Context, in TemplateAttachmentInput) (*TemplateAttachment, error) {
	if in.TemplateID == 0 || in.TemplateVersionID == 0 || strings.TrimSpace(in.Filename) == "" || in.StoragePath == "" {
		return nil, fmt.Errorf("%w: incomplete attachment", ErrInvalid)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM template_versions WHERE id=? AND template_id=?`,
		in.TemplateVersionID, in.TemplateID).Scan(&n); err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, fmt.Errorf("%w: template version not found", ErrNotFound)
	}
	res, err := s.DB.ExecContext(ctx, `INSERT INTO template_attachments
		(template_id,template_version_id,filename,content_type,size,storage_path,sha256)
		VALUES(?,?,?,?,?,?,?)`, in.TemplateID, in.TemplateVersionID, in.Filename, in.ContentType, in.Size,
		in.StoragePath, in.SHA256)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.TemplateAttachmentByID(ctx, id)
}

// DeleteTemplateAttachment removes the version row and returns its storage
// path. The caller may delete the file only if AttachmentPathReferenced is
// false, because older template versions can share the same file.
func (s *Store) DeleteTemplateAttachment(ctx context.Context, id int64) (string, error) {
	a, err := s.TemplateAttachmentByID(ctx, id)
	if err != nil {
		return "", err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM template_attachments WHERE id=?`, id); err != nil {
		return "", err
	}
	return a.StoragePath, nil
}

func (s *Store) AttachmentPathReferenced(ctx context.Context, path string) (bool, error) {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM template_attachments WHERE storage_path=?`, path).Scan(&n); err != nil {
		return false, err
	}
	return n > 0, nil
}

func (s *Store) AttachmentInFlight(ctx context.Context, path string) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_messages
		WHERE status IN ('pending','scheduled','preparing','ready','sending','deferred')
		  AND instr(attachments_json, ?) > 0`, path).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func copyTemplateAttachmentsTx(ctx context.Context, tx *sql.Tx, templateID, fromVersionID, toVersionID int64) error {
	if fromVersionID == 0 || toVersionID == 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO template_attachments
		(template_id,template_version_id,filename,content_type,size,storage_path,sha256,created_at)
		SELECT template_id,?,filename,content_type,size,storage_path,sha256,created_at
		FROM template_attachments WHERE template_id=? AND template_version_id=?`,
		toVersionID, templateID, fromVersionID)
	return err
}

type AttachmentLibraryItem struct {
	ID                int64  `json:"id"`
	TemplateID        int64  `json:"template_id"`
	TemplateVersionID int64  `json:"template_version_id"`
	TemplateName      string `json:"template_name"`
	Filename          string `json:"filename"`
	ContentType       string `json:"content_type"`
	Size              int64  `json:"size"`
	CreatedAt         string `json:"created_at"`
}

func (s *Store) AttachmentLibrary(ctx context.Context) ([]AttachmentLibraryItem, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id,a.template_id,a.template_version_id,t.name,a.filename,a.content_type,a.size,a.created_at
		FROM template_attachments a
		JOIN templates t ON t.id=a.template_id
		JOIN template_versions v ON v.id=a.template_version_id AND v.version=t.current_version
		ORDER BY t.name,a.filename`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AttachmentLibraryItem, 0)
	for rows.Next() {
		var item AttachmentLibraryItem
		if err := rows.Scan(&item.ID, &item.TemplateID, &item.TemplateVersionID, &item.TemplateName,
			&item.Filename, &item.ContentType, &item.Size, &item.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}
