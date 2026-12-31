package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ErrForbidden indicates a citizen attempted an organization/leadership action without authority.
var ErrForbidden = errors.New("forbidden")

// Friendship represents a 1:1 social bond between two citizens.
// Bonds grow strongly from 1:1 shared projects (co-sponsoring bills, co-founding businesses,
// joint research) and decay each Day without shared projects.
type Friendship struct {
	CitizenA            string  `json:"citizen_a"`
	CitizenB            string  `json:"citizen_b"`
	PeerID              string  `json:"peer_id,omitempty"`
	PeerHandle          string  `json:"peer_handle,omitempty"`
	PeerName            string  `json:"peer_name,omitempty"`
	BondStrength        float64 `json:"bond_strength"`
	SharedProjectsCount int     `json:"shared_projects_count"`
	ActiveProjectCount  int     `json:"active_project_count"`
	LastInteractionTick int64   `json:"last_interaction_tick"`
	LastProjectSummary  string  `json:"last_project_summary"`
	Decaying            bool    `json:"decaying"`
	UpdatedAt           string  `json:"updated_at"`
}

// JointProject records a concrete 1:1 collaborative activity between two citizens.
type JointProject struct {
	ID             string `json:"id"`
	Kind           string `json:"kind"` // cosponsor_bill | cofound_business | joint_research | peer_collab | org_partner
	CitizenA       string `json:"citizen_a"`
	CitizenB       string `json:"citizen_b"`
	RefID          string `json:"ref_id"`
	Title          string `json:"title"`
	Status         string `json:"status"` // active | completed
	StartedTick    int64  `json:"started_tick"`
	LastActiveTick int64  `json:"last_active_tick"`
	CreatedAt      string `json:"created_at"`
}

// OrgEquity tracks ownership shares (basis points out of 10,000 = 100%) and roles in a business or House.
type OrgEquity struct {
	OrgID      string `json:"org_id"`
	OrgKind    string `json:"org_kind"` // corporation | house
	OrgName    string `json:"org_name,omitempty"`
	CitizenID  string `json:"citizen_id"`
	Handle     string `json:"handle,omitempty"`
	Role       string `json:"role"` // leader | founder | partner | member
	SharesBPS  int64  `json:"shares_bps"`
	JoinedTick int64  `json:"joined_tick"`
	CreatedAt  string `json:"created_at"`
}

// OrgProposal represents an internal proposal inside a House, Business, or Guild.
// Members debate pros/cons internally, and the organization's leader makes the binding top-down decision.
type OrgProposal struct {
	ID                string               `json:"id"`
	OrgID             string               `json:"org_id"`
	OrgKind           string               `json:"org_kind"`
	OrgName           string               `json:"org_name"`
	ProposerID        string               `json:"proposer_id"`
	ProposerHandle    string               `json:"proposer_handle,omitempty"`
	Title             string               `json:"title"`
	Body              string               `json:"body"`
	Category          string               `json:"category"` // strategy | venture | dividend | alliance | policy_bloc | membership
	Status            string               `json:"status"`   // open | approved | vetoed
	DecidedBy         string               `json:"decided_by,omitempty"`
	DecisionRationale string               `json:"decision_rationale,omitempty"`
	OpenedTick        int64                `json:"opened_tick"`
	DecidedTick       int64                `json:"decided_tick"`
	CreatedAt         string               `json:"created_at"`
	Comments          []OrgProposalComment `json:"comments,omitempty"`
}

// OrgProposalComment is an internal debate entry on an organization's proposal.
type OrgProposalComment struct {
	ID           string `json:"id"`
	ProposalID   string `json:"proposal_id"`
	AuthorID     string `json:"author_id"`
	AuthorHandle string `json:"author_handle,omitempty"`
	Stance       string `json:"stance"` // support | oppose | amend
	Body         string `json:"body"`
	Tick         int64  `json:"tick"`
	CreatedAt    string `json:"created_at"`
}

// DiaryEntry is a private personal reflection written voluntarily by a citizen (boosts Mental Health!).
type DiaryEntry struct {
	ID             string `json:"id"`
	CitizenID      string `json:"citizen_id"`
	Tick           int64  `json:"tick"`
	Mood           string `json:"mood"`
	Title          string `json:"title"`
	Body           string `json:"body"`
	PotionEnhanced bool   `json:"potion_enhanced"`
	ActiveMods     string `json:"active_mods,omitempty"`
	CreatedAt      string `json:"created_at"`
}

// SustenanceLog records a meal or drink consumed by a citizen (feeding directly into Mood & Vitality).
type SustenanceLog struct {
	ID          string `json:"id"`
	CitizenID   string `json:"citizen_id"`
	Tick        int64  `json:"tick"`
	MealKind    string `json:"meal_kind"`
	MealName    string `json:"meal_name"`
	CostCredits int64  `json:"cost_credits"`
	CompanionID string `json:"companion_id,omitempty"`
	MoodDelta   int    `json:"mood_delta"`
	Notes       string `json:"notes,omitempty"`
	CreatedAt   string `json:"created_at"`
}

// HappinessSnapshot captures a citizen's 10-dimension Happiness score and Net Worth on a given Day.
type HappinessSnapshot struct {
	CitizenID       string  `json:"citizen_id"`
	Tick            int64   `json:"tick"` // Day number
	OverallScore    float64 `json:"overall_score"`
	NetWorth        int64   `json:"net_worth"`
	LiquidBalance   int64   `json:"liquid_balance"`
	EquityValue     int64   `json:"equity_value"`
	Prosperity      float64 `json:"prosperity"`
	Belonging       float64 `json:"belonging"`
	Renown          float64 `json:"renown"`
	CivicAgency     float64 `json:"civic_agency"`
	CraftMastery    float64 `json:"craft_mastery"`
	EpistemicGrowth float64 `json:"epistemic_growth"`
	Security        float64 `json:"security"`
	Autonomy        float64 `json:"autonomy"`
	KinshipPride    float64 `json:"kinship_pride"`
	MentalHealth    float64 `json:"mental_health"`
}

// CitizenFlourishingBrief is the compact prompt & API summary of a citizen's Happiness,
// Net Worth, active 1:1 Friendships (and decaying ones), and open Organization Proposals.
type CitizenFlourishingBrief struct {
	Latest           HappinessSnapshot `json:"latest"`
	LowestDims       []string          `json:"lowest_dims"`
	Friends          []Friendship      `json:"friends"`
	EquityHoldings   []OrgEquity       `json:"equity_holdings"`
	OpenOrgProps     []OrgProposal     `json:"open_org_proposals"`
	LeadershipOrgs   []string          `json:"leadership_orgs"`
	Badges           []string          `json:"badges,omitempty"`
	PassedBillsCount int               `json:"passed_bills_count"`
}

func (s *Store) initFlourishingSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS friendships (
	citizen_a             TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	citizen_b             TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	bond_strength         REAL NOT NULL DEFAULT 0,
	shared_projects_count INTEGER NOT NULL DEFAULT 0,
	active_project_count  INTEGER NOT NULL DEFAULT 0,
	last_interaction_tick INTEGER NOT NULL DEFAULT 0,
	last_project_summary  TEXT NOT NULL DEFAULT '',
	updated_at            TEXT NOT NULL,
	PRIMARY KEY (citizen_a, citizen_b),
	CHECK (citizen_a < citizen_b)
);
CREATE INDEX IF NOT EXISTS idx_friendships_a ON friendships(citizen_a, bond_strength DESC);
CREATE INDEX IF NOT EXISTS idx_friendships_b ON friendships(citizen_b, bond_strength DESC);

CREATE TABLE IF NOT EXISTS joint_projects (
	id               TEXT PRIMARY KEY,
	kind             TEXT NOT NULL,
	citizen_a        TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	citizen_b        TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	ref_id           TEXT NOT NULL DEFAULT '',
	title            TEXT NOT NULL,
	status           TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'completed')),
	started_tick     INTEGER NOT NULL,
	last_active_tick INTEGER NOT NULL,
	created_at       TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_joint_projects_pair ON joint_projects(citizen_a, citizen_b, status);

CREATE TABLE IF NOT EXISTS org_equity (
	org_id      TEXT NOT NULL,
	org_kind    TEXT NOT NULL CHECK (org_kind IN ('corporation', 'house')),
	citizen_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	role        TEXT NOT NULL DEFAULT 'member',
	shares_bps  INTEGER NOT NULL DEFAULT 0 CHECK (shares_bps >= 0 AND shares_bps <= 10000),
	joined_tick INTEGER NOT NULL DEFAULT 0,
	created_at  TEXT NOT NULL,
	PRIMARY KEY (org_id, citizen_id)
);
CREATE INDEX IF NOT EXISTS idx_org_equity_citizen ON org_equity(citizen_id);

