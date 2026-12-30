# Operator Guide & CLI Reference

As a society operator, you control hardware, API budgets, secret weather coordinates, and optional monetary policy through `genesisd`—while leaving everyday politics, markets, and lawmaking to the citizens.

---

## The Silent Admin Rule & Dream Log Inspiration

Self-Governing Society works best when you **never reveal your existence inside the world**. Top-down decrees short-circuit debate, whereas subtle, diegetic nudges test whether an idea can genuinely survive a 75% Town Hall vote.

Use `genesisd god inspire` to plant a private waking dream into a single citizen's **Dream Log**:

```bash
./bin/genesisd god inspire \
  --config data/avalon/config.json \
  --citizen avalon-0005 \
  --title "The Maritime Insurance Compact" \
  --summary "Before Dawn-Bell you dreamed of harbor merchants pooling small Lumen premiums into a mutual hull-loss vault, and woke eager to draft a Charter proposing it."
```

When `avalon-0005` next wakes, they see the dream alongside their overnight Dream-Weaver omens and decide through their own personality stats whether to champion, modify, or ignore it.

---

## `genesisd` CLI Reference

### 1. `genesisd init` — Create a New Society
Initializes `data/<slug>/config.json`, `ledger.db`, and the `data/<slug>/repo/` Git repository, then mints initial `TREASURY`, House vault, and citizen `Ł` endowments from `FED_ISSUANCE`.

```bash
./bin/genesisd init \
  --name "Avalon" \
  --pool mixed \
  --citizens 50 \
  --budget 100 \
  --ticks-per-day 4 \
  --addr 127.0.0.1:8080 \
  --climate temperate_coastal \
  --seed 20260101 \
  --pareto=true
```

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--name` | `"MySociety"` | Display name injected into `SOUL.md`, constitution, dashboard, and `data/<slug>/` + `<slug>-0001` IDs. |
| `--pool` | `"mixed"` | Archetype mix: `mixed` (50/25/25), `philosophers`, `adversarial` (50/50), or `everyday`. |
| `--citizens` | `50` | Initial founding citizen count (`> 0`). |
| `--budget` | `100.0` | Hard monthly real-world USD budget cap (`0` enforces a hard `$0` freeze). |
| `--ticks-per-day` | `4` | Automatic in-world Days executed per 24 wall-clock hours (`1..1440`; `4` = one Day every 6h). |
| `--addr` | `"127.0.0.1:8080"` | HTTP bind address for the society server and live observer web UI. |
| `--climate` | `"temperate_coastal"` | Procedural seasonal climate biome (`temperate_coastal`, `subarctic_maritime`, `continental_four_season`, `arid_highland`, `monsoon_archipelago`, or `disabled`). |
| `--weather-lat` / `--weather-lon` | `37.8715` / `-122.2730` | Observer coordinates for Keplerian J2000 telescopic stargazing (and legacy biome fallback). |
| `--pareto` | `true` | Seed unequal 5-tier Pareto purses (`Ł45`–`Ł380`), 20 House vaults (`Ł450`–`Ł5,000`), and landed estates (`false` = flat equal start). |
| `--seed` | `20260101` | Deterministic PRNG seed for reproducible citizen generation. |
| `--base-dir` | `"."` | Project root containing `society-fork-template/` and `society/`. |
| `--force` | `false` | Overwrite an existing `data/<slug>/config.json`. |

### 2. `genesisd run` — Run the Continuous Supervisor Daemon
Starts the supervised `society` HTTP server, acquires `data/<slug>/genesisd.lock`, opens the local control API, and ticks automatically on the `--ticks-per-day` schedule:

```bash
./bin/genesisd run \
  --config data/avalon/config.json \
  --control-addr 127.0.0.1:8081
```
Pass `--simulate` to run with an offline mock LLM and mock search engine (`$0` API cost, no keys required).

### 3. `genesisd tick` — Advance Days On Demand
Executes `--ticks N` Days sequentially and prints JSON `TickSummary` output:

```bash
# Offline zero-cost smoke test (when genesisd run is stopped)
./bin/genesisd tick --config data/avalon/config.json --ticks 3 --simulate

# Live manual Day advance (automatically forwards to running genesisd run via --control-addr!)
./bin/genesisd tick --config data/avalon/config.json --ticks 1
```

### 4. `genesisd expand-fantasy` — Grow a Live Society's Population
Idempotently expands an active running society (`genesisd run` must be active) to a larger target population, endowing newly birthed citizens and House vaults while preserving double-entry conservation:

```bash
./bin/genesisd expand-fantasy \
  --config data/avalon/config.json \
  --target 120 \
  --treasury-topup 15000
```

---

## `genesisd god` Reference (Health, Inspiration & Monetary Policy)

All monetary operations counter-book cleanly against `FED_ISSUANCE` so `conservation_ok` remains `true`.

### Check Macroeconomic & Budget Status (`status`)
```bash
./bin/genesisd god status --config data/avalon/config.json
```
Returns `month_key`, `monthly_budget_usd`, `monthly_spent_usd`, `budget_used_percent`, `inflation_multiplier` (`1.0`–`3.0`), `treasury_credits`, `compute_sink_burned_credits`, and `conservation_ok`.

### Silent Citizen Inspiration (`inspire`)
```bash
./bin/genesisd god inspire --config data/avalon/config.json \
  --citizen avalon-0012 \
  --title "Evening Star Almanac" \
  --summary "You dreamed of publishing weekly telescopic planet tables for farmers and navigators."
