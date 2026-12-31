package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// RentalToolSpec defines a single-day enhancement tool that citizens must reserve 1 or 2 Days in advance.
// Because weather, wild blooms, ship arrivals, and crop regrowth must be anticipated ahead of time,
// forward-booked rentals reward forecasting, prediction markets, and calendar planning.
type RentalToolSpec struct {
	Code            string `json:"code"`
	Name            string `json:"name"`
	LeadDays        int    `json:"lead_days"`        // Minimum days in advance (1 or 2)
	FeeCredits      int64  `json:"fee_credits"`      // Upfront rental fee in Lumens (Ł)
	TargetActivity  string `json:"target_activity"`  // e.g. "go_foraging"
	EffectSummary   string `json:"effect_summary"`   // Concise mechanical bonus
	ConditionRisk   string `json:"condition_risk"`   // Weather/calendar requirement or risk
}

// ToolRental records a citizen's forward-booked single-day tool reservation.
type ToolRental struct {
	ID            string `json:"id"`
	CitizenID     string `json:"citizen_id"`
	CitizenHandle string `json:"citizen_handle,omitempty"`
	ToolCode      string `json:"tool_code"`
	ToolName      string `json:"tool_name"`
	BookedTick    int64  `json:"booked_tick"`
	TargetTick    int64  `json:"target_tick"`
	LeadDays      int    `json:"lead_days"`
	FeeCredits    int64  `json:"fee_credits"`
	UsesCount     int    `json:"uses_count"`
	Status        string `json:"status"` // reserved | active | used | expired
	OutcomeNote   string `json:"outcome_note,omitempty"`
	CreatedAt     string `json:"created_at"`
}

// RentalToolCatalog lists all 8 Guild Tool Depot single-day enhancement rentals.
var RentalToolCatalog = []RentalToolSpec{
	{
		Code:           "foraging_basket",
		Name:           "Wicker Foraging Basket & Knife",
		LeadDays:       2,
		FeeCredits:     14,
		TargetActivity: "go_foraging",
		EffectSummary:  "3x wild foraging speed/yield per AP all Day (plus triple rare-find odds)",
		ConditionRisk:  "Requires a CLEAR Day (dry & cloud cover <=65%). Foraging is CLOSED on rainy/foggy/overcast days — wasted if weather turns!",
	},
	{
		Code:           "river_seine_net",
		Name:           "Weighted River Seine Net",
		LeadDays:       2,
		FeeCredits:     16,
		TargetActivity: "go_fishing",
		EffectSummary:  "3x river fishing catch per AP + boosted Golden Sturgeon & River Pearl odds",
		ConditionRisk:  "Extra +1 rare catch on Rainy/Overcast runoff days; loses 1 unit in high wind (>=14 mph chop).",
	},
	{
		Code:           "trackers_snare_kit",
		Name:           "Master Tracker's Snare & Blind Kit",
		LeadDays:       2,
		FeeCredits:     18,
		TargetActivity: "go_hunting / skin_game",
		EffectSummary:  "3x hunting yield per arrow bundle + 2x hides & pelts when skinning",
		ConditionRisk:  "Requires a DRY Day (<0.05 in rain). Heavy rain washes out tracks and negates the kit bonus!",
	},
	{
		Code:           "equatorial_lens",
		Name:           "Brass Equatorial Star-Lens",
		LeadDays:       2,
		FeeCredits:     20,
		TargetActivity: "stargaze",
		EffectSummary:  "3x astronomical precision + Deep-Sky Ephemeris discovery (+12 Renown & publishable telemetry)",
		ConditionRisk:  "Requires a CLEAR Night (dry & <=50% clouds). Clouded out and wasted on rainy/overcast nights!",
	},
	{
		Code:           "seed_drill_plow",
		Name:           "Iron-Shod Seed Drill & Harrow",
		LeadDays:       2,
		FeeCredits:     22,
		TargetActivity: "farm_harvest",
		EffectSummary:  "2.5x crop harvest units on your owned/leased land parcel (+20% extra if soil was rained on)",
		ConditionRisk:  "Must align with your parcel's 2-Day regrowth cooldown; wasted if parcel is on cooldown.",
	},
	{
		Code:           "artisan_lathe_bench",
		Name:           "Clockwork Guild Lathe & Bench",
		LeadDays:       1,
		FeeCredits:     15,
		TargetActivity: "craft_arrows / tan_leather / labor_shift",
		EffectSummary:  "2.5x crafting output (arrows & tanned leather) + +Ł6 extra wage per labor_shift all Day",
		ConditionRisk:  "Indoor weather-proof! Requires having raw hides/leather ready or AP budgeted for shifts.",
	},
	{
		Code:           "dockside_handcart",
		Name:           "Brass-Rim Mall & Thrift Handcart",
		LeadDays:       1,
		FeeCredits:     12,
		TargetActivity: "sell_thrift",
		EffectSummary:  "+30% Mall Thrift Store NPC buyback prices & 0% Civic Sales Tax on all goods sold that Day",
		ConditionRisk:  "Indoor weather-proof! Best booked 1 Day ahead when your pack is stocked with crafts, fish, forage, or artisan goods.",
	},
	{
		Code:           "rhetoricians_lectern",
		Name:           "Resonant Assembly Lectern & Folio",
		LeadDays:       1,
		FeeCredits:     16,
		TargetActivity: "post_argument / review_scroll / propose_bill",
		EffectSummary:  "+Ł10 extra peer-review stipend per scholarly review + boosted civic renown on debate arguments",
		ConditionRisk:  "Weather-proof, but only pays off if active Proposals or Scrolls are open on your target Day.",
	},
}

