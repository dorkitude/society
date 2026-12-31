package store

import (
	"context"
	"strings"
	"testing"

	"github.com/self-governing-society/society/internal/models"
)

func seedTestCitizen(t *testing.T, st *Store, id, handle string) {
	t.Helper()
	_, err := st.CreateCitizen(context.Background(), models.Citizen{
		ID:          id,
		Handle:      handle,
		DisplayName: handle,
		Status:      "active",
		Role:        models.RoleGeneral,
		SoulMD:      "Test soul",
	})
	if err != nil {
		t.Fatalf("seed citizen %s: %v", id, err)
	}
}

func TestExpandedItemCatalogAndCrafting(t *testing.T) {
	if len(ExpandedItemCatalog) != 84 {
		t.Fatalf("expected 84 expanded items, got %d", len(ExpandedItemCatalog))
	}
	seen := map[string]bool{}
	for _, it := range ExpandedItemCatalog {
		if seen[it.Code] {
			t.Fatalf("duplicate item code: %s", it.Code)
		}
		seen[it.Code] = true
		if _, ok := MerchantShipBuyPrices[it.Code]; !ok {
			t.Fatalf("item %s missing from MerchantShipBuyPrices", it.Code)
		}
	}
	imports := RotatingShipImportsForTick(206)
	if len(imports) != 4 {
		t.Fatalf("expected 4 rotating ship imports, got %d", len(imports))
	}

	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	seedTestCitizen(t, st, "cit-1", "smith")
	if err := st.AddPackItem(ctx, "cit-1", "bog_iron_ore", "Heavy Bog Iron Ore", "resource", 1, 0, 10, 1); err != nil {
		t.Fatal(err)
	}
	if err := st.AddPackItem(ctx, "cit-1", "coal_seam", "Black Seam Coal Chunk", "resource", 1, 0, 8, 1); err != nil {
		t.Fatal(err)
	}
	drop, note, err := st.CraftSupplyItem(ctx, "cit-1", "wrought_iron_nails", 1)
	if err != nil {
		t.Fatalf("CraftSupplyItem: %v", err)
	}
	if drop.Qty != 3 || !strings.Contains(note, "catalyst bonus") {
		t.Fatalf("expected catalyst bonus qty=3, got qty=%d note=%q", drop.Qty, note)
	}
}

