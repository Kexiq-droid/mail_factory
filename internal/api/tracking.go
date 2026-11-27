package api

import (
	"net/http"
	"net/url"
	"strings"
)

var trackingPixel = []byte{
	0x47, 0x49, 0x46, 0x38, 0x39, 0x61, 0x01, 0x00, 0x01, 0x00, 0x80, 0x00, 0x00,
	0x00, 0x00, 0x00, 0xff, 0xff, 0xff, 0x21, 0xf9, 0x04, 0x01, 0x00, 0x00, 0x00,
	0x00, 0x2c, 0x00, 0x00, 0x00, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x02, 0x02,
	0x44, 0x01, 0x00, 0x3b,
}

func (s *Server) handleTrackingOpen(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		http.NotFound(w, r)
		return
	}
	if _, err := s.deps.Store.TrackingToken(r.Context(), token); err != nil {
		http.NotFound(w, r)
		return
	}
	ua := strings.ToLower(r.UserAgent())
	bot := ua == "" || strings.Contains(ua, "bot") || strings.Contains(ua, "crawler") ||
		strings.Contains(ua, "spider") || strings.Contains(ua, "curl") || strings.Contains(ua, "python")
	_ = s.deps.Store.RecordTrackingEvent(r.Context(), token, bot)
	w.Header().Set("Content-Type", "image/gif")
	w.Header().Set("Cache-Control", "no-store, max-age=0")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(trackingPixel)
}

func (s *Server) handleTrackingClick(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		http.NotFound(w, r)
		return
	}
	info, err := s.deps.Store.TrackingToken(r.Context(), token)
	if err != nil || info.Kind != "click" {
		http.NotFound(w, r)
		return
	}
	target, err := url.Parse(info.TargetURL)
	if err != nil || target.Host == "" || (target.Scheme != "http" && target.Scheme != "https") {
		http.NotFound(w, r)
		return
	}
	ua := strings.ToLower(r.UserAgent())
	bot := ua == "" || strings.Contains(ua, "bot") || strings.Contains(ua, "crawler") ||
		strings.Contains(ua, "spider") || strings.Contains(ua, "curl") || strings.Contains(ua, "python")
	_ = s.deps.Store.RecordTrackingEvent(r.Context(), token, bot)
	http.Redirect(w, r, target.String(), http.StatusFound)
}
