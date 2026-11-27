package store

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"time"
)

func NormalizeEmail(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("email is required")
	}
	if len(value) > 254 || strings.ContainsAny(value, "\r\n\t ") {
		return "", errors.New("invalid email address")
	}
	addr, err := mail.ParseAddress(value)
	if err != nil {
		return "", errors.New("invalid email address")
	}
	if addr.Name != "" || addr.Address != value {
		return "", errors.New("email must contain only an address")
	}
	at := strings.LastIndex(value, "@")
	if at <= 0 || at == len(value)-1 {
		return "", errors.New("invalid email address")
	}
	local, domain := value[:at], strings.ToLower(value[at+1:])
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", errors.New("email domain is invalid")
	}
	// Lowercasing the local part is safe for matching in this application and
	// preserves every dot and plus-tag. We never rewrite the address itself.
	return strings.ToLower(local) + "@" + domain, nil
}

func EmailDomain(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 0 {
		return ""
	}
	return strings.ToLower(email[at+1:])
}

func IsValidEmailSyntax(email string) bool {
	_, err := NormalizeEmail(email)
	return err == nil
}

func CleanString(s string, max int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) > max {
		r := []rune(s)
		s = string(r[:max])
	}
	return s
}

func NormalizeTag(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("tag name is required")
	}
	if len([]rune(name)) > 40 {
		return "", errors.New("tag name is too long")
	}
	return name, nil
}

func ParseTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.Parse(layout, value); err == nil {
			if layout == "2006-01-02" {
				return t.UTC(), nil
			}
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid time %q", value)
}

func FormatDBTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}
