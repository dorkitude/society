package scheduler

import (
	"fmt"
	"strings"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

// TurnModelPlan specifies the model, reasoning/thinking effort, token budget, and metering
// rates selected dynamically for a citizen's wake based on their effective Intelligence (INT)
// at turn time (base gene INT + equipped gear INT + active elixir/substance modifiers).
type TurnModelPlan struct {
	EffectiveINT    int
	Breakdown       string
	ModelID         string
	AdapterID       string
	ReasoningEffort string
	Temperature     float64
	MaxTokens       int
	InputUSDPer1M   float64
	OutputUSDPer1M  float64
	SpendCategory   ledger.SpendCategory
	TierLabel       string
}

// ComputeEffectiveINT calculates a citizen's live Intelligence for the current Day turn.
// Base INT comes from their genetic stats (0-20; defaults to 12 if unset), modified by
// equipped gear bonuses (e.g. Cowl of Quiet Deduction +1 INT, Architect's Calipers +1 INT)
// and active substances (Liquid Courage -5 INT, Astral Lotus -2 INT, Genius Potion 2x INT).
func ComputeEffectiveINT(baseINT int, equippedIntBonus int, activePotions []ledger.PotionKind) (int, string) {
	if baseINT <= 0 {
		baseINT = 12
	}
	eff := baseINT
	var parts []string
	parts = append(parts, fmt.Sprintf("base %d", baseINT))

	if equippedIntBonus != 0 {
		eff += equippedIntBonus
		parts = append(parts, fmt.Sprintf("%+d gear", equippedIntBonus))
	}

	hasGenius := false
	for _, pk := range activePotions {
		switch pk {
		case ledger.PotionLiquidCourage:
			eff -= 5
			parts = append(parts, "-5 Liquid Courage")
		case ledger.PotionPsychedelicElixir:
			eff -= 2
			parts = append(parts, "-2 Astral Lotus")
		case ledger.PotionElixirOfInsight:
			hasGenius = true
		}
	}
	if eff < 1 {
		eff = 1
	}
	if hasGenius {
		eff *= 2
		if eff < 22 {
			eff = 22 // Genius Potion always lifts cognition into the >20 overcap tier
		}
		parts = append(parts, "×2 Genius Potion")
	}
	return eff, strings.Join(parts, ", ")
}

// SelectTurnModel maps a citizen's live Effective INT at turn time to a Fireworks model
// and thinking level (reasoning_effort):
//
//   - INT <= 8   (fogged / Liquid Courage debuff): LowIntCitizenModel,  effort="none"
//   - INT 9-11   (everyday practical wit):         LowIntCitizenModel,  effort="low"
//   - INT 12-14  (solid analytical thinker):       BaseCitizenModel,    effort="low"
//   - INT 15-17  (scholar / strategist):           BaseCitizenModel,    effort="medium"
//   - INT 18-19  (polymath / mastermind):          BaseCitizenModel,    effort="high"
//   - INT 20     (peak mortal intellect):          HighIntCitizenModel, effort="medium"
//   - INT 21-29  (overcap via relics or elixir):   ElixirSmartModel,    effort="medium"
//   - INT >= 30  (transcendent Genius overcap):    ElixirSmartModel,    effort="high"
func SelectTurnModel(cfg config.Config, effectiveINT int, breakdown string, genomeModelID, genomeAdapterID string, hasGeniusPotion bool) TurnModelPlan {
	lowModel := strings.TrimSpace(cfg.LowIntCitizenModel)
	if lowModel == "" {
		lowModel = "accounts/fireworks/models/nemotron-lightning-3p5-30b-a3b"
	}
	baseModel := strings.TrimSpace(cfg.BaseCitizenModel)
	if baseModel == "" {
		baseModel = "accounts/fireworks/models/glm-5p3-flash"
	}
	highModel := strings.TrimSpace(cfg.HighIntCitizenModel)
	if highModel == "" {
		highModel = "accounts/fireworks/models/glm-5p4"
	}
	overcapModel := strings.TrimSpace(cfg.ElixirSmartModel)
	if overcapModel == "" {
		overcapModel = "accounts/fireworks/models/kimi-k3p1-pro"
	}

	lowIn, lowOut := cfg.LowIntInputUSDPer1M, cfg.LowIntOutputUSDPer1M
	if lowIn <= 0 {
		lowIn = 0.15
	}
	if lowOut <= 0 {
		lowOut = 0.45
	}
	baseIn, baseOut := cfg.BaseInputUSDPer1M, cfg.BaseOutputUSDPer1M
	if baseIn <= 0 {
		baseIn = 0.25
	}
	if baseOut <= 0 {
		baseOut = 0.75
	}
	highIn, highOut := cfg.HighIntInputUSDPer1M, cfg.HighIntOutputUSDPer1M
	if highIn <= 0 {
		highIn = 0.90
	}
	if highOut <= 0 {
		highOut = 2.70
	}
	overIn, overOut := cfg.ElixirInputUSDPer1M, cfg.ElixirOutputUSDPer1M
	if overIn <= 0 {
		overIn = 0.90
	}
	if overOut <= 0 {
		overOut = 2.70
	}

	spendCat := ledger.SpendBaseTick
	if hasGeniusPotion {
		spendCat = ledger.SpendPotion
	}

	plan := TurnModelPlan{
		EffectiveINT:  effectiveINT,
		Breakdown:     breakdown,
		SpendCategory: spendCat,
	}

	switch {
	case effectiveINT <= 8:
		plan.ModelID = lowModel
		plan.ReasoningEffort = "none"
		plan.Temperature = 0.78
		plan.MaxTokens = 2560
		plan.InputUSDPer1M, plan.OutputUSDPer1M = lowIn, lowOut
		plan.TierLabel = "INT ≤8 · Impulsive (no-think, high-temp)"
	case effectiveINT <= 11:
		plan.ModelID = lowModel
		plan.ReasoningEffort = "none"
		plan.Temperature = 0.55
		plan.MaxTokens = 2560
		plan.InputUSDPer1M, plan.OutputUSDPer1M = lowIn, lowOut
		plan.TierLabel = "INT 9–11 · Everyday (fast no-think)"
	case effectiveINT <= 14:
		plan.ModelID = baseModel
		plan.ReasoningEffort = "low"
		plan.Temperature = 0.50
		plan.MaxTokens = 3584
		plan.InputUSDPer1M, plan.OutputUSDPer1M = baseIn, baseOut
		plan.TierLabel = "INT 12–14 · Sharp (low-think)"
	case effectiveINT <= 17:
		plan.ModelID = baseModel
		plan.ReasoningEffort = "medium"
		plan.Temperature = 0.50
		plan.MaxTokens = 4096
		plan.InputUSDPer1M, plan.OutputUSDPer1M = baseIn, baseOut
		plan.TierLabel = "INT 15–17 · Scholar (medium-think)"
	case effectiveINT <= 19:
		plan.ModelID = baseModel
		plan.ReasoningEffort = "high"
		plan.Temperature = 0.48
		plan.MaxTokens = 5120
		plan.InputUSDPer1M, plan.OutputUSDPer1M = baseIn, baseOut
		plan.TierLabel = "INT 18–19 · Polymath (high-think)"
	case effectiveINT == 20:
		plan.ModelID = highModel
		plan.ReasoningEffort = "medium"
		plan.Temperature = 0.45
		plan.MaxTokens = 5120
		plan.InputUSDPer1M, plan.OutputUSDPer1M = highIn, highOut
		plan.TierLabel = "INT 20 · Peak Mortal (frontier medium-think)"
	case effectiveINT <= 29:
		plan.ModelID = overcapModel
		plan.ReasoningEffort = "medium"
		plan.Temperature = 0.45
		plan.MaxTokens = 6144
		plan.InputUSDPer1M, plan.OutputUSDPer1M = overIn, overOut
		plan.TierLabel = "INT 21–29 · Overcap Genius (pro medium-think)"
	default:
		plan.ModelID = overcapModel
		plan.ReasoningEffort = "high"
		plan.Temperature = 0.45
		plan.MaxTokens = 6144
		plan.InputUSDPer1M, plan.OutputUSDPer1M = overIn, overOut
		plan.TierLabel = "INT 30+ · Transcendent Overcap (pro high-think)"
	}

	// Preserve explicit per-citizen LoRA adapter only when running on the base model tier.
	if strings.TrimSpace(genomeAdapterID) != "" && plan.ModelID == baseModel && !hasGeniusPotion {
		plan.AdapterID = strings.TrimSpace(genomeAdapterID)
	}
	// If an operator explicitly pinned a custom non-default genome model ID (not the base default)
	// and the citizen is not under a Genius Potion, honor that explicit pin while keeping INT thinking effort.
	gm := strings.TrimSpace(genomeModelID)
	if gm != "" && gm != baseModel && !hasGeniusPotion && effectiveINT <= 20 {
		plan.ModelID = gm
	}
	return plan
}