func TestBackroomsCompactsPamphletsBountiesBarterAuctionsInsurance(t *testing.T) {
	st, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	seedTestCitizen(t, st, "cit-a", "baron-a")
	seedTestCitizen(t, st, "cit-b", "baron-b")
	seedTestCitizen(t, st, "cit-c", "investigator-c")

	// 1. Private Backroom isolation & leak
	br, err := st.OpenBackroom(ctx, "cit-a", "Landlord Syndicate", "Private rent coordination", []string{"cit-b"})
	if err != nil {
		t.Fatalf("OpenBackroom: %v", err)
	}
	if _, err := st.SpeakInParlor(ctx, br.ID, "cit-c", "trying to sneak in"); err == nil {
		t.Fatal("expected non-member cit-c to be rejected from private backroom")
	}
	if _, err := st.SpeakInParlor(ctx, br.ID, "cit-a", "Hold rents at 12 Lumens"); err != nil {
		t.Fatalf("member post failed: %v", err)
	}
	recentPub, _ := st.ListRecentParlorMessages(ctx, 20)
	for _, m := range recentPub {
		if m.ParlorID == br.ID {
			t.Fatal("private backroom message leaked into ListRecentParlorMessages")
		}
	}
	if _, err := st.LeakBackroom(ctx, br.ID, "cit-b", "Whistleblower drop"); err != nil {
		t.Fatalf("LeakBackroom: %v", err)
	}

	// 2. Anonymous Pamphlet + Anti-Context-Rot 2-Slot Cap + Investigation Trace
	for i := 0; i < 3; i++ {
		pub, _, err := st.PublishPamphlet(ctx, "cit-a", "cit-b", "Baron B Betrayed Us", "Secret rent cuts exposed.", 10)
		if err != nil {
			t.Fatalf("PublishPamphlet: %v", err)
		}
		if pub.AuthorID != "" {
			t.Fatal("expected public pamphlet to strip AuthorID")
		}
	}
	brief, err := st.GetCivicIntrigueBrief(ctx, "cit-c", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(brief.HotPamphlets) > 2 {
		t.Fatalf("expected <=2 hot pamphlets for anti-context-rot, got %d", len(brief.HotPamphlets))
	}
	rep, err := st.InvestigateCitizen(ctx, "cit-c", "cit-a", 10)
	if err != nil {
		t.Fatalf("InvestigateCitizen: %v", err)
	}
	if len(rep.TracedPamphlets) == 0 {
		t.Fatal("expected InvestigateCitizen to trace cit-a's anonymous pamphlets")
	}

	// 3. Bulk Item Bounty
	bnty, err := st.PostBounty(ctx, "cit-a", "bulk_items", "winter_turnip", 5, "", "Stock winter cellar", 60, 10)
	if err != nil {
		t.Fatalf("PostBounty: %v", err)
	}
	_ = st.AddPackItem(ctx, "cit-b", "winter_turnip", "Cellar Winter Turnips", "food", 5, 11, 6, 10)
	claimed, err := st.ClaimBounty(ctx, bnty.ID, "cit-b", "", 10)
	if err != nil || claimed.Status != "completed" {
		t.Fatalf("ClaimBounty bulk_items failed: %v", err)
	}

	// 4. Direct Barter (0% tax)
	_ = st.AddPackItem(ctx, "cit-a", "coal_seam", "Black Seam Coal Chunk", "resource", 3, 0, 8, 10)
	_ = st.AddPackItem(ctx, "cit-c", "linen_rope", "Braided Heavy Linen Rope", "crafted", 2, 0, 18, 10)
	swap, err := st.OfferBarter(ctx, "cit-a", "coal_seam", 3, "linen_rope", 1, "Fair trade", 10)
	if err != nil {
		t.Fatalf("OfferBarter: %v", err)
	}
	if _, err := st.AcceptBarter(ctx, swap.ID, "cit-c", 10); err != nil {
		t.Fatalf("AcceptBarter: %v", err)
	}

	// 5. Citizen Auction & Weather Insurance auto-settlement
	_ = st.AddPackItem(ctx, "cit-a", "bronze_coin_hoard", "Clay Jar of Ancient Bronze Coins", "relic", 1, 0, 95, 10)
	auct, err := st.HostAuction(ctx, "cit-a", "item", "bronze_coin_hoard", 1, 50, 10)
	if err != nil {
		t.Fatalf("HostAuction: %v", err)
	}
	if _, _, _, err := st.BidAuction(ctx, auct.ID, "cit-b", 80, 10); err != nil {
		t.Fatalf("BidAuction: %v", err)
	}
	wp, err := st.UnderwriteWeatherPolicy(ctx, "cit-a", "rain", 12, 10, 45, 10)
	if err != nil {
		t.Fatalf("UnderwriteWeatherPolicy: %v", err)
	}
	if _, err := st.BuyWeatherPolicy(ctx, wp.ID, "cit-b", 10); err != nil {
		t.Fatalf("BuyWeatherPolicy: %v", err)
	}
	settlements, err := st.AdvanceCivicIntrigue(ctx, 12, true, false, 8.0)
	if err != nil {
		t.Fatalf("AdvanceCivicIntrigue: %v", err)
	}
	foundAuction, foundIns := false, false
	for _, s := range settlements {
		if strings.HasPrefix(s.Reason, "AUCTION_SETTLED:") {
			foundAuction = true
		}
		if strings.HasPrefix(s.Reason, "WEATHER_INSURANCE_PAYOUT:") && s.ToAccount == "citizen:cit-b" && s.Amount == 45 {
			foundIns = true
		}
	}
	if !foundAuction || !foundIns {
		t.Fatalf("expected both auction and rain insurance settlements, got %+v", settlements)
	}
}
