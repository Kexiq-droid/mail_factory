package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/mailpilot-app/mailpilot/internal/importer"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

type importUploadResponse struct {
	BatchID     int64                   `json:"batch_id"`
	Filename    string                  `json:"filename"`
	FileType    string                  `json:"file_type"`
	Sheets      []importer.SheetPreview `json:"sheets"`
	Preview     importer.SheetPreview   `json:"preview"`
	CustomHints []string                `json:"custom_hints"`
}

func (s *Server) handleImportUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 26<<20)
	if err := r.ParseMultipartForm(26 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "upload_too_large", "Файл больше 25 МБ или форма повреждена.")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file_required", "Выберите XLSX, XLS или CSV.")
		return
	}
	defer file.Close()
	name := filepath.Base(header.Filename)
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".xlsx" && ext != ".xls" && ext != ".csv" && ext != ".txt" {
		writeError(w, http.StatusBadRequest, "unsupported_file", "Поддерживаются только XLSX, XLS и CSV.")
		return
	}
	if header.Size > 25<<20 {
		writeError(w, http.StatusBadRequest, "upload_too_large", "Файл больше 25 МБ.")
		return
	}
	dir := filepath.Join(s.deps.Dirs.Temp, "imports")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeInternal(w, err)
		return
	}
	tmpPath := filepath.Join(dir, uuid.NewString()+ext)
	dst, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		writeInternal(w, err)
		return
	}
	if _, err := io.Copy(dst, io.LimitReader(file, 25<<20)); err != nil {
		_ = dst.Close()
		_ = os.Remove(tmpPath)
		writeError(w, http.StatusBadRequest, "upload_failed", "Не удалось сохранить файл.")
		return
	}
	_ = dst.Close()

	data, err := importer.Parse(tmpPath, name)
	if err != nil {
		_ = os.Remove(tmpPath)
		writeError(w, http.StatusBadRequest, "parse_failed", err.Error())
		return
	}
	if len(data.Sheets) == 0 {
		_ = os.Remove(tmpPath)
		writeError(w, http.StatusBadRequest, "empty_file", "В файле нет листов.")
		return
	}
	previews := make([]importer.SheetPreview, 0, len(data.Sheets))
	for _, sheet := range data.Sheets {
		previews = append(previews, importer.PreviewSheet(sheet))
	}
	first := previews[0]
	options, _ := json.Marshal(map[string]any{"path": tmpPath, "type": data.Type, "filename": name})
	batch, err := s.deps.Store.CreateImportBatch(r.Context(), name, first.Name, string(options))
	if err != nil {
		_ = os.Remove(tmpPath)
		writeInternal(w, err)
		return
	}
	_ = s.deps.Store.UpdateImportBatch(r.Context(), batch.ID, first.Total, 0, 0, 0, 0, "preview", "{}")
	hints := []string{}
	if first.Mapping["email"] == "" {
		hints = append(hints, "Колонка email не распознана — укажите её вручную.")
	}
	writeJSON(w, http.StatusOK, importUploadResponse{
		BatchID: batch.ID, Filename: name, FileType: data.Type, Sheets: previews, Preview: first, CustomHints: hints,
	})
}

func (s *Server) handleImportGet(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	batch, err := s.deps.Store.ImportBatch(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	errorsList, _ := s.deps.Store.ImportErrors(r.Context(), id, 200)
	writeJSON(w, http.StatusOK, map[string]any{"batch": batch, "errors": errorsList})
}

func (s *Server) handleImportCommit(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	batch, err := s.deps.Store.ImportBatch(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	var req struct {
		Sheet              string            `json:"sheet"`
		HeaderRow          int               `json:"header_row"`
		Mapping            map[string]string `json:"mapping"`
		DuplicateMode      string            `json:"duplicate_mode"`
		CreateCustomFields bool              `json:"create_custom_fields"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	options := s.deps.Store.ImportBatchOptions(batch)
	path, _ := options["path"].(string)
	if path == "" {
		writeError(w, http.StatusBadRequest, "import_expired", "Временный файл импорта не найден.")
		return
	}
	absTemp, _ := filepath.Abs(s.deps.Dirs.Temp)
	absPath, err := filepath.Abs(path)
	if err != nil || !strings.HasPrefix(absPath, absTemp+string(filepath.Separator)) {
		writeError(w, http.StatusForbidden, "invalid_path", "Некорректный путь импорта.")
		return
	}
	if _, err := os.Stat(absPath); err != nil {
		writeError(w, http.StatusBadRequest, "import_expired", "Временный файл импорта удалён.")
		return
	}
	data, err := importer.Parse(absPath, batch.Filename)
	if err != nil {
		writeError(w, http.StatusBadRequest, "parse_failed", err.Error())
		return
	}
	if req.Sheet == "" {
		req.Sheet = batch.Sheet
	}
	if req.HeaderRow < 0 {
		req.HeaderRow = 0
	}
	_ = s.deps.Store.UpdateImportBatch(r.Context(), id, batch.TotalRows, 0, 0, 0, 0, "processing", batch.MappingJSON)
	report, err := importer.Commit(r.Context(), s.deps.Store, importer.CommitRequest{
		Batch: batch, Filename: batch.Filename, Data: data, Sheet: req.Sheet, HeaderRow: req.HeaderRow,
		Mapping: req.Mapping, DuplicateMode: req.DuplicateMode, CreateCustomFields: req.CreateCustomFields,
	})
	if err != nil {
		_ = s.deps.Store.UpdateImportBatch(r.Context(), id, batch.TotalRows, 0, 0, 0, 0, "failed", batch.MappingJSON)
		writeError(w, http.StatusBadRequest, "import_failed", err.Error())
		return
	}
	_ = os.Remove(absPath)
	s.deps.Hub.Publish("contacts", map[string]any{"action": "imported", "batch_id": id})
	updated, _ := s.deps.Store.ImportBatch(r.Context(), id)
	writeJSON(w, http.StatusOK, map[string]any{"report": report, "batch": updated})
}

var _ = fmt.Sprint
var _ = store.ImportBatch{}
