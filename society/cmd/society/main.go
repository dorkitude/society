package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lux-society/society/internal/api"
	"github.com/lux-society/society/internal/genome"
	"github.com/lux-society/society/internal/models"
	"github.com/lux-society/society/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dbPath := flag.String("db", "lux.db", "SQLite database path")
	genesisToken := flag.String("genesis-token", os.Getenv("LUX_GENESIS_TOKEN"), "Shared secret for authenticated endpoints")
	seedCitizens := flag.Int("seed-citizens", 0, "If >0 and DB has 0 total citizens, seed this many Lux founders")
	seedVal := flag.Uint64("seed", 20260101, "Deterministic seed for initial Lux citizen generation")
	defaultModel := flag.String("default-model", "", "Default Fireworks model ID assigned to seeded citizens")
	flag.Parse()

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open society store: %v", err)
	}
	defer func() { _ = st.Close() }()

	if *seedCitizens > 0 {
		ctx := context.Background()
		n, err := st.CountAllCitizens(ctx)
		if err != nil {
			log.Fatalf("count citizens: %v", err)
		}
		if n == 0 {
			citizens := genome.GenerateLuxCitizens(genome.GenerateOptions{
				Seed:         *seedVal,
				Count:        *seedCitizens,
				DefaultModel: *defaultModel,
			})
			for _, c := range citizens {
				if _, err := st.CreateCitizen(ctx, c); err != nil {
					log.Fatalf("seed citizen %s: %v", c.Handle, err)
				}
			}
			// Index Lux's Founding Constitution into public RAG so citizens can query constitutional rules directly.
			_, _ = st.IndexDocument(ctx, models.RAGDocument{
				ID:      "doc-lux-constitution-v1",
				Scope:   models.RAGScopePublic,
				DocType: models.RAGDocBill,
				Title:   "Constitution of the Republic of Lux",
				Content: "The Republic of Lux is a direct Town Hall constitutional republic of Nine Peoples, Great Houses, Merchant Dynasties, Endowed Colleges, Guilds, and Freeholders. All Charters require a flat 75% YES supermajority of active votes (above 20% quorum; DEFER excluded). Charters begin with 1 Cycle of Blind Opening (stances and falsifiable Crux Locks hidden), followed by 8 Cycles of Civil Disagreement (extendable +4 Cycles when >=10% of participants request), then 1 voting Cycle. No Unfunded Mandates: every non-zero Charter must declare its Lumen cost and funding source. Every Charter receives a Loyal Opposition Con-Brief from an assigned skeptic (paid a fixed fee). Flipping between SUPPORT and OPPOSE requires citing a triggering argument node on the same Charter plus written rationale and a fresh crux. World Charters passing 75% are forged into the Civic Apparatus by the non-voting Silent Artificers of the Deep Forge and sealed with a Runic Seal once their Foundry Trials pass.",
				Tags:    "constitution,rules,voting,quorum,treasury,crux,civil_disagreement",
				Tick:    0,
			})
			log.Printf("seeded %d founding Lux citizens + Founding Constitution", len(citizens))
		}
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           api.NewServer(st, *genesisToken),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("Lux society server listening on %s (db=%s)", *addr, *dbPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
