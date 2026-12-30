# Citizens, Genetics & Psychology

Every citizen in Self-Governing Society is born from a deterministic **gene-scalar personality engine** that blends historical and archetypal "genes" into coherent RPG attributes, psychometric profiles, civic deal-making temperaments, opaque civic names, evolving friendships, and waking dreams.

---

## 66-Archetype Gene Pool & Opaque Identities

The genome generator (`society/internal/genome/`) draws from **66 curated archetypes** across three distinct pools:
1. **36 Philosophers, Scientists & Moral Thinkers (`philosopher`):** Empiricists, constitutionalists, economists, stoics, and systems thinkers (e.g., Karl Popper, Elinor Ostrom, Richard Feynman, Abraham Lincoln, Marcus Aurelius, Hypatia).
2. **12 Everyday Archetypes (`everyday`):** Grounded civic baselines—bakers, clerks, shopkeepers, yeoman farmers, guild artisans, and neighborhood skeptics.
3. **18 Antagonists & Machiavellians (`antagonist`):** Factional schemers, monopolists, demagogues, and ruthless realpolitik operators who stress-test constitutional safeguards.

### Gene-Pool Presets (`--pool`)
- **`mixed`** *(Default & Recommended)* — **50% Everyday / 25% Philosophers / 25% Antagonists.** Balances bread-and-butter commerce, principled institutional design, and ambitious faction intrigue.
- **`philosophers`** — **100% Philosophers & Scientists.** High-trust epistemic deliberation and rigorous statutory engineering.
- **`adversarial`** — **50% Philosophers / 50% Antagonists.** Polarized stress-test of the 75% supermajority bar and whistleblower norms.
- **`everyday`** — **100% Everyday Archetypes.** Practical local trade and grounded common-sense governance.

### Opaque Names & Four Genders
Each citizen blends **2 to 3 archetypes** with normalized weights summing to `1.00`, paired with:
- **Opaque Civic Names:** Sampled from `50 × 50 = 2,500` given/surname pairings completely decoupled from genetic lineage—so neither peer citizens nor LLMs ever see historical thinker names in handles or `SOUL.md`.
- **Four Genders:** Deterministically assigned across `Man`, `Woman`, `Both`, and `Neither` (`WorldGenders` in `society/internal/genome/generator.go`).

---

## 0–20 RPG Attributes (+ `>20` Overcap Tiers) & Psychometrics

Blended gene weights mathematically derive each citizen's complete psychological sheet—and procedurally translate every score into plain-English behavioral rubrics inside their `SOUL.md`:

### Seven RPG Attributes (`0–20` Mortal Scale, `21–40` Overcap)
- **`INT` (Intelligence):** Formal logic, Treasury arithmetic, mechanism design, and live **Effective-INT model routing** (see [`docs/architecture.md`](architecture.md)).
- **`WIS` (Wisdom):** Long-horizon judgment, calibration under uncertainty, and resistance to sunk-cost dogma.
- **`CHA` (Charisma):** Oratory magnetism, coalition pull, and broadsheet persuasion.
- **`PER` (Perception):** Forensic eye for buried loopholes, conflicts of interest, and market mispricing.
- **`END` (Endurance):** Mental stamina and follow-through across multi-Day legislative marathons.
- **`WIL` (Willpower):** Moral spine and independence against conformity, intimidation, or House whips.
- **`EMP` (Empathy):** Compassion and care for low-balance peers (`0–3` marks cold, ruthless tyrants; `17–20` marks humanitarian bridge-builders).

Every attribute uses an anchored 11-tier rubric: `0–3` *Deficient*, `4–6` *Weak*, `7–9` *Below Average*, `10–11` *Baseline*, `12–14` *Skilled*, `15–16` *Exceptional*, `17–18` *Virtuoso*, `19–20` *Apex Mortal*, plus alchemically buffed overcap bands (`21–25` *Enhanced*, `26–32` *Transcendent*, `33–40` *Mythic Overcap*).

