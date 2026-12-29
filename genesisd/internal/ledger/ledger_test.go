package ledger_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"sync"
	"testing"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

func TestLedgerConservationIdempotencyRetryAndZeroBudgetFreeze(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "ledger.db")
	led, err := ledger.Open(dbPath, 200*config.MicroUSDPerDollar, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = led.Close() }()

	if _, err := led.MintToTreasury(ctx, 1000, "initial", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount("c1"), 100, "seed", 1, "seed-c1"); err != nil {
		t.Fatal(err)
	}
	// Drain c1 completely to 0 using idem key "drain-1".
	if _, err := led.Transfer(ctx, ledger.CitizenAccount("c1"), ledger.AccountSinkCompute, 100, "fee", 1, "drain-1"); err != nil {
		t.Fatal(err)
	}
	// Retry with exact same idem key when balance is 0 MUST return ErrDuplicateIdemKey, NOT ErrInsufficientFunds!
	if _, err := led.Transfer(ctx, ledger.CitizenAccount("c1"), ledger.AccountSinkCompute, 100, "fee", 1, "drain-1"); !errors.Is(err, ledger.ErrDuplicateIdemKey) {
		t.Fatalf("expected ErrDuplicateIdemKey on retry at 0 balance, got %v", err)
	}

	// Concurrent transfers preserve conservation.
	_, _ = led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount("c2"), 100, "seed", 1, "")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			_, _ = led.Transfer(ctx, ledger.CitizenAccount("c2"), ledger.AccountSinkCompute, 10, fmt.Sprintf("spend-%d", n), 1, "")
		}(i)
	}
	wg.Wait()
	if err := led.VerifyConservation(ctx); err != nil {
		t.Fatalf("conservation violated: %v", err)
	}

	// $0 budget cap MUST act as a hard freeze (never unlimited!).
	frozen, err := ledger.Open(":memory:", 0, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = frozen.Close() }()
	if _, err := frozen.ReserveBudget(ctx, "2026-12", ledger.SpendBaseTick, "glm", "c1", 1); !errors.Is(err, ledger.ErrBudgetExceeded) {
		t.Fatalf("expected ErrBudgetExceeded on $0 cap, got %v", err)
	}
}

func TestUSDBudgetOverflowSREReserveAndChronoPotionCharges(t *testing.T) {
	ctx := context.Background()
	led, err := ledger.Open(":memory:", 10*config.MicroUSDPerDollar, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = led.Close() }()

	const month = "2026-12"
	r1, err := led.ReserveBudget(ctx, month, ledger.SpendBaseTick, "glm-flash", "c1", 8*config.MicroUSDPerDollar)
	if err != nil {
		t.Fatal(err)
	}
	if err := led.FinalizeSpend(ctx, r1, 1000, 500, 8*config.MicroUSDPerDollar); err != nil {
		t.Fatal(err)
	}
	// Double finalization rejected.
	if err := led.FinalizeSpend(ctx, r1, 0, 0, 0); !errors.Is(err, ledger.ErrReservationClosed) {
		t.Fatalf("expected ErrReservationClosed on double finalize, got %v", err)
	}
	// Overflow-huge estimate rejected safely.
	if _, err := led.ReserveBudget(ctx, month, ledger.SpendBaseTick, "glm", "c1", math.MaxInt64); !errors.Is(err, ledger.ErrBudgetExceeded) {
		t.Fatalf("expected ErrBudgetExceeded on MaxInt64 estimate, got %v", err)
	}
	// Non-SRE blocked at $9.50 > $9.00; SRE allowed up to $10.00.
	if _, err := led.ReserveBudget(ctx, month, ledger.SpendPotion, "kimi-k3", "c1", 1_500_000); !errors.Is(err, ledger.ErrBudgetExceeded) {
		t.Fatalf("expected ErrBudgetExceeded for non-SRE into reserve, got %v", err)
	}
	if _, err := led.ReserveBudget(ctx, month, ledger.SpendSREIncident, "kimi-k3", "SRE", 1_500_000); err != nil {
		t.Fatalf("expected SRE reserve allowed, got %v", err)
	}

	// Potions: exact N-tick duration + chrono_tonic charge exhaustion check!
	_, _ = led.MintToTreasury(ctx, 500, "seed", 1)
	_, _ = led.Transfer(ctx, ledger.AccountTreasury, ledger.CitizenAccount("c1"), 400, "seed", 1, "")

	// Elixir bought at tick 1 with duration 2 ticks -> active on ticks 1 & 2, expired on tick 3!
	if _, err := led.BuyPotion(ctx, "c1", ledger.PotionElixirOfInsight, 40, 1, 2, 0, month); err != nil {
		t.Fatal(err)
	}
	a1, _ := led.HasActivePotion(ctx, "c1", ledger.PotionElixirOfInsight, 1)
	a2, _ := led.HasActivePotion(ctx, "c1", ledger.PotionElixirOfInsight, 2)
	a3, _ := led.HasActivePotion(ctx, "c1", ledger.PotionElixirOfInsight, 3)
	if !a1 || !a2 || a3 {
		t.Fatalf("expected exact 2-tick elixir [1,2], got t1=%v t2=%v t3=%v", a1, a2, a3)
	}

	// Chrono-Tonic with 1 charge -> HasActivePotion MUST become false after consuming 1 charge!
	if _, err := led.BuyPotion(ctx, "c1", ledger.PotionChronoTonic, 10, 1, 4, 1, month); err != nil {
		t.Fatal(err)
	}
	potID, err := led.ConsumePotionCharge(ctx, "c1", ledger.PotionChronoTonic, 1)
	if err != nil || potID == "" {
		t.Fatalf("expected consumed chrono_tonic potionID, got %q err=%v", potID, err)
	}
	stillActive, _ := led.HasActivePotion(ctx, "c1", ledger.PotionChronoTonic, 1)
	if stillActive {
		t.Fatalf("chrono_tonic with 0 charges should not be active")
	}
	// Refunding charge restores active status!
	if err := led.RefundPotionCharge(ctx, potID); err != nil {
		t.Fatal(err)
	}
	restored, _ := led.HasActivePotion(ctx, "c1", ledger.PotionChronoTonic, 1)
	if !restored {
		t.Fatalf("expected refunded chrono_tonic to be active again")
	}
}
