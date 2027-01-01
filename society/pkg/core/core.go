package core

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/self-governing-society/society/internal/api"
	"github.com/self-governing-society/society/internal/genome"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/store"
)

// LawRegistry is the sandboxed extension surface exposed to each society's mutable `laws/` package.
// Core physics (ledger, genome, happiness, friendships, households, journals, debate rules) live
// inside the immutable upgradeable `society` module; citizen-enacted Go laws register their own
// routes and `law_*` tables through this interface so platform upgrades roll out to ALL societies
// with zero merge conflicts!
type LawRegistry struct {
	st  *store.Store
	srv *api.Server
}

// DB returns the SQLite database connection so enacted laws may create and query `law_*` tables.
func (r *LawRegistry) DB() *sql.DB { return r.st.RawWriterDB() }

// Handle registers a public HTTP endpoint implemented by a citizen-enacted law.
func (r *LawRegistry) Handle(pattern string, h http.HandlerFunc) { r.srv.MountLawRoute(pattern, h) }

// HandleGenesis registers a genesis-authenticated HTTP endpoint implemented by a citizen-enacted law.
func (r *LawRegistry) HandleGenesis(pattern string, h http.HandlerFunc) {
	r.srv.MountLawGenesisRoute(pattern, h)
}

// OnBeforeTick registers a callback executed immediately before canonical tick & bill resolution.
func (r *LawRegistry) OnBeforeTick(fn func(context.Context) error) {
	r.srv.RegisterBeforeTickHook(fn)
}

// OnAfterTick registers a callback executed immediately after canonical tick & bill resolution.
func (r *LawRegistry) OnAfterTick(fn func(context.Context, int64) error) {
	r.srv.RegisterAfterTickHook(fn)
}

// OnBeforeProposeBill registers a validator executed on raw JSON before a bill is created.
func (r *LawRegistry) OnBeforeProposeBill(fn func(context.Context, []byte) error) {
	r.srv.RegisterBeforeProposeBillHook(fn)
}

// OnAfterProposeBill registers a callback executed after a bill is created.
func (r *LawRegistry) OnAfterProposeBill(fn func(context.Context, []byte, string, int64) error) {
	r.srv.RegisterAfterProposeBillHook(fn)
}

// RunMain boots a society server powered by the shared upgradeable core + the society's own `laws/` package.
func RunMain(registerLaws func(*LawRegistry) error) {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dbPath := flag.String("db", "society.db", "SQLite database path")
	genesisToken := flag.String("genesis-token", os.Getenv("GENESIS_TOKEN"), "Shared secret for authenticated endpoints")
	seedCitizens := flag.Int("seed-citizens", 0, "If >0 and DB has 0 total citizens, seed this many founders")
	seedVal := flag.Uint64("seed", 20260101, "Deterministic seed for initial citizen generation")
	pool := flag.String("pool", "philosophers", "Gene pool preset: 'philosophers', 'mixed' (50% everyday / 25% philosophers / 25% antagonists), 'adversarial', or 'everyday'")
	societyName := flag.String("society-name", "MySociety", "Display name of the society")
	defaultModel := flag.String("default-model", "", "Default model ID assigned to seeded citizens")
	flag.Parse()

	st, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("open society store: %v", err)
	}
	defer func() { _ = st.Close() }()

	if *seedCitizens > 0 {
		if err := seedInitialSociety(context.Background(), st, *pool, *societyName, *seedVal, *seedCitizens, *defaultModel); err != nil {
			log.Fatalf("seed society: %v", err)
		}
	}

	apiSrv := api.NewServer(st, *genesisToken)
	if registerLaws != nil {
		reg := &LawRegistry{st: st, srv: apiSrv}
		if err := registerLaws(reg); err != nil {
			log.Fatalf("register citizen laws: %v", err)
		}
	}

	name := strings.TrimSpace(*societyName)
	if name == "" {
		name = "MySociety"
	}
	_, _ = st.RawWriterDB().Exec(`INSERT OR REPLACE INTO meta (key, value) VALUES ('society_name', ?)`, name)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           apiSrv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("%s society server (core-backed) listening on %s (db=%s)", name, *addr, *dbPath)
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

func seedInitialSociety(ctx context.Context, st *store.Store, pool, societyName string, seedVal uint64, count int, defaultModel string) error {
	n, err := st.CountAllCitizens(ctx)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}

	societyName = strings.TrimSpace(societyName)
	if societyName == "" {
		societyName = "MySociety"
	}
	idPrefix := slugPrefix(societyName)
	citizens := genome.GenerateCitizens(genome.GenerateOptions{
		Seed:           seedVal,
		Count:          count,
		DefaultModel:   defaultModel,
		Pool:           pool,
		SocietyName:    societyName,
		IDPrefix:       idPrefix,
		DisablePresets: strings.EqualFold(pool, "mixed") || strings.EqualFold(pool, "adversarial") || strings.EqualFold(pool, "everyday"),
	})

	// Create all 20 Households first and assign first member of each House as Head of Household!
	headAssigned := map[string]string{}
	for _, c := range citizens {
		if c.HouseID != "" && headAssigned[c.HouseID] == "" {
			headAssigned[c.HouseID] = c.ID
		}
	}
	for _, h := range genome.DefaultHouseCatalog {
		_, _ = st.UpsertHouse(ctx, models.House{
			ID:            h.ID,
			Name:          h.Name,
			Kind:          h.Kind,
			EstateTier:    h.EstateTier,
			HeadCitizenID: headAssigned[h.ID],
			Motto:         h.Motto,
			RivalryNote:   h.RivalryNote,
			CreatedTick:   0,
		})
		_, _ = st.EnsureHouseholdState(ctx, h.ID)
	}

	for _, c := range citizens {
		if _, err := st.CreateCitizen(ctx, c); err != nil {
			return fmt.Errorf("seed citizen %s: %w", c.Handle, err)
		}
	}

	_, _ = st.IndexDocument(ctx, models.RAGDocument{
		ID:      "doc-constitution-v1",
		Scope:   models.RAGScopePublic,
		DocType: models.RAGDocBill,
		Title:   fmt.Sprintf("Founding Constitution of %s", societyName),
		Content: fmt.Sprintf("%s is a direct Town Hall republic governed by a 75%% supermajority (20%% quorum; DEFER excluded), mandatory Opposition Audits, Mind-Change Tests, zero-leak double-entry Lumens, 10-dimension Happiness, 1:1 Friendships, and opaque 10-dimension Households. Accepted World-Spell Proposals are cast by paid Visiting Wizards to reshape the realm's rules.", societyName),
		Tags:    "constitution,rules,voting,quorum,treasury,crux",
		Tick:    0,
	})
	log.Printf("seeded %d founding %s citizens (pool=%s) + 20 Households + Constitution", len(citizens), societyName, pool)
	return nil
}

func slugPrefix(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
		if b.Len() >= 12 {
			break
		}
	}
	if b.Len() == 0 {
		return "cit"
	}
	return b.String()
}