// LookupRentalTool finds a RentalToolSpec by code (case-insensitive).
func LookupRentalTool(code string) (RentalToolSpec, bool) {
	c := strings.ToLower(strings.TrimSpace(code))
	for _, spec := range RentalToolCatalog {
		if spec.Code == c {
			return spec, true
		}
	}
	return RentalToolSpec{}, false
}

func (s *Store) initToolRentalsSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS tool_rentals (
	id           TEXT PRIMARY KEY,
	citizen_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tool_code    TEXT NOT NULL,
	tool_name    TEXT NOT NULL,
	booked_tick  INTEGER NOT NULL,
	target_tick  INTEGER NOT NULL,
	lead_days    INTEGER NOT NULL,
	fee_credits  INTEGER NOT NULL CHECK (fee_credits > 0),
	uses_count   INTEGER NOT NULL DEFAULT 0,
	status       TEXT NOT NULL DEFAULT 'reserved' CHECK (status IN ('reserved', 'active', 'used', 'expired')),
	outcome_note TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tool_rentals_cit_target ON tool_rentals(citizen_id, target_tick DESC);
CREATE INDEX IF NOT EXISTS idx_tool_rentals_target ON tool_rentals(target_tick DESC, status);
`
	_, err := s.writer.ExecContext(ctx, ddl)
	return err
}

// BookToolRental reserves a single-day enhancement tool for targetTick (must be >= currentTick + spec.LeadDays).
func (s *Store) BookToolRental(ctx context.Context, citizenID, toolCode string, currentTick, targetTick int64) (ToolRental, error) {
	spec, ok := LookupRentalTool(toolCode)
	if !ok {
		return ToolRental{}, fmt.Errorf("%w: unknown rental tool %q", ErrInvalidInput, toolCode)
	}
	minTarget := currentTick + int64(spec.LeadDays)
	if targetTick <= 0 {
		targetTick = minTarget
	}
	if targetTick < minTarget {
		return ToolRental{}, fmt.Errorf("%w: %s must be reserved at least %d Day(s) in advance (earliest Day %d, requested Day %d)", ErrInvalidInput, spec.Name, spec.LeadDays, minTarget, targetTick)
	}
	if targetTick > currentTick+5 {
		return ToolRental{}, fmt.Errorf("%w: cannot book %s more than 5 Days ahead (max Day %d)", ErrInvalidInput, spec.Name, currentTick+5)
	}
	var dup int
	_ = s.reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM tool_rentals
		WHERE citizen_id = ? AND tool_code = ? AND status IN ('reserved', 'active') AND target_tick >= ?`,
		citizenID, spec.Code, currentTick-3).Scan(&dup)
	if dup > 0 {
		return ToolRental{}, fmt.Errorf("%w: you already have a %s booked or active — use it first!", ErrInvalidInput, spec.Name)
	}
	var totalOpen int
	_ = s.reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM tool_rentals
		WHERE citizen_id = ? AND status IN ('reserved', 'active')`, citizenID).Scan(&totalOpen)
	if totalOpen >= 2 {
		return ToolRental{}, fmt.Errorf("%w: max 2 active/reserved rental tools at a time — use your current rentals first!", ErrInvalidInput)
	}

	now := time.Now().UTC().Format(time.RFC3339Nano)
	rec := ToolRental{
		ID:         "rent-" + uuid.NewString()[:12],
		CitizenID:  citizenID,
		ToolCode:   spec.Code,
		ToolName:   spec.Name,
		BookedTick: currentTick,
		TargetTick: targetTick,
		LeadDays:   int(targetTick - currentTick),
		FeeCredits: spec.FeeCredits,
		UsesCount:  0,
		Status:     "reserved",
		CreatedAt:  now,
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO tool_rentals (id, citizen_id, tool_code, tool_name, booked_tick, target_tick, lead_days, fee_credits, uses_count, status, outcome_note, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, 'reserved', '', ?)`,
		rec.ID, rec.CitizenID, rec.ToolCode, rec.ToolName, rec.BookedTick, rec.TargetTick, rec.LeadDays, rec.FeeCredits, rec.CreatedAt)
	return rec, err
}

