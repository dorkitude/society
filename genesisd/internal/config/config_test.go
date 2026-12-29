package config_test

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/self-governing-society/genesisd/internal/config"
)

func TestConfigSecretsNotPersistedAndSafeBudgetMath(t *testing.T) {
	dir := t.TempDir()
	cfg := config.DefaultConfig(dir, "TestSociety")
	cfg.FireworksAPIKey = "fw-secret-123"
	cfg.BraveAPIKey = "brave-secret-456"
	cfg.GenesisToken = "god-secret-789"

	cfgPath := filepath.Join(dir, "config.json")
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"fw-secret-123", "brave-secret-456", "god-secret-789"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("config.Save leaked secret %q to disk!", secret)
		}
	}

	// Partial JSON config inherits DefaultConfig defaults (never zeroing monthly budget accidentally).
	partialPath := filepath.Join(dir, "partial.json")
	if err := os.WriteFile(partialPath, []byte(`{"society_name":"CivicTest"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load(partialPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.MonthlyBudgetUSD != 100.0 || loaded.TicksPerDay != 4 {
		t.Fatalf("expected DefaultConfig defaults preserved on partial load, got %+v", loaded)
	}

	// NaN / Inf / <=0 budget safely returns 0 micro-USD.
	for _, bad := range []float64{0, -10, math.NaN(), math.Inf(1)} {
		c := config.Config{MonthlyBudgetUSD: bad}
		if got := c.MonthlyBudgetMicroUSD(); got != 0 {
			t.Fatalf("expected 0 micro-USD for %v, got %d", bad, got)
		}
	}
}
