package laws_test

import (
	"testing"

	"github.com/self-governing-society/society-laws/laws"
)

func TestRegisterBaseline(t *testing.T) {
	if err := laws.Register(nil); err != nil {
		t.Fatalf("empty baseline Register failed: %v", err)
	}
}
