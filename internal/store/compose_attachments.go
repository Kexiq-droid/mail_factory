package store

import (
	"context"
	"database/sql"
	"errors"
)

type ComposeAttachment struct {
	ID          int64  `json:"id"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	SHA256      string `json:"sha256"`
	StoragePath string `json:"-"`
	CreatedAt   string `json:"created_at"`
}

func (s *Store) CreateComposeAttachment(ctx context.Context, in ComposeAttachment) (*ComposeAttachment, error) {
	res, err := s.DB.ExecContext(ctx, `INSERT INTO compose_attachments(filename,content_type,size,storage_path,sha256)
		VALUES(?,?,?,?,?)`, in.Filename, in.ContentType, in.Size, in.StoragePath, in.SHA256)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return s.ComposeAttachment(ctx, id)
}

func (s *Store) ComposeAttachment(ctx context.Context, id int64) (*ComposeAttachment, error) {
	var a ComposeAttachment
	err := s.DB.QueryRowContext(ctx, `SELECT id,filename,content_type,size,storage_path,sha256,created_at
		FROM compose_attachments WHERE id=?`, id).
		Scan(&a.ID, &a.Filename, &a.ContentType, &a.Size, &a.StoragePath, &a.SHA256, &a.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (s *Store) DeleteComposeAttachment(ctx context.Context, id int64) (string, error) {
	a, err := s.ComposeAttachment(ctx, id)
	if err != nil {
		return "", err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM compose_attachments WHERE id=?`, id); err != nil {
		return "", err
	}
	return a.StoragePath, nil
}

func (s *Store) MarkComposeAttachmentsUsed(ctx context.Context, ids []int64) {
	for _, id := range ids {
		_, _ = s.DB.ExecContext(ctx, `UPDATE compose_attachments SET used_at=? WHERE id=?`, NowUTC(), id)
	}
}

func (s *Store) CleanupComposeAttachments(ctx context.Context, before string) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id,storage_path FROM compose_attachments
		WHERE used_at IS NOT NULL AND used_at<? OR (used_at IS NULL AND created_at<?)`, before, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	var paths []string
	for rows.Next() {
		var id int64
		var path string
		if err := rows.Scan(&id, &path); err != nil {
			return nil, err
		}
		ids = append(ids, id)
		paths = append(paths, path)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, id := range ids {
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM compose_attachments WHERE id=?`, id)
	}
	return paths, nil
}