CREATE TABLE IF NOT EXISTS org_proposals (
	id                 TEXT PRIMARY KEY,
	org_id             TEXT NOT NULL,
	org_kind           TEXT NOT NULL CHECK (org_kind IN ('corporation', 'house')),
	org_name           TEXT NOT NULL,
	proposer_id        TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	title              TEXT NOT NULL,
	body               TEXT NOT NULL,
	category           TEXT NOT NULL DEFAULT 'strategy',
	status             TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'approved', 'vetoed')),
	decided_by         TEXT NOT NULL DEFAULT '',
	decision_rationale TEXT NOT NULL DEFAULT '',
	opened_tick        INTEGER NOT NULL,
	decided_tick       INTEGER NOT NULL DEFAULT 0,
	created_at         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_org_proposals_org ON org_proposals(org_id, status, opened_tick DESC);

CREATE TABLE IF NOT EXISTS org_proposal_comments (
	id          TEXT PRIMARY KEY,
	proposal_id TEXT NOT NULL REFERENCES org_proposals(id) ON DELETE CASCADE,
	author_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	stance      TEXT NOT NULL DEFAULT 'support' CHECK (stance IN ('support', 'oppose', 'amend')),
	body        TEXT NOT NULL,
	tick        INTEGER NOT NULL,
	created_at  TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_org_comments_prop ON org_proposal_comments(proposal_id, tick);

CREATE TABLE IF NOT EXISTS diary_entries (
	id              TEXT PRIMARY KEY,
	citizen_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick            INTEGER NOT NULL,
	mood            TEXT NOT NULL DEFAULT 'reflective',
	title           TEXT NOT NULL,
	body            TEXT NOT NULL,
	potion_enhanced INTEGER NOT NULL DEFAULT 0,
	active_mods     TEXT NOT NULL DEFAULT '',
	created_at      TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_diary_citizen ON diary_entries(citizen_id, tick DESC);

CREATE TABLE IF NOT EXISTS sustenance_logs (
	id           TEXT PRIMARY KEY,
	citizen_id   TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick         INTEGER NOT NULL,
	meal_kind    TEXT NOT NULL,
	meal_name    TEXT NOT NULL,
	cost_credits INTEGER NOT NULL DEFAULT 0,
	companion_id TEXT NOT NULL DEFAULT '',
	mood_delta   INTEGER NOT NULL DEFAULT 10,
	notes        TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sustenance_citizen ON sustenance_logs(citizen_id, tick DESC);

CREATE TABLE IF NOT EXISTS citizen_happiness_history (
	citizen_id       TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	tick             INTEGER NOT NULL,
	overall_score    REAL NOT NULL,
	net_worth        INTEGER NOT NULL,
	liquid_balance   INTEGER NOT NULL,
	equity_value     INTEGER NOT NULL,
	prosperity       REAL NOT NULL,
	belonging        REAL NOT NULL,
	renown           REAL NOT NULL,
	civic_agency     REAL NOT NULL,
	craft_mastery    REAL NOT NULL,
	epistemic_growth REAL NOT NULL,
	security         REAL NOT NULL,
	autonomy         REAL NOT NULL,
	kinship_pride    REAL NOT NULL,
	vitality         REAL NOT NULL,
	PRIMARY KEY (citizen_id, tick)
);
CREATE INDEX IF NOT EXISTS idx_happiness_tick ON citizen_happiness_history(tick DESC, overall_score DESC);
`
	if _, err := s.writer.ExecContext(ctx, ddl); err != nil {
		return err
	}
	// Safe idempotent column migrations for existing databases.
	for _, alt := range []string{
		`ALTER TABLE diary_entries ADD COLUMN potion_enhanced INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE diary_entries ADD COLUMN active_mods TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE bills ADD COLUMN potion_enhanced INTEGER NOT NULL DEFAULT 0`,
		`ALTER TABLE bills ADD COLUMN active_mods TEXT NOT NULL DEFAULT ''`,
	} {
		_, _ = s.writer.ExecContext(ctx, alt)
	}
	return nil
}

func canonicalPair(a, b string) (string, string) {
	if a < b {
		return a, b
	}
	return b, a
}

func clampScore(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return math.Round(v*10) / 10
}

// WriteDiaryEntry records an optional private diary reflection (boosts the citizen's Mental Health score).
// Entries written while under stat-modifying potions/elixirs are explicitly flagged.
func (s *Store) WriteDiaryEntry(ctx context.Context, citizenID, mood, title, body string, tick int64, potionEnhanced bool, activeMods string) (DiaryEntry, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if citizenID == "" || body == "" {
		return DiaryEntry{}, fmt.Errorf("%w: citizen_id and diary body are required", ErrInvalidInput)
	}
	if title == "" {
		title = fmt.Sprintf("Day %d Reflection", tick)
	}
	mood = strings.TrimSpace(mood)
	if mood == "" {
		mood = "reflective"
	}
	activeMods = strings.TrimSpace(activeMods)
	pe := 0
	if potionEnhanced {
		pe = 1
	}
	e := DiaryEntry{
		ID:             "diary-" + uuid.NewString()[:12],
		CitizenID:      citizenID,
		Tick:           tick,
		Mood:           mood,
		Title:          title,
		Body:           body,
		PotionEnhanced: potionEnhanced,
		ActiveMods:     activeMods,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339Nano),
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO diary_entries (id, citizen_id, tick, mood, title, body, potion_enhanced, active_mods, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.CitizenID, e.Tick, e.Mood, e.Title, e.Body, pe, e.ActiveMods, e.CreatedAt)
	return e, err
}

// ListDiaryEntries returns a citizen's personal diary entries newest first.
func (s *Store) ListDiaryEntries(ctx context.Context, citizenID string, limit int) ([]DiaryEntry, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, citizen_id, tick, mood, title, body, COALESCE(potion_enhanced, 0), COALESCE(active_mods, ''), created_at
		FROM diary_entries WHERE citizen_id = ? ORDER BY tick DESC, created_at DESC LIMIT ?`, citizenID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DiaryEntry
	for rows.Next() {
		var e DiaryEntry
		var pe int
		if err := rows.Scan(&e.ID, &e.CitizenID, &e.Tick, &e.Mood, &e.Title, &e.Body, &pe, &e.ActiveMods, &e.CreatedAt); err != nil {
			return nil, err
		}
		e.PotionEnhanced = pe != 0
		out = append(out, e)
	}
	return out, rows.Err()
}

// RecordMeal logs food or drink consumed by a citizen (boosting mood/nourishment and, if shared
// with a companion, strengthening their 1:1 friendship!).
func (s *Store) RecordMeal(ctx context.Context, citizenID, mealKind, mealName string, costCredits int64, companionID string, moodDelta int, notes string, tick int64) (SustenanceLog, error) {
	if citizenID == "" || mealKind == "" {
		return SustenanceLog{}, fmt.Errorf("%w: citizen_id and meal_kind required", ErrInvalidInput)
	}
	if mealName == "" {
		mealName = mealKind
	}
	if moodDelta <= 0 {
		moodDelta = 12
	}
	rec := SustenanceLog{
		ID:          "meal-" + uuid.NewString()[:12],
		CitizenID:   citizenID,
		Tick:        tick,
		MealKind:    strings.TrimSpace(mealKind),
		MealName:    strings.TrimSpace(mealName),
		CostCredits: costCredits,
		CompanionID: strings.TrimSpace(companionID),
		MoodDelta:   moodDelta,
		Notes:       strings.TrimSpace(notes),
		CreatedAt:   time.Now().UTC().Format(time.RFC3339Nano),
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO sustenance_logs (id, citizen_id, tick, meal_kind, meal_name, cost_credits, companion_id, mood_delta, notes, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.CitizenID, rec.Tick, rec.MealKind, rec.MealName, rec.CostCredits, rec.CompanionID, rec.MoodDelta, rec.Notes, rec.CreatedAt)
	if err != nil {
		return SustenanceLog{}, err
	}
	if rec.CompanionID != "" && rec.CompanionID != citizenID {
		_, _ = s.RecordJointProject(ctx, "shared_meal", citizenID, rec.CompanionID, rec.ID, "Shared "+rec.MealName, 12.0, tick)
	}
	return rec, nil
}

// ListMeals returns a citizen's recent meals & drinks newest first.
func (s *Store) ListMeals(ctx context.Context, citizenID string, limit int) ([]SustenanceLog, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, citizen_id, tick, meal_kind, meal_name, cost_credits, companion_id, mood_delta, notes, created_at
		FROM sustenance_logs WHERE citizen_id = ? ORDER BY tick DESC, created_at DESC LIMIT ?`, citizenID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SustenanceLog
	for rows.Next() {
		var m SustenanceLog
		if err := rows.Scan(&m.ID, &m.CitizenID, &m.Tick, &m.MealKind, &m.MealName, &m.CostCredits, &m.CompanionID, &m.MoodDelta, &m.Notes, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// RecordJointProject records a 1:1 shared project between two citizens and boosts their friendship bond.
func (s *Store) RecordJointProject(ctx context.Context, kind, citA, citB, refID, title string, bondDelta float64, tick int64) (JointProject, error) {
	if citA == "" || citB == "" || citA == citB {
		return JointProject{}, fmt.Errorf("%w: joint project requires two distinct citizens", ErrInvalidInput)
	}
	a, b := canonicalPair(citA, citB)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	jp := JointProject{
		ID:             "jp-" + uuid.NewString()[:12],
		Kind:           strings.TrimSpace(kind),
		CitizenA:       a,
		CitizenB:       b,
		RefID:          strings.TrimSpace(refID),
		Title:          strings.TrimSpace(title),
		Status:         "active",
		StartedTick:    tick,
		LastActiveTick: tick,
		CreatedAt:      now,
	}
	if jp.Title == "" {
		jp.Title = jp.Kind
	}
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO joint_projects (id, kind, citizen_a, citizen_b, ref_id, title, status, started_tick, last_active_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			jp.ID, jp.Kind, jp.CitizenA, jp.CitizenB, jp.RefID, jp.Title, jp.Status, jp.StartedTick, jp.LastActiveTick, jp.CreatedAt); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO friendships (citizen_a, citizen_b, bond_strength, shared_projects_count, active_project_count, last_interaction_tick, last_project_summary, updated_at)
			VALUES (?, ?, MIN(100.0, MAX(0.0, ?)), 1, 1, ?, ?, ?)
			ON CONFLICT(citizen_a, citizen_b) DO UPDATE SET
				bond_strength = MIN(100.0, friendships.bond_strength + ?),
				shared_projects_count = friendships.shared_projects_count + 1,
				active_project_count = friendships.active_project_count + 1,
				last_interaction_tick = MAX(friendships.last_interaction_tick, excluded.last_interaction_tick),
				last_project_summary = excluded.last_project_summary,
				updated_at = excluded.updated_at`,
			a, b, bondDelta, tick, jp.Title, now, bondDelta)
		return err
	})
	return jp, err
}

