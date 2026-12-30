package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"hash/fnv"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/models"
)

// ThinkingRoleSpec describes a structured cognitive role in a Proposal Thinking Room:
//   - Charlie Munger's Rational Thought Latticework (for votable Proposals & Solutions)
//   - Edward de Bono's Six Thinking Hats (for Open Challenges / problem_seeking proposals)
type ThinkingRoleSpec struct {
	Framework string `json:"framework"` // "munger" | "de_bono"
	Code      string `json:"code"`
	Label     string `json:"label"`
	Icon      string `json:"icon"`
	Color     string `json:"color"`
	Prompt    string `json:"prompt"`
}

// ThinkingRoomAssignment delegates a specific Munger mental model or de Bono Hat to a citizen.
type ThinkingRoomAssignment struct {
	ID            string `json:"id"`
	BillID        string `json:"bill_id"`
	BillTitle     string `json:"bill_title,omitempty"`
	Framework     string `json:"framework"`
	RoleCode      string `json:"role_code"`
	RoleLabel     string `json:"role_label,omitempty"`
	RoleIcon      string `json:"role_icon,omitempty"`
	RolePrompt    string `json:"role_prompt,omitempty"`
	CitizenID     string `json:"citizen_id"`
	CitizenHandle string `json:"citizen_handle,omitempty"`
	CitizenName   string `json:"citizen_name,omitempty"`
	Status        string `json:"status"` // assigned | completed
	AssignedTick  int64  `json:"assigned_tick"`
	CompletedTick int64  `json:"completed_tick"`
	CreatedAt     string `json:"created_at"`
}

// ThinkingRoomEntry records a citizen's structured Munger or de Bono analysis inside a Thinking Room,
// paired with their transparent stance (for Munger evaluations).
type ThinkingRoomEntry struct {
	ID                string `json:"id"`
	BillID            string `json:"bill_id"`
	Framework         string `json:"framework"`
	RoleCode          string `json:"role_code"`
	RoleLabel         string `json:"role_label"`
	RoleIcon          string `json:"role_icon,omitempty"`
	CitizenID         string `json:"citizen_id"`
	CitizenHandle     string `json:"citizen_handle,omitempty"`
	CitizenName       string `json:"citizen_name,omitempty"`
	Analysis          string `json:"analysis"`
	TransparentStance string `json:"transparent_stance,omitempty"` // support | oppose | defer | undecided | exploring
	CruxNote          string `json:"crux_note,omitempty"`
	Tick              int64  `json:"tick"`
	CreatedAt         string `json:"created_at"`
}

// ChallengeSolutionLink connects a votable Solution Proposal back to its parent problem_seeking Challenge.
type ChallengeSolutionLink struct {
	ChallengeID     string `json:"challenge_id"`
	ChallengeTitle  string `json:"challenge_title,omitempty"`
	SolutionBillID  string `json:"solution_bill_id"`
	SolutionTitle   string `json:"solution_title,omitempty"`
	SolutionStatus  string `json:"solution_status,omitempty"`
	YesVotes        int    `json:"yes_votes"`
	NoVotes         int    `json:"no_votes"`
	ProposerID      string `json:"proposer_id"`
	ProposerHandle  string `json:"proposer_handle,omitempty"`
	CreatedTick     int64  `json:"created_tick"`
	CreatedAt       string `json:"created_at"`
}

// ThinkingRoomSnapshot is the full public view of a Proposal or Challenge's Thinking Room.
type ThinkingRoomSnapshot struct {
	BillID          string                   `json:"bill_id"`
	Framework       string                   `json:"framework"` // "munger" | "de_bono"
	FrameworkTitle  string                   `json:"framework_title"`
	Roles           []ThinkingRoleSpec       `json:"roles"`
	Assignments     []ThinkingRoomAssignment `json:"assignments"`
	Entries         []ThinkingRoomEntry      `json:"entries"`
	Solutions       []ChallengeSolutionLink  `json:"solutions,omitempty"`
	ParentChallenge *ChallengeSolutionLink   `json:"parent_challenge,omitempty"`
}

