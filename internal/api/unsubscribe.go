package api

import (
	"html"
	"net/http"
	"strings"
)

func (s *Server) handleUnsubscribePage(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		s.renderUnsubscribe(w, http.StatusNotFound, "Ссылка не найдена", "Проверьте ссылку или свяжитесь с отправителем.")
		return
	}
	if r.Method == http.MethodPost {
		info, applied, err := s.deps.Store.UseUnsubscribeToken(r.Context(), token)
		if err != nil {
			s.renderUnsubscribe(w, http.StatusNotFound, "Ссылка не найдена", "Возможно, ссылка устарела.")
			return
		}
		if !applied {
			s.renderUnsubscribe(w, http.StatusOK, "Вы уже отписаны", "Адрес "+html.EscapeString(info.Email)+" уже находится в списке отписки.")
			return
		}
		s.deps.Hub.Publish("suppression", map[string]any{"action": "unsubscribed", "email": info.Email})
		s.renderUnsubscribe(w, http.StatusOK, "Вы отписаны", "Адрес "+html.EscapeString(info.Email)+" добавлен в глобальный стоп-лист. Повторные письма отправляться не будут.")
		return
	}
	info, err := s.deps.Store.UnsubscribeToken(r.Context(), token)
	if err != nil {
		s.renderUnsubscribe(w, http.StatusNotFound, "Ссылка не найдена", "Возможно, ссылка устарела.")
		return
	}
	if info.Used {
		s.renderUnsubscribe(w, http.StatusOK, "Вы уже отписаны", "Адрес "+html.EscapeString(info.Email)+" уже находится в списке отписки.")
		return
	}
	s.renderUnsubscribe(w, http.StatusOK, "Отписаться от писем?", "Адрес: "+html.EscapeString(info.Email)+". Подтвердите отписку — это действие необратимо для этого адреса.", token)
}

func (s *Server) renderUnsubscribe(w http.ResponseWriter, status int, title, message string, token ...string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	action := ""
	if len(token) > 0 && token[0] != "" {
		action = `<form method="post" action="/u/` + html.EscapeString(token[0]) + `"><button type="submit">Отписаться</button></form>`
	}
	_, _ = w.Write([]byte(`<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + html.EscapeString(title) + ` — MailPilot</title>
<style>body{font-family:system-ui,sans-serif;background:#f6f5f1;color:#14161b;display:grid;place-items:center;min-height:100vh;margin:0}main{max-width:520px;background:#fff;border:1px solid #e2dfd7;border-radius:10px;padding:32px}button{background:#d34c25;color:#fff;border:0;border-radius:6px;padding:10px 18px;font-size:14px;cursor:pointer}p{line-height:1.6;color:#626874}</style></head><body><main><h1>` + html.EscapeString(title) + `</h1><p>` + message + `</p>` + action + `<p style="font-size:12px;color:#8f949e">MailPilot · локальная обработка отписки</p></main></body></html>`))
}
