package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

const (
	AccountFedIssuance = "FED_ISSUANCE"
	AccountTreasury    = "TREASURY"
	AccountEscrow      = "ESCROW"
	AccountSinkCompute = "SINK_COMPUTE"
	AccountPortTrade   = "PORT_TRADE_EXPORT" // External trade galleon / export buyers (counter-booked against FED_ISSUANCE)
)

// CitizenAccount returns the canonical ledger account ID for a citizen.
func CitizenAccount(citizenID string) string {
	return "citizen:" + strings.TrimSpace(citizenID)
}

// PotionKind enumerates Compute Apothecary items backed by real genesisd behavior.
type PotionKind string

const (
	PotionElixirOfInsight   PotionKind = "elixir_of_insight"  // Genius Potion: 2x INT (frontier model tick)
	PotionChronoTonic       PotionKind = "chrono_tonic"       // Extra off-cycle turn +4 END
	PotionSightDraught      PotionKind = "sight_draught"      // +4 PER + bundle of Great Library scryings
	PotionLiquidCourage     PotionKind = "liquid_courage"     // Berserker Mead: +6 WIL, +4 CHA, -5 INT, -4 WIS
	PotionSilverTongue      PotionKind = "silver_tongue"      // Velvet Absinthe: +6 CHA, +4 EMP, -3 PER, -3 WIS
	PotionIronNerve         PotionKind = "iron_nerve"         // Black Tea of the Deep: +6 END, +4 PER, -4 EMP, -2 CHA
	PotionPsychedelicElixir PotionKind = "psychedelic_elixir" // Astral Lotus: Shamanic Trance & Divination (7 divine draws, +8 PER, +6 WIS, -4 END)
	PotionHyperElixir       PotionKind = "hyper_elixir"       // Hyper Elixir: +4 Action Points (12 AP instead of 8 AP!)
)

// AllPotionKinds lists every valid apothecary elixir/substance.
func ValidPotionKind(k PotionKind) bool {
	switch k {
	case PotionElixirOfInsight, PotionChronoTonic, PotionSightDraught,
		PotionLiquidCourage, PotionSilverTongue, PotionIronNerve, PotionPsychedelicElixir, PotionHyperElixir:
		return true
	default:
		return false
	}
}

// SpendCategory classifies real-world USD spend against the monthly budget governor.
type SpendCategory string

const (
	SpendBaseTick    SpendCategory = "base_tick"
	SpendPotion      SpendCategory = "potion"
	SpendBraveSearch SpendCategory = "brave_search"
	SpendContractor  SpendCategory = "contractor"
	SpendSREIncident SpendCategory = "sre_incident"
)

var (
	ErrInsufficientFunds = errors.New("insufficient credit balance")
	ErrBudgetExceeded    = errors.New("monthly USD budget cap reached")
	ErrInvalidAmount     = errors.New("invalid amount or parameter")
	ErrInvalidPotion     = errors.New("invalid potion kind")
	ErrDuplicateIdemKey  = errors.New("duplicate idempotency key")
	ErrReservationClosed = errors.New("spend reservation not found or already finalized")
)

// Ledger owns the society's immutable double-entry credit conservation ledger, Apothecary potions,
// and real-world USD budget governor.
// Note: monthlyCapMicro == 0 enforces a strict $0 freeze (never unlimited).
type Ledger struct {
	writer          *sql.DB
	reader          *sql.DB
	monthlyCapMicro int64
	sreReservePct   int
}

