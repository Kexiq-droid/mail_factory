package api

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid id")
	}
	return id, nil
}

func (s *Server) handleContacts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("page_size"))
	f := store.ContactFilter{
		Query: q.Get("q"), StatusSlug: q.Get("status"), Permission: q.Get("permission"),
		Archived: q.Get("archived"), Page: page, PageSize: size, Sort: q.Get("sort"), Order: q.Get("order"),
	}
	if v, _ := strconv.ParseInt(q.Get("status_id"), 10, 64); v > 0 {
		f.StatusID = v
	}
	if v, _ := strconv.ParseInt(q.Get("tag_id"), 10, 64); v > 0 {
		f.TagID = v
	}
	if v, _ := strconv.ParseInt(q.Get("company_id"), 10, 64); v > 0 {
		f.CompanyID = v
	}
	f.Suppressed = q.Get("suppressed") == "true"
	result, err := s.deps.Store.Contacts(r.Context(), f)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCreateContact(w http.ResponseWriter, r *http.Request) {
	var input store.ContactInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.deps.Store.CreateContact(r.Context(), input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("contacts", map[string]any{"action": "created", "id": c.ID})
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleContact(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	c, err := s.deps.Store.Contact(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleUpdateContact(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var input store.ContactInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := s.deps.Store.UpdateContact(r.Context(), id, input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("contacts", map[string]any{"action": "updated", "id": id})
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleDeleteContact(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if r.URL.Query().Get("hard") == "true" {
		err = s.deps.Store.DeleteContact(r.Context(), id)
	} else {
		err = s.deps.Store.ArchiveContact(r.Context(), id, true)
	}
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("contacts", map[string]any{"action": "deleted", "id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleArchiveContact(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var body struct {
		Archived bool `json:"archived"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	if err := s.deps.Store.ArchiveContact(r.Context(), id, body.Archived); err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("contacts", map[string]any{"action": "archived", "id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleContactTimeline(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	events, err := s.deps.Store.ContactTimeline(r.Context(), id, limit)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, events)
}

func (s *Server) handleBulkContacts(w http.ResponseWriter, r *http.Request) {
	var req store.BulkContactAction
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	n, err := s.deps.Store.BulkContacts(r.Context(), req)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("contacts", map[string]any{"action": "bulk", "count": n})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "affected": n})
}

func (s *Server) handleExportContacts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := store.ContactFilter{
		Query: q.Get("q"), StatusSlug: q.Get("status"), Permission: q.Get("permission"),
		Archived: "all", Page: 1, PageSize: 200,
	}
	if v, _ := strconv.ParseInt(q.Get("tag_id"), 10, 64); v > 0 {
		f.TagID = v
	}
	items, err := s.deps.Store.ExportContacts(r.Context(), f)
	if err != nil {
		writeInternal(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="mailpilot-contacts.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	cw.Comma = ';'
	_ = cw.Write([]string{"email", "first_name", "last_name", "middle_name", "position", "company", "phone", "website", "source", "status", "permission", "permission_basis", "tags", "notes", "created_at"})
	for _, c := range items {
		tags := make([]string, 0, len(c.Tags))
		for _, t := range c.Tags {
			tags = append(tags, t.Name)
		}
		company := ""
		if c.Company != nil {
			company = c.Company.Name
		}
		_ = cw.Write([]string{
			safeCSVCell(c.Email), safeCSVCell(c.FirstName), safeCSVCell(c.LastName), safeCSVCell(c.MiddleName),
			safeCSVCell(c.Position), safeCSVCell(company), safeCSVCell(c.Phone), safeCSVCell(c.Website),
			safeCSVCell(c.Source), safeCSVCell(statusName(c)), safeCSVCell(c.PermissionStatus),
			safeCSVCell(c.PermissionBasis), safeCSVCell(strings.Join(tags, ", ")), safeCSVCell(c.Notes), safeCSVCell(c.CreatedAt),
		})
	}
	cw.Flush()
}

func statusName(c store.Contact) string {
	if c.Status != nil {
		return c.Status.Name
	}
	return ""
}

// safeCSVCell prevents spreadsheet formula injection. Values are otherwise
// preserved; a leading apostrophe is displayed only by spreadsheet software.
func safeCSVCell(v string) string {
	if v == "" {
		return ""
	}
	switch v[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + v
	}
	return v
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case err == nil:
		return
	case isErr(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "Запись не найдена.")
	case isErr(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", err.Error())
	case isErr(err, store.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid", err.Error())
	default:
		writeInternal(w, err)
	}
}

func isErr(err, target error) bool {
	return err != nil && (err == target || strings.Contains(err.Error(), target.Error()))
}