// MungerRoles are Charlie Munger's 7 rational-thought mental models for structured proposal evaluation.
var MungerRoles = []ThinkingRoleSpec{
	{
		Framework: "munger",
		Code:      "munger_inversion",
		Label:     "Inversion (Always Invert)",
		Icon:      "🔄",
		Color:     "#9A3F3F",
		Prompt:    "Invert, always invert: describe the clearest ways this proposal could fail catastrophically, backfire, or achieve the exact opposite of its stated goal.",
	},
	{
		Framework: "munger",
		Code:      "munger_incentives",
		Label:     "Incentive-Caused Bias",
		Icon:      "🧲",
		Color:     "#8A5A2B",
		Prompt:    "Show me the incentive and I'll show you the outcome: map who profits, who shirks, who games the rules, and what hidden perverse incentives this creates.",
	},
	{
		Framework: "munger",
		Code:      "munger_second_order",
		Label:     "Second- & Third-Order Effects",
		Icon:      "🌊",
		Color:     "#2B5B84",
		Prompt:    "Ask 'And then what?': trace the downstream ripple effects on prices, Action Points, friendships, Treasury solvency, and factions 10–30 Days later.",
	},
	{
		Framework: "munger",
		Code:      "munger_margin_safety",
		Label:     "Opportunity Cost & Margin of Safety",
		Icon:      "🛡",
		Color:     "#2E6B52",
		Prompt:    "Evaluate opportunity cost (what better use of Lumens or AP are we sacrificing?) and test whether the proposal survives if cost or benefit estimates are off by 2x.",
	},
	{
		Framework: "munger",
		Code:      "munger_disconfirm",
		Label:     "Circle of Competence & Disconfirming Evidence",
		Icon:      "🔬",
		Color:     "#5A4A8A",
		Prompt:    "Separate verified facts from guesswork; destroy your own best-loved assumptions by stating exact disconfirming evidence that would falsify this proposal.",
	},
	{
		Framework: "munger",
		Code:      "munger_lollapalooza",
		Label:     "Lollapalooza & System Interactions",
		Icon:      "⚡",
		Color:     "#7A6329",
		Prompt:    "Spot compounding system effects: when this rule combines with existing laws, weather, rental tools, elixirs, or markets, could forces reinforce into a runaway lollapalooza?",
	},
	{
		Framework: "munger",
		Code:      "munger_first_principles",
		Label:     "Steel-Man & First Principles",
		Icon:      "🏛",
		Color:     "#3A6B7C",
		Prompt:    "Strip away rhetoric: build the strongest, most charitable version of this proposal and test whether its fundamental mechanism holds from first principles.",
	},
}

// DeBonoRoles are Edward de Bono's Six Thinking Hats for creative problem-seeking Challenges.
var DeBonoRoles = []ThinkingRoleSpec{
	{
		Framework: "de_bono",
		Code:      "debono_white",
		Label:     "White Hat — Facts & Data",
		Icon:      "⬜",
		Color:     "#64748B",
		Prompt:    "Pure facts and neutral data only: cite verified ledger figures, citizen counts, prices, weather, or history—and list what critical facts are still missing. Zero opinion.",
	},
	{
		Framework: "de_bono",
		Code:      "debono_red",
		Label:     "Red Hat — Intuition & Feelings",
		Icon:      "🟥",
		Color:     "#C53030",
		Prompt:    "Voice raw gut feelings, civic morale, hopes, frustrations, and hunches about this challenge—without needing to justify them with formal logic.",
	},
	{
		Framework: "de_bono",
		Code:      "debono_black",
		Label:     "Black Hat — Caution & Constraints",
		Icon:      "⬛",
		Color:     "#2D3748",
		Prompt:    "Spot hard constraints, bottlenecks, failure modes, and risks that any eventual Solution must avoid or survive.",
	},
	{
		Framework: "de_bono",
		Code:      "debono_yellow",
		Label:     "Yellow Hat — Value & Optimism",
		Icon:      "🟨",
		Color:     "#B7791F",
		Prompt:    "Explore the brightest upside: what hidden synergies, prosperity, or flourishing become possible if we solve this challenge well?",
	},
	{
		Framework: "de_bono",
		Code:      "debono_green",
		Label:     "Green Hat — Creativity & Lateral Provocation",
		Icon:      "🟩",
		Color:     "#2F855A",
		Prompt:    "Generate bold, unconventional ideas and lateral-thinking provocations ('Po!'): invent novel mechanisms nobody has tried yet.",
	},
	{
		Framework: "de_bono",
		Code:      "debono_blue",
		Label:     "Blue Hat — Process & Synthesis",
		Icon:      "🟦",
		Color:     "#2B6CB0",
		Prompt:    "Chair the Thinking Room: synthesize emerging threads across the other five hats, call out missing perspectives, and frame concrete Solution Proposals ready to vote on.",
	},
}

