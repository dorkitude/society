package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/self-governing-society/society/internal/models"
)

func TestCoreParlorsAndHappinessBoost(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "society.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()

	for _, id := range []string{"cit-0001", "cit-0002"} {
		if _, err := st.CreateCitizen(ctx, models.Citizen{
			ID: id, Handle: id, DisplayName: id, Status: "active", Role: models.RoleGeneral,
		}); err != nil {
			t.Fatalf("create %s: %v", id, err)
		}
	}
	_, _ = st.AdvanceTick(ctx)

	parlors, err := st.ListParlors(ctx)
	if err != nil || len(parlors) < 5 {
		t.Fatalf("expected >=5 built-in standing parlors, got %d err=%v", len(parlors), err)
	}

	if _, err := st.ComputeAndRecordDailyHappiness(ctx, 1, map[string]int64{"citizen:cit-0001": 100, "citizen:cit-0002": 100}); err != nil {
		t.Fatalf("baseline snap: %v", err)
	}
	before, err := st.GetCitizenFlourishingBrief(ctx, "cit-0001")
	if err != nil {
		t.Fatalf("before brief: %v", err)
	}

	if _, err := st.SpeakInParlor(ctx, "#hearth", "cit-0002", "Anyone trading arrows before the ship docks?"); err != nil {
		t.Fatalf("speak cit-0002: %v", err)
	}
	if _, err := st.SpeakInParlor(ctx, "hearth", "cit-0001", "I have 6 arrow bundles at Ł7!"); err != nil {
		t.Fatalf("speak cit-0001 hearth: %v", err)
	}
	if _, err := st.SpeakInParlor(ctx, "#bourse", "cit-0001", "Listing arrows on the market floor now."); err != nil {
		t.Fatalf("speak cit-0001 bourse: %v", err)
	}

	recent, err := st.ListRecentParlorMessages(ctx, 10)
	if err != nil || len(recent) != 3 {
		t.Fatalf("expected 3 recent chat messages, got %d err=%v", len(recent), err)
	}

	if _, err := st.ComputeAndRecordDailyHappiness(ctx, 2, map[string]int64{"citizen:cit-0001": 100, "citizen:cit-0002": 100}); err != nil {
		t.Fatalf("after snap: %v", err)
	}
	after, err := st.GetCitizenFlourishingBrief(ctx, "cit-0001")
	if err != nil {
		t.Fatalf("after brief: %v", err)
	}
	if after.Latest.Belonging <= before.Latest.Belonging+15 {
		t.Fatalf("expected Belonging boost >15 from chat, before=%.1f after=%.1f", before.Latest.Belonging, after.Latest.Belonging)
	}
	if after.Latest.MentalHealth <= before.Latest.MentalHealth+5 {
		t.Fatalf("expected MentalHealth boost >5 from chat, before=%.1f after=%.1f", before.Latest.MentalHealth, after.Latest.MentalHealth)
	}
	if after.Latest.Renown <= before.Latest.Renown+4 {
		t.Fatalf("expected Renown boost >4 from chat, before=%.1f after=%.1f", before.Latest.Renown, after.Latest.Renown)
	}
	if len(after.Friends) == 0 {
		t.Fatalf("expected organic friendship formed from chatting in same channel")
	}
}