// AdvanceToolRentalsForDay activates today's booked tools and closes/expires past-day bookings.
func (s *Store) AdvanceToolRentalsForDay(ctx context.Context, currentTick int64) (activated int, expired int, err error) {
	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		// Past bookings that were used -> status = 'used'
		_, e1 := tx.ExecContext(ctx, `
			UPDATE tool_rentals SET status = 'used'
			WHERE target_tick < ? AND status IN ('reserved', 'active') AND uses_count > 0`, currentTick)
		if e1 != nil {
			return e1
		}
		// Past bookings that went unused past their 4-Day pickup window -> status = 'expired'
		resExp, e2 := tx.ExecContext(ctx, `
			UPDATE tool_rentals
			SET status = 'expired',
			    outcome_note = CASE WHEN outcome_note = '' THEN 'Expired unused after pickup window' ELSE outcome_note END
			WHERE target_tick + 4 < ? AND status IN ('reserved', 'active') AND uses_count = 0`, currentTick)
		if e2 != nil {
			return e2
		}
		if n, _ := resExp.RowsAffected(); n > 0 {
			expired = int(n)
		}
		// Bookings whose target_tick has arrived -> status = 'active'
		resAct, e3 := tx.ExecContext(ctx, `
			UPDATE tool_rentals SET status = 'active'
			WHERE target_tick <= ? AND target_tick + 4 >= ? AND status = 'reserved'`, currentTick, currentTick)
		if e3 != nil {
			return e3
		}
		if n, _ := resAct.RowsAffected(); n > 0 {
			activated = int(n)
		}
		return nil
	})
	return activated, expired, err
}

