package mailservice

import (
	"strings"
	"testing"
)

func TestParseMessageAndClassification(t *testing.T) {
	raw := strings.Join([]string{
		"From: \"Иван Петров\" <client@example.ru>",
		"To: sales@example.com",
		"Subject: =?UTF-8?B?0J7RgtCy0LXRgiDQvdCwINC60L7QvNC80LXRgNGH0LXRgdC60L7QtSDQv9GA0LXQtNC70L7QttC10L3QuNC1?=",
		"Message-ID: <reply-1@example.ru>",
		"In-Reply-To: <sent-1@example.com>",
		"Date: Fri, 27 Nov 2026 10:00:00 +0700",
		"MIME-Version: 1.0",
		"Content-Type: multipart/mixed; boundary=boundary",
		"",
		"--boundary",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"Здравствуйте! Интересно, расскажите подробнее о ценах.",
		"--boundary",
		"Content-Type: application/pdf; name=offer.pdf",
		"Content-Disposition: attachment; filename=offer.pdf",
		"Content-Transfer-Encoding: base64",
		"",
		"JVBERi0xLjQ=",
		"--boundary--",
	}, "\r\n")
	parsed, err := parseMessage([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.MessageID != "reply-1@example.ru" {
		t.Fatalf("unexpected message id %q", parsed.MessageID)
	}
	if parsed.From.Address != "client@example.ru" {
		t.Fatalf("unexpected from %q", parsed.From.Address)
	}
	if parsed.Subject != "Ответ на коммерческое предложение" {
		t.Fatalf("unexpected subject %q", parsed.Subject)
	}
	if len(parsed.Attachments) != 1 || parsed.Attachments[0].Filename != "offer.pdf" {
		t.Fatalf("unexpected attachments %#v", parsed.Attachments)
	}
	category, reason, confidence := classify(parsed)
	if category != "request_for_proposal" && category != "interested" {
		t.Fatalf("unexpected classification %q (%s, %.2f)", category, reason, confidence)
	}
}

func TestParseMessageSanitizesHTML(t *testing.T) {
	raw := strings.Join([]string{
		"From: sender@example.com",
		"To: sales@example.com",
		"Subject: Test",
		"Message-ID: <x@example.com>",
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=utf-8",
		"",
		`<p onclick="evil()">Hello<script>alert(1)</script><a href="javascript:alert(1)">link</a></p>`,
	}, "\r\n")
	parsed, err := parseMessage([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(parsed.HTML), "script") || strings.Contains(strings.ToLower(parsed.HTML), "javascript:") {
		t.Fatalf("HTML was not sanitized: %s", parsed.HTML)
	}
}

func TestClassificationUnsubscribe(t *testing.T) {
	parsed := &parsedMail{Subject: "Re: предложение", Text: "Пожалуйста, отпишите меня от рассылки."}
	category, _, _ := classify(parsed)
	if category != "unsubscribe" {
		t.Fatalf("unexpected category %q", category)
	}
}

func TestClassificationDoesNotUseSubjectAloneForReply(t *testing.T) {
	parsed := &parsedMail{Subject: "Re: коммерческое предложение", Text: "Спасибо, не интересно."}
	category, _, _ := classify(parsed)
	if category != "not_interested" {
		t.Fatalf("unexpected category %q", category)
	}
}
