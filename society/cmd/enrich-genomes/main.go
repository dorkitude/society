package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"

	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
	_ "modernc.org/sqlite"
)

func main() {
	dbPath := flag.String("db", "", "path to society.db to enrich")
	rubricOut := flag.String("rubric-out", "", "path to write canonical rubric_and_genepool.json")
	soulsOnly := flag.Bool("souls-only", false, "only regenerate soul_md without modifying existing lineages or stats")
	flag.Parse()

	if *rubricOut != "" {
		if err := exportRubricAndPool(*rubricOut); err != nil {
			log.Fatalf("export rubric: %v", err)
		}
		fmt.Printf("Exported canonical Stat Rubric (7 stats x 11 tiers) + 66-archetype Gene Pool (36 Philosophers + 12 Everyday + 18 Antagonists) -> %s\n", *rubricOut)
	}

	if *dbPath == "" {
		return
	}
	db, err := sql.Open("sqlite", *dbPath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	var socName string
	_ = db.QueryRow(`SELECT value FROM meta WHERE key = 'society_name'`).Scan(&socName)
	if socName == "" {
		socName = "the Republic"
	}

	rows, err := db.Query(`SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name, genome_json FROM citizens ORDER BY id ASC`)
	if err != nil {
		log.Fatalf("query citizens: %v", err)
	}
	type row struct {
		id, handle, displayName, role, race, houseID, houseName, estateTier, profession, guildName, genomeJSON string
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.handle, &r.displayName, &r.role, &r.race, &r.houseID, &r.houseName, &r.estateTier, &r.profession, &r.guildName, &r.genomeJSON); err != nil {
			log.Fatalf("scan: %v", err)
		}
		all = append(all, r)
	}
	_ = rows.Close()

	tx, err := db.Begin()
	if err != nil {
		log.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`UPDATE citizens SET genome_json = ?, soul_md = ? WHERE id = ?`)
	if err != nil {
		log.Fatalf("prepare: %v", err)
	}
	defer stmt.Close()

	newPhilosophers := genome.PhilosopherPool[18:] // 18 new philosophers & moral thinkers!
	updated := 0
	for idx, r := range all {
		var g models.Genome
		if err := json.Unmarshal([]byte(r.genomeJSON), &g); err != nil {
			log.Fatalf("unmarshal genome for %s: %v", r.id, err)
		}
		if g.Pool == "" {
			g.Pool = "philosopher"
		}
		crng := rand.New(rand.NewPCG(g.Seed^0xBEEF1337, uint64(idx+1)*0x9E3779B97F4A7C15))
		if g.Gender == "" {
			g.Gender = genome.PickGender(crng)
		}

		// Keep Founding 10 (idx < 10) exact lineages; for citizens 11..250, deterministically weave in
		// one of our 18 new philosophers & moral thinkers on ~60% of citizens (if not already present)
		// so the expanded 36-thinker philosophical pool is richly represented across the republic!
		if !*soulsOnly && g.Pool == "philosopher" && idx >= 10 && len(g.Lineage) < 3 && crng.Float64() < 0.65 {
			pick := newPhilosophers[(idx+int(crng.IntN(len(newPhilosophers))))%len(newPhilosophers)]
			already := false
			for _, lw := range g.Lineage {
				if lw.Name == pick.Name {
					already = true
					break
				}
			}
			if !already {
				// Allocate 24%..38% weight to the newly woven philosopher, scaling existing weights cleanly to sum=1.00
				newW := math.Round((0.24+crng.Float64()*0.14)*100) / 100
				scale := 1.0 - newW
				partial := 0.0
				for i := range g.Lineage {
					g.Lineage[i].Weight = math.Round(g.Lineage[i].Weight*scale*100) / 100
					partial += g.Lineage[i].Weight
				}
				g.Lineage = append(g.Lineage, models.ThinkerWeight{
					Name:   pick.Name,
					Weight: math.Round((1.0-partial)*100) / 100,
				})
				sort.SliceStable(g.Lineage, func(a, b int) bool { return g.Lineage[a].Weight > g.Lineage[b].Weight })
			}
		}

		// Resolve ordered Archetypes from the expanded pool
		ordered := make([]genome.Archetype, 0, len(g.Lineage))
		for _, lw := range g.Lineage {
			if arch, ok := genome.LookupArchetype(lw.Name); ok {
				ordered = append(ordered, arch)
			}
		}
		if len(ordered) == 0 {
			ordered = append(ordered, genome.PhilosopherPool[0], genome.PhilosopherPool[1])
		}

		if !*soulsOnly {
			stats, statMath, bf, disc, mbti, breakdown := genome.ComputePsychometricsAndStats(ordered, g.Lineage, r.race, crng)
			g.Stats = stats
			g.StatMath = statMath
			g.BigFive = bf
			g.DISC = disc
			g.MBTI = mbti
			g.GameTraits = genome.ComputeGameTraits(ordered, g.Lineage, bf, disc, stats, g.Sliders, g.Seed)
			g.GeneBreakdown = breakdown
		}

		cit := models.Citizen{
			ID:          r.id,
			Handle:      r.handle,
			DisplayName: r.displayName,
			Role:        models.CitizenRole(r.role),
			Race:        r.race,
			HouseID:     r.houseID,
			HouseName:   r.houseName,
			EstateTier:  r.estateTier,
			Profession:  r.profession,
			GuildName:   r.guildName,
			Genome:      g,
		}
		raceSpec := genome.LookupRace(r.race)
		profSpec := genome.LookupProfession(r.profession)
		var housePtr *genome.HouseTemplate
		if r.houseID != "" {
			if ht, ok := genome.LookupHouseTemplate(r.houseID); ok {
				housePtr = &ht
			}
		}
		newSoul := genome.RenderFantasySoulMD(cit, raceSpec, profSpec, housePtr, ordered, g.Lineage, socName)
		newGenomeBytes, err := json.Marshal(g)
		if err != nil {
			log.Fatalf("marshal genome %s: %v", r.id, err)
		}
		if _, err := stmt.Exec(string(newGenomeBytes), newSoul, r.id); err != nil {
			log.Fatalf("update %s: %v", r.id, err)
		}
		updated++
	}
	if err := tx.Commit(); err != nil {
		log.Fatalf("commit: %v", err)
	}
	fmt.Printf("Enriched %d citizens in %s with full 36-thinker Psychometrics (Big Five, DISC, MBTI Type-2), 0-20 RPG Stats, Gene Math Breakdown, and procedural SOUL.md rubrics!\n", updated, *dbPath)
}