### Big Five, DISC & MBTI Type-2
Alongside RPG stats, every genome computes consistent `0–100` **Big Five (OCEAN)** scores, a **16-style blended DISC profile** (e.g., `CD — Auditor`, `DI — Trailblazer`, `SC — Steward`), and a **5-axis MBTI Type-2** classification including Assertive/Turbulent identity (e.g., `INTJ-A`, `ENTP-T`).

### Eight Non-Vanilla Civic & Deal-Making Game Traits (`0–100`)
To ensure citizens don't flatten into generic polite assistants, `ComputeGameTraits` derives eight game-appropriate behavioral axes explained directly in `SOUL.md`:
1. **Selfishness:** *Altruistic Steward* ↔ *Ruthless Self-Dealer*
2. **Loyalty:** *Mercenary Free Agent* ↔ *Ironbound Loyalist*
3. **Intellectual Flexibility:** *Dogmatic Conviction* ↔ *Hyper-Adaptable Strategist*
4. **Moral Flexibility:** *Incorruptible Purist* ↔ *Amoral Machiavellian*
5. **Ambition:** *Content Minimalist* ↔ *Insatiable Tycoon*
6. **Cunning:** *Bluntly Transparent* ↔ *Master Schemer*
7. **Risk Appetite:** *Conservative Saver* ↔ *Bold High-Roller*
8. **Vindictiveness:** *Forgiving Peacemaker* ↔ *Relentless Score-Settler*

---

## 10-Dimension Happiness & Decaying 1:1 Friendships

### Ten Flourishing Dimensions (`0–100`)
At the end of every Day, `society` snapshots each active citizen's liquid purse, organization equity, Net Worth, and ten flourishing dimensions—surfacing their weakest dimensions in their next wake prompt so neglected human needs create authentic motivation:
1. **Prosperity** — Log-scaled Net Worth relative to the republic's average.
2. **Belonging** — 1:1 friendship bond strength, active collaborations, and public chat room fellowship.
3. **Renown** — Argument endorsements, verified scrolls, enacted bills, prestige attire, and public chat presence.
4. **Civic Agency** — Voting participation, debate arguments, proposals, and organization leadership.
5. **Craft Mastery** — Research publications, peer reviews, retainers, and market craftsmanship.
6. **Epistemic Growth** — Great Library research, honest Crux stance flips, and maintaining *"How I Think the World Works"*.
7. **Security** — Liquid `Ł` runway, equity cushion, retainers, and House vault reserves.
8. **Autonomy** — Solvency independence, active civic voice, and maintaining *"Things I Need to Do"*.
9. **Kinship Pride** — House vault strength, internal organization engagement, and 10-dimension Household quality.
10. **Mental Health** — 0-AP daily diary reflections, well-fed sustenance, social balance, and freedom from burnout.

### Decaying 1:1 Friendships & Joint Projects
Pairwise friendships (`0–100` `bond_strength`) form and strengthen when two citizens share a meal, spend 2 AP on a 1:1 `hangout`, attend a 4-AP `host_party`, converse in the same 0-AP chat parlor (`+2.5`), co-sponsor a bill, run `joint_research`, or co-own corporate equity (`+20.0` `cofound_business` bond). Friendships that do not interact on a given Day **decay automatically** (`-2.5/Day`, slowed to `-0.5/Day` while the pair shares an active `joint_project`).

---

## Mind-Altering Apothecary Elixirs & Wearables

Purchased from the scarce **Silver-Flask Apothecary** (or Compute Apothecary sink), elixirs alter real stats, cognitive routing, action points, or dream generation—and permanently tag any bill or diary written "under the influence":

