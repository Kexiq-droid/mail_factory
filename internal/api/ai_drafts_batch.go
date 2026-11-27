package api

import (
	"fmt"
	"net/http"
)

func (s *Server) handleApproveAllAIDrafts(w http.ResponseWriter, r *http.Request) {
	campaignID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор кампании.")
		return
	}
	count, err := s.deps.Store.ApproveAllAIDrafts(r.Context(), campaignID)
	if err != nil {
		writeInternal(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "campaign.ai_drafts_approved_all", "campaign", campaignID,
		fmt.Sprintf(`{"count":%d}`, count))
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "ai_drafts_approved_all", "campaign_id": campaignID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": count})
}

func (s *Server) handleRejectAllAIDrafts(w http.ResponseWriter, r *http.Request) {
	campaignID, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор кампании.")
		return
	}
	count, err := s.deps.Store.RejectAllAIDrafts(r.Context(), campaignID)
	if err != nil {
		writeInternal(w, err)
		return
	}
	s.deps.Store.Audit(r.Context(), "campaign.ai_drafts_rejected_all", "campaign", campaignID,
		fmt.Sprintf(`{"count":%d}`, count))
	s.deps.Hub.Publish("campaigns", map[string]any{"action": "ai_drafts_rejected_all", "campaign_id": campaignID})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "count": count})
}
