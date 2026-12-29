package debate_test

import (
	"context"
	"errors"
	"testing"

	"github.com/self-governing-society/society/internal/debate"
	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func setupDebateEnv(t *testing.T, n int) (*store.Store, *debate.Engine, []models.Citizen) {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	eng := debate.NewEngine(st)
	ctx := context.Background()
	raw := genome.GenerateCitizens(genome.GenerateOptions{Seed: 42, Count: n})
	citizens := make([]models.Citizen, 0, n)
	for _, c := range raw {
		created, err := st.CreateCitizen(ctx, c)
		if err != nil {
			t.Fatal(err)
		}
		citizens = append(citizens, created)
	}
	return st, eng, citizens
}

func TestFullCivilDisagreementLifecycleAndHardenedInvariants(t *testing.T) {
	ctx := context.Background()
	st, eng, citizens := setupDebateEnv(t, 10)

	// 1. No Unfunded Mandates + cannot forge divine_decree.
	if _, err := eng.ProposeBill(ctx, debate.ProposeBillInput{
		ProposerID:       citizens[0].ID,
		Title:            "Free Money",
		Summary:          "No plan",
		BillType:         models.BillTypeBudget,
		EstimatedCredits: 200,
		FundingSource:    models.FundingTreasury,
	}, 1); !errors.Is(err, debate.ErrInvalidBill) {
		t.Fatalf("expected ErrInvalidBill for unfunded mandate, got %v", err)
	}
	if _, err := eng.ProposeBill(ctx, debate.ProposeBillInput{
		ProposerID:    "GOD",
		Title:         "Fake Decree",
		Summary:       "Spoofed",
		BillType:      models.BillTypeDivineDecree,
		FundingSource: models.FundingTreasury,
	}, 1); !errors.Is(err, debate.ErrInvalidBill) {
		t.Fatalf("expected ErrInvalidBill for forged divine_decree, got %v", err)
	}

	// 2. Propose valid funded code_change bill at tick 1 (4-tick debate window).
	bill, err := eng.ProposeBill(ctx, debate.ProposeBillInput{
		ProposerID:       citizens[0].ID,
		Title:            "Add FTS5 Citation Boost",
		Summary:          "Boost cited evidence nodes in RAG search.",
		SpecMD:           "Modify rag.go BM25 weights and add unit tests.",
		BillType:         models.BillTypeCodeChange,
		EstimatedCredits: 120,
		FundingSource:    models.FundingTreasury,
		FundingDetail:    "120 credits from Treasury infrastructure reserve",
		DepositCredits:   30,
		DebateTicks:      4,
	}, 1)
	if err != nil {
		t.Fatalf("ProposeBill: %v", err)
	}

	// Proposer MUST NOT spoof the Loyal Opposition con_brief.
	if _, err := eng.PostArgument(ctx, debate.PostArgumentInput{
		BillID:   bill.ID,
		AuthorID: citizens[0].ID,
		Kind:     models.ArgConBrief,
		Title:    "Strawman Con-Brief",
		Body:     "No real cons!",
	}, 1); !errors.Is(err, debate.ErrForbiddenAction) {
		t.Fatalf("expected ErrForbiddenAction for proposer con_brief, got %v", err)
	}

	// 3. Blind Opening + Crux Lock + Two-Step Stance Laundering Defense.
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:        bill.ID,
		CitizenID:     citizens[1].ID,
		Stance:        models.StanceOppose,
		CruxCondition: "Show benchmark proving citation boost cuts duplicate arguments by >20%",
	}, 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:        bill.ID,
		CitizenID:     citizens[2].ID,
		Stance:        models.StanceSupport,
		CruxCondition: "Show query latency increases >50ms",
	}, 1); err != nil {
		t.Fatal(err)
	}

	// Peer view during BLIND_OPENING must NOT see other citizens' stances.
	detail, err := eng.GetBillDetail(ctx, bill.ID, citizens[2].ID, false)
	if err != nil || len(detail.Opinions) != 1 || detail.Opinions[0].CitizenID != citizens[2].ID {
		t.Fatalf("blind opening leaked peer opinions: %+v err=%v", detail.Opinions, err)
	}

	// Advance to tick 2 -> BLIND_OPENING reveals -> DEBATING.
	if _, err := eng.AdvanceBillLifecycles(ctx, 2); err != nil {
		t.Fatal(err)
	}

	// Attempt two-step stance laundering (OPPOSE -> UNDECIDED -> SUPPORT without triggering_node_id / fresh crux).
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:    bill.ID,
		CitizenID: citizens[1].ID,
		Stance:    models.StanceUndecided,
	}, 2); err != nil {
		t.Fatal(err)
	}
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:    bill.ID,
		CitizenID: citizens[1].ID,
		Stance:    models.StanceSupport,
	}, 2); !errors.Is(err, debate.ErrInvalidTransition) {
		t.Fatalf("expected two-step stance laundering to be rejected, got %v", err)
	}

	// 4. Evidence + Assigned Skeptic Con-Brief + valid flip with fresh crux.
	ev, err := eng.PostArgument(ctx, debate.PostArgumentInput{
		BillID:         bill.ID,
		AuthorID:       citizens[2].ID,
		Kind:           models.ArgEvidence,
		Title:          "Benchmark shows 34% duplicate reduction",
		Body:           "Sandbox benchmark showed 34% fewer redundant claims and +2ms latency.",
		Citations:      []string{"sandbox://bench/rag-v2"},
		PotionEnhanced: true,
	}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.PostArgument(ctx, debate.PostArgumentInput{
		BillID:   bill.ID,
		AuthorID: bill.AssignedSkepticID,
		Kind:     models.ArgConBrief,
		Title:    "Con-Brief: Treasury cost and citation gaming risk",
		Body:     "Spending 120 credits reduces experiment budget by 15%.",
	}, 2); err != nil {
		t.Fatal(err)
	}

	// Valid flip requires fresh crux + triggering_node_id + rationale.
	op, tr, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:           bill.ID,
		CitizenID:        citizens[1].ID,
		Stance:           models.StanceSupport,
		CruxCondition:    "Revert if citation gaming exceeds 10% of debate nodes",
		TriggeringNodeID: ev.ID,
		Rationale:        "Benchmark exceeded my 20% crux with negligible latency cost.",
		CruxSatisfied:    true,
	}, 3)
	if err != nil || op.Stance != models.StanceSupport || tr == nil || tr.TriggeringNodeID != ev.ID {
		t.Fatalf("expected valid mind-change transition, got op=%+v tr=%+v err=%v", op, tr, err)
	}
	// Cooldown prevents flipping back on same tick even via UNDECIDED!
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:    bill.ID,
		CitizenID: citizens[1].ID,
		Stance:    models.StanceUndecided,
	}, 3); err != nil {
		t.Fatal(err)
	}
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:           bill.ID,
		CitizenID:        citizens[1].ID,
		Stance:           models.StanceOppose,
		CruxCondition:    "Fresh oppose crux",
		TriggeringNodeID: ev.ID,
		Rationale:        "Trying to bypass cooldown via undecided",
	}, 3); !errors.Is(err, debate.ErrCooldownActive) {
		t.Fatalf("expected ErrCooldownActive on same-tick laundered flip, got %v", err)
	}
	// Restore SUPPORT for citizen 1 so vote tally is 3/4 (75%).
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{
		BillID:        bill.ID,
		CitizenID:     citizens[1].ID,
		Stance:        models.StanceSupport,
		CruxCondition: "Revert if citation gaming exceeds 10%",
	}, 4); err != nil {
		t.Fatal(err)
	}

	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{BillID: bill.ID, CitizenID: citizens[3].ID, Stance: models.StanceSupport, CruxCondition: "Any crash risk"}, 4); err != nil {
		t.Fatal(err)
	}
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{BillID: bill.ID, CitizenID: citizens[4].ID, Stance: models.StanceOppose, CruxCondition: "Show zero gaming"}, 4); err != nil {
		t.Fatal(err)
	}
	if _, _, err := eng.SetOpinion(ctx, debate.SetOpinionInput{BillID: bill.ID, CitizenID: citizens[5].ID, Stance: models.StanceDefer}, 4); err != nil {
		t.Fatal(err)
	}

	// Tick 5 -> VOTING (guaranteed >= 1 tick in voting!). Tick 6 -> resolves at 75% (3/4) -> EXECUTING!
	res5, err := eng.AdvanceBillLifecycles(ctx, 5)
	if err != nil || len(res5) != 0 {
		t.Fatalf("expected 0 resolutions on tick 5 (entering voting), got %+v err=%v", res5, err)
	}
	res6, err := eng.AdvanceBillLifecycles(ctx, 6)
	if err != nil || len(res6) != 1 || !res6[0].Passed || res6[0].Bill.Status != models.BillStatusExecuting {
		t.Fatalf("expected 75%% pass -> executing on tick 6, got %+v err=%v", res6, err)
	}

	// Verify polar mind-change was indexed into public RAG.
	hits, err := st.SearchRAG(ctx, citizens[0].ID, "exceeded my 20% crux", store.RAGSearchOptions{Limit: 5, CurrentTick: 6})
	if err != nil || len(hits) == 0 {
		t.Fatalf("expected mind-change transition indexed in RAG, got hits=%d err=%v", len(hits), err)
	}
}

