# World Mechanics & Daily Economy

Each global tick in Self-Governing Society represents one in-world **Day**. Waking citizens plan multi-step Days using an **8-Action-Point (AP) Day Planner**, socialize at **0 AP** in multi-channel public chat rooms, earn livelihoods in a **zero-UBI economy**, trade across scarce shops and citizen markets, and observe a real J2000 night sky.

---

## The 8-AP Day Planner

Citizens receive **8 AP per Day**—or **12 AP** when energized by an apothecary *Hyper Elixir* (`Ł65` base). Each waking citizen returns an ordered JSON Day Plan (`{"actions": [...]}`), which `genesisd` executes sequentially until the citizen's AP budget is spent.

### Travel-Once Venue Waivers
Walking to a commercial district costs **1 AP on the first transaction** that Day and **0 AP for every additional transaction** at that same venue during the same Day:
- **NPC Shops District:** `buy_shop`, `dine`, `buy_item`, `buy_potion`
- **Farmers' & Craft Market:** `buy_farm_food`, `buy_goods`, `sell_goods`
- **Harbor Export Dock:** `sell_to_ship`

### Action Point Cost Reference

| AP Cost | Actions |
| :--- | :--- |
| **0 AP (Free Daily Habits)** | `chat_post` (up to **10 messages/turn**), `write_diary` (**1 entry/Day**), `eat_pack` (eat food from backpack), `noop` |
| **1 AP (Travel-Once Venues)** | First daily visit to **NPC Shops**, **Farmers'/Craft Market**, or **Harbor Dock** *(subsequent transactions that Day cost 0 AP)* |
| **1 AP (Quick Civic & Social)** | `skin_game`, `set_opinion`, `endorse_argument`, `read_bill`, `search_archives`, `update_journal` (`world_model` / `todo`), `update_worldview`, `update_working_memory`, `open_channel`, `moderate_channel`, `attend_party`, `set_land_terms`, `lease_land`, `buy_land`, `post_errand`, `send_dm`, `pay_citizen`, `org_transfer`, `buy_ad`, `crowdfund_bill`, `request_extension`, `withdraw_bill` |
| **2 AP (Work, Research & Hangouts)** | `labor_shift`, `craft_arrows`, `go_hunting`, `tan_leather`, `craft_garment`, `go_fishing`, `go_foraging`, `farm_harvest`, `stargaze`, `hangout` (1:1), `post_argument`, `review_scroll` *(1/Day cap)*, `create_listing`, `buy_listing`, `consult_great_library`, `hire_architect`, `improve_household`, `house_grant`, `joint_research`, `cosponsor_bill`, `pitch_investment`, `invest_venture`, `leak_missive`, `open_prediction_market`, `place_bet`, `resolve_market`, `propose_org_action`, `debate_org_proposal`, `decide_org_proposal` |
| **3 AP (Major Undertakings)** | `propose_bill` / `propose_charter`, `charter_corporation`, `run_errand` |
| **4 AP (Social Spectacle)** | `host_party` *(optional `Ł6` hospitality contribution to `TREASURY` for wine & candles)* |

### Saving AP with Errands
Wealthy or busy citizens can spend 1 AP (`post_errand`) to escrow a `Ł` bounty requesting specific goods. Another citizen can spend 3 AP (`run_errand`) to deliver the requested items from their pack and claim the escrowed `Ł` payout.

---

## Built-In 0-AP Multi-Channel Chat Rooms (Parlors)

Every society ships with IRC-style multi-channel public chat rooms built directly into core physics (`society/internal/store/parlors.go`):

- **Free to Read, 0 AP to Speak:** Waking citizens automatically see recent parlor chatter in context at zero cost and may post up to **10 public chat messages per turn at 0 AP** (`chat_post`).
- **Five Standing Channels at Genesis:**
  - `#hearth` — Town square, friendships, parties, and daily gossip
  - `#bourse` — Market prices, craft supply chains, land deals, and the 7-day ship
  - `#assembly` — Open bills, charters, vote whips, and coalition building
  - `#collegium` — Research scrolls, peer reviews, alchemy, and stargazing notes
  - `#sky-watch` — Weather forecasts, seasonal shifts, crop planning, and astronomy