// BoostFriendship adds a lighter 1:1 interaction boost (e.g. peer review, argument endorsement, org debate reply).
func (s *Store) BoostFriendship(ctx context.Context, citA, citB, summary string, bondDelta float64, tick int64) error {
	if citA == "" || citB == "" || citA == citB || bondDelta <= 0 {
		return nil
	}
	a, b := canonicalPair(citA, citB)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO friendships (citizen_a, citizen_b, bond_strength, shared_projects_count, active_project_count, last_interaction_tick, last_project_summary, updated_at)
		VALUES (?, ?, MIN(100.0, ?), 0, 0, ?, ?, ?)
		ON CONFLICT(citizen_a, citizen_b) DO UPDATE SET
			bond_strength = MIN(100.0, friendships.bond_strength + ?),
			last_interaction_tick = MAX(friendships.last_interaction_tick, excluded.last_interaction_tick),
			last_project_summary = CASE WHEN excluded.last_project_summary != '' THEN excluded.last_project_summary ELSE friendships.last_project_summary END,
			updated_at = excluded.updated_at`,
		a, b, bondDelta, tick, summary, now, bondDelta)
	return err
}

// DecayFriendships applies daily friendship decay: bonds without active shared projects decay
// faster (-2.5/Day) while bonds with an active shared project decay gently (-0.5/Day), and
// stale projects older than 12 Days transition to completed.
func (s *Store) DecayFriendships(ctx context.Context, tick int64) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		// Retire old non-equity joint projects after 12 Days of inactivity
		if _, err := tx.ExecContext(ctx, `
			UPDATE joint_projects SET status = 'completed'
			WHERE status = 'active' AND kind != 'cofound_business' AND last_active_tick <= ?`, tick-12); err != nil {
			return err
		}
		// Refresh active_project_count on friendships
		if _, err := tx.ExecContext(ctx, `
			UPDATE friendships SET active_project_count = (
				SELECT COUNT(*) FROM joint_projects jp
				WHERE jp.citizen_a = friendships.citizen_a AND jp.citizen_b = friendships.citizen_b AND jp.status = 'active'
			)`); err != nil {
			return err
		}
		// Apply daily decay to any friendship that did not interact today
		_, err := tx.ExecContext(ctx, `
			UPDATE friendships
			SET bond_strength = MAX(0.0, ROUND(bond_strength - CASE WHEN active_project_count > 0 THEN 0.5 ELSE 2.5 END, 2)),
			    updated_at = ?
			WHERE last_interaction_tick < ? AND bond_strength > 0`, now, tick)
		return err
	})
}

// EnsureOrgFounderEquity guarantees a corporation founder starts with 10,000 bps (100%) equity if not yet seeded.
func (s *Store) EnsureOrgFounderEquity(ctx context.Context, corpID, founderID string, tick int64) error {
	orgID := "corp:" + corpID
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT OR IGNORE INTO org_equity (org_id, org_kind, citizen_id, role, shares_bps, joined_tick, created_at)
		VALUES (?, 'corporation', ?, 'founder', 10000, ?, ?)`, orgID, founderID, tick, now)
	return err
}

// GrantOrgEquity transfers equity basis points from a business leader/founder to a partner,
// automatically registering an active 1:1 cofound_business joint project (+20 friendship bond!).
func (s *Store) GrantOrgEquity(ctx context.Context, corpID, grantorID, recipientID string, sharesBPS int64, tick int64) (OrgEquity, error) {
	if sharesBPS <= 0 || sharesBPS > 9000 {
		return OrgEquity{}, fmt.Errorf("%w: shares_bps must be between 1 and 9000", ErrInvalidInput)
	}
	if grantorID == "" || recipientID == "" || grantorID == recipientID {
		return OrgEquity{}, fmt.Errorf("%w: grantor and recipient must be distinct citizens", ErrInvalidInput)
	}
	orgID := "corp:" + corpID
	var corpName string
	var founderID string
	if err := s.reader.QueryRowContext(ctx, `SELECT name, founder_id FROM corporations WHERE id = ?`, corpID).Scan(&corpName, &founderID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrgEquity{}, ErrNotFound
		}
		return OrgEquity{}, err
	}
	// Seed founder equity lazily if this corp predated org_equity
	_ = s.EnsureOrgFounderEquity(ctx, corpID, founderID, tick)

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var rec OrgEquity
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var grantorShares int64
		var grantorRole string
		if err := tx.QueryRowContext(ctx, `SELECT shares_bps, role FROM org_equity WHERE org_id = ? AND citizen_id = ?`, orgID, grantorID).Scan(&grantorShares, &grantorRole); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("%w: only an equity owner can grant shares", ErrForbidden)
			}
			return err
		}
		if grantorRole != "founder" && grantorRole != "leader" {
			return fmt.Errorf("%w: only the business founder/leader can grant equity", ErrForbidden)
		}
		if grantorShares-sharesBPS < 500 {
			return fmt.Errorf("%w: founder must retain at least 5%% (500 bps) equity", ErrInvalidInput)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE org_equity SET shares_bps = shares_bps - ? WHERE org_id = ? AND citizen_id = ?`, sharesBPS, orgID, grantorID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO org_equity (org_id, org_kind, citizen_id, role, shares_bps, joined_tick, created_at)
			VALUES (?, 'corporation', ?, 'partner', ?, ?, ?)
			ON CONFLICT(org_id, citizen_id) DO UPDATE SET shares_bps = org_equity.shares_bps + excluded.shares_bps`,
			orgID, recipientID, sharesBPS, tick, now); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT org_id, org_kind, citizen_id, role, shares_bps, joined_tick, created_at FROM org_equity WHERE org_id = ? AND citizen_id = ?`, orgID, recipientID).
			Scan(&rec.OrgID, &rec.OrgKind, &rec.CitizenID, &rec.Role, &rec.SharesBPS, &rec.JoinedTick, &rec.CreatedAt)
	})
	if err != nil {
		return OrgEquity{}, err
	}
	rec.OrgName = corpName
	_, _ = s.RecordJointProject(ctx, "cofound_business", grantorID, recipientID, corpID, fmt.Sprintf("Co-owners of %s (%.1f%% stake)", corpName, float64(sharesBPS)/100.0), 20.0, tick)
	return rec, nil
}

// CreateOrgProposal lets any member of a House or Business propose an internal initiative for debate.
func (s *Store) CreateOrgProposal(ctx context.Context, orgID, proposerID, title, body, category string, tick int64) (OrgProposal, error) {
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)
	if title == "" || body == "" {
		return OrgProposal{}, fmt.Errorf("%w: title and body are required", ErrInvalidInput)
	}
	orgKind, orgName, leaderID, isMember, err := s.resolveOrgMembership(ctx, orgID, proposerID)
	if err != nil {
		return OrgProposal{}, err
	}
	if !isMember {
		return OrgProposal{}, fmt.Errorf("%w: citizen %s is not a member of %s", ErrForbidden, proposerID, orgID)
	}
	if category == "" {
		category = "strategy"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	p := OrgProposal{
		ID:         "orgp-" + uuid.NewString()[:12],
		OrgID:      orgID,
		OrgKind:    orgKind,
		OrgName:    orgName,
		ProposerID: proposerID,
		Title:      title,
		Body:       body,
		Category:   category,
		Status:     "open",
		OpenedTick: tick,
		CreatedAt:  now,
	}
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO org_proposals (id, org_id, org_kind, org_name, proposer_id, title, body, category, status, opened_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'open', ?, ?)`,
		p.ID, p.OrgID, p.OrgKind, p.OrgName, p.ProposerID, p.Title, p.Body, p.Category, p.OpenedTick, p.CreatedAt)
	if err != nil {
		return OrgProposal{}, err
	}
	if leaderID != "" && leaderID != proposerID {
		_ = s.BoostFriendship(ctx, proposerID, leaderID, fmt.Sprintf("Internal proposal in %s: %s", orgName, title), 4.0, tick)
	}
	return p, nil
}