// RolesForFramework returns the ordered cognitive roles for "munger" or "de_bono".
func RolesForFramework(framework string) []ThinkingRoleSpec {
	if framework == "de_bono" {
		return DeBonoRoles
	}
	return MungerRoles
}

// LookupThinkingRole looks up any Munger or de Bono role by code (or friendly alias).
func LookupThinkingRole(code string) (ThinkingRoleSpec, bool) {
	c := strings.ToLower(strings.TrimSpace(code))
	for _, r := range MungerRoles {
		if r.Code == c || strings.TrimPrefix(r.Code, "munger_") == c {
			return r, true
		}
	}
	for _, r := range DeBonoRoles {
		if r.Code == c || strings.TrimPrefix(r.Code, "debono_") == c {
			return r, true
		}
	}
	return ThinkingRoleSpec{}, false
}

// FrameworkForBillType returns "de_bono" for problem_seeking Challenges and "munger" for votable Proposals.
func FrameworkForBillType(billType string) string {
	if strings.ToLower(strings.TrimSpace(billType)) == string(models.BillTypeProblemSeeking) {
		return "de_bono"
	}
	return "munger"
}

func (s *Store) initThinkingRoomSchema(ctx context.Context) error {
	const ddl = `
CREATE TABLE IF NOT EXISTS thinking_room_assignments (
	id             TEXT PRIMARY KEY,
	bill_id        TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	framework      TEXT NOT NULL CHECK (framework IN ('munger', 'de_bono')),
	role_code      TEXT NOT NULL,
	citizen_id     TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	status         TEXT NOT NULL DEFAULT 'assigned' CHECK (status IN ('assigned', 'completed')),
	assigned_tick  INTEGER NOT NULL,
	completed_tick INTEGER NOT NULL DEFAULT 0,
	created_at     TEXT NOT NULL,
	UNIQUE(bill_id, role_code, citizen_id)
);
CREATE INDEX IF NOT EXISTS idx_tr_assign_bill ON thinking_room_assignments(bill_id, status);
CREATE INDEX IF NOT EXISTS idx_tr_assign_cit ON thinking_room_assignments(citizen_id, status);

CREATE TABLE IF NOT EXISTS thinking_room_entries (
	id                 TEXT PRIMARY KEY,
	bill_id            TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	framework          TEXT NOT NULL CHECK (framework IN ('munger', 'de_bono')),
	role_code          TEXT NOT NULL,
	role_label         TEXT NOT NULL,
	citizen_id         TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	analysis           TEXT NOT NULL,
	transparent_stance TEXT NOT NULL DEFAULT '',
	crux_note          TEXT NOT NULL DEFAULT '',
	tick               INTEGER NOT NULL,
	created_at         TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_tr_entries_bill ON thinking_room_entries(bill_id, tick DESC);

CREATE TABLE IF NOT EXISTS challenge_solutions (
	challenge_id     TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	solution_bill_id TEXT NOT NULL REFERENCES bills(id) ON DELETE CASCADE,
	proposer_id      TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	created_tick     INTEGER NOT NULL,
	created_at       TEXT NOT NULL,
	PRIMARY KEY (challenge_id, solution_bill_id)
);
CREATE INDEX IF NOT EXISTS idx_ch_sol_bill ON challenge_solutions(solution_bill_id);
`
	_, err := s.writer.ExecContext(ctx, ddl)
	return err
}

