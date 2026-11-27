package api

import (
	"fmt"
	"net/http"
)

func (s *Server) handleCampaignAIDrafts(w http.ResponseWriter, r *http.Request) {
	campaignID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор кампании.")
		return
	}
	items, err := s.deps.Store.CampaignAIDrafts(r.Context(), campaignID)
	if err != nil {
		writeInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleApproveAIDraft(w http.ResponseWriter, r *http.Request) {
	campaignID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор кампании.")
		return
	}
	draftID, err := pathValueID(r, "draftID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор черновика.")
		return
	}
	if err := s.deps.Store.ApproveAIDraft(r.Context(), campaignID, draftID); err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "campaign.ai_draft_approved", "campaign", campaignID,
		fmt.Sprintf(`{"draft_id":%d}`, draftID))
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "ai_draft_approved", "campaign_id": campaignID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRejectAIDraft(w http.ResponseWriter, r *http.Request) {
	campaignID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор кампании.")
		return
	}
	draftID, err := pathValueID(r, "draftID")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор черновика.")
		return
	}
	if err := s.deps.Store.RejectAIDraft(r.Context(), campaignID, draftID); err != nil {
		writeStoreError(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "campaign.ai_draft_rejected", "campaign", campaignID,
		fmt.Sprintf(`{"draft_id":%d}`, draftID))
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "ai_draft_rejected", "campaign_id": campaignID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
