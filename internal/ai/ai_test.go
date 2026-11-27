package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestChatOpenAICompatible(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		var request struct {
			Model string `json:"model"`
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		if request.Model != "test-model" {
			http.Error(w, "bad model", http.StatusBadRequest)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model":   "test-model",
			"choices": []map[string]any{{"message": map[string]string{"content": "Готовый текст"}}},
			"usage":   map[string]int{"prompt_tokens": 12, "completion_tokens": 5},
		})
	}))
	defer server.Close()
	result, err := Chat(context.Background(), Config{
		BaseURL: server.URL, Model: "test-model", APIKey: "test-key", Temperature: 0.2, MaxTokens: 100, Timeout: 5 * time.Second,
	}, "system", "user")
	if err != nil {
		t.Fatal(err)
	}
	if result.Text != "Готовый текст" || result.PromptTokens != 12 || result.CompletionTokens != 5 {
		t.Fatalf("unexpected result %+v", result)
	}
}

func TestRenderPrompt(t *testing.T) {
	out, missing := render("Привет, {{first_name}} из {{company_name|вашей компании}}! {{unknown}}", map[string]string{"first_name": "Иван", "company_name": ""})
	if out != "Привет, Иван из вашей компании! " {
		t.Fatalf("unexpected output %q", out)
	}
	if len(missing) != 1 || missing[0] != "unknown" {
		t.Fatalf("unexpected missing %v", missing)
	}
}