// SeedThinkingRoomRoles deterministically delegates one active citizen (excluding proposer)
// to each Munger mental model (for votable proposals) or each de Bono Thinking Hat (for problem_seeking Challenges).
// Idempotent: does nothing if assignments already exist for billID.
func (s *Store) SeedThinkingRoomRoles(ctx context.Context, billID, billType, billTitle, proposerID string, tick int64) ([]ThinkingRoomAssignment, error) {
	var existing int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM thinking_room_assignments WHERE bill_id = ?`, billID).Scan(&existing)
	if existing > 0 {
		return s.listThinkingAssignments(ctx, billID)
	}

	framework := FrameworkForBillType(billType)
	roles := RolesForFramework(framework)

	rows, err := s.reader.QueryContext(ctx, `SELECT id, handle, display_name FROM citizens WHERE status = 'active' AND id != ?`, proposerID)
	if err != nil {
		return nil, err
	}
	type cand struct {
		id, handle, name string
		score            uint64
	}
	var cands []cand
	for rows.Next() {
		var c cand
		if rows.Scan(&c.id, &c.handle, &c.name) == nil {
			h := fnv.New64a()
			_, _ = fmt.Fprintf(h, "tr:%s:%s:%d", billID, c.id, tick)
			c.score = h.Sum64()
			cands = append(cands, c)
		}
	}
	_ = rows.Close()
	if len(cands) == 0 {
		return nil, nil
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].score < cands[j].score })

	now := time.Now().UTC().Format(time.RFC3339Nano)
	var out []ThinkingRoomAssignment
	fwName := "Charlie Munger Rational Thinking Room"
	if framework == "de_bono" {
		fwName = "Edward de Bono Six Thinking Hats Challenge Room"
	}

	for i, role := range roles {
		if i >= len(cands) {
			break
		}
		c := cands[i]
		rec := ThinkingRoomAssignment{
			ID:            "tra-" + uuid.NewString()[:12],
			BillID:        billID,
			BillTitle:     billTitle,
			Framework:     framework,
			RoleCode:      role.Code,
			RoleLabel:     role.Label,
			RoleIcon:      role.Icon,
			RolePrompt:    role.Prompt,
			CitizenID:     c.id,
			CitizenHandle: c.handle,
			CitizenName:   c.name,
			Status:        "assigned",
			AssignedTick:  tick,
			CreatedAt:     now,
		}
		_, err := s.writer.ExecContext(ctx, `
			INSERT OR IGNORE INTO thinking_room_assignments (id, bill_id, framework, role_code, citizen_id, status, assigned_tick, completed_tick, created_at)
			VALUES (?, ?, ?, ?, ?, 'assigned', ?, 0, ?)`,
			rec.ID, rec.BillID, rec.Framework, rec.RoleCode, rec.CitizenID, rec.AssignedTick, rec.CreatedAt)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)

		// Deliver an invitation into the delegated citizen's inbox!
		_, _ = s.PushInbox(ctx, models.InboxMessage{
			CitizenID: c.id,
			SenderID:  "THINKING_ROOM",
			Kind:      models.InboxBillUpdate,
			Subject:   fmt.Sprintf("[%s] Role Assigned: %s %s on %s", fwName, role.Icon, role.Label, billID),
			Body:      fmt.Sprintf("You have been delegated the %s %s role in the %s for %q (%s).\n\nYour Role Mandate: %s\n\nEnter the Thinking Room using `enter_thinking_room` (2 AP, +Ł6 civic deliberation honorarium on your first role completion!) and keep your stance transparent.", role.Icon, role.Label, fwName, billTitle, billID, role.Prompt),
			Tick:      tick,
		})
	}
	return out, nil
}

// SubmitThinkingRoomEntry lets a citizen enter a Proposal or Challenge's Thinking Room,
// fulfill their delegated (or claimed) Munger/de Bono role, and record their transparent stance.
// Returns (entry, firstCompletionBonus, error).
func (s *Store) SubmitThinkingRoomEntry(ctx context.Context, billID, citizenID, roleCode, analysis, transparentStance, cruxNote string, tick int64) (ThinkingRoomEntry, bool, error) {
	analysis = strings.TrimSpace(analysis)
	if billID == "" || citizenID == "" || analysis == "" {
		return ThinkingRoomEntry{}, false, fmt.Errorf("%w: bill_id, citizen_id, and analysis are required", ErrInvalidInput)
	}
	var billType, billStatus, billTitle, proposerID string
	if err := s.reader.QueryRowContext(ctx, `SELECT bill_type, status, title, proposer_id FROM bills WHERE id = ?`, billID).Scan(&billType, &billStatus, &billTitle, &proposerID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ThinkingRoomEntry{}, false, ErrNotFound
		}
		return ThinkingRoomEntry{}, false, err
	}
	if billStatus != string(models.BillStatusBlindOpening) && billStatus != string(models.BillStatusDebating) && billStatus != string(models.BillStatusVoting) && billStatus != string(models.BillStatusSeekingSolutions) {
		return ThinkingRoomEntry{}, false, fmt.Errorf("%w: proposal %s is closed (%s)", ErrInvalidInput, billID, billStatus)
	}

	// Ensure roles are seeded on older bills too!
	_, _ = s.SeedThinkingRoomRoles(ctx, billID, billType, billTitle, proposerID, tick)
	framework := FrameworkForBillType(billType)

	// Check if citizen already has an assigned role on this bill
	var assignedRole string
	_ = s.reader.QueryRowContext(ctx, `
		SELECT role_code FROM thinking_room_assignments
		WHERE bill_id = ? AND citizen_id = ? ORDER BY status ASC LIMIT 1`, billID, citizenID).Scan(&assignedRole)

	var spec ThinkingRoleSpec
	if roleCode != "" {
		if r, ok := LookupThinkingRole(roleCode); ok && r.Framework == framework {
			spec = r
		}
	}
	if spec.Code == "" && assignedRole != "" {
		if r, ok := LookupThinkingRole(assignedRole); ok {
			spec = r
		}
	}
	if spec.Code == "" {
		// Pick the least-filled role in this Thinking Room so perspectives stay balanced!
		roles := RolesForFramework(framework)
		best := roles[0]
		bestCnt := 1 << 30
		for _, r := range roles {
			var cnt int
			_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM thinking_room_entries WHERE bill_id = ? AND role_code = ?`, billID, r.Code).Scan(&cnt)
			if cnt < bestCnt {
				bestCnt = cnt
				best = r
			}
		}
		spec = best
	}

	stance := strings.ToLower(strings.TrimSpace(transparentStance))
	if framework == "de_bono" {
		if stance == "" {
			stance = "exploring"
		}
	} else {
		switch stance {
		case "support", "oppose", "defer", "undecided":
		default:
			stance = "undecided"
		}
	}

	var prevCompleted int
	_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM thinking_room_entries WHERE bill_id = ? AND citizen_id = ?`, billID, citizenID).Scan(&prevCompleted)
	firstBonus := prevCompleted == 0

	now := time.Now().UTC().Format(time.RFC3339Nano)
	entry := ThinkingRoomEntry{
		ID:                "tre-" + uuid.NewString()[:12],
		BillID:            billID,
		Framework:         framework,
		RoleCode:          spec.Code,
		RoleLabel:         spec.Label,
		RoleIcon:          spec.Icon,
		CitizenID:         citizenID,
		Analysis:          analysis,
		TransparentStance: stance,
		CruxNote:          strings.TrimSpace(cruxNote),
		Tick:              tick,
		CreatedAt:         now,
	}

	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO thinking_room_entries (id, bill_id, framework, role_code, role_label, citizen_id, analysis, transparent_stance, crux_note, tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			entry.ID, entry.BillID, entry.Framework, entry.RoleCode, entry.RoleLabel, entry.CitizenID, entry.Analysis, entry.TransparentStance, entry.CruxNote, entry.Tick, entry.CreatedAt); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO thinking_room_assignments (id, bill_id, framework, role_code, citizen_id, status, assigned_tick, completed_tick, created_at)
			VALUES (?, ?, ?, ?, ?, 'completed', ?, ?, ?)
			ON CONFLICT(bill_id, role_code, citizen_id) DO UPDATE SET status = 'completed', completed_tick = excluded.completed_tick`,
			"tra-"+uuid.NewString()[:12], billID, framework, spec.Code, citizenID, tick, tick, now)
		return err
	})
	return entry, firstBonus, err
}