func exportRubricAndPool(outPath string) error {
	type poolEntry struct {
		Name      string              `json:"name"`
		Pool      string              `json:"pool"`
		Cluster   string              `json:"cluster"`
		Era       string              `json:"era"`
		CoreEthos string              `json:"core_ethos"`
		VoiceCue  string              `json:"voice_cue"`
		Stats     models.RPGStats     `json:"stats"`
		BigFive   models.BigFive      `json:"big_five"`
		DISC      models.DISC         `json:"disc"`
		MBTI      models.MBTIType2    `json:"mbti"`
		Sliders   models.TraitSliders `json:"sliders"`
	}
	pack := func(list []genome.Archetype) []poolEntry {
		out := make([]poolEntry, 0, len(list))
		for _, a := range list {
			out = append(out, poolEntry{
				Name:      a.Name,
				Pool:      a.Pool,
				Cluster:   a.Cluster,
				Era:       a.Era,
				CoreEthos: a.CoreEthos,
				VoiceCue:  a.VoiceCue,
				Stats:     a.Stats,
				BigFive:   a.BigFive,
				DISC:      a.DISC,
				MBTI:      a.MBTI,
				Sliders:   a.Sliders,
			})
		}
		return out
	}

	elixirs := []map[string]any{
		{"kind": "elixir_of_insight", "name": "Genius Potion (Elixir of Insight)", "price": 40, "effects": "2× INT (Overcap >20 up to 40) · Frontier reasoning LLM turn", "tradeoff": "High Lumen cost"},
		{"kind": "liquid_courage", "name": "Liquid Courage (Berserker Mead)", "price": 12, "effects": "+6 WIL, +4 CHA", "tradeoff": "-5 INT, -4 WIS (extra brave, reckless & blunt)"},
		{"kind": "silver_tongue", "name": "Velvet Absinthe (Silver-Tongue Cordial)", "price": 14, "effects": "+6 CHA, +4 EMP", "tradeoff": "-3 PER, -3 WIS (charming & warm, more gullible)"},
		{"kind": "iron_nerve", "name": "Iron-Nerve Tonic (Black Tea of the Deep)", "price": 12, "effects": "+6 END, +4 PER", "tradeoff": "-4 EMP, -2 CHA (cold forensic focus)"},
		{"kind": "psychedelic_elixir", "name": "Astral Lotus (Psychedelic Elixir)", "price": 22, "effects": "+8 PER, +6 WIS, +25 Openness + 7-card alan-botts/divine Shamanic Trance Vision", "tradeoff": "-4 END (dreamy, surreal divination state)"},
		{"kind": "sight_draught", "name": "Phial of Far-Sight", "price": 20, "effects": "+4 PER + 3 Great Library (web search) scryings", "tradeoff": "Consumes charges"},
		{"kind": "chrono_tonic", "name": "Draught of Quickened Sand", "price": 15, "effects": "+4 END + 1 bonus off-cycle turn", "tradeoff": "Single-use speed charge"},
	}

	payload := map[string]any{
		"stat_order": genome.StatOrder,
		"rubric":     genome.StatRubric,
		"mbti_labels": genome.MBTILabels,
		"elixirs":    elixirs,
		"gene_pools": map[string]any{
			"philosophers": pack(genome.PhilosopherPool),
			"normie": pack(genome.EverydayPool),
			"antagonists":  pack(genome.AntagonistPool),
		},
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, raw, 0o644)
}
