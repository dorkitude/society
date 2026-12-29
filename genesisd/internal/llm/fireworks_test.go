package llm_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/llm"
)

func TestFireworksClientMeteringAdapterRoutingAndHTTPErrorRelease(t *testing.T) {
	ctx := context.Background()
	led, err := ledger.Open(":memory:", 10*config.MicroUSDPerDollar, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = led.Close() }()

	status := http.StatusOK
	var gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"error":"upstream fail"}`))
			return
		}
		gotModel = "ok"
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"action\":\"noop\"}"}}],"usage":{"prompt_tokens":1000,"completion_tokens":200}}`))
	}))
	defer srv.Close()

	client := llm.NewFireworksClient(srv.URL, "fw-test-key", led)
	resp, err := client.Complete(ctx, llm.CompletionRequest{
		ModelID:        "accounts/fireworks/models/glm-5p3-flash",
		AdapterID:      "accounts/society/models/sagan-lora-v1",
		Messages:       []llm.Message{{Role: "user", Content: "hello"}},
		MaxTokens:      256,
		SpendCategory:  ledger.SpendBaseTick,
		CitizenID:      "cit-0001",
		InputUSDPer1M:  0.25,
		OutputUSDPer1M: 0.75,
	})
	if err != nil || gotModel != "ok" || resp.ModelUsed != "accounts/society/models/sagan-lora-v1" {
		t.Fatalf("unexpected Complete result: resp=%+v err=%v", resp, err)
	}
	// 1000*0.25 + 200*0.75 = 250 + 150 = 400 micro-USD.
	if resp.ActualMicroUSD != 400 {
		t.Fatalf("expected 400 micro-USD, got %d", resp.ActualMicroUSD)
	}

	// Explicit upstream 500 releases reservation back to 0!
	status = http.StatusInternalServerError
	if _, err := client.Complete(ctx, llm.CompletionRequest{
		ModelID:       "accounts/fireworks/models/glm-5p3-flash",
		Messages:      []llm.Message{{Role: "user", Content: "fail"}},
		SpendCategory: ledger.SpendBaseTick,
	}); err == nil {
		t.Fatalf("expected error on 500")
	}
	spent, _ := led.MonthlySpendMicroUSD(ctx, ledger.MonthKey(time.Now()))
	if spent != 400 {
		t.Fatalf("expected 500 error reservation released (total spent=400), got %d", spent)
	}
}