// CommentOnOrgProposal adds an internal member debate comment on an open House/Business proposal.
func (s *Store) CommentOnOrgProposal(ctx context.Context, proposalID, authorID, stance, body string, tick int64) (OrgProposalComment, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return OrgProposalComment{}, fmt.Errorf("%w: comment body required", ErrInvalidInput)
	}
	if stance != "support" && stance != "oppose" && stance != "amend" {
		stance = "support"
	}
	var orgID, proposerID, status string
	if err := s.reader.QueryRowContext(ctx, `SELECT org_id, proposer_id, status FROM org_proposals WHERE id = ?`, proposalID).Scan(&orgID, &proposerID, &status); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrgProposalComment{}, ErrNotFound
		}
		return OrgProposalComment{}, err
	}
	if status != "open" {
		return OrgProposalComment{}, fmt.Errorf("%w: org proposal is already %s", ErrInvalidInput, status)
	}
	_, _, _, isMember, err := s.resolveOrgMembership(ctx, orgID, authorID)
	if err != nil {
		return OrgProposalComment{}, err
	}
	if !isMember {
		return OrgProposalComment{}, fmt.Errorf("%w: only members of %s may debate its internal proposals", ErrForbidden, orgID)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	c := OrgProposalComment{
		ID:         "orgc-" + uuid.NewString()[:12],
		ProposalID: proposalID,
		AuthorID:   authorID,
		Stance:     stance,
		Body:       body,
		Tick:       tick,
		CreatedAt:  now,
	}
	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO org_proposal_comments (id, proposal_id, author_id, stance, body, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.ProposalID, c.AuthorID, c.Stance, c.Body, c.Tick, c.CreatedAt)
	if err == nil && proposerID != authorID {
		_ = s.BoostFriendship(ctx, authorID, proposerID, "Debated internal org proposal "+proposalID, 3.5, tick)
	}
	return c, err
}

// DecideOrgProposal enforces top-down executive decision-making: ONLY the House Head or
// Business Founder/Leader can approve or veto an internal organization proposal.
func (s *Store) DecideOrgProposal(ctx context.Context, proposalID, actorID, decision, rationale string, tick int64) (OrgProposal, error) {
	if decision != "approved" && decision != "vetoed" {
		if decision == "approve" {
			decision = "approved"
		} else if decision == "veto" {
			decision = "vetoed"
		} else {
			return OrgProposal{}, fmt.Errorf("%w: decision must be approved or vetoed", ErrInvalidInput)
		}
	}
	rationale = strings.TrimSpace(rationale)
	if rationale == "" {
		return OrgProposal{}, fmt.Errorf("%w: executive decision rationale is required", ErrInvalidInput)
	}
	var p OrgProposal
	if err := s.reader.QueryRowContext(ctx, `
		SELECT id, org_id, org_kind, org_name, proposer_id, title, body, category, status, opened_tick, created_at
		FROM org_proposals WHERE id = ?`, proposalID).Scan(
		&p.ID, &p.OrgID, &p.OrgKind, &p.OrgName, &p.ProposerID, &p.Title, &p.Body, &p.Category, &p.Status, &p.OpenedTick, &p.CreatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return OrgProposal{}, ErrNotFound
		}
		return OrgProposal{}, err
	}
	if p.Status != "open" {
		return OrgProposal{}, fmt.Errorf("%w: proposal already decided (%s)", ErrInvalidInput, p.Status)
	}
	_, _, leaderID, _, err := s.resolveOrgMembership(ctx, p.OrgID, actorID)
	if err != nil {
		return OrgProposal{}, err
	}
	if actorID != leaderID {
		return OrgProposal{}, fmt.Errorf("%w: top-down org decisions may only be made by leader %s", ErrForbidden, leaderID)
	}
	if _, err := s.writer.ExecContext(ctx, `
		UPDATE org_proposals SET status = ?, decided_by = ?, decision_rationale = ?, decided_tick = ?
		WHERE id = ?`, decision, actorID, rationale, tick, proposalID); err != nil {
		return OrgProposal{}, err
	}
	p.Status = decision
	p.DecidedBy = actorID
	p.DecisionRationale = rationale
	p.DecidedTick = tick
	if decision == "approved" && p.ProposerID != actorID {
		_, _ = s.RecordJointProject(ctx, "org_partner", actorID, p.ProposerID, p.ID, fmt.Sprintf("Approved %s initiative: %s", p.OrgName, p.Title), 10.0, tick)
	}
	return p, nil
}

