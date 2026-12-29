package market_test

import (
	"context"
	"errors"
	"testing"

	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/market"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

func TestMarketplaceRAGScrollPurchaseNoWashTradeAndAds(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()

	svc := market.NewService(st)
	raw := genome.GenerateCitizens(genome.GenerateOptions{Seed: 11, Count: 2})
	seller, _ := st.CreateCitizen(ctx, raw[0])
	buyer, _ := st.CreateCitizen(ctx, raw[1])

	listing, err := svc.CreateListing(ctx, market.CreateListingInput{
		SellerID:     seller.ID,
		Kind:         models.ListingKnowledgeScroll,
		Title:        "ArXiv Multi-LoRA Scaling Dossier",
		Description:  "Empirical breakdown of LoRA rank vs reasoning fidelity.",
		Content:      "Rank 32 LoRA adapters preserve 98.4% formal proof accuracy while halving memory footprint.",
		PriceCredits: 25,
	}, 1)
	if err != nil {
		t.Fatalf("CreateListing: %v", err)
	}

	// Public catalog must NOT leak paid Content!
	cat, err := svc.ListCatalog(ctx, 10)
	if err != nil || len(cat) != 1 || cat[0].Content != "" {
		t.Fatalf("expected catalog without paid content, got %+v err=%v", cat, err)
	}

	// Self-purchase forbidden.
	if _, err := svc.RecordPurchase(ctx, listing.ID, seller.ID, 1); !errors.Is(err, market.ErrSelfPurchase) {
		t.Fatalf("expected ErrSelfPurchase, got %v", err)
	}

	// Buyer purchases -> automatically gets RAG access + seller gets inbox notification!
	res, err := svc.RecordPurchase(ctx, listing.ID, buyer.ID, 2)
	if err != nil || res.RAGDocID == "" {
		t.Fatalf("RecordPurchase failed: %+v err=%v", res, err)
	}
	// Duplicate purchase (wash-trading sales_count) MUST be rejected!
	if _, err := svc.RecordPurchase(ctx, listing.ID, buyer.ID, 2); !errors.Is(err, market.ErrAlreadyPurchased) {
		t.Fatalf("expected ErrAlreadyPurchased on repeat buy, got %v", err)
	}

	hits, err := st.SearchRAG(ctx, buyer.ID, "Rank 32 LoRA adapters proof accuracy", store.RAGSearchOptions{Limit: 5, CurrentTick: 2})
	if err != nil || len(hits) != 1 || hits[0].Document.ID != res.RAGDocID {
		t.Fatalf("buyer should find purchased scroll in RAG, got %+v err=%v", hits, err)
	}

	// Ad duration cap blocks int64 overflow / permanent ads.
	if _, err := svc.CreateAdBanner(ctx, market.CreateAdInput{
		SponsorID:   seller.ID,
		Headline:    "Forever Ad",
		Body:        "Should fail",
		CostCredits: 1,
		Duration:    999999,
	}, 2); !errors.Is(err, store.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for huge ad duration, got %v", err)
	}

	if _, err := svc.CreateAdBanner(ctx, market.CreateAdInput{
		SponsorID:   seller.ID,
		Headline:    "Buy My LoRA Scroll!",
		Body:        "Save Brave API fees—read my synthesized arXiv dossier.",
		ListingID:   listing.ID,
		CostCredits: 10,
		Duration:    4,
	}, 2); err != nil {
		t.Fatal(err)
	}
	adsTick3, _ := svc.ListActiveAds(ctx, 3, 5)
	adsTick10, _ := svc.ListActiveAds(ctx, 10, 5)
	if len(adsTick3) != 1 || len(adsTick10) != 0 {
		t.Fatalf("expected 1 ad at tick 3 and 0 at tick 10, got %d / %d", len(adsTick3), len(adsTick10))
	}
}
