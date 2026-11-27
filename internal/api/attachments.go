package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mailpilot-app/mailpilot/internal/mailer"
	"github.com/mailpilot-app/mailpilot/internal/security"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

const (
	maxTemplateAttachmentSize  = 25 << 20
	maxTemplateAttachmentsSize = 40 << 20
	maxTemplateAttachments     = 10
)

var blockedAttachmentExtensions = map[string]bool{
	".exe": true, ".bat": true, ".cmd": true, ".com": true, ".scr": true, ".msi": true,
	".ps1": true, ".vbs": true, ".js": true, ".jar": true, ".hta": true, ".lnk": true,
	".iso": true, ".docm": true, ".xlsm": true, ".pptm": true, ".reg": true,
}

func (s *Server) handleTemplateAttachments(w http.ResponseWriter, r *http.Request) {
	templateID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор шаблона.")
		return
	}
	var versionID int64
	if raw := r.URL.Query().Get("version_id"); raw != "" {
		versionID, _ = strconv.ParseInt(raw, 10, 64)
	}
	items, err := s.deps.Store.TemplateAttachments(r.Context(), templateID, versionID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleUploadTemplateAttachment(w http.ResponseWriter, r *http.Request) {
	templateID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор шаблона.")
		return
	}
	template, err := s.deps.Store.Template(r.Context(), templateID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	versionID, err := s.deps.Store.CurrentTemplateVersionID(r.Context(), templateID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	existing, err := s.deps.Store.TemplateAttachments(r.Context(), templateID, versionID)
	if err != nil {
		writeInternal(w, err)
		return
	}
	if len(existing) >= maxTemplateAttachments {
		writeError(w, http.StatusConflict, "too_many_attachments", "К шаблону можно прикрепить не более 10 файлов.")
		return
	}
	var total int64
	for _, item := range existing {
		total += item.Size
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxTemplateAttachmentSize+1<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "Не удалось прочитать файл.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_required", "Выберите файл.")
		return
	}
	defer file.Close()
	if header.Size > maxTemplateAttachmentSize {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "Файл больше 25 МБ.")
		return
	}
	if total+header.Size > maxTemplateAttachmentsSize {
		writeError(w, http.StatusConflict, "attachment_quota", "Суммарный размер вложений шаблона превышает 40 МБ.")
		return
	}
	name := safeTemplateFilename(header.Filename)
	if name == "" {
		writeError(w, http.StatusBadRequest, "invalid_filename", "Некорректное имя файла.")
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if blockedAttachmentExtensions[ext] {
		writeError(w, http.StatusUnprocessableEntity, "blocked_attachment",
			"Этот тип файла заблокирован как потенциально опасный.")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTemplateAttachmentSize+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "read_failed", "Не удалось прочитать файл.")
		return
	}
	if len(data) > maxTemplateAttachmentSize {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "Файл больше 25 МБ.")
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "empty_file", "Файл пуст.")
		return
	}
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = strings.TrimSpace(header.Header.Get("Content-Type"))
		if parsed, _, err := mime.ParseMediaType(contentType); err == nil {
			contentType = parsed
		}
	}
	if contentType == "" || strings.HasPrefix(contentType, "text/html") || strings.HasPrefix(contentType, "image/svg") {
		contentType = "application/octet-stream"
	}
	token, err := security.RandomToken(8)
	if err != nil {
		writeInternal(w, err)
		return
	}
	rel := filepath.ToSlash(filepath.Join("attachments", "outbound", fmt.Sprint(templateID), fmt.Sprint(versionID),
		token+"_"+name))
	abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_path", "Некорректное имя файла.")
		return
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		writeInternal(w, err)
		return
	}
	if err := os.WriteFile(abs, data, 0o600); err != nil {
		writeInternal(w, err)
		return
	}
	sum := sha256.Sum256(data)
	attachment, err := s.deps.Store.AddTemplateAttachment(r.Context(), store.TemplateAttachmentInput{
		TemplateID: templateID, TemplateVersionID: versionID, Filename: name, ContentType: contentType,
		Size: int64(len(data)), SHA256: hex.EncodeToString(sum[:]), StoragePath: rel,
	})
	if err != nil {
		_ = os.Remove(abs)
		writeStoreError(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "template.attachment_added", "template", templateID,
		fmt.Sprintf(`{"filename":%q,"size":%d,"version":%d}`, name, len(data), template.CurrentVersion))
	s.deps.Hub.Publish("templates", map[string]any{"action": "attachment_added", "template_id": templateID})
	writeJSON(w, http.StatusCreated, attachment)
}

