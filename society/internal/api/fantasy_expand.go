package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

const fantasyConstitutionText = `This Republic is a direct Town Hall constitutional republic of Nine Peoples, Great Houses, Merchant Dynasties, Endowed Colleges, Guilds, and Freeholders. All Charters require a flat 75% YES supermajority of active votes (above 20% quorum; DEFER excluded). Charters begin with 1 Cycle of Blind Opening (stances and falsifiable Crux Locks hidden), followed by 8 Cycles of Civil Disagreement (extendable +4 Cycles when >=10% of participants request), then 1 voting Cycle. No Unfunded Mandates: every non-zero Charter must declare its Lumen cost and funding source. Every Charter receives a Loyal Opposition Con-Brief from an assigned skeptic (paid a fixed fee). Flipping between SUPPORT and OPPOSE requires citing a triggering argument node on the same Charter plus written rationale and a fresh crux. World Charters passing 75% are forged into the Civic Apparatus by the non-voting Silent Artificers of the Deep Forge and sealed with a Runic Seal once their Foundry Trials pass.`

// handleFantasyExpand idempotently upgrades Founding Elders (keyed strictly by citizen ID),
// registers all 20 Great Houses, Merchant Dynasties, Academic Colleges & Working Clans,
// expands the population up to target_total (never birthing duplicates on retry), updates the
// public Constitution to pure in-world text, seeds sustainable merit-gated retainers from each
// citizen's OWN House/College vault, and returns the complete ledger endowment schedule.
func (s *Server) handleFantasyExpand(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var req struct {
		TargetTotal  int    `json:"target_total"`
		AddCount     int    `json:"add_count"`
		Seed         uint64 `json:"seed"`
		DefaultModel string `json:"default_model"`
		Pool         string `json:"pool"`
		SocietyName  string `json:"society_name"`
	}
	if !decodeJSON(w, r, &req) {
		return
	}
	if req.Seed == 0 {
		req.Seed = 20261229
	}

	tick, err := s.st.CurrentTick(ctx)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	existing, err := s.st.ListCitizensPrivate(ctx, false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	usedHandles := make(map[string]bool, len(existing)+250)
	for _, c := range existing {
		usedHandles[strings.ToLower(c.Handle)] = true
	}

	// Scrub public Constitution scroll to pure in-world fantasy text.
	_ = s.st.UpsertPublicConstitution(ctx, fantasyConstitutionText, tick)

	// 1. Register all 20 Great Houses, Merchant Dynasties, Academic Colleges & Working Clans.
	type houseEndowment struct {
		HouseID     string `json:"house_id"`
		Name        string `json:"name"`
		VaultSeedCr int64  `json:"vault_seed_cr"`
	}
	houseHeads := map[string]string{}
	var houseEndowments []houseEndowment
	for _, ht := range genome.DefaultHouseCatalog {
		_, err := s.st.UpsertHouse(ctx, models.House{
			ID:          ht.ID,
			Name:        ht.Name,
			Kind:        ht.Kind,
			EstateTier:  ht.EstateTier,
			Motto:       ht.Motto,
			RivalryNote: ht.RivalryNote,
			CreatedTick: tick,
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		houseEndowments = append(houseEndowments, houseEndowment{
			HouseID:     ht.ID,
			Name:        ht.Name,
			VaultSeedCr: ht.VaultSeedCr,
		})
	}

	// 2. Upgrade existing Founding Elders keyed strictly by Citizen ID (never alphabetical handle order!).
	elderSpecs := map[string]struct {
		race    string
		houseID string
		prof    string
	}{
		"cit-0001": {"Vesperian Human", "house-solis", "charter_legist"},
		"cit-0002": {"Sylvan Elf", "oakhart-compact", "sky_seer"},
		"cit-0003": {"Quick-Silver Goblin", "house-corvus", "bourse_factor"},
		"cit-0004": {"Clockwork Gnome", "guild-of-scales", "ledger_inquisitor"},
		"cit-0005": {"Aurelian High Elf", "house-vance-marlowe", "charter_legist"},
		"cit-0006": {"Mountain Dwarf", "royal-astral-collegium", "natural_philosopher"},
		"cit-0007": {"Hearth-Ward Halfling", "granary-hearth-kin", "exchequer_economist"},
		"cit-0008": {"Iron-March Orc", "house-ashblood", "exchequer_economist"},
		"cit-0009": {"Starborn Tiefling", "house-sterling", "cipher_warden"},
		"cit-0010": {"Aurelian High Elf", "luminous-stacks", "precedent_archivist"},
	}

	upgraded := 0
	for _, c := range existing {
		es, ok := elderSpecs[c.ID]
		if !ok {
			if c.HouseID != "" && houseHeads[c.HouseID] == "" {
				houseHeads[c.HouseID] = c.ID
			}
			continue
		}
		race := genome.LookupRace(es.race)
		prof := genome.LookupProfession(es.prof)
		ht, hasH := genome.LookupHouseTemplate(es.houseID)
		var hPtr *genome.HouseTemplate
		hName := "Freeholder"
		estate := "freeholder"
		hID := ""
		if hasH {
			hPtr = &ht
			hName = ht.Name
			estate = ht.EstateTier
			hID = ht.ID
			if houseHeads[hID] == "" {
				houseHeads[hID] = c.ID
			}
		}
		var ordered []genome.Archetype
		for _, lw := range c.Genome.Lineage {
			for _, a := range genome.PhilosopherPool {
				if a.Name == lw.Name {
					ordered = append(ordered, a)
					break
				}
			}
		}
		if len(ordered) == 0 {
			ordered = genome.PhilosopherPool[:2]
		}
		c.Race = race.Name
		c.HouseID = hID
		c.HouseName = hName
		c.EstateTier = estate
		c.Profession = prof.Code
		c.GuildName = prof.GuildName
		soulMD := genome.RenderFantasySoulMD(c, race, prof, hPtr, ordered, c.Genome.Lineage)
		wvMD := genome.RenderFantasyWorldviewMD(race, prof, hName, c.Genome.Sliders)
		if err := s.st.UpdateCitizenProfile(ctx, c.ID, store.CitizenProfileUpdate{
			Race:        race.Name,
			HouseID:     hID,
			HouseName:   hName,
			EstateTier:  estate,
			Profession:  prof.Code,
			GuildName:   prof.GuildName,
			SoulMD:      soulMD,
			WorldviewMD: wvMD,
		}); err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		upgraded++
	}

	// 3. Determine idempotent birth count using TargetTotal (so re-runs never birth duplicates!).
	targetTotal := req.TargetTotal
	if targetTotal <= 0 && req.AddCount > 0 {
		targetTotal = len(existing) + req.AddCount
	}
	toCreate := targetTotal - len(existing)
	if toCreate < 0 {
		toCreate = 0
	}

	createdCount := 0
	if toCreate > 0 {
		socName := strings.TrimSpace(req.SocietyName)
		if socName == "" {
			socName = s.st.SocietyName(ctx)
		}
		idPrefix := "cit"
		if len(existing) > 0 {
			if p, _, ok := strings.Cut(existing[0].ID, "-"); ok && p != "" {
				idPrefix = p
			}
		}
		newCitizens := genome.GenerateCitizens(genome.GenerateOptions{
			Seed:            req.Seed,
			Count:           toCreate,
			StartOffset:     len(existing),
			DisablePresets:  true,
			ExistingHandles: usedHandles,
			DefaultModel:    req.DefaultModel,
			CreatedTick:     tick,
			Pool:            req.Pool,
			SocietyName:     socName,
			IDPrefix:        idPrefix,
		})
		for _, c := range newCitizens {
			if c.HouseID != "" && houseHeads[c.HouseID] == "" {
				houseHeads[c.HouseID] = c.ID
			}
			if _, err := s.st.CreateCitizen(ctx, c); err != nil {
				writeErr(w, http.StatusInternalServerError, fmt.Sprintf("create citizen %s: %v", c.ID, err))
				return
			}
			createdCount++
		}
	}

	// 4. Persist designated House Heads.
	for _, ht := range genome.DefaultHouseCatalog {
		if headID := houseHeads[ht.ID]; headID != "" {
			_, _ = s.st.UpsertHouse(ctx, models.House{
				ID:            ht.ID,
				Name:          ht.Name,
				Kind:          ht.Kind,
				EstateTier:    ht.EstateTier,
				HeadCitizenID: headID,
				Motto:         ht.Motto,
				RivalryNote:   ht.RivalryNote,
				CreatedTick:   tick,
			})
		}
	}

	// 5. Return birth endowment schedule for ALL non-elder citizens (idempotent on genesisd's side via idem key!)
	// and seed sustainable merit-gated retainers paid strictly from each citizen's OWN College/House vault.
	type citizenEndowment struct {
		CitizenID    string `json:"citizen_id"`
		Handle       string `json:"handle"`
		Race         string `json:"race"`
		HouseID      string `json:"house_id"`
		EstateTier   string `json:"estate_tier"`
		Profession   string `json:"profession"`
		BirthCredits int64  `json:"birth_credits"`
		IsHouseHead  bool   `json:"is_house_head"`
	}
	allCitizens, err := s.st.ListCitizensPrivate(ctx, true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	var birthEndowments []citizenEndowment
	retainersSeeded := 0
	for _, c := range allCitizens {
		isHead := c.HouseID != "" && houseHeads[c.HouseID] == c.ID
		if _, isElder := elderSpecs[c.ID]; !isElder {
			birthEndowments = append(birthEndowments, citizenEndowment{
				CitizenID:    c.ID,
				Handle:       c.Handle,
				Race:         c.Race,
				HouseID:      c.HouseID,
				EstateTier:   c.EstateTier,
				Profession:   c.Profession,
				BirthCredits: genome.BirthCreditsForCitizen(c.Genome.Seed, c.EstateTier, isHead),
				IsHouseHead:  isHead,
			})
		}

		// Sustainable retainers: paid ONLY from the citizen's OWN House/Academic College vault (never overloading 1 vault!).
		// At 10-12 lm per 8 cycles (~12 payouts over 100 ticks), a 6,500 lm College vault easily supports ~25-30 Fellows
		// for 100+ ticks while leaving plenty of reserve for peer-review bounties!
		if c.HouseID == "" || isHead {
			continue
		}
		ht, ok := genome.LookupHouseTemplate(c.HouseID)
		if !ok {
			continue
		}
		var retTitle string
		var amt int64
		switch ht.Kind {
		case "academic_college":
			retTitle = ht.Name + " Fellowship Stipend"
			amt = 12
		case "great_house":
			retTitle = ht.Name + " Patrician Retainer"
			amt = 10
		case "merchant_dynasty":
			retTitle = ht.Name + " Guild Factor Stipend"
			amt = 8
		default:
			continue
		}
		if _, err := s.st.CreateRetainer(ctx, models.Retainer{
			ID:            "ret-init-" + c.ID,
			PatronAccount: "house:" + c.HouseID,
			PatronName:    ht.Name,
			WorkerID:      c.ID,
			Title:         retTitle,
			AmountCredits: amt,
			IntervalTicks: 8,
			LastPaidTick:  tick,
			Active:        true,
		}); err == nil {
			retainersSeeded++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"upgraded_elders":  upgraded,
		"created_citizens": createdCount,
		"total_active":     len(allCitizens),
		"retainers_seeded": retainersSeeded,
		"house_endowments": houseEndowments,
		"birth_endowments": birthEndowments,
	})
}