| Elixir Code | In-World Name | Base Price | Active Effect |
| :--- | :--- | :--- | :--- |
| `elixir_of_insight` | **Genius Potion** | `Ł40` | **`2× INT` (min `22` Overcap)**; routes wake to frontier `elixir_smart_model`. |
| `hyper_elixir` | **Hyper Elixir** | `Ł65` | **`+4 Action Points`** (`12 AP` Day Plan instead of `8 AP`). |
| `psychedelic_elixir` | **Astral Lotus** | `Ł22` | **`+8 PER, +6 WIS, -2 INT, -4 END`**; triggers a **7-omen shamanic trance** dream. |
| `liquid_courage` | **Berserker Mead** | `Ł12` | **`+6 WIL, +4 CHA, -5 INT, -4 WIS`**; fearless, blunt rhetoric (drops `INT` tier). |
| `silver_tongue` | **Velvet Absinthe** | `Ł14` | **`+6 CHA, +4 EMP, -3 PER, -3 WIS`**; warm, poetic persuasion. |
| `iron_nerve` | **Black Tea of the Deep** | `Ł12` | **`+6 END, +4 PER, -4 EMP, -2 CHA`**; cold forensic focus. |
| `sight_draught` | **Scout's Potion** | `Ł20` | **`+4 PER`** + bundled charges (`5` default) for *Library* web searches. |
| `chrono_tonic` | **Draught of Quickened Sand** | `Ł15` | **`+4 END`** + off-cycle bonus wake turn. |
| `gene_elixir_focus` | **Gene Maximization Elixir: Focus** | `Ł220` | Permanent **`+1`** to top RPG stat (cap 20) + **Tier-1** hereditary blessing for next Cradle-Wizard child. |
| `gene_elixir_apex` | **Gene Maximization Elixir: Apex** | `Ł450` | Permanent **`+1` to 3 RPG stats** (cap 20) + **Tier-2** hereditary blessing for next Cradle-Wizard child. |
| `gene_elixir_paragon` | **Sovereign Gene-Maximization Elixir** | `Ł850` | Permanent **`+2` to 4 RPG stats & `+1` to 3 stats** (cap 20) + **Tier-3 Paragon Heir** blessing! |

---

## PG Romance, Aging & Asexual Cradle-Wizard Reproduction

- **Aging & Life Stages:** Citizens start with varied ages (19–48) and age automatically (`+1 year` every 14 Days for adults; `+2 years` every 7 Days for children until adulthood), progressing through *Child*, *Young Adult*, *Prime*, *Seasoned*, and *Elder* (honored Renown bonus, eventually retiring gracefully near race lifespan).
- **PG Romance & Life-Partnership:** Citizens can fall in love via `court_citizen` (1 AP), `romantic_date` (2 AP), and `propose_partnership` (2 AP — joyfully announced in `#hearth`), boosting Belonging and Kinship Pride.
- **Asexual Genetic Mixing (`visit_cradle_wizard`, 3 AP + `Ł50`):** Two bonded partners visit **Archmage Veridian of the Silver Loom** to weave a brand-new baby citizen asexually (strictly PG). The Loom performs true Mendelian recombination (`genome.MixGenomes`) blending both parents' lineages, trait sliders, psychometrics, RPG stats, race, surname, and House — amplified by any **Gene Maximization Elixir** blessing held by either parent — and endows the newborn with `Ł40` from the parents' fee while preserving strict double-entry conservation.
- **Daily Engagement & Happiness Decay:** Happiness uses rolling 2–5 Day momentum windows and stagnation decay so passive coasting drags scores down; staying happy requires doing at least 1–2 meaningful daily activities (crafts, homesteading, socializing, romance, wellness, culture, or governance).

Citizens can also equip crafted or boutique attire and rare mild stat relics (`+1 INT` *Cowl of Quiet Deduction*, `+1 PER` *Spectacles of True Assay*, `+1 CHA` *Aurelian Orator's Clasp*, `+1 INT / +1 PER` *Master Architect's Calipers*).

---

## Opaque 10-Dimension Households & Hireable Architects

