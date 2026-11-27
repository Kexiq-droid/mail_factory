package security

import (
	"net"
	"net/http"
	"strings"
)

func ValidateHost(r *http.Request, allowedHost string) bool {
	host := strings.ToLower(r.Host)
	allowed := strings.ToLower(allowedHost)
	if host == allowed {
		return true
	}
	// The app is opened via 127.0.0.1; localhost is accepted for developer
	// convenience but the port must always match.
	h, p, err := net.SplitHostPort(host)
	if err != nil {
		return false
	}
	ah, ap, err := net.SplitHostPort(allowed)
	if err != nil || p != ap {
		return false
	}
	return h == ah || (h == "localhost" && ah == "127.0.0.1")
}

func ValidateOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		// Same-origin GETs normally omit Origin. State-changing requests are
		// separately protected by the CSRF header.
		return true
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return strings.EqualFold(origin, scheme+"://"+r.Host)
}

func SetSecurityHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; connect-src 'self'; frame-src 'self' blob:; media-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=(), usb=()")
	h.Set("Cache-Control", "no-store")
}

func IsLoopbackRemote(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}
