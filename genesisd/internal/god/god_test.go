package god_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/god"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

func TestGodDecreeInspirationAndIdempotentHelicopterDrop(t *testing.T) {
	ctx := context.Background()
	led, err := ledger.Open(":memory:", 200*config.MicroUSDPerDollar, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = led.Close() }()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Genesis-Token") != "god-tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"path":"` + r.URL.Path + `"}`))
	}))
	defer srv.Close()

	cfg := config.DefaultConfig(t.TempDir(), "TestSociety")
	cfg.SocietyBaseURL = srv.URL
	cfg.GenesisToken = "god-tok"

	ctrl := god.NewController(cfg, led)
	if _, err := ctrl.IssueDivineDecree(ctx, god.DecreeInput{Title: "Theorem Proving", Summary: "Focus on proofs"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ctrl.WhisperInspiration(ctx, "cit-0001", "Sunset", "Propose a sunset clause"); err != nil {
		t.Fatal(err)
	}

	// Helicopter drop deduplicates IDs, ignores empty IDs, and is idempotent on retry with same dropID.
	n1, err := ctrl.FedHelicopterDrop(ctx, "stimulus-q1", []string{"cit-0001", "", "cit-0001", "cit-0002"}, 50, "Q1 stimulus", 1)
	if err != nil || n1 != 2 {
		t.Fatalf("expected 2 unique payouts, got %d err=%v", n1, err)
	}
	n2, err := ctrl.FedHelicopterDrop(ctx, "stimulus-q1", []string{"cit-0001", "cit-0002"}, 50, "Q1 stimulus retry", 1)
	if err != nil || n2 != 0 {
		t.Fatalf("expected 0 duplicate payouts on retry, got %d err=%v", n2, err)
	}

	b1, _ := led.Balance(ctx, ledger.CitizenAccount("cit-0001"))
	if b1 != 50 {
		t.Fatalf("expected exact 50 credits for cit-0001, got %d", b1)
	}
	st, err := ctrl.StatusReport(ctx)
	if err != nil || !st.ConservationOK {
		t.Fatalf("expected valid StatusReport with ConservationOK=true, got %+v err=%v", st, err)
	}
}
