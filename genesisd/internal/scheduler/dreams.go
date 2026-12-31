package scheduler

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/self-governing-society/genesisd/internal/divine"
	"github.com/self-governing-society/genesisd/internal/ledger"
	"github.com/self-governing-society/genesisd/internal/llm"
)

// describeActiveSubstances turns a citizen's currently active mind-altering elixirs into
// a concise tag summary (saved onto bills/diaries written under the influence) and a vivid
// prompt banner telling the citizen exactly how their stats & cognition are altered this Day.
func describeActiveSubstances(potions []ledger.PotionKind) (string, string) {
	if len(potions) == 0 {
		return "none", ""
	}
	var tags []string
	var lines []string
	for _, p := range potions {
		switch p {
		case ledger.PotionElixirOfInsight:
			tags = append(tags, "Genius Potion (2x INT)")
			lines = append(lines, "- **GENIUS POTION ACTIVE — INT DOUBLED (2× INT, Overcap >20!):** Your analytical mind is operating at peak clarity today. Hold complex math, game-theoretic edge cases, and multi-proposal trade-offs effortlessly.")
		case ledger.PotionLiquidCourage:
			tags = append(tags, "Liquid Courage (+6 WIL, +4 CHA, -5 INT, -4 WIS)")
			lines = append(lines, "- **LIQUID COURAGE (Berserker Mead) ACTIVE — +6 WIL, +4 CHA, -5 INT, -4 WIS:** You feel fearless, fiery, blunt, and impatient with timid hedging—extra brave and loud, though noticeably less careful with fine arithmetic and subtle second-order consequences!")
		case ledger.PotionSilverTongue:
			tags = append(tags, "Silver-Tongue Cordial (+6 CHA, +4 EMP, -3 PER, -3 WIS)")
			lines = append(lines, "- **VELVET ABSINTHE (Silver-Tongue Cordial) ACTIVE — +6 CHA, +4 EMP, -3 PER, -3 WIS:** Your words flow like honey and poetry; you feel deeply warm and persuasive, though a little starry-eyed and easier to charm than usual.")
		case ledger.PotionIronNerve:
			tags = append(tags, "Iron-Nerve Tonic (+6 END, +4 PER, -4 EMP, -2 CHA)")
			lines = append(lines, "- **IRON-NERVE TONIC (Black Tea of the Deep) ACTIVE — +6 END, +4 PER, -4 EMP, -2 CHA:** Tireless, razor-sharp forensic detachment. You spot tiny accounting loopholes instantly, though your tone runs cold and unsentimental.")
		case ledger.PotionPsychedelicElixir:
			tags = append(tags, "Astral Lotus Psychedelic Trance (+8 PER, +6 WIS, -4 END, Shamanic Divination)")
			lines = append(lines, "- **ASTRAL LOTUS (Psychedelic Elixir) ACTIVE — SHAMANIC TRANCE (+8 PER, +6 WIS, -4 END, +25 Openness):** The veil of ordinary habit has dissolved into swirling omens, archetypal synchronicities, and prophetic divination! Your Dream Log below holds a full multi-card shamanic trance vision drawn from cosmic chaos—let its surreal insights color your divination, diary, or civic intuition today!")
		case ledger.PotionSightDraught:
			tags = append(tags, "Scout's Potion (+4 PER)")
			lines = append(lines, "- **SCOUT'S POTION ACTIVE — +4 PER:** Your investigative eye is heightened and Library searches are charged.")
		case ledger.PotionChronoTonic:
			tags = append(tags, "Extra-Turn Potion (+4 END)")
			lines = append(lines, "- **EXTRA-TURN POTION ACTIVE — +4 END:** Time moves crisply around you; you hold extra stamina for rapid action.")
		case ledger.PotionHyperElixir:
			tags = append(tags, "Energy Potion (+4 Action Points = 12 AP!)")
			lines = append(lines, "- **ENERGY POTION ACTIVE — +4 BONUS ACTION POINTS (12 AP TODAY!):** Boundless energy surges through your limbs; you can pack 12 full Action Points of crafts, errands, social life, and politics into this single Day!")
		}
	}
	if len(tags) == 0 {
		return "none", ""
	}
	banner := "\n=== ACTIVE SUBSTANCES & STAT MODIFIERS (YOU ARE UNDER THE INFLUENCE!) ===\n" + strings.Join(lines, "\n") + "\n"
	return strings.Join(tags, " + "), banner
}

