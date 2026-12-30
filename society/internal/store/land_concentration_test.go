package store

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"testing"

	"github.com/self-governing-society/society/internal/models"
)

func TestLandConcentrationTop10Hold90Percent(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "society.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	// Seed 40 active citizens across all estate tiers.
	tiers := []string{"patrician", "patrician", "merchant", "scholar", "artisan", "freeholder"}
	for i := 1; i <= 40; i++ {
		tier := tiers[(i-1)%len(tiers)]
		if i <= 10 {
			tier = "patrician"
		}
		_, err := st.CreateCitizen(ctx, models.Citizen{
			ID:          fmt.Sprintf("cit-%04d", i),
			Handle:      fmt.Sprintf("citizen-%02d", i),
			DisplayName: fmt.Sprintf("Citizen %d", i),
			Role:        models.RoleGeneral,
			EstateTier:  tier,
			Status:      "active",
			SoulMD:      "soul",
			WorldviewMD: "wv",
		})
		if err != nil {
			t.Fatalf("create citizen %d: %v", i, err)
		}
	}

	parcels, err := st.ListLandParcels(ctx)
	if err != nil {
		t.Fatalf("list parcels: %v", err)
	}
	if len(parcels) != DefaultTotalLandParcels {
		t.Fatalf("expected %d parcels, got %d", DefaultTotalLandParcels, len(parcels))
	}

	byOwner := make(map[string]int)
	for _, p := range parcels {
		byOwner[p.OwnerID]++
	}
	counts := make([]int, 0, len(byOwner))
	for _, c := range byOwner {
		counts = append(counts, c)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(counts)))
	if len(counts) < 11 {
		t.Fatalf("expected >10 landowners, got %d", len(counts))
	}
	top10Sum := 0
	for i := 0; i < 10; i++ {
		top10Sum += counts[i]
	}
	if top10Sum != 900 {
		t.Fatalf("expected Top 10 landowners to own exactly 900 parcels (90%%), got %d (top counts: %v)", top10Sum, counts[:12])
	}
	if counts[0] != 180 {
		t.Fatalf("expected #1 landowner to inherit 180 parcels, got %d", counts[0])
	}

	// Verify bulk SetLandTerms("all", ...) updates all 180 parcels of cit-0001 cleanly.
	if _, err := st.SetLandTerms(ctx, "all", "cit-0001", 7, true, 175); err != nil {
		t.Fatalf("bulk SetLandTerms failed: %v", err)
	}
	after, _ := st.ListLandParcels(ctx)
	updated := 0
	for _, p := range after {
		if p.OwnerID == "cit-0001" {
			if p.RentPerDay != 7 || !p.ForSale || p.SalePrice != 175 {
				t.Fatalf("parcel %s not bulk-updated: %+v", p.ID, p)
			}
			updated++
		}
	}
	if updated != 180 {
		t.Fatalf("expected 180 bulk-updated parcels, got %d", updated)
	}
}
