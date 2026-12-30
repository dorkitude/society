package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/self-governing-society/genesisd/internal/config"
	"github.com/self-governing-society/genesisd/internal/ledger"
)

func cmdExpandFantasy(ctx context.Context, args []string) {
	fs := flag.NewFlagSet("expand-fantasy", flag.ExitOnError)
	cfgPath := fs.String("config", "data/my-society/config.json", "Path to society config.json")
	targetTotal := fs.Int("target", 250, "Idempotent target total citizen population")
	seed := fs.Uint64("seed", 20261229, "Deterministic RNG seed for new fantasy citizens")
	treasuryTopup := fs.Int64("treasury-topup", 15000, "Additional Treasury endowment for the expanded republic")
	_ = fs.Parse(args)

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatal(err)
	}
	if cfg.GenesisToken == "" {
		log.Fatal("GENESIS_TOKEN required")
	}

	ledPath := filepath.Join(cfg.DataDir, "ledger.db")
	led, err := ledger.Open(ledPath, cfg.MonthlyBudgetMicroUSD(), cfg.SREReservePercent)
	if err != nil {
		log.Fatalf("open ledger: %v", err)
	}
	defer func() { _ = led.Close() }()

	// Call live society's POST /internal/v1/fantasy/expand to upgrade Founding Elders,
	// register all 20 Houses/Colleges/Clans, birth new citizens, and seed retainers.
	payload, _ := json.Marshal(map[string]any{
		"target_total":  *targetTotal,
		"seed":          *seed,
		"default_model": cfg.BaseCitizenModel,
		"pool":          cfg.Pool,
		"society_name":  cfg.SocietyName,
	})
	u := strings.TrimRight(cfg.SocietyBaseURL, "/") + "/internal/v1/fantasy/expand"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(payload))
	if err != nil {
		log.Fatal(err)
	}
	req.Header.Set("X-Genesis-Token", cfg.GenesisToken)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		log.Fatalf("call society /internal/v1/fantasy/expand (is genesisd run active?): %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		log.Fatalf("expand failed HTTP %d: %s", resp.StatusCode, string(body))
	}

	var out struct {
		UpgradedElders  int `json:"upgraded_elders"`
		CreatedCitizens int `json:"created_citizens"`
		TotalActive     int `json:"total_active"`
		RetainersSeeded int `json:"retainers_seeded"`
		HouseEndowments []struct {
			HouseID     string `json:"house_id"`
			Name        string `json:"name"`
			VaultSeedCr int64  `json:"vault_seed_cr"`
		} `json:"house_endowments"`
		BirthEndowments []struct {
			CitizenID    string `json:"citizen_id"`
			Handle       string `json:"handle"`
			Race         string `json:"race"`
			HouseID      string `json:"house_id"`
			EstateTier   string `json:"estate_tier"`
			Profession   string `json:"profession"`
			BirthCredits int64  `json:"birth_credits"`
			IsHouseHead  bool   `json:"is_house_head"`
		} `json:"birth_endowments"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		log.Fatalf("decode expand response: %v", err)
	}

	// Mint House/College Vault endowments idempotently via FED_ISSUANCE.
	var totalHouseMinted int64
	for _, h := range out.HouseEndowments {
		if h.VaultSeedCr <= 0 {
			continue
		}
		_, err := led.Transfer(ctx, ledger.AccountFedIssuance, "house:"+h.HouseID, h.VaultSeedCr, "HOUSE_VAULT_ENDOWMENT:"+h.Name, 0, "fantasy-house-"+h.HouseID)
		if err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
			log.Fatalf("endow house %s: %v", h.HouseID, err)
		}
		totalHouseMinted += h.VaultSeedCr
	}

	// Mint Pareto birth inheritances for all newly birthed citizens idempotently via FED_ISSUANCE.
	var totalBirthMinted int64
	for _, b := range out.BirthEndowments {
		if b.BirthCredits <= 0 {
			continue
		}
		_, err := led.Transfer(ctx, ledger.AccountFedIssuance, ledger.CitizenAccount(b.CitizenID), b.BirthCredits, "BIRTH_INHERITANCE:"+b.EstateTier+":"+b.Profession, 0, "fantasy-birth-"+b.CitizenID)
		if err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
			log.Fatalf("endow citizen %s: %v", b.CitizenID, err)
		}
		totalBirthMinted += b.BirthCredits
	}

	// Recapitalize Treasury for the expanded metropolis (idempotent!).
	if *treasuryTopup > 0 {
		if _, err := led.Transfer(ctx, ledger.AccountFedIssuance, ledger.AccountTreasury, *treasuryTopup, "REPUBLIC_EXPANSION_TREASURY_ENDOWMENT", 0, "fantasy-treasury-topup"); err != nil && !errors.Is(err, ledger.ErrDuplicateIdemKey) {
			log.Fatalf("treasury topup: %v", err)
		}
	}

	if err := led.VerifyConservation(ctx); err != nil {
		log.Fatalf("CRITICAL: ledger conservation check failed: %v", err)
	}

	fmt.Printf("Society %q expanded!\n  Upgraded Elders:   %d\n  New Citizens:      %d\n  Total Active:      %d\n  Houses/Colleges:   %d (vaults minted: %d lm)\n  Retainers Seeded:  %d\n  Birth Inheritances:%d lm\n  Treasury Top-Up:   %d lm\n  Conservation OK:   true\n",
		cfg.SocietyName, out.UpgradedElders, out.CreatedCitizens, out.TotalActive,
		len(out.HouseEndowments), totalHouseMinted, out.RetainersSeeded, totalBirthMinted, *treasuryTopup)
}
