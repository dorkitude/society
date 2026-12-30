package main

import (
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
	_ "modernc.org/sqlite"
)

func main() {
	dbPath := flag.String("db", "", "path to society.db to enrich or retcon")
	rubricOut := flag.String("rubric-out", "", "path to write canonical rubric_and_genepool.json")
	soulsOnly := flag.Bool("souls-only", false, "only regenerate soul_md without modifying existing lineages or stats")
	retcon1000 := flag.Bool("retcon-1000", false, "retcon all citizens to 10-gene 1,000-figure corpus + 16 extended dimensions in Gen-1 -> Gen-2 -> Gen-3 Mendelian order")
	flag.Parse()

	if *rubricOut != "" {
		if err := exportRubricAndPool(*rubricOut); err != nil {
			log.Fatalf("export rubric: %v", err)
		}
		fmt.Printf("Exported canonical Stat Rubric + 1,000-figure Historical Gene Corpus -> %s\n", *rubricOut)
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

	// Detect optional generation / parent columns cleanly (older DBs like Lux might not have them yet!)
	hasGenCols := false
	colRows, _ := db.Query(`PRAGMA table_info(citizens)`)
	if colRows != nil {
		for colRows.Next() {
			var cid int
			var name, ctype string
			var notnull, pk int
			var dflt sql.NullString
			if colRows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil && name == "parent_a_id" {
				hasGenCols = true
			}
		}
		_ = colRows.Close()
	}

	type row struct {
		id, handle, displayName, role, race, houseID, houseName, estateTier, profession, guildName, genomeJSON string
		generation                                                                                              int
		parentAID, parentBID                                                                                    string
	}
	query := `SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name, genome_json, 1, '', '' FROM citizens ORDER BY id ASC`
	if hasGenCols {
		query = `SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name, genome_json, COALESCE(generation, 1), COALESCE(parent_a_id, ''), COALESCE(parent_b_id, '') FROM citizens ORDER BY COALESCE(generation, 1) ASC, id ASC`
	}
	rows, err := db.Query(query)
	if err != nil {
		log.Fatalf("query citizens: %v", err)
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.handle, &r.displayName, &r.role, &r.race, &r.houseID, &r.houseName, &r.estateTier, &r.profession, &r.guildName, &r.genomeJSON, &r.generation, &r.parentAID, &r.parentBID); err != nil {
			log.Fatalf("scan: %v", err)
		}
		all = append(all, r)
	}
	_ = rows.Close()

	// Sort strictly by generation (Gen-1 -> Gen-2 -> Gen-3) then ID so parents are ALWAYS retconned before children!
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].generation != all[j].generation {
			return all[i].generation < all[j].generation
		}
		return all[i].id < all[j].id
	})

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

	isPurePhilosopherSociety := strings.EqualFold(socName, "Lux")
	retconnedByID := make(map[string]models.Genome, len(all))
	updated := 0
	genCounts := map[int]int{}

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

		var ordered []genome.Archetype
		if *retcon1000 && !*soulsOnly {
			hasParents := r.generation > 1 && r.parentAID != "" && r.parentBID != ""
			pA, okA := retconnedByID[r.parentAID]
			pB, okB := retconnedByID[r.parentBID]
			if hasParents && okA && okB {
				// Gen-2 / Gen-3: True ~50/50 Mendelian recombination from already-retconned parents!
				// ZERO Lamarckian stat inheritance — stats & 16 dimensions derive purely from inherited genes!
				ordered, g.Lineage = genome.RecombineLineages(pA.Lineage, pB.Lineage, crng)
			} else {
				// Gen-1 Stock Citizen: preserve valid existing historical anchor(s) and expand to 10 historical figures!
				seen := map[string]bool{}
				var chosen []genome.Archetype
				domPool := g.Pool
				for _, lw := range g.Lineage {
					if arch, ok := genome.LookupArchetype(lw.Name); ok && !seen[arch.Name] {
						seen[arch.Name] = true
						chosen = append(chosen, arch)
						if len(chosen) == 1 {
							domPool = arch.Pool
						}
					}
				}
				// Infer dominant sub-pool cleanly from existing citizen breakdown or society mix
				subPool := genome.PhilosopherPool
				switch domPool {
				case "antagonist":
					if !isPurePhilosopherSociety {
						subPool = genome.AntagonistPool
					}
				case "everyday":
					if !isPurePhilosopherSociety {
						subPool = genome.EverydayPool
					}
				default:
					if !isPurePhilosopherSociety && len(chosen) == 0 {
						switch idx % 4 {
						case 0, 1:
							subPool = genome.EverydayPool
						case 2:
							subPool = genome.PhilosopherPool
						case 3:
							subPool = genome.AntagonistPool
						}
					}
				}
				// Fill to 8 from subPool + 2 cross-corpus nuance genes (never antagonists in Lux)
				perm := crng.Perm(len(subPool))
				primaryTarget := genome.DefaultGenesPerCitizen - 2
				for _, pIdx := range perm {
					if len(chosen) >= primaryTarget {
						break
					}
					cand := subPool[pIdx]
					if !seen[cand.Name] {
						seen[cand.Name] = true
						chosen = append(chosen, cand)
					}
				}
				allPool := genome.CorpusPool
				for len(chosen) < genome.DefaultGenesPerCitizen {
					var cand genome.Archetype
					if crng.Float64() < 0.72 {
						cand = subPool[crng.IntN(len(subPool))]
					} else {
						cand = allPool[crng.IntN(len(allPool))]
						if isPurePhilosopherSociety && cand.Pool == "antagonist" {
							continue
						}
					}
					if !seen[cand.Name] {
						seen[cand.Name] = true
						chosen = append(chosen, cand)
					}
				}
				weights := genome.SampleGeneWeights(len(chosen), crng)
				lineage := make([]models.ThinkerWeight, len(chosen))
				for j, a := range chosen {
					lineage[j] = models.ThinkerWeight{Name: a.Name, Weight: weights[j]}
				}
				ordered = chosen
				g.Lineage = lineage
			}

			// Recompute Sliders, RPGStats, BigFive, DISC, MBTI, 16 Extended Dimensions, and 8 GameTraits PURELY from genes!
			raceSpec := genome.LookupRace(r.race)
			var sl models.TraitSliders
			for j, a := range ordered {
				w := g.Lineage[j].Weight
				sl.Individualism += a.Sliders.Individualism * w
				sl.Empiricism += a.Sliders.Empiricism * w
				sl.RiskTolerance += a.Sliders.RiskTolerance * w
				sl.InstitutionalSkeptic += a.Sliders.InstitutionalSkeptic * w
				sl.Pragmatism += a.Sliders.Pragmatism * w
				sl.OpennessToRevision += a.Sliders.OpennessToRevision * w
				sl.RhetoricalWarmth += a.Sliders.RhetoricalWarmth * w
				sl.FiscalConservatism += a.Sliders.FiscalConservatism * w
				sl.TimeHorizon += a.Sliders.TimeHorizon * w
				sl.GuildLoyalty += a.Sliders.GuildLoyalty * w
			}
			clamp01 := func(v float64) float64 {
				if v < 0.02 {
					return 0.02
				}
				if v > 0.98 {
					return 0.98
				}
				return float64(int(v*100+0.5)) / 100.0
			}
			sl.Individualism = clamp01(sl.Individualism + raceSpec.Nudge.Individualism)
			sl.Empiricism = clamp01(sl.Empiricism + raceSpec.Nudge.Empiricism)
			sl.RiskTolerance = clamp01(sl.RiskTolerance + raceSpec.Nudge.RiskTolerance)
			sl.InstitutionalSkeptic = clamp01(sl.InstitutionalSkeptic + raceSpec.Nudge.InstitutionalSkeptic)
			sl.Pragmatism = clamp01(sl.Pragmatism + raceSpec.Nudge.Pragmatism)
			sl.OpennessToRevision = clamp01(sl.OpennessToRevision + raceSpec.Nudge.OpennessToRevision)
			sl.RhetoricalWarmth = clamp01(sl.RhetoricalWarmth + raceSpec.Nudge.RhetoricalWarmth)
			sl.FiscalConservatism = clamp01(sl.FiscalConservatism + raceSpec.Nudge.FiscalConservatism)
			sl.TimeHorizon = clamp01(sl.TimeHorizon + raceSpec.Nudge.TimeHorizon)
			sl.GuildLoyalty = clamp01(sl.GuildLoyalty + raceSpec.Nudge.GuildLoyalty)
			g.Sliders = sl

			stats, statMath, bf, disc, mbti, ext, breakdown := genome.ComputePsychometricsAndStats(ordered, g.Lineage, r.race, crng)
			g.Stats = stats
			g.StatMath = statMath
			g.BigFive = bf
			g.DISC = disc
			g.MBTI = mbti
			g.Extended = ext
			g.GameTraits = genome.ComputeGameTraits(ordered, g.Lineage, bf, disc, stats, g.Sliders, ext, g.Seed)
			g.GeneBreakdown = breakdown
			if len(ordered) >= 2 {
				g.VoiceStyle = fmt.Sprintf("Primary cadence: %s Secondary inflection: %s", ordered[0].VoiceCue, ordered[1].VoiceCue)
			}
		} else {
			for _, lw := range g.Lineage {
				if arch, ok := genome.LookupArchetype(lw.Name); ok {
					ordered = append(ordered, arch)
				}
			}
			if len(ordered) == 0 {
				ordered = append(ordered, genome.PhilosopherPool[0], genome.PhilosopherPool[1])
			}
			if !*soulsOnly {
				stats, statMath, bf, disc, mbti, ext, breakdown := genome.ComputePsychometricsAndStats(ordered, g.Lineage, r.race, crng)
				g.Stats = stats
				g.StatMath = statMath
				g.BigFive = bf
				g.DISC = disc
				g.MBTI = mbti
				g.Extended = ext
				g.GameTraits = genome.ComputeGameTraits(ordered, g.Lineage, bf, disc, stats, g.Sliders, ext, g.Seed)
				g.GeneBreakdown = breakdown
			}
		}

		retconnedByID[r.id] = g
		genCounts[r.generation]++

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
	fmt.Printf("Updated %d citizens in %s (generations=%v, 10-gene 1,000-figure corpus + 16 extended personality dimensions)!\n", updated, *dbPath, genCounts)
}

