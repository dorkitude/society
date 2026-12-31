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

	// 2. Everyday INT 10 sober -> Base model, effort="low", spontaneous temperature
	eff, _ = ComputeEffectiveINT(10, 0, nil)
	plan = SelectTurnModel(cfg, eff, "", cfg.BaseCitizenModel, "", false)
	if plan.ModelID != cfg.BaseCitizenModel || plan.ReasoningEffort != "low" {
		t.Fatalf("INT 10 got (%s, %s), want (%s, low)", plan.ModelID, plan.ReasoningEffort, cfg.BaseCitizenModel)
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

func TestFourTierMultiProviderRouting(t *testing.T) {
	cfg := config.DefaultConfig(t.TempDir(), "TestRealm")
	cfg.SecondaryBaseURL = "https://secondary.example/v1"
	cfg.NormieModel = "Qwen/Qwen4-35B-A3B"
	cfg.NormieInputUSDPer1M, cfg.NormieOutputUSDPer1M = 0.06, 0.36
	cfg.ScholarModel = "deepseek-ai/DeepSeek-V4.1-Flash-1214"
	cfg.ScholarInputUSDPer1M, cfg.ScholarOutputUSDPer1M = 0.10, 0.60
	cfg.VillainModel = "huihui-ai/Huihui-gemma-4-31B-it-abliterated-v2"
	cfg.VillainInputUSDPer1M, cfg.VillainOutputUSDPer1M = 0.12, 0.36
	cfg.VillainMinTrait = 70

	// 1. Everyday non-villain INT 12 -> NormieModel on SecondaryBaseURL
	p := SelectTurnModelWithTraits(cfg, 12, "base 12", "", "", false, 30, 25)
	if p.BaseURL != cfg.SecondaryBaseURL || p.ModelID != cfg.NormieModel || p.InputUSDPer1M != 0.06 {
		t.Fatalf("normie routing mismatch: %+v", p)
	}
	// 2. Scholar non-villain INT 17 -> ScholarModel on SecondaryBaseURL
	p = SelectTurnModelWithTraits(cfg, 17, "base 17", "", "", false, 40, 30)
	if p.BaseURL != cfg.SecondaryBaseURL || p.ModelID != cfg.ScholarModel || p.InputUSDPer1M != 0.10 {
		t.Fatalf("scholar routing mismatch: %+v", p)
	}
	// 3. Villain INT 16 with Mach=88 -> VillainModel on SecondaryBaseURL with 32K prompt guard
	p = SelectTurnModelWithTraits(cfg, 16, "base 16", "", "", false, 88, 60)
	if p.BaseURL != cfg.SecondaryBaseURL || p.ModelID != cfg.VillainModel || p.MaxPromptChars != 64000 {
		t.Fatalf("villain routing mismatch: %+v", p)
	}
	// 4. INT 20 prodigy or Genius Potion villain -> stays on Fireworks flagship (BaseURL == "")
	p = SelectTurnModelWithTraits(cfg, 20, "base 20", "", "", false, 95, 95)
	if p.BaseURL != "" || p.ModelID != cfg.HighIntCitizenModel {
		t.Fatalf("INT 20 prodigy should stay on Fireworks flagship, got: %+v", p)
	}
	p = SelectTurnModelWithTraits(cfg, 32, "base 16, x2 Genius", "", "", true, 95, 95)
	if p.BaseURL != "" || p.ModelID != cfg.ElixirSmartModel {
		t.Fatalf("Genius Potion should route to ElixirSmartModel on Fireworks, got: %+v", p)
	}
}