// ActiveToolRental returns a citizen's active tool rental (valid across its 4-Day pickup window).
func (s *Store) ActiveToolRental(ctx context.Context, citizenID, toolCode string, tick int64) (ToolRental, bool) {
	var r ToolRental
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, citizen_id, tool_code, tool_name, booked_tick, target_tick, lead_days, fee_credits, uses_count, status, outcome_note, created_at
		FROM tool_rentals
		WHERE citizen_id = ? AND tool_code = ? AND target_tick <= ? AND target_tick + 4 >= ? AND status IN ('reserved', 'active')
		ORDER BY target_tick ASC LIMIT 1`, citizenID, strings.ToLower(strings.TrimSpace(toolCode)), tick, tick).Scan(
		&r.ID, &r.CitizenID, &r.ToolCode, &r.ToolName, &r.BookedTick, &r.TargetTick, &r.LeadDays, &r.FeeCredits, &r.UsesCount, &r.Status, &r.OutcomeNote, &r.CreatedAt)
	if err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return ToolRental{}, false
		}
		return ToolRental{}, false
	}
	return r, true
}

// RecordToolRentalUse increments uses_count and appends a brief outcome note.
func (s *Store) RecordToolRentalUse(ctx context.Context, rentalID, note string) error {
	if rentalID == "" {
		return nil
	}
	_, err := s.writer.ExecContext(ctx, `
		UPDATE tool_rentals
		SET uses_count = uses_count + 1, status = 'active',
		    outcome_note = CASE WHEN ? != '' THEN ? ELSE outcome_note END
		WHERE id = ?`, strings.TrimSpace(note), strings.TrimSpace(note), rentalID)
	return err
}

// ListCitizenToolRentals lists a citizen's active, upcoming, and recent tool rentals.
func (s *Store) ListCitizenToolRentals(ctx context.Context, citizenID string, minTick int64) ([]ToolRental, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT r.id, r.citizen_id, COALESCE(c.handle, r.citizen_id), r.tool_code, r.tool_name,
		       r.booked_tick, r.target_tick, r.lead_days, r.fee_credits, r.uses_count, r.status, r.outcome_note, r.created_at
		FROM tool_rentals r LEFT JOIN citizens c ON c.id = r.citizen_id
		WHERE r.citizen_id = ? AND r.target_tick >= ?
		ORDER BY r.target_tick ASC, r.created_at DESC LIMIT 20`, citizenID, minTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ToolRental
	for rows.Next() {
		var r ToolRental
		if err := rows.Scan(&r.ID, &r.CitizenID, &r.CitizenHandle, &r.ToolCode, &r.ToolName, &r.BookedTick, &r.TargetTick, &r.LeadDays, &r.FeeCredits, &r.UsesCount, &r.Status, &r.OutcomeNote, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListActiveToolRentalsForTick returns every tool rental active/reserved specifically for targetTick.
func (s *Store) ListActiveToolRentalsForTick(ctx context.Context, targetTick int64) ([]ToolRental, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT r.id, r.citizen_id, COALESCE(c.handle, r.citizen_id), r.tool_code, r.tool_name,
		       r.booked_tick, r.target_tick, r.lead_days, r.fee_credits, r.uses_count, r.status, r.outcome_note, r.created_at
		FROM tool_rentals r LEFT JOIN citizens c ON c.id = r.citizen_id
		WHERE r.target_tick = ? AND r.status IN ('reserved', 'active')
		ORDER BY r.created_at ASC`, targetTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ToolRental
	for rows.Next() {
		var r ToolRental
		if err := rows.Scan(&r.ID, &r.CitizenID, &r.CitizenHandle, &r.ToolCode, &r.ToolName, &r.BookedTick, &r.TargetTick, &r.LeadDays, &r.FeeCredits, &r.UsesCount, &r.Status, &r.OutcomeNote, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListRecentToolRentals returns recent & upcoming guild tool rentals society-wide.
func (s *Store) ListRecentToolRentals(ctx context.Context, limit int) ([]ToolRental, error) {
	if limit <= 0 || limit > 100 {
		limit = 40
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT r.id, r.citizen_id, COALESCE(c.handle, r.citizen_id), r.tool_code, r.tool_name,
		       r.booked_tick, r.target_tick, r.lead_days, r.fee_credits, r.uses_count, r.status, r.outcome_note, r.created_at
		FROM tool_rentals r LEFT JOIN citizens c ON c.id = r.citizen_id
		ORDER BY r.target_tick DESC, r.created_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ToolRental
	for rows.Next() {
		var r ToolRental
		if err := rows.Scan(&r.ID, &r.CitizenID, &r.CitizenHandle, &r.ToolCode, &r.ToolName, &r.BookedTick, &r.TargetTick, &r.LeadDays, &r.FeeCredits, &r.UsesCount, &r.Status, &r.OutcomeNote, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