func (s *Server) handleDeleteTemplateAttachment(w http.ResponseWriter, r *http.Request) {
	templateID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор шаблона.")
		return
	}
	attachmentID, err := pathValueID(r, "attachmentID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор вложения.")
		return
	}
	attachment, err := s.deps.Store.TemplateAttachmentByID(r.Context(), attachmentID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if attachment.TemplateID != templateID {
		writeError(w, http.StatusNotFound, "not_found", "Вложение не найдено.")
		return
	}
	inFlight, err := s.deps.Store.AttachmentInFlight(r.Context(), attachment.StoragePath)
	if err != nil {
		writeInternal(w, err)
		return
	}
	if inFlight {
		writeError(w, http.StatusConflict, "attachment_in_use",
			"Вложение уже стоит в очереди отправки. Дождитесь отправки или отмените кампанию.")
		return
	}
	path, err := s.deps.Store.DeleteTemplateAttachment(r.Context(), attachmentID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	referenced, _ := s.deps.Store.AttachmentPathReferenced(r.Context(), path)
	if !referenced {
		if abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, path); err == nil {
			_ = os.Remove(abs)
		}
	}
	s.deps.Store.Audit(r.Context(), "template.attachment_deleted", "template", templateID,
		fmt.Sprintf(`{"attachment_id":%d}`, attachmentID))
	s.deps.Hub.Publish("templates", map[string]any{"action": "attachment_deleted", "template_id": templateID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDownloadTemplateAttachment(w http.ResponseWriter, r *http.Request) {
	templateID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор шаблона.")
		return
	}
	attachmentID, err := pathValueID(r, "attachmentID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор вложения.")
		return
	}
	attachment, err := s.deps.Store.TemplateAttachmentByID(r.Context(), attachmentID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if attachment.TemplateID != templateID {
		writeError(w, http.StatusNotFound, "not_found", "Вложение не найдено.")
		return
	}
	abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, attachment.StoragePath)
	if err != nil {
		writeError(w, http.StatusForbidden, "invalid_path", "Некорректный путь вложения.")
		return
	}
	f, err := os.Open(abs)
	if err != nil {
		writeError(w, http.StatusNotFound, "not_found", "Файл вложения не найден.")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeInternal(w, err)
		return
	}
	w.Header().Set("Content-Type", attachment.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": attachment.Filename}))
	w.Header().Set("Cache-Control", "private, max-age=60")
	http.ServeContent(w, r, attachment.Filename, info.ModTime(), f)
}

func pathValueID(r *http.Request, name string) (int64, error) {
	raw := r.PathValue(name)
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func safeTemplateFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"|?*`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(strings.Trim(name, "."))
	if len(name) > 180 {
		ext := filepath.Ext(name)
		name = name[:180-len(ext)] + ext
	}
	return name
}

type mailAttachmentMeta struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
}

func (s *Server) handleAttachmentLibrary(w http.ResponseWriter, r *http.Request) {
	items, err := s.deps.Store.AttachmentLibrary(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) loadMailAttachments(ctx context.Context, templateIDs, uploadIDs []int64) ([]mailer.Attachment, string, error) {
	if len(templateIDs)+len(uploadIDs) > 10 {
		return nil, "", fmt.Errorf("%w: не более 10 вложений", store.ErrInvalid)
	}
	seen := map[int64]bool{}
	out := make([]mailer.Attachment, 0, len(templateIDs)+len(uploadIDs))
	meta := make([]mailAttachmentMeta, 0, len(templateIDs)+len(uploadIDs))
	var total int64
	for _, id := range templateIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		attachment, err := s.deps.Store.TemplateAttachmentByID(ctx, id)
		if err != nil {
			return nil, "", fmt.Errorf("%w: вложение %d не найдено", store.ErrInvalid, id)
		}
		if attachment.Size > maxTemplateAttachmentSize {
			return nil, "", fmt.Errorf("%w: вложение больше 25 МБ", store.ErrInvalid)
		}
		abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, attachment.StoragePath)
		if err != nil {
			return nil, "", fmt.Errorf("%w: некорректный путь вложения", store.ErrInvalid)
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, "", fmt.Errorf("%w: файл вложения недоступен", store.ErrInvalid)
		}
		total += int64(len(data))
		if total > maxTemplateAttachmentsSize {
			return nil, "", fmt.Errorf("%w: суммарный размер вложений больше 40 МБ", store.ErrInvalid)
		}
		out = append(out, mailer.Attachment{Filename: attachment.Filename, ContentType: attachment.ContentType, Data: data})
		meta = append(meta, mailAttachmentMeta{Filename: attachment.Filename, ContentType: attachment.ContentType, Size: int64(len(data))})
	}
	for _, id := range uploadIDs {
		attachment, err := s.deps.Store.ComposeAttachment(ctx, id)
		if err != nil {
			return nil, "", fmt.Errorf("%w: вложение %d не найдено", store.ErrInvalid, id)
		}
		abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, attachment.StoragePath)
		if err != nil {
			return nil, "", fmt.Errorf("%w: некорректный путь вложения", store.ErrInvalid)
		}
		data, err := os.ReadFile(abs)
		if err != nil {
			return nil, "", fmt.Errorf("%w: файл вложения недоступен", store.ErrInvalid)
		}
		total += int64(len(data))
		if total > maxTemplateAttachmentsSize {
			return nil, "", fmt.Errorf("%w: суммарный размер вложений больше 40 МБ", store.ErrInvalid)
		}
		out = append(out, mailer.Attachment{Filename: attachment.Filename, ContentType: attachment.ContentType, Data: data})
		meta = append(meta, mailAttachmentMeta{Filename: attachment.Filename, ContentType: attachment.ContentType, Size: int64(len(data))})
	}
	raw, err := json.Marshal(meta)
	if err != nil {
		return nil, "", err
	}
	return out, string(raw), nil
}

