package api_test

import (
	"context"
	"testing"

	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func TestToolRentalsAndClearDayForaging(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cit, err := st.CreateCitizen(ctx, models.Citizen{
		ID:          "cit-forage-1",
		Handle:      "forager-test",
		DisplayName: "Maren Moss",
		Role:        models.RoleGeneral,
		SoulMD:      "SOUL",
		CreatedTick: 1,
	})
	if err != nil {
		t.Fatalf("create citizen: %v", err)
	}

	// 1. Lead-time enforcement: foraging_basket requires 2 Days in advance!
	if _, err := st.BookToolRental(ctx, cit.ID, "foraging_basket", 10, 10); err == nil {
		t.Fatalf("expected same-day foraging_basket booking to be rejected")
	}
	if _, err := st.BookToolRental(ctx, cit.ID, "foraging_basket", 10, 11); err == nil {
		t.Fatalf("expected 1-day-ahead foraging_basket booking to be rejected (requires 2 days)")
	}
	basket, err := st.BookToolRental(ctx, cit.ID, "foraging_basket", 10, 12)
	if err != nil {
		t.Fatalf("expected 2-day-ahead foraging_basket booking to succeed: %v", err)
	}
	if basket.Status != "reserved" || basket.TargetTick != 12 || basket.LeadDays != 2 {
		t.Fatalf("unexpected basket booking: %+v", basket)
	}

	// Duplicate booking on same target day rejected
	if _, err := st.BookToolRental(ctx, cit.ID, "foraging_basket", 10, 12); err == nil {
		t.Fatalf("expected duplicate booking for same target day to be rejected")
	}

	// 1-day-ahead tool (artisan_lathe_bench) accepted for Day 11
	lathe, err := st.BookToolRental(ctx, cit.ID, "artisan_lathe_bench", 10, 11)
	if err != nil {
		t.Fatalf("expected 1-day-ahead artisan_lathe_bench booking to succeed: %v", err)
	}
	if lathe.TargetTick != 11 {
		t.Fatalf("expected lathe target Day 11, got %d", lathe.TargetTick)
	}

	// 2. Advance to Day 11 -> lathe activates; Day 12 -> basket activates (lathe remains in its 4-day pickup window until Day 16!)
	act, exp, err := st.AdvanceToolRentalsForDay(ctx, 11)
	if err != nil || act != 1 || exp != 0 {
		t.Fatalf("Day 11 advance: got act=%d exp=%d err=%v", act, exp, err)
	}
	act, exp, err = st.AdvanceToolRentalsForDay(ctx, 12)
	if err != nil || act != 1 || exp != 0 {
		t.Fatalf("Day 12 advance: expected basket activated (1) and lathe still in pickup window (exp=0), got act=%d exp=%d err=%v", act, exp, err)
	}

	// 3. Hard Clear-Day Foraging Rule: Rainy/Overcast day MUST reject foraging!
	if _, _, err := st.GoForaging(ctx, cit.ID, 12, false, false); err == nil {
		t.Fatalf("expected foraging on non-clear day to be rejected")
	}

	// 4. Clear Day WITH booked Foraging Basket + Post-Rain Bloom -> 3x speed/yield!
	citPlain, err := st.CreateCitizen(ctx, models.Citizen{
		ID:          "cit-forage-2",
		Handle:      "forager-plain",
		DisplayName: "Bram Leaf",
		Role:        models.RoleGeneral,
		SoulMD:      "SOUL",
		CreatedTick: 1,
	})
	if err != nil {
		t.Fatalf("create plain citizen: %v", err)
	}
	dropPlain, _, err := st.GoForaging(ctx, citPlain.ID, 12, true, true)
	if err != nil {
		t.Fatalf("plain clear-day foraging failed: %v", err)
	}
	dropBasket, _, err := st.GoForaging(ctx, cit.ID, 12, true, true)
	if err != nil {
		t.Fatalf("basket clear-day foraging failed: %v", err)
	}
	// Baseline yield on bloom is 3..4 (or 2 for truffles); 3x basket must be >= 6 (3x minimum 2)
	if dropBasket.Qty < 6 {
		t.Fatalf("expected 3x Foraging Basket yield >= 6, got %d (plain=%d)", dropBasket.Qty, dropPlain.Qty)
	}

	// Advance to Day 16 -> used basket becomes status='used', unused lathe expires past its 4-day pickup window!
	if _, _, err := st.AdvanceToolRentalsForDay(ctx, 16); err != nil {
		t.Fatalf("Day 16 advance failed: %v", err)
	}
	list, err := st.ListCitizenToolRentals(ctx, cit.ID, 10)
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 rental records, got %d err=%v", len(list), err)
	}
	var sawUsed, sawExpired bool
	for _, r := range list {
		if r.ID == basket.ID && r.Status == "used" && r.UsesCount == 1 {
			sawUsed = true
		}
		if r.ID == lathe.ID && r.Status == "expired" && r.UsesCount == 0 {
			sawExpired = true
		}
	}
	if !sawUsed || !sawExpired {
		t.Fatalf("expected basket=used & lathe=expired, got: %+v", list)
	}
}
