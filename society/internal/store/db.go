package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"runtime"
	"strings"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound                = errors.New("not found")
	ErrDuplicateHandle         = errors.New("citizen handle already exists")
	ErrWorldviewBudgetExceeded = errors.New("worldview edit budget exceeded for current window")
	ErrInvalidInput            = errors.New("invalid input")
	ErrOwnershipConflict       = errors.New("resource owned by a different citizen")
)

// Store wraps SQLite WAL connections for society's central state and RAG index.
// For file-backed databases, writes serialize cleanly on a 1-connection writer pool while
// reads fan out concurrently across a multi-connection WAL reader pool—no Go-level mutex
// wraps database calls, eliminating AB-BA deadlock hazards.
type Store struct {
	writer   *sql.DB
	reader   *sql.DB
	isMemory bool
}

// Open initializes the SQLite database (file path or ":memory:"), applies persistent
// per-connection pragmas via DSN parameters, and migrates the canonical schema idempotently.
func Open(path string) (*Store, error) {
	isMemory := path == ":memory:" || strings.Contains(path, "mode=memory")

	writerDSN := buildDSN(path, isMemory, false)
	writer, err := sql.Open("sqlite", writerDSN)
	if err != nil {
		return nil, fmt.Errorf("open sqlite writer %q: %w", path, err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)

	if err := writer.Ping(); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("ping sqlite writer: %w", err)
	}

	s := &Store{
		writer:   writer,
		reader:   writer,
		isMemory: isMemory,
	}

	if err := s.migrate(context.Background()); err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("migrate schema: %w", err)
	}

	// File-backed WAL databases get a dedicated concurrent reader pool for 1,000-citizen scale.
	if !isMemory {
		readerDSN := buildDSN(path, false, true)
		reader, err := sql.Open("sqlite", readerDSN)
		if err != nil {
			_ = writer.Close()
			return nil, fmt.Errorf("open sqlite reader %q: %w", path, err)
		}
		conns := runtime.GOMAXPROCS(0)
		if conns < 4 {
			conns = 4
		}
		reader.SetMaxOpenConns(conns)
		reader.SetMaxIdleConns(conns)
		if err := reader.Ping(); err != nil {
			_ = reader.Close()
			_ = writer.Close()
			return nil, fmt.Errorf("ping sqlite reader: %w", err)
		}
		s.reader = reader
	}

	return s, nil
}

// buildDSN attaches connection-scoped SQLite pragmas to the modernc.org/sqlite URI so every
// connection opened by database/sql inherits foreign_keys=ON, busy_timeout, and WAL mode.
func buildDSN(path string, isMemory bool, readOnly bool) string {
	params := url.Values{}
	params.Add("_pragma", "foreign_keys(1)")
	params.Add("_pragma", "busy_timeout(5000)")
	params.Add("_pragma", "synchronous(NORMAL)")
	if !isMemory {
		params.Add("_pragma", "journal_mode(WAL)")
		if readOnly {
			params.Add("_pragma", "query_only(1)")
		}
	}
	if strings.Contains(path, "?") {
		return path + "&" + params.Encode()
	}
	if isMemory && path == ":memory:" {
		return "file::memory:?" + params.Encode()
	}
	return path + "?" + params.Encode()
}

// RawWriterDB exposes the serialized SQLite writer pool so sandboxed citizen laws
// can create and query their own law_* extension tables without modifying core store code.
func (s *Store) RawWriterDB() *sql.DB {
	return s.writer
}

// Close closes both reader and writer SQLite pools cleanly.
func (s *Store) Close() error {
	var err1, err2 error
	if s.reader != nil && s.reader != s.writer {
		err1 = s.reader.Close()
	}
	if s.writer != nil {
		err2 = s.writer.Close()
	}
	if err1 != nil {
		return err1
	}
	return err2
}

// WithWriteTx runs fn inside an atomic write transaction serialized on the writer pool.
// Callers must use only the provided *sql.Tx inside fn (never re-enter Store writer methods).
func (s *Store) WithWriteTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// QueryRowReader executes a single-row read on the WAL reader pool.
func (s *Store) QueryRowReader(ctx context.Context, query string, args ...any) *sql.Row {
	return s.reader.QueryRowContext(ctx, query, args...)
}

// QueryReader executes a multi-row read on the WAL reader pool.
func (s *Store) QueryReader(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return s.reader.QueryContext(ctx, query, args...)
}

