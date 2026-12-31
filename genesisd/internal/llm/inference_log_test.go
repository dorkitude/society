package llm_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/llm"
)

func TestFireworksClientLogsPromptsCoTAndTokensSharded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices": [{
				"finish_reason": "stop",
				"message": {
					"content": "{\"actions\":[{\"action\":\"labor_shift\"}]}",
					"reasoning_content": "Let me carefully weigh my 8 AP budget."
				}
			}],
			"usage": {
				"prompt_tokens": 1200,
				"completion_tokens": 350,
				"total_tokens": 1550,
				"prompt_tokens_details": {"cached_tokens": 200},
				"completion_tokens_details": {"reasoning_tokens": 240}
			}
		}`))
	}))
	defer srv.Close()

	spoolDir := t.TempDir()
	client := llm.NewFireworksClient(srv.URL, "test-key", nil)
	client.SetInferenceLog(spoolDir, "testville")

	resp, err := client.Complete(context.Background(), llm.CompletionRequest{
		ModelID:       "test-reasoning-model",
		Messages:      []llm.Message{{Role: "system", Content: "You are a citizen."}, {Role: "user", Content: "Day 12"}},
		MaxTokens:     2048,
		Temperature:   0.6,
		SpendCategory: ledger.SpendBaseTick,
		CitizenID:     "cit-0042",
		LogType:       "citizen_turn",
		Tick:          12,
		Metadata:      map[string]any{"tier": "scholar"},
	})
	if err != nil {
		t.Fatalf("Complete: %v", err)
	}
	if resp.ReasoningTokens != 240 || resp.ReasoningContent == "" {
		t.Fatalf("expected reasoning captured, got tok=%d text=%q", resp.ReasoningTokens, resp.ReasoningContent)
	}

	now := time.Now().UTC()
	dir := filepath.Join(spoolDir, now.Format("2006"), now.Format("01"), now.Format("02"), "citizen_turn")
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("expected 1 sharded JSONL file in %s, err=%v entries=%v", dir, err, entries)
	}
	raw, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	var rec llm.InferenceLogRecord
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(raw))), &rec); err != nil {
		t.Fatalf("invalid jsonl: %v", err)
	}
	if rec.Type != "citizen_turn" || rec.Society != "testville" || rec.Tick != 12 || rec.ActorID != "cit-0042" {
		t.Fatalf("unexpected metadata: %+v", rec)
	}
	if len(rec.PromptMessages) != 2 || rec.PromptMessages[1].Content != "Day 12" {
		t.Fatalf("prompt messages not logged: %+v", rec.PromptMessages)
	}
	if rec.ReasoningText != "Let me carefully weigh my 8 AP budget." || rec.ReasoningTokens != 240 || rec.CacheReadTokens != 200 {
		t.Fatalf("CoT/tokens mismatch: %+v", rec)
	}
	if rec.InputTokens != 1200 || rec.OutputTokens != 350 || rec.TotalTokens != 1550 {
		t.Fatalf("usage mismatch: %+v", rec)
	}
}