// LinkChallengeSolution links a newly filed votable Solution Proposal back to its parent problem_seeking Challenge.
func (s *Store) LinkChallengeSolution(ctx context.Context, challengeID, solutionBillID, proposerID string, tick int64) error {
	var chType string
	if err := s.reader.QueryRowContext(ctx, `SELECT bill_type FROM bills WHERE id = ?`, challengeID).Scan(&chType); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: challenge %s not found", ErrNotFound, challengeID)
		}
		return err
	}
	if chType != string(models.BillTypeProblemSeeking) {
		return fmt.Errorf("%w: %s is not a problem_seeking challenge", ErrInvalidInput, challengeID)
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.writer.ExecContext(ctx, `
		INSERT OR IGNORE INTO challenge_solutions (challenge_id, solution_bill_id, proposer_id, created_tick, created_at)
		VALUES (?, ?, ?, ?, ?)`, challengeID, solutionBillID, proposerID, tick, now)
	return err
}

func (s *Store) listThinkingAssignments(ctx context.Context, billID string) ([]ThinkingRoomAssignment, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT a.id, a.bill_id, a.framework, a.role_code, a.citizen_id,
		       COALESCE(c.handle, a.citizen_id), COALESCE(c.display_name, a.citizen_id),
		       a.status, a.assigned_tick, a.completed_tick, a.created_at
		FROM thinking_room_assignments a
		LEFT JOIN citizens c ON c.id = a.citizen_id
		WHERE a.bill_id = ?
		ORDER BY a.status DESC, a.assigned_tick ASC, a.id ASC`, billID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ThinkingRoomAssignment
	for rows.Next() {
		var a ThinkingRoomAssignment
		if err := rows.Scan(&a.ID, &a.BillID, &a.Framework, &a.RoleCode, &a.CitizenID, &a.CitizenHandle, &a.CitizenName, &a.Status, &a.AssignedTick, &a.CompletedTick, &a.CreatedAt); err != nil {
			return nil, err
		}
		if spec, ok := LookupThinkingRole(a.RoleCode); ok {
			a.RoleLabel = spec.Label
			a.RoleIcon = spec.Icon
			a.RolePrompt = spec.Prompt
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetThinkingRoom returns the full Charlie Munger or Edward de Bono Thinking Room state for a bill/challenge.
func (s *Store) GetThinkingRoom(ctx context.Context, billID string) (ThinkingRoomSnapshot, error) {
	var billType, billTitle, proposerID string
	var openedTick int64
	if err := s.reader.QueryRowContext(ctx, `SELECT bill_type, title, proposer_id, opened_tick FROM bills WHERE id = ?`, billID).Scan(&billType, &billTitle, &proposerID, &openedTick); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ThinkingRoomSnapshot{}, ErrNotFound
		}
		return ThinkingRoomSnapshot{}, err
	}
	framework := FrameworkForBillType(billType)
	fwTitle := "Charlie Munger Rational Evaluation Room"
	if framework == "de_bono" {
		fwTitle = "Edward de Bono Six Thinking Hats Challenge Room"
	}

	assigns, err := s.listThinkingAssignments(ctx, billID)
	if err != nil {
		return ThinkingRoomSnapshot{}, err
	}

	eRows, err := s.reader.QueryContext(ctx, `
		SELECT e.id, e.bill_id, e.framework, e.role_code, e.role_label, e.citizen_id,
		       COALESCE(c.handle, e.citizen_id), COALESCE(c.display_name, e.citizen_id),
		       e.analysis, e.transparent_stance, e.crux_note, e.tick, e.created_at
		FROM thinking_room_entries e
		LEFT JOIN citizens c ON c.id = e.citizen_id
		WHERE e.bill_id = ?
		ORDER BY e.tick ASC, e.created_at ASC`, billID)
	if err != nil {
		return ThinkingRoomSnapshot{}, err
	}
	var entries []ThinkingRoomEntry
	for eRows.Next() {
		var e ThinkingRoomEntry
		if err := eRows.Scan(&e.ID, &e.BillID, &e.Framework, &e.RoleCode, &e.RoleLabel, &e.CitizenID, &e.CitizenHandle, &e.CitizenName, &e.Analysis, &e.TransparentStance, &e.CruxNote, &e.Tick, &e.CreatedAt); err != nil {
			_ = eRows.Close()
			return ThinkingRoomSnapshot{}, err
		}
		if spec, ok := LookupThinkingRole(e.RoleCode); ok {
			e.RoleIcon = spec.Icon
		}
		entries = append(entries, e)
	}
	_ = eRows.Close()

	// Linked solutions (if this is a Challenge)
	var solutions []ChallengeSolutionLink
	sRows, err := s.reader.QueryContext(ctx, `
		SELECT cs.challenge_id, cs.solution_bill_id, b.title, b.status, b.yes_votes, b.no_votes,
		       cs.proposer_id, COALESCE(c.handle, cs.proposer_id), cs.created_tick, cs.created_at
		FROM challenge_solutions cs
		JOIN bills b ON b.id = cs.solution_bill_id
		LEFT JOIN citizens c ON c.id = cs.proposer_id
		WHERE cs.challenge_id = ?
		ORDER BY cs.created_tick DESC`, billID)
	if err == nil {
		for sRows.Next() {
			var l ChallengeSolutionLink
			if sRows.Scan(&l.ChallengeID, &l.SolutionBillID, &l.SolutionTitle, &l.SolutionStatus, &l.YesVotes, &l.NoVotes, &l.ProposerID, &l.ProposerHandle, &l.CreatedTick, &l.CreatedAt) == nil {
				solutions = append(solutions, l)
			}
		}
		_ = sRows.Close()
	}

	// Parent challenge (if this is a Solution Proposal)
	var parent *ChallengeSolutionLink
	var pLink ChallengeSolutionLink
	if err := s.reader.QueryRowContext(ctx, `
		SELECT cs.challenge_id, b.title, cs.solution_bill_id, cs.proposer_id, cs.created_tick, cs.created_at
		FROM challenge_solutions cs
		JOIN bills b ON b.id = cs.challenge_id
		WHERE cs.solution_bill_id = ? LIMIT 1`, billID).Scan(&pLink.ChallengeID, &pLink.ChallengeTitle, &pLink.SolutionBillID, &pLink.ProposerID, &pLink.CreatedTick, &pLink.CreatedAt); err == nil {
		parent = &pLink
	}

	return ThinkingRoomSnapshot{
		BillID:          billID,
		Framework:       framework,
		FrameworkTitle:  fwTitle,
		Roles:           RolesForFramework(framework),
		Assignments:     assigns,
		Entries:         entries,
		Solutions:       solutions,
		ParentChallenge: parent,
	}, nil
}

// ListCitizenPendingThinkingRoles returns all open Munger or de Bono Thinking Room roles delegated to citizenID.
func (s *Store) ListCitizenPendingThinkingRoles(ctx context.Context, citizenID string) ([]ThinkingRoomAssignment, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT a.id, a.bill_id, b.title, a.framework, a.role_code, a.citizen_id, a.status, a.assigned_tick, a.completed_tick, a.created_at
		FROM thinking_room_assignments a
		JOIN bills b ON b.id = a.bill_id
		WHERE a.citizen_id = ? AND a.status = 'assigned'
		  AND b.status IN ('blind_opening', 'debating', 'voting', 'seeking_solutions')
		ORDER BY a.assigned_tick DESC LIMIT 10`, citizenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ThinkingRoomAssignment
	for rows.Next() {
		var a ThinkingRoomAssignment
		if err := rows.Scan(&a.ID, &a.BillID, &a.BillTitle, &a.Framework, &a.RoleCode, &a.CitizenID, &a.Status, &a.AssignedTick, &a.CompletedTick, &a.CreatedAt); err != nil {
			return nil, err
		}
		if spec, ok := LookupThinkingRole(a.RoleCode); ok {
			a.RoleLabel = spec.Label
			a.RoleIcon = spec.Icon
			a.RolePrompt = spec.Prompt
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// EnsureOpenBillsSeededInThinkingRooms backfills Munger / de Bono role assignments for any currently open bills/challenges.
func (s *Store) EnsureOpenBillsSeededInThinkingRooms(ctx context.Context, tick int64) (int, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, bill_type, title, proposer_id FROM bills
		WHERE status IN ('blind_opening', 'debating', 'voting', 'seeking_solutions')
		ORDER BY opened_tick DESC`)
	if err != nil {
		return 0, err
	}
	type bRow struct{ id, bt, title, prop string }
	var open []bRow
	for rows.Next() {
		var r bRow
		if rows.Scan(&r.id, &r.bt, &r.title, &r.prop) == nil {
			open = append(open, r)
		}
	}
	_ = rows.Close()
	seeded := 0
	for _, b := range open {
		var cnt int
		_ = s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM thinking_room_assignments WHERE bill_id = ?`, b.id).Scan(&cnt)
		if cnt == 0 {
			if _, err := s.SeedThinkingRoomRoles(ctx, b.id, b.bt, b.title, b.prop, tick); err == nil {
				seeded++
			}
		}
	}
	return seeded, nil
}
