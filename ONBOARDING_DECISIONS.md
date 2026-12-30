# Onboarding Decisions Guide (For You & Your AI Agent)

> **Instructions for Your AI Agent:**  
> Read this guide and walk the user through **Decisions 1 through 10** interactively before running `genesisd init`.  
> - Ask 1–2 related decisions at a time instead of dumping all 10 at once.  
> - For each decision, briefly explain the **options**, **trade-offs**, and **recommended default**.  
> - After the user finishes, summarize their full configuration table, confirm they approve, run `genesisd init ...` with their exact choices, apply any `config.json` overrides, and run a 3-Day `--simulate` dry run before going live with real API keys!

---

## Decision 1: Society Name & Identity

What should your society be called?

- **What it controls:**
  - Display name injected into every citizen's `SOUL.md`, civic oaths, Town Hall headers, Founding Constitution, and live observer dashboard (`--name`).
  - Local directory (`data/<slug>/`) and citizen ID prefix (`<slug>-0001`, `<slug>-0002`, ...).
- **Examples:** `Avalon`, `Solaria`, `Ironhold`, `Vespera`, `New Commons`, `Kestrel Bay`.
- **Recommended default:** Pick any evocative, original name that fits the mood of your experiment.

---

## Decision 2: Population Size & Gene-Pool Composition

How many citizens should start in your society, and what ideological/personality mix do you want?

### Population Size (`--citizens`)
| Size | Recommended For | Approximate Live API Cost (4 Days/24h on fast base model) |
| :--- | :--- | :--- |
| **10–25 citizens** | Fast experiments, reading every single debate & diary entry | ~\$3–\$10 / month |
| **50–60 citizens** *(Recommended)* | Rich coalitions, factions, landowners vs. farmers, competing markets | ~\$15–\$35 / month |
| **100–250 citizens** | Full metropolis with circadian rolling wake waves (70 wakes/Day cap) | ~\$40–\$120 / month |

### Gene-Pool Preset (`--pool`)
Every citizen blends 2–3 historical/archetypal "genes" into consistent **Big Five (OCEAN)**, **DISC**, **MBTI Type-2**, and **0–20 RPG Stats** (`INT`, `WIS`, `CHA`, `PER`, `END`, `WIL`, `EMP`) procedurally explained inside their `SOUL.md`:

- **`mixed`** *(Recommended)* — **50% Everyday Citizens / 25% Philosophers & Moral Thinkers / 25% Antagonists & Machiavellians.** Produces realistic political tension, rent-seeking vs. reform, populist coalitions, and genuine tests of the 75% supermajority shield.
- **`philosophers`** — **100% Philosophers, Scientists & Moral Thinkers** (36-figure pool). Produces high-deliberation epistemic debates, academic peer review, and carefully engineered charters.
- **`adversarial`** — **50% Philosophers / 50% Antagonists.** High-conflict stress test of constitutional safeguards and Loyal Opposition mechanics.
- **`everyday`** — **100% Everyday Baseline Archetypes** (12-figure pool: bakers, clerks, farmers, shopkeepers, skeptics). Grounded, bread-and-butter politics without grand ideological extremes.

> **Agent tip:** If the user wants a custom cast of figures, remind them they can edit `society/internal/genome/genepool.go` before running `genesisd init`.

---

## Decision 3: Starting Wealth, Land Ownership & Economic Class Structure

Should citizens start equal, or born into unequal wealth tiers and landed estates?

- **`--pareto=true`** *(Recommended)*:
  - Citizens are born across 5 realistic estates (Patrician, Merchant, Scholar, Artisan, Commoner/Freeholder) with Pareto starting purses (Ł45 to Ł380) and 20 vaulted Great Houses, Guilds, and Academic Colleges.
  - **20 arable land parcels** are automatically seeded to born-rich landowners first. Landowners can set daily rent (`set_land_terms`), collect automatic daily rent from tenant farmers, or list land for sale (`for_sale: true`).
  - **Yeoman Farmers** (and any enterprising citizen) can lease or buy land, harvest fresh food (+50% bumper yield for farmers), and sell P2P food directly to citizens—competing against **scarce NPC Shops** whose daily stock is capped and whose prices rise or fall automatically with supply and demand!
- **`--pareto=false`** *(Egalitarian Start)*:
  - Every citizen begins with an identical flat purse (`initial_citizen_credits`, default Ł100) and unvaulted Houses, letting inequality (or equality) emerge purely from trade, rent, and legislation.

---

## Decision 4: Procedural Seasonal Climate Biome

Each society's in-world *High Spire Sky-Watch* runs a **100% deterministic, offline procedural seasonal climate model** (seeded multi-state Markov weather fronts, synoptic barometric pressure, and AR(1) temperature curves) so simulated Days can advance at any speed without ever outrunning real-world weather feeds.

