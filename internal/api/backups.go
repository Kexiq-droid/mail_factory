package api

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleBackups(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "Сервис резервных копий не инициализирован.")
		return
	}
	items, err := s.deps.Backups.List(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleCreateBackup(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "Сервис резервных копий не инициализирован.")
		return
	}
	var in struct {
		Kind string `json:"kind"`
	}
	if r.ContentLength > 0 {
		_ = decodeJSON(r, &in)
	}
	entry, err := s.deps.Backups.Create(r.Context(), in.Kind)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "backup_failed", err.Error())
		return
	}
	s.deps.Hub.Publish("backup", map[string]any{"action": "created", "id": entry.ID})
	writeJSON(w, http.StatusCreated, entry)
}

func (s *Server) handleRestoreBackup(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "Сервис резервных копий не инициализирован.")
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Backups.StageRestore(r.Context(), id); err != nil {
		writeError(w, http.StatusBadRequest, "restore_failed", err.Error())
		return
	}
	if s.deps.Queue != nil {
		s.deps.Queue.Pause("Подготовлено восстановление из резервной копии")
	}
	_ = s.deps.Store.SetSetting(r.Context(), "sending.enabled", "false")
	_ = s.deps.Store.SetSetting(r.Context(), "sending.resume_required", "true")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "restart_required": true,
		"message": "Копия подготовлена. Завершите приложение и запустите его снова; данные будут восстановлены, отправка останется приостановленной.",
	})
}

func (s *Server) handleDeleteBackup(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "Сервис резервных копий не инициализирован.")
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if err := s.deps.Backups.Delete(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDownloadBackup(w http.ResponseWriter, r *http.Request) {
	if s.deps.Backups == nil {
		writeError(w, http.StatusServiceUnavailable, "backup_unavailable", "Сервис резервных копий не инициализирован.")
		return
	}
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	items, err := s.deps.Backups.List(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	for _, item := range items {
		if item.ID != id {
			continue
		}
		abs, err := filepath.Abs(item.FilePath)
		if err != nil || !fileExists(abs) {
			writeError(w, http.StatusNotFound, "not_found", "Файл копии не найден.")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+item.Name+`"`)
		http.ServeFile(w, r, abs)
		return
	}
	writeError(w, http.StatusNotFound, "not_found", "Копия не найдена.")
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

var _ = store.ImportBatch{}