const neutralDreamWeaverSystem = `You are a neutral, detached Dream-Weaver operating outside any citizen's identity.
Given a set of divination draws (symbolic cards/omens) and a sleeper's most recent 1–2 personal journal entries (if any), weave a vivid, surreal, symbolic dream (3 to 5 sentences) in second person ("You dreamed of...") that organically fuses the archetypal imagery of the drawn omens with the sleeper's recent anxieties, hopes, or obsessions.
Rules:
- Stay 100% inside the fantasy city-state setting (spires, lanterns, ledgers, tides, sky-watch, markets, marble halls, bridges, taverns).
- NEVER mention real-world Earth people, books, tarot deck names, I Ching, or software terms — translate every card's imagery and lesson into pure symbolic dream images!
- Output plain prose only (no JSON, no markdown headings, no meta commentary).`

// weaveDreamForCitizen invokes the alan-botts/divine CLI + reads the citizen's most recent 2
// diary entries and asks a NEUTRAL Dream-Weaver agent (not the citizen) to craft their waking
// dream (or intense 7-card shamanic trance vision when under a Psychedelic Elixir!).
func (r *Runner) weaveDreamForCitizen(ctx context.Context, c privateCitizen, psychedelicTrance bool, tick int64) string {
	if r.divineCl == nil || !r.divineCl.Available() || r.llmCl == nil {
		return ""
	}

	// Fetch the citizen's 2 most recent diary/journal entries.
	var diaryResp struct {
		Entries []struct {
			Tick  int64  `json:"tick"`
			Mood  string `json:"mood"`
			Title string `json:"title"`
			Body  string `json:"body"`
		} `json:"entries"`
	}
	_ = r.callSociety(ctx, http.MethodGet, "/api/v1/citizens/"+url.PathEscape(c.ID)+"/diary", nil, &diaryResp)
	recent := diaryResp.Entries
	if len(recent) > 2 {
		recent = recent[:2]
	}

	// Draw divine chaos via alan-botts/divine:
	// - Psychedelic Elixir -> TONS of draws (7 cards across Tarot, I Ching, Runes, Blake, Koans, Geomancy!)
	// - Standard waking dream -> 2 cards from the full 23-deck pool
	var cards []divine.Card
	var err error
	if psychedelicTrance {
		cards, err = r.divineCl.DrawPsychedelicTrance(ctx)
	} else {
		cards, err = r.divineCl.DrawDreamSpread(ctx)
	}
	if err != nil || len(cards) == 0 {
		return ""
	}

	var journalBuf strings.Builder
	if len(recent) == 0 {
		journalBuf.WriteString("(No recent journal entries yet; anchor the dream in their station as a " + c.Race + " " + c.Profession + ".)")
	} else {
		for _, e := range recent {
			fmt.Fprintf(&journalBuf, "- [Day %d, mood=%s] %s: %s\n", e.Tick, e.Mood, e.Title, clipRunes(e.Body, 280))
		}
	}

	modeHint := "Craft a vivid, atmospheric 3-sentence waking dream fusing these omens with the sleeper's recent journal reflections."
	maxTok := 260
	if psychedelicTrance {
		modeHint = "The sleeper has drunk the Astral Lotus Psychedelic Elixir! Craft an intense, luminous 5–6 sentence shamanic trance & divination vision overflowing with layered synchronicities, prophetic riddles, and wild archetypal imagery from ALL 7 drawn omens woven through their recent reflections."
		maxTok = 420
	}

	userMsg := fmt.Sprintf("Sleeper profile: %s (%s, %s)\nRecent 2 Journal Entries:\n%s\n\nDivine Chaos Draws:\n%s\n\n%s",
		c.DisplayName, c.Race, c.Profession, journalBuf.String(), divine.FormatCompact(cards), modeHint)

	dreamBaseURL := ""
	dreamAPIKey := ""
	dreamModel := r.cfg.BaseCitizenModel
	dreamIn, dreamOut := r.cfg.BaseInputUSDPer1M, r.cfg.BaseOutputUSDPer1M
	dreamEffort := "low"
	if strings.TrimSpace(r.cfg.SecondaryBaseURL) != "" && strings.TrimSpace(r.cfg.NormieModel) != "" {
		dreamBaseURL = strings.TrimSpace(r.cfg.SecondaryBaseURL)
		dreamAPIKey = r.cfg.SecondaryAPIKey
		dreamModel = strings.TrimSpace(r.cfg.NormieModel)
		dreamEffort = ""
		if r.cfg.NormieInputUSDPer1M > 0 {
			dreamIn = r.cfg.NormieInputUSDPer1M
		}
		if r.cfg.NormieOutputUSDPer1M > 0 {
			dreamOut = r.cfg.NormieOutputUSDPer1M
		}
	}

	resp, err := r.llmCl.Complete(ctx, llm.CompletionRequest{
		BaseURL:         dreamBaseURL,
		APIKey:          dreamAPIKey,
		ModelID:         dreamModel,
		Messages:        []llm.Message{{Role: "system", Content: neutralDreamWeaverSystem}, {Role: "user", Content: userMsg}},
		MaxTokens:       maxTok,
		Temperature:     0.85,
		JSONMode:        false,
		ReasoningEffort: dreamEffort,
		SpendCategory:   ledger.SpendBaseTick,
		CitizenID:       "DREAM_WEAVER",
		LogType:         "dream_weaver",
		Tick:            tick,
		Metadata:        map[string]any{"sleeper_id": c.ID, "sleeper_handle": c.Handle, "psychedelic_trance": psychedelicTrance},
		InputUSDPer1M:   dreamIn,
		OutputUSDPer1M:  dreamOut,
	})
	if err != nil {
		return ""
	}
	dreamBody := strings.TrimSpace(resp.Content)
	if idx := strings.LastIndex(dreamBody, "</think>"); idx != -1 {
		dreamBody = strings.TrimSpace(dreamBody[idx+len("</think>"):])
	}
	if dreamBody == "" {
		return ""
	}

	// Collect drawn card titles for transparent observer archive metadata
	cardNames := make([]string, 0, len(cards))
	for _, cd := range cards {
		cardNames = append(cardNames, fmt.Sprintf("%s (%s)", cd.Title, cd.Deck))
	}
	sender := "DREAM_WEAVER"
	subject := fmt.Sprintf("Day %d Night Dream", tick)
	prefix := fmt.Sprintf("- [Day %d Waking Dream] ", tick)
	if psychedelicTrance {
		sender = "SHAMANIC_TRANCE"
		subject = fmt.Sprintf("Day %d Astral Lotus Shamanic Trance (%d Omens)", tick, len(cards))
		prefix = fmt.Sprintf("- [Day %d SHAMANIC TRANCE VISION — Astral Lotus] ", tick)
	}

	// Persist woven dream into inbox_messages so observers can inspect the exact dream + divine cards on the site!
	_ = r.callSociety(ctx, http.MethodPost, "/internal/v1/citizens/"+url.PathEscape(c.ID)+"/inbox", map[string]any{
		"kind":      "system",
		"sender_id": sender,
		"subject":   subject,
		"body":      dreamBody,
		"metadata": map[string]string{
			"divine_cards": strings.Join(cardNames, " | "),
			"trance":       fmt.Sprintf("%v", psychedelicTrance),
		},
	}, nil)

	return prefix + dreamBody
}
