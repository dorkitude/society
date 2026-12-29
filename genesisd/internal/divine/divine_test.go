package divine_test

import (
	"context"
	"testing"

	"github.com/self-governing-society/genesisd/internal/divine"
)

func TestDivineDrawsAndPsychedelicSpread(t *testing.T) {
	cl := divine.New("")
	if !cl.Available() {
		t.Skip("divine CLI binary not installed in environment")
	}
	ctx := context.Background()
	cards, err := cl.DrawDreamSpread(ctx)
	if err != nil {
		t.Fatalf("DrawDreamSpread failed: %v", err)
	}
	if len(cards) != 2 {
		t.Fatalf("expected 2 dream cards, got %d (%+v)", len(cards), cards)
	}
	for _, c := range cards {
		if c.Title == "" || c.Deck == "" {
			t.Fatalf("parsed empty card title/deck: %+v", c)
		}
	}

	trance, err := cl.DrawPsychedelicTrance(ctx)
	if err != nil {
		t.Fatalf("DrawPsychedelicTrance failed: %v", err)
	}
	if len(trance) < 5 {
		t.Fatalf("expected >=5 shamanic trance cards, got %d", len(trance))
	}
	t.Logf("Psychedelic trance drew %d cards:\n%s", len(trance), divine.FormatCompact(trance))
}
