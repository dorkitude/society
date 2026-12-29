package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func openMemoryStore(t *testing.T) *store.Store {
	t.Helper()
	s, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open memory store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func openWALStore(t *testing.T) *store.Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "society.db")
	s, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open WAL store: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestCitizenCRUDAndStrictGenomePrivacyBoundary(t *testing.T) {
	ctx := context.Background()
	s := openWALStore(t)

	generated := genome.GenerateCitizens(genome.GenerateOptions{Seed: 42, Count: 5})
	created, err := s.CreateCitizen(ctx, generated[0])
	if err != nil {
		t.Fatalf("CreateCitizen: %v", err)
	}

	// Duplicate handle (including uppercase/whitespace variants) rejected.
	dup := generated[0]
	dup.ID = "dup-id"
	dup.Handle = "  " + strings.ToUpper(generated[0].Handle) + " "
	if _, err := s.CreateCitizen(ctx, dup); !errors.Is(err, store.ErrDuplicateHandle) {
		t.Fatalf("expected ErrDuplicateHandle, got %v", err)
	}

	// Private view includes Genome & SoulMD.
	priv, err := s.GetCitizenPrivate(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCitizenPrivate: %v", err)
	}
	if len(priv.Genome.Lineage) < 2 {
		t.Fatalf("expected lineage in private citizen, got %+v", priv.Genome)
	}

	// Public view MUST NOT leak Genome keys, thinker names, voice style, SoulMD, or raw sliders.
	pub, err := s.GetCitizenPublic(ctx, created.ID)
	if err != nil {
		t.Fatalf("GetCitizenPublic: %v", err)
	}
	pubJSONBytes, err := json.Marshal(pub)
	if err != nil {
		t.Fatalf("marshal public citizen: %v", err)
	}
	pubJSON := string(pubJSONBytes)
	for _, forbidden := range []string{
		"genome", "sliders", "soul_md", "working_memory",
		priv.Genome.VoiceStyle,
		fmt.Sprintf("%.2f", priv.Genome.Sliders.Empiricism),
	} {
		if forbidden != "" && strings.Contains(pubJSON, forbidden) {
			t.Fatalf("public citizen leaked forbidden token %q in: %s", forbidden, pubJSON)
		}
	}
	for _, lw := range priv.Genome.Lineage {
		if strings.Contains(strings.ToLower(pubJSON), strings.ToLower(lw.Name)) {
			t.Fatalf("public citizen leaked lineage thinker %q in: %s", lw.Name, pubJSON)
		}
		parts := strings.Fields(lw.Name)
		last := strings.ToLower(parts[len(parts)-1])
		if strings.Contains(strings.ToLower(pubJSON), last) {
			t.Fatalf("public citizen leaked lineage surname %q in: %s", last, pubJSON)
		}
	}

	// Peer RAG search must also never return hidden thinker names.
	peer, err := s.CreateCitizen(ctx, generated[1])
	if err != nil {
		t.Fatal(err)
	}
	res, err := s.SearchRAG(ctx, peer.ID, "Abraham Lincoln Carl Sagan", store.RAGSearchOptions{Limit: 10, CurrentTick: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Fatalf("peer RAG search leaked private lineage thinkers: %+v", res)
	}
}

func TestWorldviewRealContentDiffBudgetAndPaidReflection(t *testing.T) {
	ctx := context.Background()
	s := openMemoryStore(t)

	c := genome.GenerateCitizens(genome.GenerateOptions{Seed: 7, Count: 1})[0]
	c, err := s.CreateCitizen(ctx, c)
	if err != nil {
		t.Fatalf("CreateCitizen: %v", err)
	}

	// Routine edit 1 & 2 succeed within the 4-tick window.
	w1 := c.WorldviewMD + "\n- Learned about treasury demurrage."
	if err := s.UpdateWorldview(ctx, c.ID, w1, 1, false); err != nil {
		t.Fatalf("edit 1 failed: %v", err)
	}

	// Same-length complete persona wipe (>1500 runes of real content diff) MUST be rejected!
	bigOld := w1 + "\n" + strings.Repeat("alpha beta gamma delta ", 60)
	if err := s.UpdateWorldview(ctx, c.ID, bigOld, 2, true); err != nil {
		t.Fatalf("paid setup failed: %v", err)
	}
	sameLenWipe := strings.Repeat("omega theta kappa sigma ", 65)
	if err := s.UpdateWorldview(ctx, c.ID, sameLenWipe, 2, false); !errors.Is(err, store.ErrWorldviewBudgetExceeded) {
		t.Fatalf("expected same-length total rewrite to fail diff budget, got %v", err)
	}

	// Tick regression rejected.
	if err := s.UpdateWorldview(ctx, c.ID, bigOld+"\n- small", 1, false); !errors.Is(err, store.ErrInvalidInput) {
		t.Fatalf("expected tick regression error, got %v", err)
	}

	// Edit 2 succeeds, edit 3 in same 4-tick window fails.
	if err := s.UpdateWorldview(ctx, c.ID, bigOld+"\n- Learned about Crux Locks.", 2, false); err != nil {
		t.Fatalf("edit 2 failed: %v", err)
	}
	if err := s.UpdateWorldview(ctx, c.ID, bigOld+"\n- Edit 3.", 3, false); !errors.Is(err, store.ErrWorldviewBudgetExceeded) {
		t.Fatalf("expected ErrWorldviewBudgetExceeded on 3rd edit, got %v", err)
	}

	// Paid reflection bypasses routine edit budget, but STILL enforces MaxWorldviewTotalRunes.
	huge := strings.Repeat("x", store.MaxWorldviewTotalRunes+10)
	if err := s.UpdateWorldview(ctx, c.ID, huge, 3, true); !errors.Is(err, store.ErrWorldviewBudgetExceeded) {
		t.Fatalf("expected max total runes cap even on paid reflection, got %v", err)
	}

	// Next 4-tick window resets routine budget.
	if err := s.UpdateWorldview(ctx, c.ID, bigOld+"\n- New day insight.", 6, false); err != nil {
		t.Fatalf("expected new window edit to succeed, got %v", err)
	}
}

func TestRAGVisibilityOwnershipSanitizationAndRecency(t *testing.T) {
	ctx := context.Background()
	s := openWALStore(t)

	citizens := genome.GenerateCitizens(genome.GenerateOptions{Seed: 99, Count: 2})
	alice, err := s.CreateCitizen(ctx, citizens[0])
	if err != nil {
		t.Fatal(err)
	}
	bob, err := s.CreateCitizen(ctx, citizens[1])
	if err != nil {
		t.Fatal(err)
	}

	// Private doc without OwnerID must be rejected.
	if _, err := s.IndexDocument(ctx, models.RAGDocument{
		Scope:   models.RAGScopePrivate,
		Title:   "Orphan secret",
		Content: "Should never index",
	}); !errors.Is(err, store.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for ownerless private doc, got %v", err)
	}

	scroll, err := s.IndexDocument(ctx, models.RAGDocument{
		ID:      "doc-scroll-1",
		OwnerID: alice.ID,
		Scope:   models.RAGScopePrivate,
		DocType: models.RAGDocScroll,
		Title:   "Secret ArXiv Methodology Scroll",
		Content: "Quantum hyperparameter calibration eliminates C++ variance spikes.",
		Tags:    "arxiv,scroll",
		Tick:    6,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Bob CANNOT overwrite Alice's document by ID.
	if _, err := s.IndexDocument(ctx, models.RAGDocument{
		ID:      scroll.ID,
		OwnerID: bob.ID,
		Scope:   models.RAGScopePrivate,
		Title:   "Hijacked",
		Content: "Hijacked content",
	}); !errors.Is(err, store.ErrOwnershipConflict) {
		t.Fatalf("expected ErrOwnershipConflict on cross-owner overwrite, got %v", err)
	}

	// Unauthenticated empty citizenID CANNOT read private docs.
	res, err := s.SearchRAG(ctx, "", "quantum calibration", store.RAGSearchOptions{Limit: 10, CurrentTick: 6})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 0 {
		t.Fatalf("empty citizenID should not see private docs, got %+v", res)
	}

	// Natural-language query packed with 2/3-letter stopwords still finds real terms at the end!
	_, err = s.IndexDocument(ctx, models.RAGDocument{
		Scope:   models.RAGScopePublic,
		DocType: models.RAGDocArgument,
		Title:   "Treasury Demurrage Proposal",
		Content: "Demurrage discourages credit hoarding across the republic.",
		Tick:    50,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err = s.SearchRAG(ctx, bob.ID, "What is in it for us if we do so on an ad bill about treasury demurrage?", store.RAGSearchOptions{Limit: 5, CurrentTick: 50})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) == 0 || !strings.Contains(res[0].Document.Title, "Demurrage") {
		t.Fatalf("stopword-heavy query failed to retrieve Demurrage doc: %+v", res)
	}

	// Grant Bob rag_access -> Bob now retrieves Alice's scroll.
	if err := s.GrantRAGAccess(ctx, scroll.ID, bob.ID, 6); err != nil {
		t.Fatal(err)
	}
	res, err = s.SearchRAG(ctx, bob.ID, `quantum "calibration" C++ OR NOT --bad:`, store.RAGSearchOptions{Limit: 10, CurrentTick: 6})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range res {
		if r.Document.ID == scroll.ID {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected Bob to find purchased Knowledge Scroll, got %+v", res)
	}

	// Recency test: insert 35 identical-text old docs at tick 1 and 1 fresh doc at tick 200;
	// fresh doc MUST rank #1 (never starved by LIMIT).
	for i := 0; i < 35; i++ {
		if _, err := s.IndexDocument(ctx, models.RAGDocument{
			Scope:   models.RAGScopePublic,
			DocType: models.RAGDocMemory,
			Title:   "Solar Flux Metric",
			Content: "Measured solar flux equilibrium baseline.",
			Tick:    1,
		}); err != nil {
			t.Fatal(err)
		}
	}
	fresh, err := s.IndexDocument(ctx, models.RAGDocument{
		Scope:   models.RAGScopePublic,
		DocType: models.RAGDocMemory,
		Title:   "Solar Flux Metric",
		Content: "Measured solar flux equilibrium baseline.",
		Tick:    200,
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err = s.SearchRAG(ctx, bob.ID, "solar flux equilibrium", store.RAGSearchOptions{Limit: 3, CurrentTick: 200})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) == 0 || res[0].Document.ID != fresh.ID {
		t.Fatalf("expected fresh tick-200 doc to rank #1, got %+v", res)
	}
}

func TestUpdateCitizenModelPreservesAdapterID(t *testing.T) {
	ctx := context.Background()
	s := openMemoryStore(t)

	c := genome.GenerateCitizens(genome.GenerateOptions{Seed: 3, Count: 1})[0]
	c, err := s.CreateCitizen(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	adapter := "cit-lora-v1"
	if err := s.UpdateCitizenModel(ctx, c.ID, nil, &adapter, 1); err != nil {
		t.Fatal(err)
	}
	newModel := "accounts/fireworks/models/kimi-k3"
	if err := s.UpdateCitizenModel(ctx, c.ID, &newModel, nil, 2); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetCitizenPrivate(ctx, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Genome.ModelID != newModel || got.Genome.AdapterID != adapter {
		t.Fatalf("expected model=%s adapter=%s, got %+v", newModel, adapter, got.Genome)
	}
}

func TestWALConcurrentReadersAndWriters(t *testing.T) {
	ctx := context.Background()
	s := openWALStore(t)

	c := genome.GenerateCitizens(genome.GenerateOptions{Seed: 5, Count: 1})[0]
	c, err := s.CreateCitizen(ctx, c)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	// 15 concurrent writers + 15 concurrent WAL readers.
	for i := 0; i < 15; i++ {
		wg.Add(2)
		go func(n int) {
			defer wg.Done()
			tick, err := s.AdvanceTick(ctx)
			if err != nil {
				t.Errorf("AdvanceTick %d: %v", n, err)
				return
			}
			if _, err := s.IndexDocument(ctx, models.RAGDocument{
				Scope:   models.RAGScopePublic,
				DocType: models.RAGDocMemory,
				Title:   fmt.Sprintf("WAL Event %d", n),
				Content: fmt.Sprintf("Concurrent observation at tick %d", tick),
				Tick:    tick,
			}); err != nil {
				t.Errorf("IndexDocument %d: %v", n, err)
			}
		}(i)
		go func(n int) {
			defer wg.Done()
			if _, err := s.SearchRAG(ctx, c.ID, "concurrent observation", store.RAGSearchOptions{Limit: 5}); err != nil {
				t.Errorf("SearchRAG %d: %v", n, err)
			}
			if _, err := s.ListCitizensPublic(ctx, true); err != nil {
				t.Errorf("ListCitizensPublic %d: %v", n, err)
			}
		}(i)
	}
	wg.Wait()

	finalTick, err := s.CurrentTick(ctx)
	if err != nil || finalTick != 15 {
		t.Fatalf("expected tick 15, got %d (err=%v)", finalTick, err)
	}
}
