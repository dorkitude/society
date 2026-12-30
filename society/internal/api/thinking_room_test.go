package api_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/self-governing-society/society/internal/debate"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func TestThinkingRoomsMungerAndDeBono(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	eng := debate.NewEngine(st)

	// Create 10 active citizens so all 7 Munger roles + 6 de Bono hats can be delegated cleanly!
	var cits []models.Citizen
	for i := 1; i <= 10; i++ {
		c, err := st.CreateCitizen(ctx, models.Citizen{
			ID:          fmt.Sprintf("cit-%02d", i),
			Handle:      fmt.Sprintf("thinker-%02d", i),
			DisplayName: fmt.Sprintf("Thinker %d", i),
			Role:        models.RoleGeneral,
			SoulMD:      "SOUL",
			CreatedTick: 1,
		})
		if err != nil {
			t.Fatalf("create citizen %d: %v", i, err)
		}
		cits = append(cits, c)
	}

	// 1. Open a problem_seeking Challenge -> enters seeking_solutions status & delegates 6 de Bono Hats!
	ch, err := eng.ProposeBill(ctx, debate.ProposeBillInput{
		ProposerID:       cits[0].ID,
		Title:            "How Should We Stabilize Winter Food Prices?",
		Summary:          "Seeking creative solutions for winter scarcity without draining Treasury.",
		SpecMD:           "Open creative inquiry across all six thinking hats.",
		BillType:         models.BillTypeProblemSeeking,
		EstimatedCredits: 0,
		FundingSource:    models.FundingTreasury,
		DepositCredits:   10,
	}, 10)
	if err != nil {
		t.Fatalf("propose problem_seeking challenge: %v", err)
	}
	if ch.Status != models.BillStatusSeekingSolutions {
		t.Fatalf("expected status seeking_solutions, got %s", ch.Status)
	}

	assigns, err := st.SeedThinkingRoomRoles(ctx, ch.ID, string(ch.BillType), ch.Title, ch.ProposerID, 10)
	if err != nil {
		t.Fatalf("seed de bono roles: %v", err)
	}
	if len(assigns) != 6 {
		t.Fatalf("expected 6 de Bono hat assignments, got %d", len(assigns))
	}

	// Delegated Green Hat citizen submits lateral idea inside the Challenge Thinking Room!
	greenCit := assigns[4].CitizenID
	entry, firstBonus, err := st.SubmitThinkingRoomEntry(ctx, ch.ID, greenCit, "debono_green", "Po! Issue weather-indexed winter root futures redeemable at communal cellars.", "exploring", "", 11)
	if err != nil || !firstBonus || entry.RoleCode != "debono_green" {
		t.Fatalf("green hat submit failed: entry=%+v bonus=%v err=%v", entry, firstBonus, err)
	}

	// 2. Anyone at any time proposes a concrete Solution linked to the Challenge!
	sol, err := eng.ProposeBill(ctx, debate.ProposeBillInput{
		ProposerID:       cits[1].ID,
		Title:            "Communal Root Cellar & Winter Granary Charter",
		Summary:          "Solution to winter food scarcity: reserve 15% of autumn surplus.",
		SpecMD:           "Concrete votable solution inspired by Green Hat lateral brainstorming.",
		BillType:         models.BillTypeSolution,
		EstimatedCredits: 120,
		FundingSource:    models.FundingTreasury,
		FundingDetail:    "Funded via 5% seasonal export tax surplus",
		DepositCredits:   20,
	}, 12)
	if err != nil {
		t.Fatalf("propose solution: %v", err)
	}
	if sol.Status != models.BillStatusBlindOpening {
		t.Fatalf("expected solution to enter standard voting lifecycle (blind_opening), got %s", sol.Status)
	}
	if err := st.LinkChallengeSolution(ctx, ch.ID, sol.ID, cits[1].ID, 12); err != nil {
		t.Fatalf("link challenge solution: %v", err)
	}

	// Seed 7 Charlie Munger mental model roles for the Solution Proposal!
	mAssigns, err := st.SeedThinkingRoomRoles(ctx, sol.ID, string(sol.BillType), sol.Title, sol.ProposerID, 12)
	if err != nil || len(mAssigns) != 7 {
		t.Fatalf("expected 7 Munger role assignments, got %d err=%v", len(mAssigns), err)
	}

	// Inversion specialist enters Thinking Room, delivers Inversion critique, and records transparent stance!
	invCit := mAssigns[0].CitizenID
	mEntry, bonus, err := st.SubmitThinkingRoomEntry(ctx, sol.ID, invCit, "munger_inversion", "Invert: if granary pricing sits above market, farmers dump spoilage into Treasury while hoarding prime grain.", "oppose", "Flip to support if spoilage inspection is audited.", 13)
	if err != nil || !bonus || mEntry.TransparentStance != "oppose" {
		t.Fatalf("munger inversion submit failed: entry=%+v bonus=%v err=%v", mEntry, bonus, err)
	}

	// Verify challenge snapshot shows linked solution AND solution snapshot points back to parent challenge!
	chSnap, err := st.GetThinkingRoom(ctx, ch.ID)
	if err != nil || chSnap.Framework != "de_bono" || len(chSnap.Solutions) != 1 || chSnap.Solutions[0].SolutionBillID != sol.ID {
		t.Fatalf("unexpected challenge snapshot: %+v err=%v", chSnap, err)
	}
	solSnap, err := st.GetThinkingRoom(ctx, sol.ID)
	if err != nil || solSnap.Framework != "munger" || solSnap.ParentChallenge == nil || solSnap.ParentChallenge.ChallengeID != ch.ID {
		t.Fatalf("unexpected solution snapshot: %+v err=%v", solSnap, err)
	}

	// Verify AdvanceBillLifecycles leaves seeking_solutions Challenge open (never auto-votes it!)
	if _, err := eng.AdvanceBillLifecycles(ctx, 99); err != nil {
		t.Fatalf("advance lifecycles: %v", err)
	}
	var chStatus string
	if err := st.QueryRowReader(ctx, `SELECT status FROM bills WHERE id = ?`, ch.ID).Scan(&chStatus); err != nil || chStatus != string(models.BillStatusSeekingSolutions) {
		t.Fatalf("expected challenge to remain seeking_solutions, got %s err=%v", chStatus, err)
	}
}