// Open initializes the genesisd SQLite WAL ledger database.
func Open(path string, monthlyCapMicro int64, sreReservePct int) (*Ledger, error) {
	isMemory := path == ":memory:" || strings.Contains(path, "mode=memory")
	if monthlyCapMicro < 0 {
		monthlyCapMicro = 0
	}
	if sreReservePct < 0 || sreReservePct > 50 {
		sreReservePct = 5
	}

	writer, err := sql.Open("sqlite", buildDSN(path, isMemory, false))
	if err != nil {
		return nil, fmt.Errorf("open ledger writer: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)
	if err := writer.Ping(); err != nil {
		_ = writer.Close()
		return nil, err
	}

	l := &Ledger{
		writer:          writer,
		reader:          writer,
		monthlyCapMicro: monthlyCapMicro,
		sreReservePct:   sreReservePct,
	}
	if err := l.migrate(context.Background()); err != nil {
		_ = writer.Close()
		return nil, err
	}

	if !isMemory {
		reader, err := sql.Open("sqlite", buildDSN(path, false, true))
		if err != nil {
			_ = writer.Close()
			return nil, err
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
			return nil, err
		}
		l.reader = reader
	}

	return l, nil
}

func buildDSN(path string, isMemory, readOnly bool) string {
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

// Close closes both reader and writer pools cleanly.
func (l *Ledger) Close() error {
	var err1, err2 error
	if l.reader != nil && l.reader != l.writer {
		err1 = l.reader.Close()
	}
	if l.writer != nil {
		err2 = l.writer.Close()
	}
	if err1 != nil {
		return err1
	}
	return err2
}

func (l *Ledger) migrate(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS accounts (
	id         TEXT PRIMARY KEY,
	balance    INTEGER NOT NULL DEFAULT 0,
	updated_at TEXT NOT NULL
);

INSERT OR IGNORE INTO accounts (id, balance, updated_at) VALUES ('FED_ISSUANCE', 0, '1970-01-01T00:00:00Z');
INSERT OR IGNORE INTO accounts (id, balance, updated_at) VALUES ('TREASURY', 0, '1970-01-01T00:00:00Z');
INSERT OR IGNORE INTO accounts (id, balance, updated_at) VALUES ('ESCROW', 0, '1970-01-01T00:00:00Z');
INSERT OR IGNORE INTO accounts (id, balance, updated_at) VALUES ('SINK_COMPUTE', 0, '1970-01-01T00:00:00Z');

CREATE TABLE IF NOT EXISTS ledger_entries (
	id              TEXT PRIMARY KEY,
	idempotency_key TEXT UNIQUE,
	from_account    TEXT NOT NULL REFERENCES accounts(id),
	to_account      TEXT NOT NULL REFERENCES accounts(id),
	amount          INTEGER NOT NULL CHECK (amount > 0),
	reason          TEXT NOT NULL,
	tick            INTEGER NOT NULL DEFAULT 0,
	created_at      TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_ledger_from_to ON ledger_entries(from_account, to_account, tick);

CREATE TABLE IF NOT EXISTS active_potions (
	id                TEXT PRIMARY KEY,
	citizen_id        TEXT NOT NULL,
	kind              TEXT NOT NULL CHECK (kind IN ('elixir_of_insight', 'chrono_tonic', 'sight_draught', 'liquid_courage', 'silver_tongue', 'iron_nerve', 'psychedelic_elixir')),
	expires_at_tick   INTEGER NOT NULL,
	remaining_charges INTEGER NOT NULL DEFAULT 0 CHECK (remaining_charges >= 0),
	purchased_tick    INTEGER NOT NULL,
	created_at        TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_potions_citizen_kind ON active_potions(citizen_id, kind, expires_at_tick);

CREATE TABLE IF NOT EXISTS usd_spend (
	id            TEXT PRIMARY KEY,
	month_key     TEXT NOT NULL,
	category      TEXT NOT NULL,
	model_or_tool TEXT NOT NULL,
	citizen_id    TEXT NOT NULL DEFAULT '',
	input_tokens  INTEGER NOT NULL DEFAULT 0,
	output_tokens INTEGER NOT NULL DEFAULT 0,
	micro_usd     INTEGER NOT NULL CHECK (micro_usd >= 0),
	finalized     INTEGER NOT NULL DEFAULT 0,
	created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_usd_spend_month ON usd_spend(month_key, category);
`
	if _, err := l.writer.ExecContext(ctx, schema); err != nil {
		return err
	}
	// Safely migrate older active_potions tables whose CHECK constraint does not yet allow hyper_elixir.
	var tblSQL string
	if err := l.writer.QueryRowContext(ctx, `SELECT COALESCE(sql, '') FROM sqlite_master WHERE type='table' AND name='active_potions'`).Scan(&tblSQL); err == nil && tblSQL != "" && !strings.Contains(tblSQL, "hyper_elixir") {
		const mig = `
CREATE TABLE active_potions_new (
	id                TEXT PRIMARY KEY,
	citizen_id        TEXT NOT NULL,
	kind              TEXT NOT NULL CHECK (kind IN ('elixir_of_insight', 'chrono_tonic', 'sight_draught', 'liquid_courage', 'silver_tongue', 'iron_nerve', 'psychedelic_elixir', 'hyper_elixir')),
	expires_at_tick   INTEGER NOT NULL,
	remaining_charges INTEGER NOT NULL DEFAULT 0 CHECK (remaining_charges >= 0),
	purchased_tick    INTEGER NOT NULL,
	created_at        TEXT NOT NULL
);
INSERT INTO active_potions_new SELECT id, citizen_id, kind, expires_at_tick, remaining_charges, purchased_tick, created_at FROM active_potions;
DROP TABLE active_potions;
ALTER TABLE active_potions_new RENAME TO active_potions;
CREATE INDEX IF NOT EXISTS idx_potions_citizen_kind ON active_potions(citizen_id, kind, expires_at_tick);
`
		if _, err := l.writer.ExecContext(ctx, mig); err != nil {
			return fmt.Errorf("migrate active_potions: %w", err)
		}
	}
	return nil
}

// Transfer atomically moves amount > 0 credits from fromAccount to toAccount.
// Checks idempotency_key BEFORE checking balance so safe retries always return ErrDuplicateIdemKey.
func (l *Ledger) Transfer(ctx context.Context, fromAccount, toAccount string, amount int64, reason string, tick int64, idempotencyKey string) (string, error) {
	if amount <= 0 {
		return "", ErrInvalidAmount
	}
	fromAccount = strings.TrimSpace(fromAccount)
	toAccount = strings.TrimSpace(toAccount)
	if fromAccount == "" || toAccount == "" || fromAccount == toAccount || fromAccount == "citizen:" || toAccount == "citizen:" {
		return "", fmt.Errorf("%w: invalid accounts from=%q to=%q", ErrInvalidAmount, fromAccount, toAccount)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	entryID := "tx-" + uuid.NewString()
	idem := strings.TrimSpace(idempotencyKey)

	tx, err := l.writer.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	if idem != "" {
		var existingID string
		err := tx.QueryRowContext(ctx, `SELECT id FROM ledger_entries WHERE idempotency_key = ?`, idem).Scan(&existingID)
		if err == nil {
			return "", ErrDuplicateIdemKey
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}

	for _, acc := range []string{fromAccount, toAccount} {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO accounts (id, balance, updated_at) VALUES (?, 0, ?)`, acc, now); err != nil {
			return "", err
		}
	}

	if fromAccount != AccountFedIssuance && fromAccount != AccountPortTrade {
		var bal int64
		if err := tx.QueryRowContext(ctx, `SELECT balance FROM accounts WHERE id = ?`, fromAccount).Scan(&bal); err != nil {
			return "", err
		}
		if bal < amount {
			return "", fmt.Errorf("%w: %s has %d, needs %d", ErrInsufficientFunds, fromAccount, bal, amount)
		}
	}

	var idemNull sql.NullString
	if idem != "" {
		idemNull = sql.NullString{String: idem, Valid: true}
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ledger_entries (id, idempotency_key, from_account, to_account, amount, reason, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		entryID, idemNull, fromAccount, toAccount, amount, reason, tick, now,
	); err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed: ledger_entries.idempotency_key") {
			return "", ErrDuplicateIdemKey
		}
		return "", err
	}

	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET balance = balance - ?, updated_at = ? WHERE id = ?`, amount, now, fromAccount); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET balance = balance + ?, updated_at = ? WHERE id = ?`, amount, now, toAccount); err != nil {
		return "", err
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return entryID, nil
}

// Balance returns an account's current credit balance (0 if account doesn't exist yet).
func (l *Ledger) Balance(ctx context.Context, accountID string) (int64, error) {
	var bal int64
	err := l.reader.QueryRowContext(ctx, `SELECT balance FROM accounts WHERE id = ?`, accountID).Scan(&bal)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return bal, err
}

// AllBalances returns a snapshot map of every account ID to its current balance.
func (l *Ledger) AllBalances(ctx context.Context) (map[string]int64, error) {
	rows, err := l.reader.QueryContext(ctx, `SELECT id, balance FROM accounts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var id string
		var bal int64
		if err := rows.Scan(&id, &bal); err != nil {
			return nil, err
		}
		out[id] = bal
	}
	return out, rows.Err()
}

// VerifyConservation asserts that the sum of ALL accounts in the double-entry ledger is exactly 0.
func (l *Ledger) VerifyConservation(ctx context.Context) error {
	var sum int64
	if err := l.reader.QueryRowContext(ctx, `SELECT COALESCE(SUM(balance), 0) FROM accounts`).Scan(&sum); err != nil {
		return err
	}
	if sum != 0 {
		return fmt.Errorf("double-entry conservation violated: net account sum = %d", sum)
	}
	return nil
}

// MintToTreasury mints new credits from the Federal Reserve into the society's Treasury.
func (l *Ledger) MintToTreasury(ctx context.Context, amount int64, reason string, tick int64) (string, error) {
	return l.Transfer(ctx, AccountFedIssuance, AccountTreasury, amount, "FED_MINT: "+reason, tick, "")
}

// BurnFromTreasury permanently removes credits from the society's Treasury back to the Federal Reserve.
func (l *Ledger) BurnFromTreasury(ctx context.Context, amount int64, reason string, tick int64) (string, error) {
	return l.Transfer(ctx, AccountTreasury, AccountFedIssuance, amount, "FED_BURN: "+reason, tick, "")
}

// GrantExternalReward mints fresh "export revenue" credits directly from Fed to a citizen.
func (l *Ledger) GrantExternalReward(ctx context.Context, citizenID string, amount int64, reason string, tick int64) (string, error) {
	if strings.TrimSpace(citizenID) == "" {
		return "", fmt.Errorf("%w: citizen_id required", ErrInvalidAmount)
	}
	return l.Transfer(ctx, AccountFedIssuance, CitizenAccount(citizenID), amount, "DIVINE_GRANT: "+reason, tick, "")
}

// MonthKey returns the UTC YYYY-MM bucket key for time t.
func MonthKey(t time.Time) string {
	return t.UTC().Format("2006-01")
}

// DailySpendMicroUSD returns total reserved + finalized real USD spend on a UTC date ("YYYY-MM-DD").
func (l *Ledger) DailySpendMicroUSD(ctx context.Context, utcDate string) (int64, error) {
	var total sql.NullInt64
	err := l.reader.QueryRowContext(ctx, `SELECT COALESCE(SUM(micro_usd), 0) FROM usd_spend WHERE substr(created_at, 1, 10) = ?`, utcDate).Scan(&total)
	return total.Int64, err
}

// MonthlySpendMicroUSD returns total reserved + finalized real USD spend in monthKey.
func (l *Ledger) MonthlySpendMicroUSD(ctx context.Context, monthKey string) (int64, error) {
	var total int64
	err := l.reader.QueryRowContext(ctx, `SELECT COALESCE(SUM(micro_usd), 0) FROM usd_spend WHERE month_key = ?`, monthKey).Scan(&total)
	return total, err
}

// PriceMultiplier computes the society's macroeconomic inflation multiplier based on monthly USD burn:
// - 0% to 70% burn -> 1.0x
// - 70% to 95% burn -> scales smoothly from 1.0x up to 3.0x
// - >=95% burn or $0 cap -> 3.0x
func (l *Ledger) PriceMultiplier(ctx context.Context, monthKey string) (float64, error) {
	if l.monthlyCapMicro == 0 {
		return 3.0, nil
	}
	spent, err := l.MonthlySpendMicroUSD(ctx, monthKey)
	if err != nil {
		return 1.0, err
	}
	ratio := float64(spent) / float64(l.monthlyCapMicro)
	if ratio <= 0.70 {
		return 1.0, nil
	}
	if ratio >= 0.95 {
		return 3.0, nil
	}
	return 1.0 + ((ratio-0.70)/0.25)*2.0, nil
}

// InflatedPrice applies PriceMultiplier to a strictly positive base credit price safely without int64 overflow.
func (l *Ledger) InflatedPrice(ctx context.Context, monthKey string, baseCredits int64) (int64, error) {
	if baseCredits <= 0 {
		return 0, ErrInvalidAmount
	}
	mult, err := l.PriceMultiplier(ctx, monthKey)
	if err != nil {
		return 0, err
	}
	scaled := math.Ceil(float64(baseCredits) * mult)
	if math.IsNaN(scaled) || math.IsInf(scaled, 0) || scaled >= float64(math.MaxInt64) {
		return 0, ErrInvalidAmount
	}
	p := int64(scaled)
	if p < 1 {
		p = 1
	}
	return p, nil
}

// ReserveBudget atomically checks the monthly USD cap (honoring SRE reserve for non-SRE categories,
// enforcing monthlyCapMicro == 0 as a hard $0 freeze, and preventing int64 overflow) and inserts a spend reservation.
func (l *Ledger) ReserveBudget(ctx context.Context, monthKey string, cat SpendCategory, modelOrTool, citizenID string, estimatedMicroUSD int64) (string, error) {
	if estimatedMicroUSD <= 0 {
		return "", fmt.Errorf("%w: estimatedMicroUSD must be > 0", ErrInvalidAmount)
	}
	resID := "usd-" + uuid.NewString()
	now := time.Now().UTC().Format(time.RFC3339Nano)

	tx, err := l.writer.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var spent int64
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(micro_usd), 0) FROM usd_spend WHERE month_key = ?`, monthKey).Scan(&spent); err != nil {
		return "", err
	}
	capForCat := l.monthlyCapMicro
	if cat != SpendSREIncident && l.sreReservePct > 0 {
		capForCat = l.monthlyCapMicro * int64(100-l.sreReservePct) / 100
	}
	if spent >= capForCat || estimatedMicroUSD > capForCat-spent {
		return "", fmt.Errorf("%w: spent=%d + est=%d > cap=%d micro_usd (cat=%s)", ErrBudgetExceeded, spent, estimatedMicroUSD, capForCat, cat)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO usd_spend (id, month_key, category, model_or_tool, citizen_id, input_tokens, output_tokens, micro_usd, finalized, created_at)
		VALUES (?, ?, ?, ?, ?, 0, 0, ?, 0, ?)`,
		resID, monthKey, string(cat), modelOrTool, citizenID, estimatedMicroUSD, now,
	); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return resID, nil
}

// FinalizeSpend updates an open budget reservation with actual token counts and exact micro-USD spend.
// Enforces single finalization (finalized = 0).
func (l *Ledger) FinalizeSpend(ctx context.Context, reservationID string, inTokens, outTokens int, actualMicroUSD int64) error {
	if actualMicroUSD < 0 {
		actualMicroUSD = 0
	}
	res, err := l.writer.ExecContext(ctx, `
		UPDATE usd_spend
		SET input_tokens = ?, output_tokens = ?, micro_usd = ?, finalized = 1
		WHERE id = ? AND finalized = 0`, inTokens, outTokens, actualMicroUSD, reservationID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrReservationClosed
	}
	return nil
}

// ReconcileStaleReservations marks orphaned unfinalized reservations older than maxAge as finalized
// (retaining their conservative reserved micro_usd so real spend is never undercounted after a crash).
func (l *Ledger) ReconcileStaleReservations(ctx context.Context, maxAge time.Duration) (int64, error) {
	cutoff := time.Now().UTC().Add(-maxAge).Format(time.RFC3339Nano)
	res, err := l.writer.ExecContext(ctx, `UPDATE usd_spend SET finalized = 1 WHERE finalized = 0 AND created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// BuyPotion atomically debits credits from a citizen into SINK_COMPUTE and activates a Compute Apothecary potion.
// durationTicks = N is active across exactly N ticks [currentTick, currentTick + N - 1].
func (l *Ledger) BuyPotion(ctx context.Context, citizenID string, kind PotionKind, basePriceCredits int64, currentTick, durationTicks int64, charges int, monthKey string) (int64, error) {
	citizenID = strings.TrimSpace(citizenID)
	if citizenID == "" {
		return 0, fmt.Errorf("%w: citizen_id required", ErrInvalidAmount)
	}
	if !ValidPotionKind(kind) {
		return 0, ErrInvalidPotion
	}
	if basePriceCredits <= 0 {
		return 0, ErrInvalidAmount
	}
	if (kind == PotionSightDraught || kind == PotionChronoTonic) && charges <= 0 {
		return 0, fmt.Errorf("%w: charge-based potion %s requires charges > 0", ErrInvalidAmount, kind)
	}
	if durationTicks <= 0 {
		durationTicks = 2
	}
	if durationTicks > 10000 || currentTick > math.MaxInt64-durationTicks {
		return 0, fmt.Errorf("%w: duration_ticks out of bounds", ErrInvalidAmount)
	}
	price, err := l.InflatedPrice(ctx, monthKey, basePriceCredits)
	if err != nil {
		return 0, err
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	fromAcc := CitizenAccount(citizenID)
	expiresAt := currentTick + durationTicks - 1

	tx, err := l.writer.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO accounts (id, balance, updated_at) VALUES (?, 0, ?)`, fromAcc, now); err != nil {
		return 0, err
	}
	var bal int64
	if err := tx.QueryRowContext(ctx, `SELECT balance FROM accounts WHERE id = ?`, fromAcc).Scan(&bal); err != nil {
		return 0, err
	}
	if bal < price {
		return 0, fmt.Errorf("%w: citizen %s has %d, potion %s costs %d", ErrInsufficientFunds, citizenID, bal, kind, price)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO ledger_entries (id, idempotency_key, from_account, to_account, amount, reason, tick, created_at)
		VALUES (?, NULL, ?, ?, ?, ?, ?, ?)`,
		"tx-"+uuid.NewString(), fromAcc, AccountSinkCompute, price, "APOTHECARY:"+string(kind), currentTick, now,
	); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET balance = balance - ?, updated_at = ? WHERE id = ?`, price, now, fromAcc); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET balance = balance + ?, updated_at = ? WHERE id = ?`, price, now, AccountSinkCompute); err != nil {
		return 0, err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO active_potions (id, citizen_id, kind, expires_at_tick, remaining_charges, purchased_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"pot-"+uuid.NewString(), citizenID, string(kind), expiresAt, charges, currentTick, now,
	); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return price, nil
}

// ActivateShopPotion grants an active potion after payment & scarce NPC shop stock consumption already succeeded.
func (l *Ledger) ActivateShopPotion(ctx context.Context, citizenID string, kind PotionKind, currentTick, durationTicks int64, charges int) error {
	citizenID = strings.TrimSpace(citizenID)
	if citizenID == "" || !ValidPotionKind(kind) {
		return ErrInvalidPotion
	}
	if durationTicks <= 0 {
		durationTicks = 2
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	expiresAt := currentTick + durationTicks - 1
	_, err := l.writer.ExecContext(ctx, `
		INSERT INTO active_potions (id, citizen_id, kind, expires_at_tick, remaining_charges, purchased_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		"pot-"+uuid.NewString(), citizenID, string(kind), expiresAt, charges, currentTick, now,
	)
	return err
}

// HasActivePotion reports whether citizenID currently has an active (unexpired, non-empty) potion of kind.
func (l *Ledger) HasActivePotion(ctx context.Context, citizenID string, kind PotionKind, currentTick int64) (bool, error) {
	var count int
	err := l.reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM active_potions
		WHERE citizen_id = ? AND kind = ? AND expires_at_tick >= ?
		  AND (kind NOT IN ('sight_draught', 'chrono_tonic') OR remaining_charges > 0)`,
		citizenID, string(kind), currentTick,
	).Scan(&count)
	return count > 0, err
}

// ActivePotionsForCitizen returns all distinct active (unexpired, non-empty) potions/elixirs for citizenID.
func (l *Ledger) ActivePotionsForCitizen(ctx context.Context, citizenID string, currentTick int64) ([]PotionKind, error) {
	rows, err := l.reader.QueryContext(ctx, `
		SELECT DISTINCT kind FROM active_potions
		WHERE citizen_id = ? AND expires_at_tick >= ?
		  AND (kind NOT IN ('sight_draught', 'chrono_tonic') OR remaining_charges > 0)
		ORDER BY kind ASC`, citizenID, currentTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PotionKind
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			return nil, err
		}
		out = append(out, PotionKind(k))
	}
	return out, rows.Err()
}

// ConsumePotionCharge decrements 1 charge from an active sight_draught or chrono_tonic atomically
// and returns the consumed potion's ID (empty string if none available) so callers can refund on failure.
func (l *Ledger) ConsumePotionCharge(ctx context.Context, citizenID string, kind PotionKind, currentTick int64) (string, error) {
	tx, err := l.writer.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var potID string
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM active_potions
		WHERE citizen_id = ? AND kind = ? AND expires_at_tick >= ? AND remaining_charges > 0
		ORDER BY expires_at_tick ASC LIMIT 1`,
		citizenID, string(kind), currentTick,
	).Scan(&potID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE active_potions SET remaining_charges = remaining_charges - 1 WHERE id = ?`, potID); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return potID, nil
}

// RefundPotionCharge restores 1 charge to a previously consumed potion after an upstream failure.
func (l *Ledger) RefundPotionCharge(ctx context.Context, potionID string) error {
	if strings.TrimSpace(potionID) == "" {
		return nil
	}
	_, err := l.writer.ExecContext(ctx, `UPDATE active_potions SET remaining_charges = remaining_charges + 1 WHERE id = ?`, potionID)
	return err
}
