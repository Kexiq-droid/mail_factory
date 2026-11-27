package store

import "testing"

func TestNormalizeEmailPreservesDotsAndPlusTags(t *testing.T) {
	cases := map[string]string{
		"  John.Doe+news@Example.COM ": "john.doe+news@example.com",
		"a.b@example.ru":               "a.b@example.ru",
	}
	for input, expected := range cases {
		got, err := NormalizeEmail(input)
		if err != nil {
			t.Fatalf("%q: %v", input, err)
		}
		if got != expected {
			t.Fatalf("%q: got %q, want %q", input, got, expected)
		}
	}
}

func TestNormalizeEmailRejectsInvalid(t *testing.T) {
	for _, input := range []string{"", "not-an-email", "Name <a@b.ru>", "a@localhost", "a b@example.com", "a@example"} {
		if _, err := NormalizeEmail(input); err == nil {
			t.Fatalf("expected %q to be rejected", input)
		}
	}
}

func TestTemplateVariablesPreserveDefaultsAndReportMissing(t *testing.T) {
	values := map[string]string{"first_name": "Иван", "company_name": ""}
	out, missing := renderVariables("Здравствуйте, {{first_name}} из {{company_name|вашей компании}}! {{unknown}}", values, true)
	if out != "Здравствуйте, Иван из вашей компании! " {
		t.Fatalf("unexpected output %q", out)
	}
	if len(missing) != 1 || missing[0] != "unknown" {
		t.Fatalf("unexpected missing %v", missing)
	}
}

func TestTemplateHTMLSanitization(t *testing.T) {
	clean := SanitizeEmailHTML(`<p onclick="x()">Hi<script>alert(1)</script><a href="javascript:alert(1)">x</a></p>`)
	if clean == "" {
		t.Fatal("sanitizer returned empty output")
	}
	for _, forbidden := range []string{"script", "javascript:", "onclick"} {
		if containsFold(clean, forbidden) {
			t.Fatalf("sanitized HTML still contains %q: %s", forbidden, clean)
		}
	}
}

func TestValidateWorkflow(t *testing.T) {
	valid := []WorkflowNode{
		{Key: "start", Type: "start"}, {Key: "send", Type: "send_email"}, {Key: "end", Type: "end"},
	}
	if err := ValidateWorkflow(valid, []WorkflowEdge{{Key: "1", Source: "start", Target: "send"}, {Key: "2", Source: "send", Target: "end"}}); err != nil {
		t.Fatalf("valid workflow rejected: %v", err)
	}
	if err := ValidateWorkflow([]WorkflowNode{{Key: "start", Type: "start"}, {Key: "end", Type: "end"}},
		[]WorkflowEdge{{Key: "1", Source: "start", Target: "end"}, {Key: "2", Source: "end", Target: "start"}}); err == nil {
		t.Fatal("cycle was not rejected")
	}
	if err := ValidateWorkflow([]WorkflowNode{{Key: "start", Type: "start"}, {Key: "end", Type: "end"}}, nil); err == nil {
		t.Fatal("start without an outgoing edge was not rejected")
	}
}

func containsFold(value, needle string) bool {
	for i := 0; i+len(needle) <= len(value); i++ {
		if equalFold(value[i:i+len(needle)], needle) {
			return true
		}
	}
	return false
}

func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