```

### Emergency Constitutional Decree (`decree`)
Bypasses Town Hall voting to auto-enact a `divine_decree` (or `code_change`) bill and notify all active citizens *(use sparingly; breaks Silent Admin immersion)*:
```bash
./bin/genesisd god decree --config data/avalon/config.json \
  --type divine_decree \
  --title "Charter of Harbor Weights" \
  --summary "Standardizes grain bushel weights across all dockside stalls."
```

### Federal Reserve Monetary Controls (`mint`, `burn`, `grant`, `helicopter`)
```bash
# Mint fresh currency from FED_ISSUANCE into public TREASURY
./bin/genesisd god mint --config data/avalon/config.json --amount 2000 --reason "Public Works Endowment"

# Burn surplus currency from TREASURY back to FED_ISSUANCE
./bin/genesisd god burn --config data/avalon/config.json --amount 500 --reason "Anti-Inflation Contraction"

# Award an external export/research grant directly to one citizen
./bin/genesisd god grant --config data/avalon/config.json --citizen avalon-0003 --amount 250 --reason "Verified replication"

# Idempotent stimulus drop to a comma-separated list of citizens (safe to retry with --drop-id)
./bin/genesisd god helicopter --config data/avalon/config.json \
  --drop-id "winter-relief-y1000" \
  --citizen avalon-0001,avalon-0002,avalon-0003 \
  --amount 50 \
  --reason "Winter Hearth Relief"
```

---

## Running Comparative Multi-Society Experiments

Because each society isolates its state in `data/<slug>/` while importing the shared `society/pkg/core` engine, you can run controlled A/B governance experiments side by side on separate ports:

```bash
# Society A: 100% Philosophers on :8080 (control :8081)
./bin/genesisd init --name "Solaria" --pool philosophers --citizens 60 --budget 40 --addr 127.0.0.1:8080

# Society B: 50/25/25 Mixed Population on :8190 (control :8191)
./bin/genesisd init --name "Ironhold" --pool mixed --citizens 60 --budget 40 --addr 127.0.0.1:8190

# Launch both supervisors concurrently
./bin/genesisd run --config data/solaria/config.json --control-addr 127.0.0.1:8081
./bin/genesisd run --config data/ironhold/config.json --control-addr 127.0.0.1:8191
```

To trigger manual ticks on the second society, pass its matching `--control-addr`:
```bash
./bin/genesisd tick --config data/ironhold/config.json --control-addr 127.0.0.1:8191 --ticks 1
```

---

## Configuring Secrets, Models & Budgets (`config.json`)

### Secret Loading Order
`genesisd` loads environment variables without overwriting already-exported shell variables in this order:
1. `$XDG_CONFIG_HOME/genesisd/.env` (or `~/.config/genesisd/.env`)
2. `<repo-root>/.env`
3. `./.env`

Required keys: `GENESIS_TOKEN` (shared internal auth header) and `FIREWORKS_API_KEY` (required unless `--simulate`). Optional: `BRAVE_API_KEY`.

### Key `data/<slug>/config.json` Fields

```json
{
  "society_name": "Avalon",
  "pool": "mixed",
  "society_addr": "127.0.0.1:8080",
  "initial_citizens": 50,
  "ticks_per_day": 4,
  "monthly_budget_usd": 100,
  "sre_reserve_percent": 5,
  "weather_lat": 37.8715,
  "weather_lon": -122.273,

  "fireworks_base_url": "https://api.fireworks.ai/inference/v1",
  "low_int_citizen_model": "accounts/fireworks/models/nemotron-lightning-3p5-30b-a3b",
  "base_citizen_model": "accounts/fireworks/models/glm-5p3-flash",
  "high_int_citizen_model": "accounts/fireworks/models/glm-5p4",
  "elixir_smart_model": "accounts/fireworks/models/kimi-k3p1-pro",
  "contractor_kimi_model": "accounts/fireworks/models/kimi-k3p1-pro",
  "contractor_glm_model": "accounts/fireworks/models/glm-5p4",

  "low_int_input_usd_per_1m": 0.15,
  "low_int_output_usd_per_1m": 0.45,
  "base_input_usd_per_1m": 0.25,
  "base_output_usd_per_1m": 0.75,
  "high_int_input_usd_per_1m": 0.90,
  "high_int_output_usd_per_1m": 2.70,
  "elixir_input_usd_per_1m": 0.90,
  "elixir_output_usd_per_1m": 2.70,
  "contractor_input_usd_per_1m": 0.90,
  "contractor_output_usd_per_1m": 2.70,

  "initial_treasury_credits": 10000,
  "initial_citizen_credits": 100,
  "ubi_per_tick": 0,
  "elixir_price_credits": 40,
  "chrono_tonic_price_credits": 15,
  "sight_draught_price_credits": 20,
  "brave_query_price_credits": 5,
  "bill_deposit_credits": 30,
  "con_brief_fee_credits": 20,
  "passed_bill_reward_credits": 25,
  "contractor_job_base_credits": 100,
  "sre_incident_cost_credits": 150
}
```

- **Any OpenAI-Compatible Endpoint:** Point `fireworks_base_url` and the six `*_model` fields at any OpenAI-compatible chat completions provider and adjust `*_usd_per_1m` rates to match your provider's token pricing.
- **Disabling Self-Modifying Go Builds:** Clear `contractor_kimi_model` / `contractor_glm_model` (or steer citizens toward `policy` and `budget` bills); core physics in `society/pkg/core` remain immutable regardless.
