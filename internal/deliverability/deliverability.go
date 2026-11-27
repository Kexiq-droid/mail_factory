package deliverability

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/mailpilot-app/mailpilot/internal/store"
)

type DNSRecord struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	Value  string `json:"value"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

type DomainReport struct {
	Domain    string    `json:"domain"`
	MX        []string  `json:"mx"`
	SPF       DNSRecord `json:"spf"`
	DMARC     DNSRecord `json:"dmarc"`
	DKIM      DNSRecord `json:"dkim"`
	CheckedAt string    `json:"checked_at"`
}

type Factor struct {
	Label  string `json:"label"`
	Delta  int    `json:"delta"`
	Detail string `json:"detail"`
}

type Health struct {
	AccountID  int64         `json:"account_id"`
	Email      string        `json:"email"`
	Score      *int          `json:"score"`
	State      string        `json:"data_state"`
	Factors    []Factor      `json:"factors"`
	Domain     string        `json:"domain"`
	DNS        *DomainReport `json:"dns,omitempty"`
	CheckedAt  string        `json:"checked_at"`
	Disclaimer string        `json:"disclaimer"`
}

var selectors = []string{"default", "google", "selector1", "selector2", "k1", "s1", "s2", "mail", "dkim"}

func CheckDomain(ctx context.Context, domain string) *DomainReport {
	domain = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(domain)), ".")
	report := &DomainReport{Domain: domain, CheckedAt: store.NowUTC()}
	report.SPF = checkSPF(ctx, domain)
	report.DMARC = checkDMARC(ctx, domain)
	report.DKIM = checkDKIM(ctx, domain)
	if mx, err := net.DefaultResolver.LookupMX(ctx, domain); err == nil {
		for _, record := range mx {
			report.MX = append(report.MX, fmt.Sprintf("%s (priority %d)", strings.TrimSuffix(record.Host, "."), record.Pref))
		}
	}
	return report
}

func checkSPF(ctx context.Context, domain string) DNSRecord {
	record := DNSRecord{Type: "TXT", Name: domain, Status: "missing"}
	txts, err := net.DefaultResolver.LookupTXT(ctx, domain)
	if err != nil {
		record.Note = "DNS-запрос не удался: " + err.Error()
		return record
	}
	for _, txt := range txts {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(txt)), "v=spf1") {
			record.Value = txt
			record.Status = "found"
			record.Note = "SPF-запись найдена. Наличие записи не гарантирует корректный проход аутентификации."
			return record
		}
	}
	record.Note = "SPF-запись не найдена. Для доменов, которыми вы не управляете, это не является ошибкой приложения."
	return record
}

func checkDMARC(ctx context.Context, domain string) DNSRecord {
	name := "_dmarc." + domain
	record := DNSRecord{Type: "TXT", Name: name, Status: "missing"}
	txts, err := net.DefaultResolver.LookupTXT(ctx, name)
	if err != nil {
		record.Note = "DMARC не найден или DNS-запрос не удался."
		return record
	}
	for _, txt := range txts {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(txt)), "v=dmarc1") {
			record.Value = txt
			record.Status = "found"
			record.Note = "DMARC-запись найдена. Политика не оценивается как гарантия доставки."
			return record
		}
	}
	record.Note = "DMARC-запись не найдена."
	return record
}

func checkDKIM(ctx context.Context, domain string) DNSRecord {
	for _, selector := range selectors {
		name := selector + "._domainkey." + domain
		txts, err := net.DefaultResolver.LookupTXT(ctx, name)
		if err != nil {
			continue
		}
		for _, txt := range txts {
			if strings.Contains(strings.ToLower(txt), "v=dkim1") || strings.Contains(strings.ToLower(txt), "p=") {
				return DNSRecord{Type: "TXT", Name: name, Status: "found", Value: maskKey(txt),
					Note: "DKIM-запись найдена для известного селектора. Приватный ключ и фактическая подпись не проверялись."}
			}
		}
	}
	return DNSRecord{Type: "TXT", Name: "*._domainkey." + domain, Status: "unknown",
		Note: "DKIM-селектор неизвестен. Отсутствие записи по проверенным селекторам не доказывает отсутствие DKIM. Проверьте Authentication-Results тестового письма."}
}

func maskKey(value string) string {
	if idx := strings.Index(strings.ToLower(value), "p="); idx >= 0 {
		return value[:idx+2] + "••••"
	}
	if len(value) > 80 {
		return value[:80] + "…"
	}
	return value
}

func Evaluate(ctx context.Context, st *store.Store, account *store.EmailAccount, includeDNS bool) *Health {
	h := &Health{
		AccountID: account.ID, Email: account.Email, Domain: store.EmailDomain(account.Email),
		CheckedAt:  store.NowUTC(),
		Disclaimer: "Внутренняя оценка MailPilot не является репутацией провайдера и не предсказывает попадание во входящие.",
	}
	score := 50
	factors := []Factor{}
	add := func(label string, delta int, detail string) {
		score += delta
		factors = append(factors, Factor{Label: label, Delta: delta, Detail: detail})
	}
	if account.Status == "connected" {
		add("Подключение", 20, "SMTP/IMAP проверены")
	} else if account.Status == "error" {
		add("Подключение", -30, "Последняя проверка выявила ошибку")
	} else {
		add("Подключение", -10, "Аккаунт ещё не проверен")
	}
	if account.LastError != "" {
		add("Последняя ошибка", -10, account.LastError)
	}
	if account.LastSyncAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, account.LastSyncAt); err == nil {
			if time.Since(t) < time.Hour {
				add("Синхронизация", 15, "Входящие синхронизированы менее часа назад")
			} else if time.Since(t) < 24*time.Hour {
				add("Синхронизация", 8, "Синхронизация была в течение суток")
			} else {
				add("Синхронизация", -10, "Данные входящих устарели")
			}
		}
	} else {
		add("Синхронизация", -5, "Синхронизация ещё не выполнялась")
	}
	var failed, bounced, accepted int
	_ = st.DB.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(CASE WHEN status IN ('failed','delivery_unknown') THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status='bounced' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN status='accepted' THEN 1 ELSE 0 END),0)
		FROM outbound_messages WHERE account_id=? AND created_at>=?`, account.ID, time.Now().AddDate(0, 0, -7).UTC().Format(time.RFC3339Nano)).
		Scan(&failed, &bounced, &accepted)
	if failed > 0 {
		delta := -min(30, failed*3)
		add("Ошибки отправки за 7 дней", delta, fmt.Sprintf("%d ошибок", failed))
	}
	if bounced > 0 {
		delta := -min(35, bounced*8)
		add("Возвраты за 7 дней", delta, fmt.Sprintf("%d возвратов", bounced))
	}
	if accepted > 0 {
		add("Фактические отправления", 10, fmt.Sprintf("%d принятых писем за 7 дней", accepted))
	}
	if includeDNS {
		dns := CheckDomain(ctx, h.Domain)
		h.DNS = dns
		if dns.SPF.Status == "found" {
			add("SPF", 8, "Запись найдена")
		} else if dns.SPF.Status == "missing" {
			add("SPF", -6, "Запись не найдена; для чужого домена это может быть вне вашего контроля")
		}
		if dns.DMARC.Status == "found" {
			add("DMARC", 8, "Запись найдена")
		} else if dns.DMARC.Status == "missing" {
			add("DMARC", -6, "Запись не найдена")
		}
		if dns.DKIM.Status == "found" {
			add("DKIM", 8, "Запись найдена для известного селектора")
		} else {
			add("DKIM", 0, "Селектор неизвестен — недостаточно данных")
		}
	}
	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}
	if account.Status == "unverified" && accepted == 0 && account.LastSyncAt == "" {
		h.Score = nil
		h.State = "insufficient"
	} else {
		h.Score = &score
		h.State = "calculated"
	}
	h.Factors = factors
	encoded, _ := json.Marshal(factors)
	_ = st.SaveHealthSnapshot(ctx, account.ID, h.Score, h.State, string(encoded))
	return h
}