func (s *Store) migrate(ctx context.Context) error {
	// Citizens are immutable historical records (hibernated, never hard-deleted), so
	// foreign keys referencing citizens use RESTRICT to preserve the society's complete civic audit log.
	const schema = `
CREATE TABLE IF NOT EXISTS meta (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

INSERT OR IGNORE INTO meta (key, value) VALUES ('society_name', 'Society');
INSERT OR IGNORE INTO meta (key, value) VALUES ('current_tick', '0');
INSERT OR IGNORE INTO meta (key, value) VALUES ('constitution_version', '1');
INSERT OR IGNORE INTO meta (key, value) VALUES ('seq_bill', '0');
INSERT OR IGNORE INTO meta (key, value) VALUES ('seq_arg', '0');
INSERT OR IGNORE INTO meta (key, value) VALUES ('seq_listing', '0');

CREATE TABLE IF NOT EXISTS citizens (
	id                        TEXT PRIMARY KEY,
	handle                    TEXT NOT NULL UNIQUE,
	display_name              TEXT NOT NULL,
	role                      TEXT NOT NULL CHECK (role IN ('general', 'scientist', 'researcher', 'auditor', 'economist')),
	status                    TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'hibernated')),
	genome_json               TEXT NOT NULL,
	soul_md                   TEXT NOT NULL,
	worldview_md              TEXT NOT NULL,
	working_memory_json       TEXT NOT NULL,
	created_tick              INTEGER NOT NULL DEFAULT 0,
	updated_tick              INTEGER NOT NULL DEFAULT 0,
	worldview_edits_in_window INTEGER NOT NULL DEFAULT 0,
	worldview_window_start    INTEGER NOT NULL DEFAULT 0,
	created_at                TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS inbox_messages (
	id            TEXT PRIMARY KEY,
	citizen_id    TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick          INTEGER NOT NULL,
	kind          TEXT NOT NULL,
	sender_id     TEXT NOT NULL DEFAULT '',
	subject       TEXT NOT NULL,
	body          TEXT NOT NULL,
	metadata_json TEXT NOT NULL DEFAULT '{}',
	read_at_tick  INTEGER,
	created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_inbox_citizen_unread ON inbox_messages(citizen_id, read_at_tick, tick);

CREATE TABLE IF NOT EXISTS rag_docs (
	rowid      INTEGER PRIMARY KEY AUTOINCREMENT,
	id         TEXT NOT NULL UNIQUE,
	owner_id   TEXT NOT NULL DEFAULT '',
	scope      TEXT NOT NULL CHECK (scope IN ('public', 'private')),
	doc_type   TEXT NOT NULL,
	ref_id     TEXT NOT NULL DEFAULT '',
	title      TEXT NOT NULL,
	content    TEXT NOT NULL,
	tags       TEXT NOT NULL DEFAULT '',
	tick       INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_rag_docs_scope_owner ON rag_docs(scope, owner_id, doc_type);
CREATE INDEX IF NOT EXISTS idx_rag_docs_tick ON rag_docs(tick DESC);

CREATE VIRTUAL TABLE IF NOT EXISTS rag_docs_fts USING fts5(
	title,
	content,
	tags,
	content='rag_docs',
	content_rowid='rowid',
	tokenize='porter unicode61'
);

CREATE TRIGGER IF NOT EXISTS rag_docs_ai AFTER INSERT ON rag_docs BEGIN
	INSERT INTO rag_docs_fts(rowid, title, content, tags)
	VALUES (new.rowid, new.title, new.content, new.tags);
END;

CREATE TRIGGER IF NOT EXISTS rag_docs_ad AFTER DELETE ON rag_docs BEGIN
	INSERT INTO rag_docs_fts(rag_docs_fts, rowid, title, content, tags)
	VALUES ('delete', old.rowid, old.title, old.content, old.tags);
END;

CREATE TRIGGER IF NOT EXISTS rag_docs_au AFTER UPDATE ON rag_docs BEGIN
	INSERT INTO rag_docs_fts(rag_docs_fts, rowid, title, content, tags)
	VALUES ('delete', old.rowid, old.title, old.content, old.tags);
	INSERT INTO rag_docs_fts(rowid, title, content, tags)
	VALUES (new.rowid, new.title, new.content, new.tags);
END;

CREATE TABLE IF NOT EXISTS rag_access (
	doc_id       TEXT NOT NULL REFERENCES rag_docs(id) ON DELETE CASCADE,
	citizen_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	granted_tick INTEGER NOT NULL,
	PRIMARY KEY (doc_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS bills (
	id                  TEXT PRIMARY KEY,
	proposer_id         TEXT NOT NULL,
	title               TEXT NOT NULL,
	summary             TEXT NOT NULL,
	spec_md             TEXT NOT NULL,
	bill_type           TEXT NOT NULL,
	status              TEXT NOT NULL,
	estimated_credits   INTEGER NOT NULL DEFAULT 0,
	funding_source      TEXT NOT NULL,
	funding_detail      TEXT NOT NULL DEFAULT '',
	deposit_credits     INTEGER NOT NULL DEFAULT 0,
	crowdfunded_credits INTEGER NOT NULL DEFAULT 0,
	opened_tick         INTEGER NOT NULL,
	debate_end_tick     INTEGER NOT NULL,
	voting_end_tick     INTEGER NOT NULL DEFAULT 0,
	last_extended_tick  INTEGER NOT NULL DEFAULT -100,
	extended_count      INTEGER NOT NULL DEFAULT 0,
	con_brief_submitted INTEGER NOT NULL DEFAULT 0,
	assigned_skeptic_id TEXT REFERENCES citizens(id) ON DELETE RESTRICT,
	is_divine_decree    INTEGER NOT NULL DEFAULT 0,
	potion_enhanced     INTEGER NOT NULL DEFAULT 0,
	active_mods         TEXT NOT NULL DEFAULT '',
	yes_votes           INTEGER NOT NULL DEFAULT 0,
	no_votes            INTEGER NOT NULL DEFAULT 0,
	defer_votes         INTEGER NOT NULL DEFAULT 0,
	enacted_commit      TEXT NOT NULL DEFAULT '',
	created_at          TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS argument_nodes (
	id              TEXT PRIMARY KEY,
	bill_id         TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	parent_id       TEXT REFERENCES argument_nodes(id) ON DELETE RESTRICT,
	author_id       TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	kind            TEXT NOT NULL,
	title           TEXT NOT NULL,
	body            TEXT NOT NULL,
	citations_json  TEXT NOT NULL DEFAULT '[]',
	endorsements    INTEGER NOT NULL DEFAULT 0,
	potion_enhanced INTEGER NOT NULL DEFAULT 0,
	tick            INTEGER NOT NULL,
	created_at      TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_arg_nodes_bill ON argument_nodes(bill_id, tick);

CREATE TABLE IF NOT EXISTS argument_endorsements (
	node_id    TEXT NOT NULL REFERENCES argument_nodes(id) ON DELETE CASCADE,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick       INTEGER NOT NULL,
	PRIMARY KEY (node_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS opinions (
	bill_id           TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	citizen_id        TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	stance            TEXT NOT NULL,
	last_polar_stance TEXT NOT NULL DEFAULT '',
	crux_condition    TEXT NOT NULL DEFAULT '',
	confidence        REAL NOT NULL DEFAULT 0.5,
	revealed          INTEGER NOT NULL DEFAULT 0,
	last_flip_tick    INTEGER NOT NULL DEFAULT -100,
	updated_tick      INTEGER NOT NULL,
	updated_at        TEXT NOT NULL,
	PRIMARY KEY (bill_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS opinion_transitions (
	id                 TEXT PRIMARY KEY,
	bill_id            TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	citizen_id         TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	from_stance        TEXT NOT NULL,
	to_stance          TEXT NOT NULL,
	triggering_node_id TEXT REFERENCES argument_nodes(id) ON DELETE RESTRICT,
	rationale          TEXT NOT NULL,
	crux_satisfied     INTEGER NOT NULL DEFAULT 0,
	tick               INTEGER NOT NULL,
	created_at         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_transitions_bill ON opinion_transitions(bill_id, tick);

CREATE TABLE IF NOT EXISTS bill_extensions (
	bill_id    TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	round      INTEGER NOT NULL,
	tick       INTEGER NOT NULL,
	PRIMARY KEY (bill_id, citizen_id, round)
);

CREATE TABLE IF NOT EXISTS market_listings (
	id            TEXT PRIMARY KEY,
	seller_id     TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	kind          TEXT NOT NULL,
	title         TEXT NOT NULL,
	description   TEXT NOT NULL,
	content       TEXT NOT NULL,
	price_credits INTEGER NOT NULL,
	rag_doc_id    TEXT REFERENCES rag_docs(id) ON DELETE SET NULL,
	active        INTEGER NOT NULL DEFAULT 1,
	sales_count   INTEGER NOT NULL DEFAULT 0,
	created_tick  INTEGER NOT NULL,
	created_at    TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS market_orders (
	id            TEXT PRIMARY KEY,
	listing_id    TEXT NOT NULL REFERENCES market_listings(id) ON DELETE RESTRICT,
	buyer_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	price_credits INTEGER NOT NULL,
	tick          INTEGER NOT NULL,
	created_at    TEXT NOT NULL,
	UNIQUE(listing_id, buyer_id)
);

CREATE TABLE IF NOT EXISTS ad_banners (
	id           TEXT PRIMARY KEY,
	sponsor_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	headline     TEXT NOT NULL,
	body         TEXT NOT NULL,
	bill_id      TEXT REFERENCES bills(id) ON DELETE SET NULL,
	listing_id   TEXT REFERENCES market_listings(id) ON DELETE SET NULL,
	cost_credits INTEGER NOT NULL,
	start_tick   INTEGER NOT NULL,
	end_tick     INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ads_ticks ON ad_banners(start_tick, end_tick);

CREATE TABLE IF NOT EXISTS corporations (
	id              TEXT PRIMARY KEY,
	founder_id      TEXT NOT NULL,
	name            TEXT NOT NULL,
	purpose         TEXT NOT NULL DEFAULT '',
	initial_capital INTEGER NOT NULL DEFAULT 0 CHECK (initial_capital >= 0),
	created_tick    INTEGER NOT NULL,
	created_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS prediction_markets (
	id           TEXT PRIMARY KEY,
	corp_id      TEXT NOT NULL REFERENCES corporations(id) ON DELETE RESTRICT,
	creator_id   TEXT NOT NULL,
	question     TEXT NOT NULL,
	category     TEXT NOT NULL DEFAULT 'general',
	status       TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
	outcome      TEXT NOT NULL DEFAULT '' CHECK (outcome IN ('', 'yes', 'no')),
	yes_pool     INTEGER NOT NULL DEFAULT 0 CHECK (yes_pool >= 0),
	no_pool      INTEGER NOT NULL DEFAULT 0 CHECK (no_pool >= 0),
	resolve_tick INTEGER NOT NULL,
	created_tick INTEGER NOT NULL,
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_prediction_markets_corp ON prediction_markets(corp_id, created_tick);

CREATE TABLE IF NOT EXISTS prediction_bets (
	id         TEXT PRIMARY KEY,
	market_id  TEXT NOT NULL REFERENCES prediction_markets(id) ON DELETE RESTRICT,
	citizen_id TEXT NOT NULL,
	side       TEXT NOT NULL CHECK (side IN ('yes', 'no')),
	amount     INTEGER NOT NULL CHECK (amount > 0),
	tick       INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_prediction_bets_market ON prediction_bets(market_id, side);

CREATE TABLE IF NOT EXISTS houses (
	id              TEXT PRIMARY KEY,
	name            TEXT NOT NULL,
	kind            TEXT NOT NULL,
	estate_tier     TEXT NOT NULL,
	head_citizen_id TEXT NOT NULL DEFAULT '',
	motto           TEXT NOT NULL DEFAULT '',
	rivalry_note    TEXT NOT NULL DEFAULT '',
	created_tick    INTEGER NOT NULL DEFAULT 0,
	created_at      TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS retainers (
	id             TEXT PRIMARY KEY,
	patron_account TEXT NOT NULL,
	patron_name    TEXT NOT NULL,
	worker_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	title          TEXT NOT NULL,
	amount_credits INTEGER NOT NULL CHECK (amount_credits > 0),
	interval_ticks INTEGER NOT NULL CHECK (interval_ticks > 0),
	last_paid_tick INTEGER NOT NULL DEFAULT 0,
	active         INTEGER NOT NULL DEFAULT 1,
	created_at     TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_retainers_worker ON retainers(worker_id, active);

CREATE TABLE IF NOT EXISTS scroll_reviews (
	id          TEXT PRIMARY KEY,
	listing_id  TEXT NOT NULL REFERENCES market_listings(id) ON DELETE RESTRICT,
	reviewer_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	verdict     TEXT NOT NULL CHECK (verdict IN ('verified', 'needs_revision')),
	notes       TEXT NOT NULL,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL,
	UNIQUE(listing_id, reviewer_id)
);
CREATE INDEX IF NOT EXISTS idx_scroll_reviews_listing ON scroll_reviews(listing_id, verdict);
`
	if _, err := s.writer.ExecContext(ctx, schema); err != nil {
		return err
	}
	if err := s.initFlourishingSchema(ctx); err != nil {
		return err
	}
	if err := s.initLivingSchema(ctx); err != nil {
		return err
	}
	if err := s.initCoreEconomySchema(ctx); err != nil {
		return err
	}
	if err := s.initWorldSystemsSchema(ctx); err != nil {
		return err
	}
	if err := s.initToolRentalsSchema(ctx); err != nil {
		return err
	}
	if err := s.initThinkingRoomSchema(ctx); err != nil {
		return err
	}
	if err := s.initParlorSchema(ctx); err != nil {
		return err
	}
	if err := s.migrateCitizenFantasyColumns(ctx); err != nil {
		return err
	}
	if err := s.initStardewLifeSchema(ctx); err != nil {
		return err
	}
	if err := s.initLootExpansionSchema(ctx); err != nil {
		return err
	}
	if err := s.initSocialExpansionSchema(ctx); err != nil {
		return err
	}
	if err := s.initHeritageExpansionSchema(ctx); err != nil {
		return err
	}
	if err := s.initFestivalExpansionSchema(ctx); err != nil {
		return err
	}
	if err := s.initGrandExpansionSchema(ctx); err != nil {
		return err
	}
	return s.initCivicIntrigueSchema(ctx)
}