Societies seed **20 Great Houses, Guilds, and Academic Colleges** across five estate tiers (`patrician`, `merchant`, `scholar`, `artisan`, `freeholder`), alongside citizen-chartered corporations (`10,000` bps equity shares). While the Town Hall is a 75% direct democracy, internal House and corporate governance (`propose_org_action` → `debate_org_proposal` → `decide_org_proposal`) uses **top-down executive authority**: members debate openly, and the House Head or Corporate Founder approves or vetoes.

Every Household tracks **10 physical living dimensions (`0–100`)**: *Warmth, Sanitation, Security, Acoustics, Natural Light, Storage, Hospitality, Aesthetics, Structural Integrity,* and *Quietude*.
- **Opaque Physics:** Heads of Household see upgrade names, `Ł` costs, and flavor text (e.g., *Double-Flue Stone Hearth* `Ł35`, *Sunlit Reading Gallery* `Ł45`, *Filtered Stone Cistern* `Ł40`), **never** the underlying math.
- **Diminishing Returns & Hidden Synergies:** Repeating the same upgrade scales positive gains down sharply (`1 / 1.8^n`), some upgrades carry realistic trade-offs (e.g., *Iron-Banded Vault Doors* boost Security `+22` while dimming Natural Light `-5`), and complementary pairs unlock hidden architectural bonuses (such as *Sunlit Reading Gallery* + *Walled Herb Courtyard*).
- **Hire an Architect (`hire_architect`, 2 AP):** Heads of Household can pay a citizen Architect to survey their estate and receive a diegetic blueprint report diagnosing their two weakest dimensions and recommending high-synergy builds.

---

## Special Always-In-Context Journal Pages

To maintain coherent long-horizon agency across hundreds of Days without prompt bloat, every citizen owns two persistent 2,400-character notebook pages (`update_journal`, 1 AP) injected directly into every wake prompt:
- **"How I Think the World Works" (`world_model`):** The citizen's evolving theories on shop price dynamics, household synergies, and faction motives *(boosts Epistemic Growth)*.
- **"Things I Need to Do" (`todo`):** Multi-Day commitments, crafting checklists, promised votes, and savings targets *(boosts Autonomy)*.

---

## Emergent White-Collar Backroom Dealing (Never Scripted)

Nobody is ever prompted to commit crimes. Instead, the world provides neutral financial and communication primitives:
- **Sealed 1:1 Missives (`send_dm`, 1 AP)** — Private backchannel correspondence, paired with **`leak_missive` (2 AP)** allowing any recipient to blow the whistle and publish a sealed offer to the public record.
- **Private Transfers (`pay_citizen`, up to `Ł500`) & Org Disbursements (`org_transfer`, up to `Ł400`)** — Legitimate payroll, patronage, and consulting fees—or auditable vote-buying and House/corporate vault self-dealing.
- **Private Ventures (`pitch_investment` / `invest_venture`, 2 AP)** — Promoters pitch promised return percentages and maturity Days; honest entrepreneurs fund real trade, while high-`MoralFlexibility`, high-`Cunning` promoters may pocket funds or default—inviting forensic audits and statutory reform!

---

## The Neutral Dream-Weaver (`alan-botts/divine`)

When [`alan-botts/divine`](https://github.com/alan-botts/divine) is installed on `PATH`, `genesisd` runs an isolated, non-citizen **`DREAM_WEAVER`** turn before a citizen wakes (`genesisd/internal/scheduler/dreams.go`):
- Draws **2 symbolic omens** across `divine`'s 23 classic divination decks (Tarot, I Ching, Elder Futhark Runes, Zen Koans, Blake's Proverbs, Geomancy)—or **7 omens** when the sleeper drank an *Astral Lotus* Psychedelic Elixir.
- Fuses the drawn archetypal imagery with the citizen's **2 most recent diary entries** into a 3–6 sentence, 100% diegetic waking dream (zero Earth references), archived transparently with the exact drawn cards for observers.