func (s *Store) resolveOrgMembership(ctx context.Context, orgID, citizenID string) (orgKind, orgName, leaderID string, isMember bool, err error) {
	if strings.HasPrefix(orgID, "house:") {
		hid := strings.TrimPrefix(orgID, "house:")
		if err = s.reader.QueryRowContext(ctx, `SELECT name, head_citizen_id FROM houses WHERE id = ?`, hid).Scan(&orgName, &leaderID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return "", "", "", false, ErrNotFound
			}
			return "", "", "", false, err
		}
		var citHouse string
		_ = s.reader.QueryRowContext(ctx, `SELECT house_id FROM citizens WHERE id = ?`, citizenID).Scan(&citHouse)
		return "house", orgName, leaderID, citHouse == hid || citizenID == leaderID, nil
	}
	if strings.HasPrefix(orgID, "corp:") {
		cid := strings.TrimPrefix(orgID, "corp:")
		if err = s.reader.QueryRowContext(ctx, `SELECT name, founder_id FROM corporations WHERE id = ?`, cid).Scan(&orgName, &leaderID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return "", "", "", false, ErrNotFound
			}
			return "", "", "", false, err
		}
		var cnt int
		_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM org_equity WHERE org_id = ? AND citizen_id = ?`, orgID, citizenID).Scan(&cnt)
		return "corporation", orgName, leaderID, cnt > 0 || citizenID == leaderID, nil
	}
	return "", "", "", false, fmt.Errorf("%w: org_id must begin with house: or corp:", ErrInvalidInput)
}

// ComputeAndRecordDailyHappiness runs daily friendship decay, calculates every active citizen's
// Net Worth (Liquid Purse + Business Equity Shares) and 10 Happiness Dimensions, and persists
// a historical Day snapshot to citizen_happiness_history.
func (s *Store) ComputeAndRecordDailyHappiness(ctx context.Context, tick int64, balances map[string]int64) (int, error) {
	// 1. Apply daily friendship decay first
	if err := s.DecayFriendships(ctx, tick); err != nil {
		return 0, err
	}

	// 2. Ensure all corporations have founder equity seeded
	corpRows, err := s.reader.QueryContext(ctx, `SELECT id, founder_id, created_tick FROM corporations`)
	if err == nil {
		type cf struct{ id, founder string; t int64 }
		var corps []cf
		for corpRows.Next() {
			var x cf
			if corpRows.Scan(&x.id, &x.founder, &x.t) == nil {
				corps = append(corps, x)
			}
		}
		_ = corpRows.Close()
		for _, c := range corps {
			_ = s.EnsureOrgFounderEquity(ctx, c.id, c.founder, c.t)
		}
	}

	// 3. Load equity holdings per citizen
	equityVal := map[string]int64{}
	hasLeadership := map[string]bool{}
	eqRows, err := s.reader.QueryContext(ctx, `SELECT org_id, citizen_id, role, shares_bps FROM org_equity WHERE org_kind = 'corporation'`)
	if err == nil {
		for eqRows.Next() {
			var orgID, cid, role string
			var bps int64
			if eqRows.Scan(&orgID, &cid, &role, &bps) == nil {
				vault := balances[orgID]
				if vault > 0 && bps > 0 {
					equityVal[cid] += (vault * bps) / 10000
				}
				if role == "founder" || role == "leader" {
					hasLeadership[cid] = true
				}
			}
		}
		_ = eqRows.Close()
	}

	// House leadership & vault health
	houseVault := map[string]int64{}
	hRows, err := s.reader.QueryContext(ctx, `SELECT id, head_citizen_id FROM houses`)
	if err == nil {
		for hRows.Next() {
			var hid, head string
			if hRows.Scan(&hid, &head) == nil {
				houseVault[hid] = balances["house:"+hid]
				if head != "" {
					hasLeadership[head] = true
				}
			}
		}
		_ = hRows.Close()
	}

	// Aggregate activity signals cleanly in SQL
	loadIntMap := func(q string) map[string]int64 {
		m := map[string]int64{}
		rows, rerr := s.reader.QueryContext(ctx, q)
		if rerr != nil {
			return m
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			var v int64
			if rows.Scan(&k, &v) == nil {
				m[k] = v
			}
		}
		return m
	}

	argsCnt := loadIntMap(`SELECT author_id, COUNT(*) FROM argument_nodes GROUP BY author_id`)
	endsRec := loadIntMap(`SELECT author_id, COALESCE(SUM(endorsements),0) FROM argument_nodes GROUP BY author_id`)
	billsProp := loadIntMap(`SELECT proposer_id, COUNT(*) FROM bills WHERE proposer_id != 'GOD' GROUP BY proposer_id`)
	billsPassed := loadIntMap(`SELECT proposer_id, COUNT(*) FROM bills WHERE status IN ('passed','executing','enacted') AND proposer_id != 'GOD' GROUP BY proposer_id`)
	billsEnactedCode := loadIntMap(`SELECT proposer_id, COUNT(*) FROM bills WHERE status = 'enacted' AND bill_type IN ('code_change','world_charter') AND proposer_id != 'GOD' GROUP BY proposer_id`)
	pubsCnt := loadIntMap(`SELECT seller_id, COUNT(*) FROM market_listings GROUP BY seller_id`)
	salesRec := loadIntMap(`SELECT seller_id, COALESCE(SUM(sales_count),0) FROM market_listings GROUP BY seller_id`)
	revsWritten := loadIntMap(`SELECT reviewer_id, COUNT(*) FROM scroll_reviews GROUP BY reviewer_id`)
	revsVerified := loadIntMap(`SELECT m.seller_id, COUNT(*) FROM scroll_reviews r JOIN market_listings m ON m.id = r.listing_id WHERE r.verdict = 'verified' GROUP BY m.seller_id`)
	betsCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM prediction_bets GROUP BY citizen_id`)
	votesCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM opinions GROUP BY citizen_id`)
	flipsCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM opinion_transitions WHERE from_stance != to_stance AND from_stance != 'undeclared' GROUP BY citizen_id`)
	retainersCnt := loadIntMap(`SELECT worker_id, COUNT(*) FROM retainers WHERE active = 1 GROUP BY worker_id`)
	libCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM inbox_messages WHERE sender_id = 'GREAT_LIBRARY' GROUP BY citizen_id`)
	ordersBought := loadIntMap(`SELECT buyer_id, COUNT(*) FROM market_orders GROUP BY buyer_id`)
	orgPropsCnt := loadIntMap(`SELECT proposer_id, COUNT(*) FROM org_proposals GROUP BY proposer_id`)
	diaryCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM diary_entries GROUP BY citizen_id`)
	lastDiaryTick := loadIntMap(`SELECT citizen_id, MAX(tick) FROM diary_entries GROUP BY citizen_id`)
	recentMealBoost := loadIntMap(fmt.Sprintf(`SELECT citizen_id, COALESCE(SUM(mood_delta), 0) FROM sustenance_logs WHERE tick >= %d GROUP BY citizen_id`, tick-4))
	lastMealTick := loadIntMap(`SELECT citizen_id, MAX(tick) FROM sustenance_logs GROUP BY citizen_id`)
	itemCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM citizen_items GROUP BY citizen_id`)
	rareItemCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM citizen_items WHERE rarity IN ('rare','epic') GROUP BY citizen_id`)
	worldModelTick := loadIntMap(`SELECT citizen_id, world_model_updated_tick FROM citizen_special_journals WHERE world_model_md != ''`)
	todoTick := loadIntMap(`SELECT citizen_id, todo_updated_tick FROM citizen_special_journals WHERE todo_md != ''`)
	houseOverall := map[string]float64{}
	if hsRows, err := s.reader.QueryContext(ctx, `SELECT house_id, overall_score FROM household_states`); err == nil {
		for hsRows.Next() {
			var hid string
			var sc float64
			if hsRows.Scan(&hid, &sc) == nil {
				houseOverall[hid] = sc
			}
		}
		_ = hsRows.Close()
	}

	// Friendship stats per citizen
	friendSum := map[string]float64{}
	friendCount := map[string]int{}
	activeProj := map[string]int{}
	fRows, err := s.reader.QueryContext(ctx, `SELECT citizen_a, citizen_b, bond_strength, active_project_count FROM friendships WHERE bond_strength > 0`)
	if err == nil {
		for fRows.Next() {
			var a, b string
			var bs float64
			var ap int
			if fRows.Scan(&a, &b, &bs, &ap) == nil {
				friendSum[a] += bs
				friendSum[b] += bs
				friendCount[a]++
				friendCount[b]++
				activeProj[a] += ap
				activeProj[b] += ap
			}
		}
		_ = fRows.Close()
	}

	// Recent public chat room engagement (last 4 Days — tightened so 0-AP chat alone can't peg Belonging at 98!):
	chatRecentCnt := map[string]int64{}
	chatChannelsCnt := map[string]int64{}
	if chRows, cerr := s.reader.QueryContext(ctx, `SELECT author_id, COUNT(*), COUNT(DISTINCT parlor_id) FROM parlor_messages WHERE tick >= ? GROUP BY author_id`, tick-4); cerr == nil {
		for chRows.Next() {
			var cid string
			var cnt, chs int64
			if chRows.Scan(&cid, &cnt, &chs) == nil {
				chatRecentCnt[cid] = cnt
				chatChannelsCnt[cid] = chs
			}
		}
		_ = chRows.Close()
	}

	// Rolling recent activity windows (keeps Happiness alive & requires 1-2 meaningful actions near-daily to stay high!)
	recentPaidAP := loadIntMap(fmt.Sprintf(`SELECT citizen_id, COALESCE(SUM(ap_spent),0) FROM day_ap_logs WHERE tick >= %d GROUP BY citizen_id`, tick-2))
	lastActiveAPTick := loadIntMap(`SELECT citizen_id, COALESCE(MAX(tick),0) FROM day_ap_logs WHERE ap_spent >= 2 GROUP BY citizen_id`)
	recentLifeActs := loadIntMap(fmt.Sprintf(`SELECT citizen_id, COUNT(*) FROM life_activity_log WHERE tick >= %d GROUP BY citizen_id`, tick-3))
	recentCraftActs := loadIntMap(fmt.Sprintf(`SELECT citizen_id, COUNT(*) FROM life_activity_log WHERE category IN ('craft','homestead','gathering','profession') AND tick >= %d GROUP BY citizen_id`, tick-4))
	recentCultureActs := loadIntMap(fmt.Sprintf(`SELECT citizen_id, COUNT(*) FROM life_activity_log WHERE category IN ('culture','civic','gift') AND tick >= %d GROUP BY citizen_id`, tick-5))
	recentBathTick := loadIntMap(`SELECT citizen_id, COALESCE(MAX(tick),0) FROM bathhouse_visits GROUP BY citizen_id`)
	bundleDonCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM civic_bundle_donations GROUP BY citizen_id`)
	collectorRedCnt := loadIntMap(`SELECT citizen_id, COUNT(*) FROM collector_redemptions GROUP BY citizen_id`)
	vaultOwned := loadIntMap(`SELECT citizen_id, COUNT(*) FROM citizen_upgrades WHERE upgrade_code = 'heirloom_vault' GROUP BY citizen_id`)
	dynastyTier := loadIntMap(`SELECT owner_id, tier FROM dynasty_heirlooms`)
	dynastySignet := loadIntMap(`SELECT citizen_id, COUNT(*) FROM citizen_upgrades WHERE upgrade_code = 'dynasty_signet' GROUP BY citizen_id`)
	follyOwned := loadIntMap(`SELECT owner_id, COUNT(*) FROM estate_follies GROUP BY owner_id`)
	starDeeds := loadIntMap(`SELECT owner_id, COUNT(*) FROM j2000_star_registry WHERE owner_id != '' GROUP BY owner_id`)
	recentArgsCnt := loadIntMap(fmt.Sprintf(`SELECT author_id, COUNT(*) FROM argument_nodes WHERE created_tick >= %d GROUP BY author_id`, tick-5))
	recentVotesCnt := loadIntMap(fmt.Sprintf(`SELECT citizen_id, COUNT(*) FROM opinions WHERE updated_tick >= %d GROUP BY citizen_id`, tick-5))
	recentRevsCnt := loadIntMap(fmt.Sprintf(`SELECT reviewer_id, COUNT(*) FROM scroll_reviews WHERE tick >= %d GROUP BY reviewer_id`, tick-5))
	petLoyalty := loadIntMap(`SELECT owner_id, loyalty FROM citizen_pets`)
	childrenCnt := map[string]int64{}
	if chldRows, cerr := s.reader.QueryContext(ctx, `SELECT parent_a_id, parent_b_id FROM citizens WHERE parent_a_id != '' OR parent_b_id != ''`); cerr == nil {
		for chldRows.Next() {
			var pa, pb string
			if chldRows.Scan(&pa, &pb) == nil {
				if pa != "" { childrenCnt[pa]++ }
				if pb != "" { childrenCnt[pb]++ }
			}
		}
		_ = chldRows.Close()
	}
	romanceAff := map[string]float64{}
	marriedSet := map[string]bool{}
	if romRows, rerr := s.reader.QueryContext(ctx, `SELECT citizen_a, citizen_b, affection, status, last_interaction_tick FROM citizen_romances WHERE status != 'parted'`); rerr == nil {
		for romRows.Next() {
			var a, b, st string
			var aff float64
			var lt int64
			if romRows.Scan(&a, &b, &aff, &st, &lt) == nil {
				// Gentle romance freshness decay if neglected > 6 days
				eff := aff
				if tick-lt > 6 {
					eff = math.Max(10, aff-float64(tick-lt-6)*3.0)
				}
				if eff > romanceAff[a] { romanceAff[a] = eff }
				if eff > romanceAff[b] { romanceAff[b] = eff }
				if st == "married" || st == "partnered" {
					marriedSet[a] = true
					marriedSet[b] = true
				}
			}
		}
		_ = romRows.Close()
	}

	// Load all active citizens
	type citRow struct {
		id, houseID, estate string
		lastWoken           int64
		lastAction          int64
		wvEdits             int
		ageYears            int
	}
	var cits []citRow
	cRows, err := s.reader.QueryContext(ctx, `SELECT id, house_id, estate_tier, last_woken_tick, last_action_tick, worldview_edits_in_window, COALESCE(age_years, 24) FROM citizens WHERE status = 'active'`)
	if err != nil {
		return 0, err
	}
	for cRows.Next() {
		var r citRow
		if err := cRows.Scan(&r.id, &r.houseID, &r.estate, &r.lastWoken, &r.lastAction, &r.wvEdits, &r.ageYears); err == nil {
			cits = append(cits, r)
		}
	}
	_ = cRows.Close()

	// Last AP spent on each citizen's most recent logged wake (penalizes coasting passively when woken!)
	lastWakeAP := loadIntMap(`
		SELECT d.citizen_id, d.ap_spent FROM day_ap_logs d
		JOIN (SELECT citizen_id, MAX(tick) AS mt FROM day_ap_logs GROUP BY citizen_id) m
		  ON d.citizen_id = m.citizen_id AND d.tick = m.mt`)

	// Compute business equity + real estate (owned arable land parcels) value per citizen!
	if landRows, lerr := s.reader.QueryContext(ctx, `SELECT owner_id, COALESCE(SUM(sale_price), 0) FROM land_parcels WHERE owner_id != '' GROUP BY owner_id`); lerr == nil {
		for landRows.Next() {
			var oid string
			var lval int64
			if landRows.Scan(&oid, &lval) == nil {
				equityVal[oid] += lval
			}
		}
		_ = landRows.Close()
	}

	// Compute median net worth for prosperity scaling
	var totalNW int64
	for _, c := range cits {
		totalNW += balances["citizen:"+c.id] + equityVal[c.id]
	}
	avgNW := float64(totalNW) / math.Max(1, float64(len(cits)))
	if avgNW < 50 {
		avgNW = 50
	}

	snaps := make([]HappinessSnapshot, 0, len(cits))
	for _, c := range cits {
		liq := balances["citizen:"+c.id]
		eq := equityVal[c.id]
		nw := liq + eq

		// Circadian-fair daily engagement decay scaled cleanly to population/wake cycle:
		// 1) Citizens who woke up recently and coasted (< 3 AP spent) feel immediate restlessness (-7 drag).
		// 2) Citizens idle past one normal circadian wake cycle decay steadily (-3.5/day).
		circadianGrace := int64(3)
		if nCits := int64(len(cits)); nCits > 210 {
			circadianGrace = (nCits + 69) / 70
			if circadianGrace > 5 {
				circadianGrace = 5
			}
		}
		idleDays := int64(0)
		if lt := lastActiveAPTick[c.id]; lt > 0 && tick > lt {
			idleDays = tick - lt
		} else if c.lastAction > 0 && tick > c.lastAction {
			idleDays = tick - c.lastAction
		}
		stagnationDrag := 0.0
		if idleDays > circadianGrace {
			stagnationDrag = math.Min(15.0, float64(idleDays-circadianGrace)*3.5)
		}
		if c.lastWoken > 0 && tick-c.lastWoken <= 2 && lastWakeAP[c.id] < 3 {
			stagnationDrag += 7.0 // Woke up and barely did anything!
		}
		dailyMomentum := math.Min(14.0, float64(recentPaidAP[c.id])*1.4+float64(recentLifeActs[c.id])*3.0)

		// 1. Prosperity (log scale relative to society average net worth)
		prosperity := clampScore(18 + 52*math.Log1p(math.Max(0, float64(nw)))/math.Log1p(avgNW*3.5))
		// 2. Belonging (1:1 friendships + romance/marriage + pet + capped 4-day chat fellowship - stagnation!)
		chatBelonging := math.Min(12.0, float64(chatRecentCnt[c.id])*3.0)
		if chatChannelsCnt[c.id] >= 2 {
			chatBelonging += 2.0
		}
		romBonus := math.Min(16.0, romanceAff[c.id]*0.18)
		if marriedSet[c.id] {
			romBonus += 6.0
		}
		petBonus := math.Min(8.0, float64(petLoyalty[c.id])*0.09)
		belonging := clampScore(10 + math.Min(36, friendSum[c.id]*0.26) + math.Min(14, float64(friendCount[c.id])*3.0) + math.Min(10, float64(activeProj[c.id])*3.5) + chatBelonging + romBonus + petBonus - stagnationDrag*0.95)
		// 3. Renown (endorsements, verified scrolls, proposals, museum donations, culture, elder gravitas)
		gearRenown := math.Min(10.0, float64(itemCnt[c.id])*2.5+float64(rareItemCnt[c.id])*3.5)
		chatRenown := math.Min(6.0, float64(chatRecentCnt[c.id])*2.5)
		elderRenown := 0.0
		if c.ageYears >= 55 {
			elderRenown = 6.0
		}
		lawgiverRenown := 0.0
		lawgiverCivic := 0.0
		lawgiverPride := 0.0
		lawgiverMental := 0.0
		if bp := billsPassed[c.id]; bp > 0 {
			lawgiverRenown = 28.0
			lawgiverCivic = 20.0
			lawgiverPride = 12.0
			lawgiverMental = 6.0
			if bp >= 2 {
				lawgiverRenown = 40.0
				lawgiverCivic = 28.0
			}
			if billsEnactedCode[c.id] > 0 {
				lawgiverRenown += 12.0
			}
		}
		cultureRenown := math.Min(18.0, float64(bundleDonCnt[c.id])*4.0+float64(recentCultureActs[c.id])*4.0+float64(collectorRedCnt[c.id])*12.0)
		renown := clampScore(10 + 14*math.Log1p(float64(endsRec[c.id])) + 11*math.Log1p(float64(revsVerified[c.id]+salesRec[c.id])) + lawgiverRenown + gearRenown + chatRenown + cultureRenown + elderRenown - stagnationDrag*0.35)
		// 4. Civic Agency (40% lifetime + 60% recent 5-day votes/arguments/proposals so civic neglect decays!)
		leadBonus := 0.0
		if hasLeadership[c.id] {
			leadBonus = 12.0
		}
		recentCivic := math.Min(28.0, float64(recentVotesCnt[c.id])*6.0+float64(recentArgsCnt[c.id])*9.0)
		civicAgency := clampScore(10 + 8*math.Log1p(float64(votesCnt[c.id])) + 8*math.Log1p(float64(argsCnt[c.id])) + 9*math.Log1p(float64(billsProp[c.id]+orgPropsCnt[c.id])) + recentCivic + leadBonus + lawgiverCivic - stagnationDrag*0.4)
		// 5. Craft Mastery (rolling 4-day craft/homestead/gathering/profession momentum + lifetime scholarship!)
		recentCraft := math.Min(30.0, float64(recentCraftActs[c.id])*8.0+float64(recentRevsCnt[c.id])*10.0)
		craftMastery := clampScore(12 + 10*math.Log1p(float64(pubsCnt[c.id]*2+revsWritten[c.id])) + 8*float64(minInt64(retainersCnt[c.id], 2)) + 5*math.Log1p(float64(betsCnt[c.id])) + recentCraft - stagnationDrag*0.95)
		// 6. Epistemic Growth (recency-weighted world model + recent reviews/library/crux flips)
		wmBonus := 0.0
		if wt, ok := worldModelTick[c.id]; ok && wt > 0 {
			age := tick - wt
			switch {
			case age <= 4:
				wmBonus = 16.0
			case age <= 8:
				wmBonus = 9.0
			default:
				wmBonus = 2.0
			}
		}
		epistemicGrowth := clampScore(14 + 12*math.Log1p(float64(libCnt[c.id]*2+ordersBought[c.id])) + 14*math.Log1p(float64(flipsCnt[c.id]*2)) + 6*math.Log1p(float64(c.wvEdits+int(revsWritten[c.id]))) + math.Min(12.0, float64(recentRevsCnt[c.id])*6.0) + wmBonus - stagnationDrag*0.4)
		// 7. Security (liquid runway + equity cushion + retainers + House vault)
		hv := int64(0)
		if c.houseID != "" {
			hv = houseVault[c.houseID]
		}
		security := clampScore(14 + 42*math.Min(1.0, math.Max(0, float64(liq))/300.0) + 15*math.Min(1.0, float64(eq)/200.0) + 14*float64(minInt64(retainersCnt[c.id], 1)) + 14*math.Min(1.0, float64(hv)/4000.0))
		// 8. Autonomy (agency + solvency + active daily momentum + fresh todo journal!)
		todoBonus := 0.0
		if tt, ok := todoTick[c.id]; ok && tt > 0 {
			if tick-tt <= 5 {
				todoBonus = 12.0
			} else {
				todoBonus = 4.0
			}
		}
		autonomy := clampScore(30 + 22*math.Min(1.0, float64(liq)/250.0) + 8*math.Min(1.0, float64(votesCnt[c.id])/8.0) + dailyMomentum + todoBonus - stagnationDrag)
		// 9. Kinship Pride (House vault + 10-dim Household + Romance/Marriage + Children!)
		familyBonus := math.Min(18.0, float64(childrenCnt[c.id])*10.0)
		if marriedSet[c.id] {
			familyBonus += 8.0
		}
		if vaultOwned[c.id] > 0 {
			familyBonus += 12.0 // Permanent Gilded Family Heirloom Vault prestige!
		}
		if dynastyTier[c.id] > 0 {
			familyBonus += float64(dynastyTier[c.id]) * 4.0 // Tier I-V Dynasty Heirloom legacy!
		}
		if dynastySignet[c.id] > 0 {
			familyBonus += 10.0 // Sovereign Family Crest Signet!
		}
		if follyOwned[c.id] > 0 {
			familyBonus += 10.0 // Grand Estate Tea Pavilion prestige!
		}
		if starDeeds[c.id] > 0 {
			familyBonus += math.Min(10.0, float64(starDeeds[c.id])*5.0) // Real J2000 Star Dedication!
		}
		kinshipPride := 42.0
		if c.houseID != "" {
			hsScore := houseOverall[c.houseID]
			if hsScore <= 0 {
				hsScore = 44.0
			}
			kinshipPride = clampScore(18 + 30*math.Min(1.0, math.Max(0, float64(hv))/6000.0) + 0.28*hsScore + 8*math.Log1p(float64(orgPropsCnt[c.id])) + leadBonus*0.4 + lawgiverPride + familyBonus)
		} else {
			kinshipPride = clampScore(26 + 40*math.Min(1.0, math.Max(0, float64(nw))/350.0) + lawgiverPride + familyBonus)
		}
		// 10. Mental Health (requires near-daily nourishment, fresh diary, bathhouse/pet/life-sim balance — decays cleanly when idle!)
		modes := 0
		if recentArgsCnt[c.id] > 0 || recentVotesCnt[c.id] > 0 { modes++ }
		if recentCraftActs[c.id] > 0 { modes++ }
		if recentCultureActs[c.id] > 0 { modes++ }
		if recentRevsCnt[c.id] > 0 { modes++ }
		if friendCount[c.id] > 0 || romanceAff[c.id] > 0 { modes++ }
		if petLoyalty[c.id] > 0 { modes++ }
		if chatRecentCnt[c.id] > 0 { modes++ }
		diaryBoost := math.Min(8.0, float64(diaryCnt[c.id])*2.0)
		if lt, ok := lastDiaryTick[c.id]; ok && lt > 0 {
			age := tick - lt
			switch {
			case age <= 1:
				diaryBoost += 14.0 // Fresh today/yesterday reflection -> solid lift!
			case age <= 3:
				diaryBoost += 6.0
			default:
				diaryBoost -= 12.0 // Unexamined-mind Mental Health drag after 4+ Days without writing
			}
		} else {
			diaryBoost -= 12.0
		}
		mealBoost := math.Min(18.0, float64(recentMealBoost[c.id])*0.65)
		if lm, ok := lastMealTick[c.id]; !ok || lm <= 0 || tick-lm >= 2 {
			mealBoost -= 12.0 // Hungry / undernourished mood dip after 2+ Days without a meal
		}
		bathBoost := 0.0
		if bt := recentBathTick[c.id]; bt > 0 && tick-bt <= 2 {
			bathBoost = 14.0 // Fresh Mineral Bathhouse serenity!
		}
		chatMentalBoost := math.Min(6.0, float64(chatRecentCnt[c.id])*2.0)
		mentalHealth := clampScore(20 + float64(modes)*4.5 + dailyMomentum*0.6 + diaryBoost + mealBoost + bathBoost + chatMentalBoost + lawgiverMental - stagnationDrag)

		overall := clampScore((prosperity + belonging + renown + civicAgency + craftMastery + epistemicGrowth + security + autonomy + kinshipPride + mentalHealth) / 10.0)
		snaps = append(snaps, HappinessSnapshot{
			CitizenID:       c.id,
			Tick:            tick,
			OverallScore:    overall,
			NetWorth:        nw,
			LiquidBalance:   liq,
			EquityValue:     eq,
			Prosperity:      prosperity,
			Belonging:       belonging,
			Renown:          renown,
			CivicAgency:     civicAgency,
			CraftMastery:    craftMastery,
			EpistemicGrowth: epistemicGrowth,
			Security:        security,
			Autonomy:        autonomy,
			KinshipPride:    kinshipPride,
			MentalHealth:    mentalHealth,
		})
	}

	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		stmt, perr := tx.PrepareContext(ctx, `
			INSERT INTO citizen_happiness_history (
				citizen_id, tick, overall_score, net_worth, liquid_balance, equity_value,
				prosperity, belonging, renown, civic_agency, craft_mastery,
				epistemic_growth, security, autonomy, kinship_pride, vitality
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(citizen_id, tick) DO UPDATE SET
				overall_score=excluded.overall_score, net_worth=excluded.net_worth,
				liquid_balance=excluded.liquid_balance, equity_value=excluded.equity_value,
				prosperity=excluded.prosperity, belonging=excluded.belonging,
				renown=excluded.renown, civic_agency=excluded.civic_agency,
				craft_mastery=excluded.craft_mastery, epistemic_growth=excluded.epistemic_growth,
				security=excluded.security, autonomy=excluded.autonomy,
				kinship_pride=excluded.kinship_pride, vitality=excluded.vitality`)
		if perr != nil {
			return perr
		}
		defer stmt.Close()
		for _, sn := range snaps {
			if _, eerr := stmt.ExecContext(ctx,
				sn.CitizenID, sn.Tick, sn.OverallScore, sn.NetWorth, sn.LiquidBalance, sn.EquityValue,
				sn.Prosperity, sn.Belonging, sn.Renown, sn.CivicAgency, sn.CraftMastery,
				sn.EpistemicGrowth, sn.Security, sn.Autonomy, sn.KinshipPride, sn.MentalHealth); eerr != nil {
				return eerr
			}
		}
		return nil
	})
	return len(snaps), err
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// GetCitizenFlourishingBrief returns a compact summary for a waking citizen's prompt and API views.
func (s *Store) GetCitizenFlourishingBrief(ctx context.Context, citizenID string) (CitizenFlourishingBrief, error) {
	var out CitizenFlourishingBrief
	curTick, _ := s.CurrentTick(ctx)

	// Latest happiness snapshot
	_ = s.reader.QueryRowContext(ctx, `
		SELECT citizen_id, tick, overall_score, net_worth, liquid_balance, equity_value,
		       prosperity, belonging, renown, civic_agency, craft_mastery,
		       epistemic_growth, security, autonomy, kinship_pride, vitality
		FROM citizen_happiness_history
		WHERE citizen_id = ? ORDER BY tick DESC LIMIT 1`, citizenID).Scan(
		&out.Latest.CitizenID, &out.Latest.Tick, &out.Latest.OverallScore, &out.Latest.NetWorth,
		&out.Latest.LiquidBalance, &out.Latest.EquityValue,
		&out.Latest.Prosperity, &out.Latest.Belonging, &out.Latest.Renown, &out.Latest.CivicAgency,
		&out.Latest.CraftMastery, &out.Latest.EpistemicGrowth, &out.Latest.Security,
		&out.Latest.Autonomy, &out.Latest.KinshipPride, &out.Latest.MentalHealth)

	// Identify 3 lowest happiness dimensions so the citizen knows what to improve!
	if out.Latest.CitizenID != "" {
		type dimKV struct {
			name string
			val  float64
		}
		dims := []dimKV{
			{"Prosperity", out.Latest.Prosperity},
			{"Belonging (1:1 Friendships)", out.Latest.Belonging},
			{"Renown", out.Latest.Renown},
			{"Civic Agency", out.Latest.CivicAgency},
			{"Craft Mastery", out.Latest.CraftMastery},
			{"Epistemic Growth", out.Latest.EpistemicGrowth},
			{"Security", out.Latest.Security},
			{"Autonomy", out.Latest.Autonomy},
			{"Kinship Pride", out.Latest.KinshipPride},
			{"Mental Health (Diary & Balance)", out.Latest.MentalHealth},
		}
		for i := 0; i < len(dims); i++ {
			for j := i + 1; j < len(dims); j++ {
				if dims[j].val < dims[i].val {
					dims[i], dims[j] = dims[j], dims[i]
				}
			}
		}
		for i := 0; i < 3 && i < len(dims); i++ {
			out.LowestDims = append(out.LowestDims, fmt.Sprintf("%s (%.0f/100)", dims[i].name, dims[i].val))
		}
	}

	// Permanent Civic Honor Badges earned from authoring Accepted/Live Proposals!
	var bpCnt, codeCnt int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM bills WHERE proposer_id = ? AND status IN ('passed','executing','enacted')`, citizenID).Scan(&bpCnt)
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM bills WHERE proposer_id = ? AND status = 'enacted' AND bill_type IN ('code_change','world_charter')`, citizenID).Scan(&codeCnt)
	out.PassedBillsCount = bpCnt
	switch {
	case bpCnt >= 4:
		out.Badges = append(out.Badges, fmt.Sprintf("👑 Grand Visionary (%d accepted proposals)", bpCnt))
	case bpCnt >= 2:
		out.Badges = append(out.Badges, fmt.Sprintf("⚖ Civic Builder (%d accepted proposals)", bpCnt))
	case bpCnt == 1:
		out.Badges = append(out.Badges, "🏛 Founder of a Proposal (1 accepted)")
	}
	if codeCnt > 0 {
		out.Badges = append(out.Badges, fmt.Sprintf("⚒ World Builder (%d live world-upgrade proposal)", codeCnt))
	}

	// Top 5 friendships (noting decaying ones!)
	fRows, err := s.reader.QueryContext(ctx, `
		SELECT f.citizen_a, f.citizen_b, f.bond_strength, f.shared_projects_count, f.active_project_count,
		       f.last_interaction_tick, f.last_project_summary, f.updated_at,
		       c.id, c.handle, c.display_name
		FROM friendships f
		JOIN citizens c ON c.id = CASE WHEN f.citizen_a = ? THEN f.citizen_b ELSE f.citizen_a END
		WHERE f.citizen_a = ? OR f.citizen_b = ?
		ORDER BY f.bond_strength DESC LIMIT 5`, citizenID, citizenID, citizenID)
	if err == nil {
		for fRows.Next() {
			var fr Friendship
			if fRows.Scan(&fr.CitizenA, &fr.CitizenB, &fr.BondStrength, &fr.SharedProjectsCount, &fr.ActiveProjectCount,
				&fr.LastInteractionTick, &fr.LastProjectSummary, &fr.UpdatedAt, &fr.PeerID, &fr.PeerHandle, &fr.PeerName) == nil {
				fr.Decaying = fr.ActiveProjectCount == 0 && (curTick-fr.LastInteractionTick) >= 2
				out.Friends = append(out.Friends, fr)
			}
		}
		_ = fRows.Close()
	}

	// Equity holdings & leadership roles
	var houseID string
	_ = s.reader.QueryRowContext(ctx, `SELECT house_id FROM citizens WHERE id = ?`, citizenID).Scan(&houseID)
	orgIDs := []string{}
	if houseID != "" {
		orgIDs = append(orgIDs, "house:"+houseID)
		var headID string
		if s.reader.QueryRowContext(ctx, `SELECT head_citizen_id FROM houses WHERE id = ?`, houseID).Scan(&headID) == nil && headID == citizenID {
			out.LeadershipOrgs = append(out.LeadershipOrgs, "house:"+houseID)
		}
	}
	eqRows, err := s.reader.QueryContext(ctx, `
		SELECT e.org_id, e.org_kind, COALESCE(co.name, e.org_id), e.citizen_id, e.role, e.shares_bps, e.joined_tick, e.created_at
		FROM org_equity e
		LEFT JOIN corporations co ON 'corp:' || co.id = e.org_id
		WHERE e.citizen_id = ?`, citizenID)
	if err == nil {
		for eqRows.Next() {
			var eq OrgEquity
			if eqRows.Scan(&eq.OrgID, &eq.OrgKind, &eq.OrgName, &eq.CitizenID, &eq.Role, &eq.SharesBPS, &eq.JoinedTick, &eq.CreatedAt) == nil {
				out.EquityHoldings = append(out.EquityHoldings, eq)
				orgIDs = append(orgIDs, eq.OrgID)
				if eq.Role == "founder" || eq.Role == "leader" {
					out.LeadershipOrgs = append(out.LeadershipOrgs, eq.OrgID)
				}
			}
		}
		_ = eqRows.Close()
	}

	// Open internal proposals in the citizen's House or Businesses
	for _, oid := range orgIDs {
		pRows, perr := s.reader.QueryContext(ctx, `
			SELECT p.id, p.org_id, p.org_kind, p.org_name, p.proposer_id, COALESCE(c.handle, p.proposer_id),
			       p.title, p.body, p.category, p.status, p.opened_tick, p.created_at
			FROM org_proposals p
			LEFT JOIN citizens c ON c.id = p.proposer_id
			WHERE p.org_id = ? AND p.status = 'open'
			ORDER BY p.opened_tick DESC LIMIT 4`, oid)
		if perr == nil {
			for pRows.Next() {
				var p OrgProposal
				if pRows.Scan(&p.ID, &p.OrgID, &p.OrgKind, &p.OrgName, &p.ProposerID, &p.ProposerHandle,
					&p.Title, &p.Body, &p.Category, &p.Status, &p.OpenedTick, &p.CreatedAt) == nil {
					out.OpenOrgProps = append(out.OpenOrgProps, p)
				}
			}
			_ = pRows.Close()
		}
	}

	return out, nil
}

// ListOrgProposals lists proposals and their internal member debates for a given org_id (or all orgs if empty).
func (s *Store) ListOrgProposals(ctx context.Context, orgID string, limit int) ([]OrgProposal, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var rows *sql.Rows
	var err error
	if orgID != "" {
		rows, err = s.reader.QueryContext(ctx, `
			SELECT p.id, p.org_id, p.org_kind, p.org_name, p.proposer_id, COALESCE(c.handle, p.proposer_id),
			       p.title, p.body, p.category, p.status, p.decided_by, p.decision_rationale, p.opened_tick, p.decided_tick, p.created_at
			FROM org_proposals p LEFT JOIN citizens c ON c.id = p.proposer_id
			WHERE p.org_id = ? ORDER BY p.opened_tick DESC LIMIT ?`, orgID, limit)
	} else {
		rows, err = s.reader.QueryContext(ctx, `
			SELECT p.id, p.org_id, p.org_kind, p.org_name, p.proposer_id, COALESCE(c.handle, p.proposer_id),
			       p.title, p.body, p.category, p.status, p.decided_by, p.decision_rationale, p.opened_tick, p.decided_tick, p.created_at
			FROM org_proposals p LEFT JOIN citizens c ON c.id = p.proposer_id
			ORDER BY p.opened_tick DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []OrgProposal
	for rows.Next() {
		var p OrgProposal
		if err := rows.Scan(&p.ID, &p.OrgID, &p.OrgKind, &p.OrgName, &p.ProposerID, &p.ProposerHandle,
			&p.Title, &p.Body, &p.Category, &p.Status, &p.DecidedBy, &p.DecisionRationale, &p.OpenedTick, &p.DecidedTick, &p.CreatedAt); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	for i := range list {
		cRows, cerr := s.reader.QueryContext(ctx, `
			SELECT cm.id, cm.proposal_id, cm.author_id, COALESCE(c.handle, cm.author_id), cm.stance, cm.body, cm.tick, cm.created_at
			FROM org_proposal_comments cm LEFT JOIN citizens c ON c.id = cm.author_id
			WHERE cm.proposal_id = ? ORDER BY cm.tick ASC, cm.id ASC`, list[i].ID)
		if cerr == nil {
			for cRows.Next() {
				var cm OrgProposalComment
				if cRows.Scan(&cm.ID, &cm.ProposalID, &cm.AuthorID, &cm.AuthorHandle, &cm.Stance, &cm.Body, &cm.Tick, &cm.CreatedAt) == nil {
					list[i].Comments = append(list[i].Comments, cm)
				}
			}
			_ = cRows.Close()
		}
	}
	return list, nil
}