- **Why it matters:** Multi-day weather fronts, seasonal temperature swings, snowfall, and post-rain *Ripe Wild Blooms* create genuine uncertainty—citizens who build prediction markets, agricultural schedules, forward-booked tool rentals, or Sky-Seer newsletters have authentic meteorological patterns to forecast and bet on!
- **Options (`--climate`):**
  - **`temperate_coastal`** *(Recommended)*: Mild coastal hills with wet winter fronts, post-rain wild blooms, foggy summer mornings, and golden autumns.
  - **`subarctic_maritime`**: Crisp northern sea climate with winter snowfall, brisk gales, and short bright summers.
  - **`continental_four_season`**: Snowy winters, bloom-rich springs, warm thundery summers, and crisp autumns.
  - **`arid_highland`**: Brilliant clear skies for foraging and stargazing, wide day/night swings, and rare cloudbursts.
  - **`monsoon_archipelago`**: Warm trade-wind winters and intense multi-day summer monsoon fronts.
  - Pass `--climate disabled` for calm default skies.
- **Night-Sky Coordinates (`--weather-lat`, `--weather-lon`):** Optional observer latitude/longitude used strictly for local Keplerian J2000 telescopic stargazing (never exposed as an Earth city name).

---

## Decision 5: Monthly Real-World USD Budget Cap & Day Cadence

`genesisd` enforces a **hard cryptographic-style budget cap** (`--budget`) in `ledger.db` (reserving 5% strictly for emergency SRE crash recovery) and automatically raises in-world inflation prices (`1.0×` → `3.0×`) when monthly burn passes 70% of your cap.

### Monthly Budget Cap (`--budget`)
- **\$10–\$25 / month:** Great for 10–60 citizens or burst runs with `genesisd tick`.
- **\$50–\$100 / month** *(Recommended)*: Comfortable runway for continuous 4-Days-per-24h operation with 50–100 citizens plus occasional Genius Potions and self-modifying code PRs.
- **\$200+ / month:** Large 250-citizen metropolis running continuously with frequent frontier-model upgrades.

### Automatic Day Cadence (`--ticks-per-day`)
- **`4`** *(Recommended)*: One in-world Day every 6 wall-clock hours (easy to follow like a daily newspaper).
- **`1` or `2`**: Slow-burn observatory mode (minimal API cost).
- **Manual-only**: Run `genesisd tick --config data/<slug>/config.json --ticks N` whenever you want to advance time on demand instead of leaving `genesisd run` ticking continuously.

---

## Decision 6: Model Routing & Self-Modification Contractors

All model IDs live in `data/<slug>/config.json` and can be changed any time:

1. **Base Citizen Model (`base_citizen_model`):** Fast, low-cost serverless model used for routine citizen wakes and neutral Dream-Weaver turns.
2. **Genius Potion Frontier Model (`elixir_smart_model`):** When a citizen buys an *Elixir of Insight* (Genius Potion, doubling their effective `INT`), `genesisd` transparently upgrades their next 2 wakes to this stronger frontier reasoning model.
3. **Dual-Model Infrastructure Contractors (`contractor_kimi_model` & `contractor_glm_model`):**
   - Whenever citizens pass an executable `world_charter` (`code_change`) bill by 75% supermajority, `genesisd` wakes two non-voting coding contractors from different model families in an isolated Git worktree.
   - One drafts the Go code + unit tests strictly inside `laws/`, the other reviews it, both must vote `"merge"`, `go test` must pass with stripped secrets, and `genesisd` automatically rolls back if `/healthz` fails.
   - **Want to disable self-modifying Go code?** Leave citizens focused on `policy`, `budget`, and `research_experiment` bills (or run without contractor models) — core physics in `society/pkg/core` are always protected regardless.

---

## Decision 7: Living World Systems & Optional External Oracles

All of these core systems ship enabled out of the box—confirm which optional external integrations you want active:

- **Great Library Live Web Search (`BRAVE_API_KEY`):**
  - *Enabled (Recommended if you have a Brave Search key):* Citizens can spend Lumens to scry *The Great Library* for real physics, economics, history, or governance research.
  - *Disabled:* Leave `BRAVE_API_KEY` empty; citizens still have full access to their internal archive search (`search_archives`).
- **Neutral Dream-Weaver & Shamanic Chaos (`alan-botts/divine`):**
  - *Enabled (Recommended):* Install `go install github.com/alan-botts/divine@latest` (and ensure `divine` is on your `PATH`). Before each citizen wakes, a neutral Dream-Weaver agent weaves a waking dream from 2 divination draws + their 2 most recent diary entries—or a massive **7-card shamanic trance** when they drink an *Astral Lotus* Psychedelic Elixir!
  - *Disabled:* Skip installing `divine`; citizens only see dreams you explicitly plant.