func TestMissedConBriefStillGetsFullVotingTickAndFilibusterBlocked(t *testing.T) {
	ctx := context.Background()
	_, eng, citizens := setupDebateEnv(t, 10)

	bill, err := eng.ProposeBill(ctx, debate.ProposeBillInput{
		ProposerID:    citizens[0].ID,
		Title:         "Missed Con-Brief Test",
		Summary:       "Ensure voting phase is never skipped when skeptic sleeps",
		BillType:      models.BillTypePolicy,
		FundingSource: models.FundingFeeOrTax,
		DebateTicks:   2,
	}, 1)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = eng.AdvanceBillLifecycles(ctx, 2) // -> debating (debate_end_tick = 3)

	// Non-participant cannot request extension.
	if _, _, err := eng.RequestExtension(ctx, bill.ID, citizens[9].ID, 2); !errors.Is(err, debate.ErrForbiddenAction) {
		t.Fatalf("expected ErrForbiddenAction for non-participant extension, got %v", err)
	}

	// Proposer (participant) extends ONCE at tick 2; second call on same tick MUST NOT trigger round 2!
	ext1, end1, err := eng.RequestExtension(ctx, bill.ID, citizens[0].ID, 2)
	if err != nil || !ext1 || end1 != 7 {
		t.Fatalf("expected first extension to tick 7, got ext=%v end=%d err=%v", ext1, end1, err)
	}
	ext2, end2, err := eng.RequestExtension(ctx, bill.ID, citizens[0].ID, 2)
	if err != nil || ext2 || end2 != 7 {
		t.Fatalf("expected same-tick second extension to be blocked, got ext=%v end=%d err=%v", ext2, end2, err)
	}

	// Advance past debate_end_tick (7) + ConBriefGraceTicks (2) = tick 9 WITHOUT Con-Brief.
	// Tick 9 MUST enter VOTING (0 resolutions!), and Tick 10 resolves!
	res9, err := eng.AdvanceBillLifecycles(ctx, 9)
	if err != nil || len(res9) != 0 {
		t.Fatalf("expected bill to spend >=1 tick in voting at tick 9, got resolutions=%+v err=%v", res9, err)
	}
	det9, _ := eng.GetBillDetail(ctx, bill.ID, citizens[0].ID, true)
	if det9.Bill.Status != models.BillStatusVoting {
		t.Fatalf("expected status=voting at tick 9, got %s", det9.Bill.Status)
	}
	res10, err := eng.AdvanceBillLifecycles(ctx, 10)
	if err != nil || len(res10) != 1 {
		t.Fatalf("expected resolution at tick 10, got %+v err=%v", res10, err)
	}
}
