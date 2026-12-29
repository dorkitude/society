package slugid_test

import (
	"strings"
	"testing"

	"github.com/self-governing-society/society/internal/slugid"
)

func TestTitleSlugAndWordCypher(t *testing.T) {
	got := slugid.TitleSlug("Open Ledger Act: Mandatory Public Audit Trail for Treasury", 4)
	if got != "open-ledger-act-mandatory" {
		t.Fatalf("unexpected slug: %q", got)
	}

	fallback := slugid.TitleSlug("!!! --- ???", 4)
	if parts := strings.Split(fallback, "-"); len(parts) != 4 {
		t.Fatalf("expected 4-word cypher fallback, got %q", fallback)
	}

	c := slugid.WordCypher(4)
	parts := strings.Split(c, "-")
	if len(parts) != 4 {
		t.Fatalf("expected 4 words, got %q", c)
	}
	seen := map[string]bool{}
	for _, p := range parts {
		if seen[p] {
			t.Fatalf("expected distinct words in cypher %q", c)
		}
		seen[p] = true
	}
}
