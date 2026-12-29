package search_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/search"
)

func TestBraveClientMeteringCreditAndSightDraughtRefunds(t *testing.T) {
	ctx := context.Background()
	led, err := ledger.Open(":memory:", 100*config.MicroUSDPerDollar, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = led.Close() }()

	_, _ = led.MintToTreasury(ctx, 200, "seed", 0)
	_, _ = led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount("c1"), 100, "seed", 0, "")

	failMode := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Subscription-Token") != "brave-test-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if failMode {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"web":{"results":[{"title":"ArXiv Paper","url":"https://arxiv.org/abs/1","description":"Key finding"}]}}`))
	}))
	defer srv.Close()

	cfg := config.DefaultConfig(t.TempDir(), "TestSociety")
	cfg.BraveBaseURL = srv.URL
	cfg.BraveAPIKey = "brave-test-key"
	cfg.BraveQueryPriceCredits = 5

	client := search.NewBraveClient(cfg, led)
	results, charged, err := client.Search(ctx, "c1", "Multi-LoRA", 1, 3)
	if err != nil || len(results) != 1 || charged != 5 {
		t.Fatalf("expected 1 result & 5 credits charged, got res=%+v charged=%d err=%v", results, charged, err)
	}

	// Upstream 500 refunds credits!
	failMode = true
	if _, _, err := client.Search(ctx, "c1", "fail query", 1, 3); err == nil {
		t.Fatalf("expected error on 500")
	}
	balAfter, _ := led.Balance(ctx, ledger.CitizenAccount("c1"))
	if balAfter != 95 {
		t.Fatalf("expected refunded balance 95, got %d", balAfter)
	}

	// Buy a 1-charge Sight Draught; upstream 500 MUST refund the Sight Draught charge too!
	month := ledger.MonthKey(time.Now())
	if _, err := led.BuyPotion(ctx, "c1", ledger.PotionSightDraught, 10, 1, 4, 1, month); err != nil {
		t.Fatal(err)
	}
	if _, _, err := client.Search(ctx, "c1", "potion fail query", 1, 3); err == nil {
		t.Fatalf("expected error on 500")
	}
	stillHasPotion, _ := led.HasActivePotion(ctx, "c1", ledger.PotionSightDraught, 1)
	if !stillHasPotion {
		t.Fatalf("expected Sight Draught charge to be refunded after upstream 500!")
	}
	if err := led.VerifyConservation(ctx); err != nil {
		t.Fatal(err)
	}
}
