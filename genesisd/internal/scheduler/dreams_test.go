package scheduler

import (
	"testing"

	"github.com/self-governing-society/genesisd/internal/config"
)

func TestSelectDreamModelMatchesAbliteratedSleeper(t *testing.T) {
	cfg := config.Config{
		BaseCitizenModel:     "base-model",
		SecondaryBaseURL:     "https://secondary.example/v1",
		NormieModel:          "normie-moe",
		NormieInputUSDPer1M:  0.06,
		NormieOutputUSDPer1M: 0.36,
		VillainModel:         "abliterated-31b",
		VillainInputUSDPer1M: 0.12,
		VillainOutputUSDPer1M: 0.36,
	}

	// Non-abliterated sleeper -> cheap NormieModel
	baseURL, _, modelID, _, inR, _ := selectDreamModel(cfg, false)
	if baseURL != cfg.SecondaryBaseURL || modelID != "normie-moe" || inR != 0.06 {
		t.Fatalf("expected normie dream model for standard sleeper, got base=%q model=%q in=%.2f", baseURL, modelID, inR)
	}

	// Abliterated sleeper -> same abliterated VillainModel!
	baseURL, _, modelID, _, inR, _ = selectDreamModel(cfg, true)
	if baseURL != cfg.SecondaryBaseURL || modelID != "abliterated-31b" || inR != 0.12 {
		t.Fatalf("expected abliterated dream model for abliterated sleeper, got base=%q model=%q in=%.2f", baseURL, modelID, inR)
	}
}