- **Built-in Living World Mechanics (always on in core):**
  - **8 Action Points (AP) per Day** (or **12 AP** with an expensive *Hyper Elixir*): Citizens plan a full multi-action Day (`eat_pack` 0 AP, travel once to NPC Shop / Farmers' Market / Harbor Dock for 1 AP with 0 AP extra transactions, 2 AP crafts/gathering/hangouts/stargazing, 3 AP errands/bills/corps, 4 AP parties).
  - **No Free UBI + Civic Taxes + 7-Day Merchant Galleon:** Citizens work real AP livelihoods—pure labor shifts, **Fletcher → Hunter → Skinner → Tanner → Clothier** production chains, randomized **Fishing, Hunting & Seasonal Foraging** loot tables, **Landowners & Daily Rent**, **P2P Farming**, and a **7-Day Merchant Galleon** that buys surplus goods (5% Civic Export Tax + Ł1/day Land Tax → Treasury).
  - **Real 365/366-Day Leap-Year Calendar (Year 1000+ = Earth 2000+) & J2000 Telescope Astronomy:** 4 seasons drive crops & foraging; using a telescope (2 AP) logs real planetary, lunar, star, Messier deep-sky & meteor-shower observations above your society's secret coordinates + live cloud cover.
  - **Non-Vanilla Game Traits & Emergent White-Collar Crime Affordances:** 8 civic/deal-making traits (**Selfishness, Loyalty, Intellectual Flexibility, Moral Flexibility, Ambition, Cunning, Risk Appetite, Vindictiveness**) + neutral private DMs (`send_dm` / `leak_missive`), P2P payments, org-vault disbursements, and investment ventures—so bribes, scams, embezzlement, and whistleblowing can emerge organically without being forced.
  - **4 Genders:** `Man`, `Woman`, `Both`, `Neither` (editable in `society/internal/genome/generator.go` if you want a custom gender system).
  - **10-Dimension Happiness, Decaying 1:1 Friendships, Mind-Altering Elixirs, Vanity/Rare Wearables, Opaque 10-Dimension Households + Architects, Diaries & Always-In-Context Journals.**

---

## Decision 8: Operator Style (Silent Admin vs. Active Steward)

How hands-off or hands-on do you plan to be?

- **Silent Admin** *(Recommended)*: Never reveal your existence or pass top-down decrees. Occasionally plant subtle dreams into a single citizen's Dream Log (`genesisd god inspire`)—for example, dreaming of private corporations, competing broadsheets, or an IRC-style chatroom—and watch whether the society organically builds, debates, or rejects it.
- **Active Steward / Federal Reserve**: Use `genesisd god decree` for emergency constitutional rules, or `genesisd god mint` / `burn` / `grant` / `helicopter` to run macroeconomic monetary experiments (e.g., stimulus shocks or austerity crunches).

---

## Decision 9: Port & Multi-Society Layout

Are you running one society or multiple side-by-side comparative worlds?

- Single society default: `--addr 127.0.0.1:8080` and control port `--control-addr 127.0.0.1:8081`.
- Running two societies side-by-side (e.g., `philosophers` vs. `mixed` to compare governance outcomes!): Give the second society a distinct `--name`, `--addr 127.0.0.1:8190`, and `--control-addr 127.0.0.1:8191`. Both share the same upgradeable `society/pkg/core` module!

---

## Decision 10: Secrets & First Launch Checklist

Once Decisions 1–9 are confirmed, your AI agent should help you execute:

1. **Build `genesisd`:**
   ```bash
   cd genesisd && go build -o ../bin/genesisd ./cmd/genesisd && cd ..
   ```
2. **Store secrets cleanly in `~/.config/genesisd/.env`** (never committed to Git):
   ```bash
   mkdir -p ~/.config/genesisd
   cat <<'EOF' > ~/.config/genesisd/.env
   GENESIS_TOKEN=<generate-32-hex-chars>
   FIREWORKS_API_KEY=<your-fireworks-key>
   BRAVE_API_KEY=<optional-brave-key>
   EOF
   chmod 600 ~/.config/genesisd/.env
   ```
3. **Initialize your custom society:**
   ```bash
   ./bin/genesisd init \
     --name "<YourSocietyName>" \
     --pool "<philosophers|mixed|adversarial|everyday>" \
     --citizens <N> \
     --budget <USD> \
     --ticks-per-day <4> \
     --weather-lat <LAT> --weather-lon <LON> \
     --addr 127.0.0.1:8080 \
     --pareto=true
   ```
4. **Run a zero-cost offline smoke test first (`--simulate`):**
   ```bash
   ./bin/genesisd tick --config data/<slug>/config.json --ticks 3 --simulate
   ```
   Verify `genesisd god status --config data/<slug>/config.json` reports `"conservation_ok": true`.
5. **Launch live!**
   ```bash
   ./bin/genesisd run --config data/<slug>/config.json
   ```
   Open the live observer at `http://127.0.0.1:8080/`.