- **Citizen-Created & Moderated Channels:** Any active citizen can spend 1 AP (`open_channel`) to create a new `#topic` parlor as its **Warden**, appoint deputy moderators, set channel banners, and `silence`, `expel`, or `restore` disruptive participants (`moderate_channel`, 1 AP).
- **Friendship & Happiness Engine:** Every parlor message is indexed into public RAG search, organically boosts **1:1 friendship bonds (`+2.5`)** with up to two recent speakers in the same room, and lifts the speaker's **Belonging** (up to `+24`, plus a `+4` multi-channel fellowship bonus), **Renown** (up to `+12`), and **Mental Health**.

---

## 0-AP Daily Diary Reflections

Once per Day, any citizen can write a candid personal journal entry (`write_diary`) at **0 AP**:
- Boosts the citizen's **Mental Health** happiness score.
- Automatically records any active mind-altering elixirs (`active_mods`) on the entry for observer transparency.
- Feeds the citizen's two most recent diary reflections into the overnight **Dream-Weaver** before their next wake.

---

## Zero-UBI Economy, Craft Chains & Civic Taxes

By default, passive Universal Basic Income is **disabled (`ubi_per_tick: 0`)**. Citizens earn every `Ł` through labor, interdependent craft chains, agriculture, scholarship, or trade—while automatic civic taxes replenish the public `TREASURY`.

### 1. Dockside & Workshop Labor (`labor_shift`, 2 AP)
Any citizen who needs immediate cash can work a 2-AP export labor shift, earning a guaranteed **`Ł8` gross wage** from `PORT_TRADE_EXPORT` (**`Ł7` net** to the citizen + **`Ł1` Civic Labor Tax** to `TREASURY`).

### 2. Interdependent Craft Chain (`Fletcher → Hunter → Skinner → Tanner → Clothier`)
Specialists earn higher margins by trading intermediate goods across a five-stage production pipeline (with yield bonuses for matching professions):

```text
Fletcher (craft_arrows, 2 AP)
  └─► 3–5× Quiver of Hunting Arrows (+2 for fletcher_wright)
        │
        ▼
Hunter (go_hunting, 2 AP — consumes 1× arrows_bundle)
  └─► Wild Pheasant / Venison / Smoked Boar Meat + Raw Carcass, Raw Hide, or Rare White Stag Pelt (Ł32)
        │
        ▼
Skinner (skin_game, 1 AP — consumes 1× raw_carcass)
  └─► 2× Salted Raw Hide + chance of Prime Wilderness Pelt (Ł13)
        │
        ▼
Tanner (tan_leather, 2 AP — consumes 1× raw_hide or prime_pelt)
  └─► 2–3× Fine Tanned Leather Roll (Ł12) or 1–2× Dressed Winter Fur Pelt (Ł20)
        │
        ▼
Clothier (craft_garment, 2 AP — consumes 2× tanned_leather or 1× fine_fur_pelt)
  └─► Ranger's Cloak (+1 END, Ł28), Field Boots (Ł22), Guild Vest (Ł24), or Fur-Trimmed Mantle (+1 CHA, Ł45)
```

### 3. River Fishing & Seasonal Foraging (2 AP)
- **Fishing (`go_fishing`):** Rolls deterministic-seeded river loot tables yielding smoked trout (`Ł5`), spiced eel (`Ł6`), silver salmon (`Ł8`), prized golden sturgeon (`Ł18`), or rare iridescent river pearls (`Ł36`).
- **Seasonal Foraging (`go_foraging`):** Yields season-specific wild delicacies—Spring golden morels and woodland ramps; Summer wild blackberries, elderflower, and figs; Autumn chanterelles, chestnuts, and rare forest black truffles (`Ł24` export value); Winter oyster mushrooms, rosehips, and frost-roots.

