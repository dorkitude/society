package scheduler

import (
	"testing"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

func TestComputeEffectiveINTAndModelLadder(t *testing.T) {
	cfg := config.DefaultConfig(t.TempDir(), "TestRealm")

	// 1. Everyday INT 10 drinking Liquid Courage (-5 INT) -> Effective INT 5 -> LowInt model, effort="none"
	eff, _ := ComputeEffectiveINT(10, 0, []ledger.PotionKind{ledger.PotionLiquidCourage})
	if eff != 5 {
		t.Fatalf("got eff INT %d, want 5", eff)
	}
	plan := SelectTurnModel(cfg, eff, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.LowIntCitizenModel || plan.ReasoningEffort != "none" {
		t.Fatalf("INT 5 got (%s, %s), want (%s, none)", plan.ModelID, plan.ReasoningEffort, cfg.LowIntCitizenModel)
	}

	// 2. Everyday INT 10 sober -> LowInt model, effort="none", moderate temperature
	eff, _ = ComputeEffectiveINT(10, 0, nil)
	plan = SelectTurnModel(cfg, eff, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.LowIntCitizenModel || plan.ReasoningEffort != "none" {
		t.Fatalf("INT 10 got (%s, %s), want (%s, none)", plan.ModelID, plan.ReasoningEffort, cfg.LowIntCitizenModel)
	}

	// 3. Sharp INT 13 -> Base model, effort="low"
	plan = SelectTurnModel(cfg, 13, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.BaseCitizenModel || plan.ReasoningEffort != "low" {
		t.Fatalf("INT 13 got (%s, %s), want (%s, low)", plan.ModelID, plan.ReasoningEffort, cfg.BaseCitizenModel)
	}

	// 4. Scholar INT 16 -> Base model, effort="medium"
	plan = SelectTurnModel(cfg, 16, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.BaseCitizenModel || plan.ReasoningEffort != "medium" {
		t.Fatalf("INT 16 got (%s, %s), want (%s, medium)", plan.ModelID, plan.ReasoningEffort, cfg.BaseCitizenModel)
	}

	// 5. Polymath INT 19 -> Base model, effort="high"
	plan = SelectTurnModel(cfg, 19, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.BaseCitizenModel || plan.ReasoningEffort != "high" {
		t.Fatalf("INT 19 got (%s, %s), want (%s, high)", plan.ModelID, plan.ReasoningEffort, cfg.BaseCitizenModel)
	}

	// 6. Peak mortal INT 20 (or 19 + Cowl +1) -> HighInt model (glm-5p4), effort="medium"
	eff, _ = ComputeEffectiveINT(19, 1, nil)
	if eff != 20 {
		t.Fatalf("got eff INT %d, want 20", eff)
	}
	plan = SelectTurnModel(cfg, eff, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.HighIntCitizenModel || plan.ReasoningEffort != "medium" {
		t.Fatalf("INT 20 got (%s, %s), want (%s, medium)", plan.ModelID, plan.ReasoningEffort, cfg.HighIntCitizenModel)
	}

	// 7. Overcap INT 21 (INT 19 + Cowl +1 + Calipers +1) -> ElixirSmartModel (kimi-k3p1-pro), effort="medium"
	eff, _ = ComputeEffectiveINT(19, 2, nil)
	if eff != 21 {
		t.Fatalf("got eff INT %d, want 21", eff)
	}
	plan = SelectTurnModel(cfg, eff, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.ElixirSmartModel || plan.ReasoningEffort != "medium" {
		t.Fatalf("INT 21 got (%s, %s), want (%s, medium)", plan.ModelID, plan.ReasoningEffort, cfg.ElixirSmartModel)
	}

	// 8. Transcendent Genius Potion (INT 18 * 2 = 36) -> ElixirSmartModel (kimi-k3p1-pro), effort="high"
	eff, _ = ComputeEffectiveINT(18, 0, []ledger.PotionKind{ledger.PotionElixirOfInsight})
	if eff != 36 {
		t.Fatalf("got eff INT %d, want 36", eff)
	}
	plan = SelectTurnModel(cfg, eff, "", cfg.BaseCitizenModel, "", true)
	if plan.ModelID != cfg.ElixirSmartModel || plan.ReasoningEffort != "high" || plan.SpendCategory != ledger.SpendPotion {
		t.Fatalf("INT 36 got (%s, %s, %s), want (%s, high, %s)", plan.ModelID, plan.ReasoningEffort, plan.SpendCategory, cfg.ElixirSmartModel, ledger.SpendPotion)
	}
}