func exportRubricAndPool(outPath string) error {
	type poolEntry struct {
		Name       string                     `json:"name"`
		Pool       string                     `json:"pool"`
		Domain     string                     `json:"domain"`
		Cluster    string                     `json:"cluster"`
		Era        string                     `json:"era"`
		CorpusNote string                     `json:"corpus_note"`
		CoreEthos  string                     `json:"core_ethos"`
		VoiceCue   string                     `json:"voice_cue"`
		Stats      models.RPGStats            `json:"stats"`
		BigFive    models.BigFive             `json:"big_five"`
		DISC       models.DISC                `json:"disc"`
		MBTI       models.MBTIType2           `json:"mbti"`
		Extended   models.ExtendedPersonality `json:"extended_personality"`
		Sliders    models.TraitSliders        `json:"sliders"`
	}
	pack := func(list []genome.Archetype) []poolEntry {
		out := make([]poolEntry, 0, len(list))
		for _, a := range list {
			out = append(out, poolEntry{
				Name:       a.Name,
				Pool:       a.Pool,
				Domain:     a.Domain,
				Cluster:    a.Cluster,
				Era:        a.Era,
				CorpusNote: a.CorpusNote,
				CoreEthos:  a.CoreEthos,
				VoiceCue:   a.VoiceCue,
				Stats:      a.Stats,
				BigFive:    a.BigFive,
				DISC:       a.DISC,
				MBTI:       a.MBTI,
				Extended:   a.Extended,
				Sliders:    a.Sliders,
			})
		}
		return out
	}

	payload := map[string]any{
		"stat_order":            genome.StatOrder,
		"stat_rubric":           genome.StatRubric,
		"genes_per_citizen":     genome.DefaultGenesPerCitizen,
		"extended_dimensions":   16,
		"corpus_size":           len(genome.CorpusPool),
		"pool_counts": map[string]int{
			"total":       len(genome.CorpusPool),
			"philosopher": len(genome.PhilosopherPool),
			"everyday":    len(genome.EverydayPool),
			"antagonist":  len(genome.AntagonistPool),
		},
		"gene_pool": map[string]any{
			"philosophers": pack(genome.PhilosopherPool),
			"everyday":     pack(genome.EverydayPool),
			"antagonists":  pack(genome.AntagonistPool),
		},
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, raw, 0o644)
}
