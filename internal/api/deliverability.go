package api

import (
	"encoding/json"
	"net/http"

	"github.com/mailpilot-app/mailpilot/internal/deliverability"
	"github.com/mailpilot-app/mailpilot/internal/store"
)

func (s *Server) handleDeliverability(w http.ResponseWriter, r *http.Request) {
	accounts, err := s.deps.Store.EmailAccounts(r.Context())
	if err != nil {
		writeInternal(w, err)
		return
	}
	refresh := r.URL.Query().Get("refresh") == "true"
	withDNS := r.URL.Query().Get("dns") == "true"
	items := []*deliverability.Health{}
	for i := range accounts {
		account := &accounts[i]
		var health *deliverability.Health
		if !refresh {
			score, state, factors, err := s.deps.Store.LatestHealth(r.Context(), account.ID)
			if err == nil {
				health = &deliverability.Health{
					AccountID: account.ID, Email: account.Email, Score: score, State: state, Factors: []deliverability.Factor{},
					Domain: store.EmailDomain(account.Email), CheckedAt: account.LastCheckedAt,
					Disclaimer: "Внутренняя оценка MailPilot не является репутацией провайдера и не предсказывает попадание во входящие.",
				}
				_ = json.Unmarshal([]byte(factors), &health.Factors)
			}
		}
		if health == nil || refresh {
			health = deliverability.Evaluate(r.Context(), s.deps.Store, account, withDNS)
		}
		items = append(items, health)
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": items})
}

func (s *Server) handleAccountHealth(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_id", "Некорректный идентификатор.")
		return
	}
	account, err := s.deps.Store.EmailAccount(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	withDNS := r.URL.Query().Get("dns") == "true"
	health := deliverability.Evaluate(r.Context(), s.deps.Store, account, withDNS)
	writeJSON(w, http.StatusOK, health)
}

func (s *Server) handleDomainCheck(w http.ResponseWriter, r *http.Request) {
	domain := r.URL.Query().Get("domain")
	if domain == "" {
		writeError(w, http.StatusBadRequest, "domain_required", "Укажите домен.")
		return
	}
	writeJSON(w, http.StatusOK, deliverability.CheckDomain(r.Context(), domain))
}