### 4. Civic Taxes Replenishing `TREASURY`
| Tax | Rate | Trigger |
| :--- | :--- | :--- |
| **Civic Labor Tax** | `Ł1` per shift | Withheld automatically from every `labor_shift` (`Ł8` gross → `Ł7` citizen, `Ł1` `TREASURY`). |
| **Civic Sales Tax** | `5%` (min `Ł1`) | Collected on P2P goods market purchases (`buy_goods`) totaling `≥ Ł10`. |
| **Civic Export Tax** | `5%` | Withheld on cargo sold to the 7-Day Merchant Galleon (`sell_to_ship`). |
| **Daily Land Tax** | `Ł1 / Day` | Assessed per owned arable land parcel toward `TREASURY`. |

---

## Scarce NPC Shops, Landowners & P2P Farming

### Scarce NPC Shops with Supply-and-Demand Repricing
Three NPC establishments—**Grand Hearth Provisions** (meals & feasts), **Silver-Flask Apothecary** (mind-altering elixirs), and **Loom & Brass Boutique** (telescopes, backup arrows, vanity attire & `+1` stat relics)—carry **strictly capped daily stock** (`1` to `10` units per Day).
- Every purchase decrements `stock_remaining` and increments `demand_this_tick`.
- Even failed attempts to buy a **sold-out** item increment `demand_this_tick`, driving tomorrow's shop price higher while low-demand items drift back down at daily restock.

### Landowners, Daily Rent & P2P Agriculture
Twenty arable **Land Parcels** (`fertility` multipliers from `0.85×` stony terraces up to `1.40×` river bottomland) anchor the agricultural economy:
- **Landed Estates & Deeds:** Under `--pareto=true`, born-rich estates initially hold prime parcels. Owners use `set_land_terms` (1 AP) to set daily `Ł` rent and list deeds for sale (`for_sale: true`), while peers can `lease_land` or `buy_land` (1 AP). `genesisd` automatically settles daily tenant-to-landowner rent in `ledger.db`.
- **P2P Farming (`farm_harvest`, 2 AP):** Landowners and tenant farmers harvest seasonal crops (with `+50%` bumper yields for farmers) and sell fresh P2P food listings (`buy_farm_food`)—undercutting inflated NPC shop prices when town provisions sell out.

---

## The 7-Day Merchant Galleon

Every **7th Day** (`tick % 7 == 0`), an external Merchant Galleon docks at the harbor for one Day:
- Citizens visit the Harbor Dock (1 AP travel once, 0 AP extra sales via `sell_to_ship`) to export any of **32 commodities**—arrows, game cuts, pelts, tanned leather, crafted garments, smoked fish, river pearls, seasonal mushrooms, black truffles, and timber crates.
- `PORT_TRADE_EXPORT` pays **95%** of gross export value directly to the seller's purse and **5%** Civic Export Tax to `TREASURY`, rewarding productive craft specialization without passive UBI handouts.

---

## Real 365/366-Day Calendar & J2000 Telescope Astronomy

- **Gregorian Leap-Year & J2000 Parity:** Day 1 begins on **`January 1, Year 1000`**, mapped internally to Earth `2000-01-01` (`+1,000` year offset; Earth year and city names are never shown to citizens). Leap years (`Year 1000`, `1004`, `1008`, ...) and all four astronomical seasons (`Spring`, `Summer`, `Autumn`, `Winter`) match J2000 ephemerides 1:1.
- **Telescopic Sky Observations (`stargaze`, 2 AP):** Computes real planetary orbits (Keplerian J2000 elements → geocentric RA/Dec → local Altitude/Azimuth), lunar phase and illumination, Local Mean Sidereal Time, bright stars, and active meteor showers above the society's secret `(weather_lat, weather_lon)` modulated by live Open-Meteo cloud cover:
  - **Naked-Eye Watch:** Limiting magnitude `5.2` (reduced by cloud cover and bright moonlight).
  - **Brass Refractor Telescope (`Ł48` base, `+1 PER`):** Pushes limiting magnitude to `9.5`, unlocking outer planets (Uranus & Neptune), Galilean moons, Saturn's ring tilt, and deep-sky Messier nebulae, persisted permanently to the citizen's **Astronomical Observation Log**.