func (s *Server) handleUploadComposeAttachment(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxTemplateAttachmentSize+1<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "Не удалось прочитать файл.")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_required", "Выберите файл.")
		return
	}
	defer file.Close()
	if header.Size > maxTemplateAttachmentSize {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "Файл больше 25 МБ.")
		return
	}
	name := safeTemplateFilename(header.Filename)
	if name == "" {
		writeError(w, http.StatusBadRequest, "invalid_filename", "Некорректное имя файла.")
		return
	}
	ext := strings.ToLower(filepath.Ext(name))
	if blockedAttachmentExtensions[ext] {
		writeError(w, http.StatusUnprocessableEntity, "blocked_attachment", "Этот тип файла заблокирован.")
		return
	}
	data, err := io.ReadAll(io.LimitReader(file, maxTemplateAttachmentSize+1))
	if err != nil || len(data) == 0 || len(data) > maxTemplateAttachmentSize {
		writeError(w, http.StatusBadRequest, "read_failed", "Не удалось прочитать файл.")
		return
	}
	contentType := mime.TypeByExtension(ext)
	if contentType == "" {
		contentType = strings.TrimSpace(header.Header.Get("Content-Type"))
		if parsed, _, err := mime.ParseMediaType(contentType); err == nil {
			contentType = parsed
		}
	}
	if contentType == "" || strings.HasPrefix(contentType, "text/html") || strings.HasPrefix(contentType, "image/svg") {
		contentType = "application/octet-stream"
	}
	token, err := security.RandomToken(8)
	if err != nil {
		writeInternal(w, err)
		return
	}
	rel := filepath.ToSlash(filepath.Join("attachments", "compose", token+"_"+name))
	abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, rel)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_path", "Некорректное имя файла.")
		return
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		writeInternal(w, err)
		return
	}
	if err := os.WriteFile(abs, data, 0o600); err != nil {
		writeInternal(w, err)
		return
	}
	sum := sha256.Sum256(data)
	attachment, err := s.deps.Store.CreateComposeAttachment(r.Context(), store.ComposeAttachment{
		Filename: name, ContentType: contentType, Size: int64(len(data)),
		StoragePath: rel, SHA256: hex.EncodeToString(sum[:]),
	})
	if err != nil {
		_ = os.Remove(abs)
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, attachment)
}

func (s *Server) handleDeleteComposeAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := pathValueID(r, "attachmentID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор вложения.")
		return
	}
	path, err := s.deps.Store.DeleteComposeAttachment(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if abs, err := s.deps.Dirs.SafeJoin(s.deps.Dirs.Root, path); err == nil {
		_ = os.Remove(abs)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