func (s *Store) migrateCitizenFantasyColumns(ctx context.Context) error {
	existing := map[string]bool{}
	rows, err := s.writer.QueryContext(ctx, `PRAGMA table_info(citizens)`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			_ = rows.Close()
			return err
		}
		existing[name] = true
	}
	if err := rows.Close(); err != nil {
		return err
	}

	cols := []struct {
		name string
		ddl  string
	}{
		{"race", "ALTER TABLE citizens ADD COLUMN race TEXT NOT NULL DEFAULT 'Vesperian Human'"},
		{"house_id", "ALTER TABLE citizens ADD COLUMN house_id TEXT NOT NULL DEFAULT ''"},
		{"house_name", "ALTER TABLE citizens ADD COLUMN house_name TEXT NOT NULL DEFAULT 'Freeholder'"},
		{"estate_tier", "ALTER TABLE citizens ADD COLUMN estate_tier TEXT NOT NULL DEFAULT 'freeholder'"},
		{"profession", "ALTER TABLE citizens ADD COLUMN profession TEXT NOT NULL DEFAULT 'charter_legist'"},
		{"guild_name", "ALTER TABLE citizens ADD COLUMN guild_name TEXT NOT NULL DEFAULT 'Civic Assembly'"},
		{"last_woken_tick", "ALTER TABLE citizens ADD COLUMN last_woken_tick INTEGER NOT NULL DEFAULT 0"},
		{"last_action_tick", "ALTER TABLE citizens ADD COLUMN last_action_tick INTEGER NOT NULL DEFAULT 0"},
	}
	for _, col := range cols {
		if !existing[col.name] {
			if _, err := s.writer.ExecContext(ctx, col.ddl); err != nil {
				return fmt.Errorf("add column citizens.%s: %w", col.name, err)
			}
		}
	}
	_, err = s.writer.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_citizens_house ON citizens(house_id, status); CREATE INDEX IF NOT EXISTS idx_citizens_wake ON citizens(status, last_woken_tick);`)
	return err
}

// GetMeta fetches a string metadata value by key.
func (s *Store) GetMeta(ctx context.Context, key string) (string, error) {
	var val string
	err := s.reader.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return val, err
}

// SetMeta upserts a string metadata value.
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	_, err := s.writer.ExecContext(ctx, `INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// SocietyName returns the configured display name of this society from meta.
func (s *Store) SocietyName(ctx context.Context) string {
	var name string
	if err := s.reader.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = 'society_name'`).Scan(&name); err == nil && strings.TrimSpace(name) != "" {
		return name
	}
	return "Society"
}

// CurrentTick returns the society's canonical global tick counter.
func (s *Store) CurrentTick(ctx context.Context) (int64, error) {
	var tick int64
	err := s.reader.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&tick)
	return tick, err
}

// AdvanceTick atomically increments the global tick counter by 1 and returns the new tick.
func (s *Store) AdvanceTick(ctx context.Context) (int64, error) {
	var next int64
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var cur int64
		if err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&cur); err != nil {
			return err
		}
		next = cur + 1
		_, err := tx.ExecContext(ctx, `UPDATE meta SET value = ? WHERE key = 'current_tick'`, fmt.Sprintf("%d", next))
		return err
	})
	return next, err
}
