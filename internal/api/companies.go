package api

import (
	"net/http"
	"strconv"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleCompanies(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("page_size"))
	f := store.CompanyFilter{Query: q.Get("q"), Archived: q.Get("archived"), Page: page, PageSize: size, Sort: q.Get("sort"), Order: q.Get("order")}
	if v, _ := strconv.ParseInt(q.Get("tag_id"), 10, 64); v > 0 {
		f.TagID = v
	}
	result, err := s.deps.Store.Companies(r.Context(), f)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCreateCompany(w http.ResponseWriter, r *http.Request) {
	var input store.CompanyInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	co, err := s.deps.Store.CreateCompany(r.Context(), input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("companies", map[string]any{"action": "created", "id": co.ID})
	writeJSON(w, http.StatusCreated, co)
}

func (s *Server) handleCompany(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	co, err := s.deps.Store.Company(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, co)
}

func (s *Server) handleUpdateCompany(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	var input store.CompanyInput
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	co, err := s.deps.Store.UpdateCompany(r.Context(), id, input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("companies", map[string]any{"action": "updated", "id": id})
	writeJSON(w, http.StatusOK, co)
}

func (s *Server) handleDeleteCompany(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	if r.URL.Query().Get("hard") == "true" {
		err = s.deps.Store.DeleteCompany(r.Context(), id)
	} else {
		err = s.deps.Store.ArchiveCompany(r.Context(), id, true)
	}
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Hub.Publish("companies", map[string]any{"action": "deleted", "id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleArchiveCompany(w http.ResponseWriter, r *http.Request) {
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
	if err := s.deps.Store.ArchiveCompany(r.Context(), id, body.Archived); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
