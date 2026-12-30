package debate

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/slugid"
	"github.com/self-governing-society/society/internal/store"
)

const (
	DefaultDebateTicks   = 8  // 2 real days at 4 ticks/day
	MaxDebateTicks       = 64 // Prevents int64 overflow & permanent unvotable bills
	ExtensionTicks       = 4  // +1 real day per extension
	MaxExtensions        = 3  // Cap extensions so a 10% bloc cannot filibuster forever
	ConBriefGraceTicks   = 2  // Grace window if assigned skeptic sleeps before voting proceeds
	PassagePercent       = 75 // Flat 75% Direct Town Hall passage bar
	QuorumPercent        = 20 // Minimum active participation floor (20% of active citizens)
	ExtensionPctRequired = 10 // >=10% of participating citizens can extend debate
	FlipCooldownTicks    = 1  // Minimum ticks between opposite-polarity transitions

	MaxTitleRunes     = 200
	MaxSummaryRunes   = 2000
	MaxSpecRunes      = 32000
	MaxArgBodyRunes   = 4000
	MaxCruxRunes      = 1000
	MaxRationaleRunes = 1000
)

var (
	ErrInvalidBill       = errors.New("invalid bill")
	ErrInvalidTransition = errors.New("invalid opinion state transition")
	ErrCooldownActive    = errors.New("opinion flip cooldown active")
	ErrDuplicateArgument = errors.New("near-duplicate argument already exists on this bill; endorse it instead")
	ErrBillClosed        = errors.New("bill is not open for this action")
	ErrInactiveCitizen   = errors.New("citizen does not exist or is hibernated")
	ErrForbiddenAction   = errors.New("citizen not permitted to perform this action")
)

// Engine implements the society's Civil Disagreement protocol, Canonical Argument Graph,
// Opinion State Machine, and flat-75% Direct Town Hall bill lifecycle.
type Engine struct {
	st *store.Store
}

// NewEngine creates a Civil Disagreement engine backed by Store.
func NewEngine(st *store.Store) *Engine {
	return &Engine{st: st}
}

// ProposeBillInput specifies a new Town Hall bill or Divine Decree.
type ProposeBillInput struct {
	ProposerID       string               `json:"proposer_id"`
	Title            string               `json:"title"`
	Summary          string               `json:"summary"`
	SpecMD           string               `json:"spec_md"`
	BillType         models.BillType      `json:"bill_type"`
	EstimatedCredits int64                `json:"estimated_credits"`
	FundingSource    models.FundingSource `json:"funding_source"`
	FundingDetail    string               `json:"funding_detail"`
	DepositCredits   int64                `json:"deposit_credits"`
	DebateTicks      int64                `json:"debate_ticks"`
	IsDivineDecree   bool                 `json:"is_divine_decree"`
	PotionEnhanced   bool                 `json:"potion_enhanced"`
	ActiveMods       string               `json:"active_mods"`
	ChallengeID      string               `json:"challenge_id,omitempty"` // Optional parent problem_seeking challenge for bill_type="solution"
}

// ProposeBill validates funding rules, creates a bill atomically with RAG & inbox records,
// and assigns a Loyal Opposition skeptic. If tick < 0, current_tick is read atomically inside the tx.
func (e *Engine) ProposeBill(ctx context.Context, in ProposeBillInput, tick int64) (models.Bill, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Summary = strings.TrimSpace(in.Summary)
	in.SpecMD = strings.TrimSpace(in.SpecMD)
	in.FundingDetail = strings.TrimSpace(in.FundingDetail)

	if in.Title == "" || in.Summary == "" {
		return models.Bill{}, fmt.Errorf("%w: title and summary are required", ErrInvalidBill)
	}
	if utf8.RuneCountInString(in.Title) > MaxTitleRunes || utf8.RuneCountInString(in.Summary) > MaxSummaryRunes || utf8.RuneCountInString(in.SpecMD) > MaxSpecRunes {
		return models.Bill{}, fmt.Errorf("%w: bill fields exceed max rune limits", ErrInvalidBill)
	}
	if in.BillType == models.BillTypeWorldCharter || in.BillType == "realm_charter" || in.BillType == "rite_of_artifice" {
		in.BillType = models.BillTypeCodeChange
	}
	if !validBillType(in.BillType) {
		return models.Bill{}, fmt.Errorf("%w: invalid bill_type %q", ErrInvalidBill, in.BillType)
	}
	if !in.IsDivineDecree && in.BillType == models.BillTypeDivineDecree {
		return models.Bill{}, fmt.Errorf("%w: citizens cannot propose divine_decree bills", ErrInvalidBill)
	}
	if in.EstimatedCredits < 0 || in.DepositCredits < 0 {
		return models.Bill{}, fmt.Errorf("%w: credits cannot be negative", ErrInvalidBill)
	}
	if !in.IsDivineDecree {
		if in.ProposerID == "" {
			return models.Bill{}, fmt.Errorf("%w: proposer_id required", ErrInvalidBill)
		}
		if !validFundingSource(in.FundingSource) {
			return models.Bill{}, fmt.Errorf("%w: valid funding_source required", ErrInvalidBill)
		}
		if in.EstimatedCredits > 0 && in.FundingDetail == "" {
			return models.Bill{}, fmt.Errorf("%w: non-zero bills must specify funding_detail (what pays or gets cut)", ErrInvalidBill)
		}
	} else {
		if in.ProposerID == "" {
			in.ProposerID = "GOD"
		}
		if in.FundingSource == "" {
			in.FundingSource = models.FundingTreasury
		}
	}

	debateTicks := in.DebateTicks
	if debateTicks < 2 {
		debateTicks = DefaultDebateTicks
	}
	if debateTicks > MaxDebateTicks {
		return models.Bill{}, fmt.Errorf("%w: debate_ticks cannot exceed %d", ErrInvalidBill, MaxDebateTicks)
	}

	now := time.Now().UTC()
	var bill models.Bill

	err := e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			var err error
			useTick, err = readTickTx(ctx, tx)
			if err != nil {
				return err
			}
		}

		if !in.IsDivineDecree {
			if err := requireActiveCitizenTx(ctx, tx, in.ProposerID); err != nil {
				return err
			}
			if in.BillType == models.BillTypeProblemSeeking {
				var openChallenges int
				if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM bills WHERE status = 'seeking_solutions'`).Scan(&openChallenges); err == nil && openChallenges >= 8 {
					return fmt.Errorf("%w: %d open Challenges are already seeking solutions; join their Thinking Rooms or propose a Solution first", ErrInvalidBill, openChallenges)
				}
			} else {
				// Cap concurrent open floor bills so a 250-citizen Assembly debates deeply instead of spamming.
				var openCount int
				if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM bills WHERE status IN ('blind_opening', 'debating', 'voting')`).Scan(&openCount); err == nil && openCount >= 10 {
					return fmt.Errorf("%w: Assembly floor already holds %d open charters; debate, amend, or vote on existing charters first", ErrInvalidBill, openCount)
				}
			}
		}

		billID, err := uniqueBillSlugTx(ctx, tx, slugid.TitleSlug(in.Title, 4))
		if err != nil {
			return err
		}
		bill = models.Bill{
			ID:               billID,
			ProposerID:       in.ProposerID,
			Title:            in.Title,
			Summary:          in.Summary,
			SpecMD:           in.SpecMD,
			BillType:         in.BillType,
			Status:           models.BillStatusBlindOpening,
			EstimatedCredits: in.EstimatedCredits,
			FundingSource:    in.FundingSource,
			FundingDetail:    in.FundingDetail,
			DepositCredits:   in.DepositCredits,
			OpenedTick:       useTick,
			DebateEndTick:    useTick + debateTicks,
			IsDivineDecree:   in.IsDivineDecree,
			PotionEnhanced:   in.PotionEnhanced,
			CreatedAt:        now,
		}

		if bill.IsDivineDecree {
			if bill.BillType == models.BillTypeCodeChange {
				bill.Status = models.BillStatusExecuting
			} else {
				bill.Status = models.BillStatusEnacted
			}
			bill.ConBriefSubmitted = true
			bill.DebateEndTick = useTick
		} else if bill.BillType == models.BillTypeProblemSeeking {
			bill.Status = models.BillStatusSeekingSolutions
			bill.ConBriefSubmitted = true
			bill.DebateEndTick = useTick + MaxDebateTicks
		} else {
			skepticID, err := pickSkepticTx(ctx, tx, in.ProposerID, useTick)
			if err != nil {
				return err
			}
			bill.AssignedSkepticID = skepticID
		}

		var assignedSkeptic sql.NullString
		if bill.AssignedSkepticID != "" {
			assignedSkeptic = sql.NullString{String: bill.AssignedSkepticID, Valid: true}
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO bills (
				id, proposer_id, title, summary, spec_md, bill_type, status,
				estimated_credits, funding_source, funding_detail, deposit_credits,
				crowdfunded_credits, opened_tick, debate_end_tick, voting_end_tick,
				last_extended_tick, extended_count, con_brief_submitted,
				assigned_skeptic_id, is_divine_decree, potion_enhanced, active_mods,
				yes_votes, no_votes, defer_votes, enacted_commit, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, 0, -100, 0, ?, ?, ?, ?, ?, 0, 0, 0, '', ?)`,
			bill.ID, bill.ProposerID, bill.Title, bill.Summary, bill.SpecMD,
			string(bill.BillType), string(bill.Status), bill.EstimatedCredits,
			string(bill.FundingSource), bill.FundingDetail, bill.DepositCredits,
			bill.OpenedTick, bill.DebateEndTick, boolToInt(bill.ConBriefSubmitted),
			assignedSkeptic, boolToInt(bill.IsDivineDecree), boolToInt(in.PotionEnhanced), strings.TrimSpace(in.ActiveMods), now.Format(time.RFC3339Nano),
		); err != nil {
			return fmt.Errorf("insert bill: %w", err)
		}

		// Atomically index bill into public RAG inside the same write tx.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
			VALUES (?, '', 'public', ?, ?, ?, ?, ?, ?, ?)`,
			"doc-"+bill.ID, string(models.RAGDocBill), bill.ID,
			fmt.Sprintf("Bill: %s", bill.Title),
			fmt.Sprintf("%s\n\nCost: %d credits (%s: %s)\n\n%s", bill.Summary, bill.EstimatedCredits, bill.FundingSource, bill.FundingDetail, bill.SpecMD),
			fmt.Sprintf("bill,%s,%s", bill.BillType, bill.FundingSource),
			useTick, now.Format(time.RFC3339Nano),
		); err != nil {
			return fmt.Errorf("index bill rag: %w", err)
		}

		// Atomically push notifications inside the same write tx.
		if bill.IsDivineDecree {
			rows, err := tx.QueryContext(ctx, `SELECT id FROM citizens WHERE status = 'active'`)
			if err != nil {
				return err
			}
			var activeIDs []string
			for rows.Next() {
				var id string
				if err := rows.Scan(&id); err != nil {
					_ = rows.Close()
					return err
				}
				activeIDs = append(activeIDs, id)
			}
			_ = rows.Close()
			metaJSON, _ := json.Marshal(map[string]string{"bill_id": bill.ID})
			for _, cid := range activeIDs {
				if err := pushInboxTx(ctx, tx, cid, useTick, models.InboxDivineDecree, "GOD",
					"DIVINE DECREE: "+bill.Title,
					fmt.Sprintf("%s\n\nThis decree is enacted by Providence. Debate and coordinate how the society will fund and implement it.", bill.Summary),
					string(metaJSON), now); err != nil {
					return err
				}
			}
		} else if bill.AssignedSkepticID != "" {
			metaJSON, _ := json.Marshal(map[string]string{"bill_id": bill.ID})
			if err := pushInboxTx(ctx, tx, bill.AssignedSkepticID, useTick, models.InboxConBriefAssignment, "SOCIETY",
				"Loyal Opposition Assignment: "+bill.Title,
				fmt.Sprintf("You are assigned to submit the mandatory Opposition Audit (opportunity cost, failure modes, downsides) for proposal %s. A fixed service fee is paid upon submission.", bill.ID),
				string(metaJSON), now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return models.Bill{}, err
	}
	return bill, nil
}

// PostArgumentInput adds a node to a bill's Canonical Argument Graph.
type PostArgumentInput struct {
	BillID         string              `json:"bill_id"`
	ParentID       string              `json:"parent_id"`
	AuthorID       string              `json:"author_id"`
	Kind           models.ArgumentKind `json:"kind"`
	Title          string              `json:"title"`
	Body           string              `json:"body"`
	Citations      []string            `json:"citations"`
	PotionEnhanced bool                `json:"potion_enhanced"`
}

// PostArgument adds a typed, deduplicated node to a bill's Argument DAG atomically with RAG & reply inbox.
// Enforces Loyal Opposition integrity: a bill's proposer cannot submit its Con-Brief, and before
// debate_end_tick only the assigned skeptic (when assigned) can satisfy con_brief_submitted.
func (e *Engine) PostArgument(ctx context.Context, in PostArgumentInput, tick int64) (models.ArgumentNode, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)
	if in.BillID == "" || in.AuthorID == "" || in.Title == "" || in.Body == "" {
		return models.ArgumentNode{}, fmt.Errorf("%w: bill_id, author_id, title, body required", store.ErrInvalidInput)
	}
	if utf8.RuneCountInString(in.Title) > MaxTitleRunes || utf8.RuneCountInString(in.Body) > MaxArgBodyRunes {
		return models.ArgumentNode{}, fmt.Errorf("%w: argument title or body exceeds max runes", store.ErrInvalidInput)
	}
	if !validArgumentKind(in.Kind) {
		return models.ArgumentNode{}, fmt.Errorf("%w: invalid argument kind %q", store.ErrInvalidInput, in.Kind)
	}

	citJSON, err := json.Marshal(in.Citations)
	if err != nil {
		return models.ArgumentNode{}, err
	}
	now := time.Now().UTC()
	var node models.ArgumentNode

	err = e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			var err error
			useTick, err = readTickTx(ctx, tx)
			if err != nil {
				return err
			}
		}

		if err := requireActiveCitizenTx(ctx, tx, in.AuthorID); err != nil {
			return err
		}

		var status, billTitle, proposerID string
		var debateEndTick int64
		var assignedSkeptic sql.NullString
		if err := tx.QueryRowContext(ctx, `
			SELECT status, title, proposer_id, debate_end_tick, assigned_skeptic_id
			FROM bills WHERE id = ?`, in.BillID).Scan(&status, &billTitle, &proposerID, &debateEndTick, &assignedSkeptic); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return store.ErrNotFound
			}
			return err
		}
		if status != string(models.BillStatusBlindOpening) && status != string(models.BillStatusDebating) && status != string(models.BillStatusSeekingSolutions) {
			return fmt.Errorf("%w: bill status is %s", ErrBillClosed, status)
		}

		if in.Kind == models.ArgConBrief {
			if in.AuthorID == proposerID {
				return fmt.Errorf("%w: bill proposer cannot submit the Loyal Opposition con_brief", ErrForbiddenAction)
			}
			if assignedSkeptic.Valid && assignedSkeptic.String != "" && in.AuthorID != assignedSkeptic.String && useTick < debateEndTick {
				return fmt.Errorf("%w: only assigned skeptic %s may submit the official con_brief before debate_end_tick", ErrForbiddenAction, assignedSkeptic.String)
			}
		}

		parentID := strings.TrimSpace(in.ParentID)
		var parentAuthor string
		if parentID != "" {
			var parentBill string
			if err := tx.QueryRowContext(ctx, `SELECT bill_id, author_id FROM argument_nodes WHERE id = ?`, parentID).Scan(&parentBill, &parentAuthor); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return fmt.Errorf("%w: parent argument %s not found", store.ErrInvalidInput, parentID)
				}
				return err
			}
			if parentBill != in.BillID {
				return fmt.Errorf("%w: parent argument belongs to a different bill", store.ErrInvalidInput)
			}
		}

		// Canonical deduplication guard: reject exact normalized title duplicates on same bill+kind.
		normTitle := strings.ToLower(strings.Join(strings.Fields(in.Title), " "))
		rows, err := tx.QueryContext(ctx, `SELECT title FROM argument_nodes WHERE bill_id = ? AND kind = ?`, in.BillID, string(in.Kind))
		if err != nil {
			return err
		}
		for rows.Next() {
			var existingTitle string
			if err := rows.Scan(&existingTitle); err != nil {
				_ = rows.Close()
				return err
			}
			if strings.ToLower(strings.Join(strings.Fields(existingTitle), " ")) == normTitle {
				_ = rows.Close()
				return ErrDuplicateArgument
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}

		argID, err := uniqueArgCypherTx(ctx, tx)
		if err != nil {
			return err
		}
		node = models.ArgumentNode{
			ID:             argID,
			BillID:         in.BillID,
			ParentID:       parentID,
			AuthorID:       in.AuthorID,
			Kind:           in.Kind,
			Title:          in.Title,
			Body:           in.Body,
			Citations:      in.Citations,
			PotionEnhanced: in.PotionEnhanced,
			Tick:           useTick,
			CreatedAt:      now,
		}

		var parentNullable sql.NullString
		if node.ParentID != "" {
			parentNullable = sql.NullString{String: node.ParentID, Valid: true}
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO argument_nodes (
				id, bill_id, parent_id, author_id, kind, title, body,
				citations_json, endorsements, potion_enhanced, tick, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?, ?, ?)`,
			node.ID, node.BillID, parentNullable, node.AuthorID, string(node.Kind),
			node.Title, node.Body, string(citJSON), boolToInt(node.PotionEnhanced),
			node.Tick, now.Format(time.RFC3339Nano),
		); err != nil {
			return err
		}

		if node.Kind == models.ArgConBrief {
			if _, err := tx.ExecContext(ctx, `UPDATE bills SET con_brief_submitted = 1 WHERE id = ?`, in.BillID); err != nil {
				return err
			}
		}

		// Atomically index into public RAG.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
			VALUES (?, '', 'public', ?, ?, ?, ?, ?, ?, ?)`,
			"doc-"+node.ID, string(models.RAGDocArgument), node.ID,
			fmt.Sprintf("[%s] %s (%s)", node.Kind, node.Title, billTitle),
			node.Body, fmt.Sprintf("argument,%s,%s", node.Kind, node.BillID),
			useTick, now.Format(time.RFC3339Nano),
		); err != nil {
			return err
		}

		// Notify parent author atomically on replies/rebuttals.
		if parentAuthor != "" && parentAuthor != node.AuthorID {
			metaJSON, _ := json.Marshal(map[string]string{"bill_id": node.BillID, "node_id": node.ID, "parent_id": node.ParentID})
			if err := pushInboxTx(ctx, tx, parentAuthor, useTick, models.InboxReply, node.AuthorID,
				fmt.Sprintf("New %s on your argument in %s", node.Kind, billTitle),
				fmt.Sprintf("%s: %s", node.Title, node.Body), string(metaJSON), now); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return models.ArgumentNode{}, err
	}
	return node, nil
}

// EndorseArgument records an idempotent endorsement on a canonical Argument Node.
func (e *Engine) EndorseArgument(ctx context.Context, nodeID, citizenID string, tick int64) (bool, error) {
	if nodeID == "" || citizenID == "" {
		return false, fmt.Errorf("%w: node_id and citizen_id required", store.ErrInvalidInput)
	}
	var added bool
	err := e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			var err error
			useTick, err = readTickTx(ctx, tx)
			if err != nil {
				return err
			}
		}
		if err := requireActiveCitizenTx(ctx, tx, citizenID); err != nil {
			return err
		}
		var billStatus string
		if err := tx.QueryRowContext(ctx, `
			SELECT b.status FROM argument_nodes a JOIN bills b ON b.id = a.bill_id WHERE a.id = ?`, nodeID).Scan(&billStatus); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return store.ErrNotFound
			}
			return err
		}
		if billStatus != string(models.BillStatusBlindOpening) && billStatus != string(models.BillStatusDebating) && billStatus != string(models.BillStatusVoting) {
			return fmt.Errorf("%w: bill status is %s", ErrBillClosed, billStatus)
		}
		res, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO argument_endorsements (node_id, citizen_id, tick)
			VALUES (?, ?, ?)`, nodeID, citizenID, useTick)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n > 0 {
			added = true
			_, err = tx.ExecContext(ctx, `UPDATE argument_nodes SET endorsements = endorsements + 1 WHERE id = ?`, nodeID)
			return err
		}
		return nil
	})
	return added, err
}

// SetOpinionInput submits an initial stance + Crux Lock or an explicit Opinion State Machine transition.
type SetOpinionInput struct {
	BillID           string               `json:"bill_id"`
	CitizenID        string               `json:"citizen_id"`
	Stance           models.OpinionStance `json:"stance"`
	CruxCondition    string               `json:"crux_condition"`
	Confidence       float64              `json:"confidence"`
	TriggeringNodeID string               `json:"triggering_node_id"`
	Rationale        string               `json:"rationale"`
	CruxSatisfied    bool                 `json:"crux_satisfied"`
}

// SetOpinion enforces Civil Disagreement's Opinion State Machine:
// - Requires active citizen & falsifiable CruxCondition when entering SUPPORT or OPPOSE.
// - Tracks last_polar_stance so two-step laundering (SUPPORT -> UNDECIDED/DEFER -> OPPOSE)
//   cannot bypass FlipCooldownTicks, TriggeringNodeID, Rationale, or a fresh CruxCondition.
// - Validates TriggeringNodeID belongs to BillID whenever provided.
func (e *Engine) SetOpinion(ctx context.Context, in SetOpinionInput, tick int64) (models.Opinion, *models.OpinionTransition, error) {
	if in.BillID == "" || in.CitizenID == "" || !validStance(in.Stance) {
		return models.Opinion{}, nil, fmt.Errorf("%w: bill_id, citizen_id, and valid stance required", ErrInvalidTransition)
	}
	in.CruxCondition = strings.TrimSpace(in.CruxCondition)
	in.Rationale = strings.TrimSpace(in.Rationale)
	in.TriggeringNodeID = strings.TrimSpace(in.TriggeringNodeID)
	if utf8.RuneCountInString(in.CruxCondition) > MaxCruxRunes || utf8.RuneCountInString(in.Rationale) > MaxRationaleRunes {
		return models.Opinion{}, nil, fmt.Errorf("%w: crux_condition or rationale exceeds max runes", ErrInvalidTransition)
	}
	if in.Confidence <= 0 || in.Confidence > 1 {
		in.Confidence = 0.7
	}

	now := time.Now().UTC()
	var resultOp models.Opinion
	var transition *models.OpinionTransition

	err := e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			var err error
			useTick, err = readTickTx(ctx, tx)
			if err != nil {
				return err
			}
		}

		if err := requireActiveCitizenTx(ctx, tx, in.CitizenID); err != nil {
			return err
		}

		var status, billTitle string
		if err := tx.QueryRowContext(ctx, `SELECT status, title FROM bills WHERE id = ?`, in.BillID).Scan(&status, &billTitle); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return store.ErrNotFound
			}
			return err
		}
		if status != string(models.BillStatusBlindOpening) && status != string(models.BillStatusDebating) && status != string(models.BillStatusVoting) {
			return fmt.Errorf("%w: bill status is %s", ErrBillClosed, status)
		}

		// Always validate TriggeringNodeID belongs to this bill if provided.
		if in.TriggeringNodeID != "" {
			var nodeBillID string
			if err := tx.QueryRowContext(ctx, `SELECT bill_id FROM argument_nodes WHERE id = ?`, in.TriggeringNodeID).Scan(&nodeBillID); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return fmt.Errorf("%w: triggering_node_id %s does not exist", ErrInvalidTransition, in.TriggeringNodeID)
				}
				return err
			}
			if nodeBillID != in.BillID {
				return fmt.Errorf("%w: triggering_node_id belongs to a different bill", ErrInvalidTransition)
			}
		}

		var prevStanceStr, lastPolarStr, prevCrux string
		var prevFlipTick int64
		hasPrev := true
		err := tx.QueryRowContext(ctx, `
			SELECT stance, last_polar_stance, crux_condition, last_flip_tick
			FROM opinions WHERE bill_id = ? AND citizen_id = ?`, in.BillID, in.CitizenID).Scan(&prevStanceStr, &lastPolarStr, &prevCrux, &prevFlipTick)
		if errors.Is(err, sql.ErrNoRows) {
			hasPrev = false
			prevStanceStr = string(models.StanceUndecided)
			lastPolarStr = ""
			prevFlipTick = -100
		} else if err != nil {
			return err
		}
		prevStance := models.OpinionStance(prevStanceStr)
		lastPolar := models.OpinionStance(lastPolarStr)

		isPolarTarget := in.Stance == models.StanceSupport || in.Stance == models.StanceOppose
		isPolarFlip := (lastPolar == models.StanceSupport && in.Stance == models.StanceOppose) ||
			(lastPolar == models.StanceOppose && in.Stance == models.StanceSupport)

		// Determine crux: polar flips MUST provide a fresh crux for their new stance (cannot inherit old opposite crux).
		crux := in.CruxCondition
		if !isPolarFlip && crux == "" {
			crux = prevCrux
		}
		if isPolarTarget && crux == "" {
			if isPolarFlip {
				return fmt.Errorf("%w: flipping to %s requires a fresh falsifiable crux_condition for the new stance", ErrInvalidTransition, in.Stance)
			}
			return fmt.Errorf("%w: entering %s requires a falsifiable crux_condition ('what would change my mind?')", ErrInvalidTransition, in.Stance)
		}

		newFlipTick := prevFlipTick
		newLastPolar := lastPolar
		if isPolarFlip {
			if useTick-prevFlipTick < FlipCooldownTicks {
				return fmt.Errorf("%w: must wait %d tick(s) before reversing stance", ErrCooldownActive, FlipCooldownTicks)
			}
			if in.TriggeringNodeID == "" || in.Rationale == "" {
				return fmt.Errorf("%w: flipping %s -> %s requires triggering_node_id and rationale", ErrInvalidTransition, lastPolar, in.Stance)
			}
			newFlipTick = useTick
			newLastPolar = in.Stance
		} else if isPolarTarget && lastPolar == "" {
			// Initial polar commitment anchors cooldown so citizen cannot commit SUPPORT and flip OPPOSE on same tick.
			newFlipTick = useTick
			newLastPolar = in.Stance
		}

		revealed := status != string(models.BillStatusBlindOpening)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO opinions (bill_id, citizen_id, stance, last_polar_stance, crux_condition, confidence, revealed, last_flip_tick, updated_tick, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(bill_id, citizen_id) DO UPDATE SET
				stance = excluded.stance,
				last_polar_stance = excluded.last_polar_stance,
				crux_condition = excluded.crux_condition,
				confidence = excluded.confidence,
				revealed = excluded.revealed,
				last_flip_tick = excluded.last_flip_tick,
				updated_tick = excluded.updated_tick,
				updated_at = excluded.updated_at`,
			in.BillID, in.CitizenID, string(in.Stance), string(newLastPolar), crux, in.Confidence,
			boolToInt(revealed), newFlipTick, useTick, now.Format(time.RFC3339Nano),
		); err != nil {
			return err
		}

		resultOp = models.Opinion{
			BillID:        in.BillID,
			CitizenID:     in.CitizenID,
			Stance:        in.Stance,
			CruxCondition: crux,
			Confidence:    in.Confidence,
			Revealed:      revealed,
			LastFlipTick:  newFlipTick,
			UpdatedTick:   useTick,
			UpdatedAt:     now,
		}

		if !hasPrev || prevStance != in.Stance {
			rationale := in.Rationale
			if rationale == "" {
				if !hasPrev {
					rationale = fmt.Sprintf("Initial commitment (%s). Crux: %s", in.Stance, crux)
				} else {
					rationale = fmt.Sprintf("Updated stance from %s to %s.", prevStance, in.Stance)
				}
			}
			var trigNullable sql.NullString
			if in.TriggeringNodeID != "" {
				trigNullable = sql.NullString{String: in.TriggeringNodeID, Valid: true}
			}
			tr := models.OpinionTransition{
				ID:               "trn-" + uuid.NewString(),
				BillID:           in.BillID,
				CitizenID:        in.CitizenID,
				FromStance:       prevStance,
				ToStance:         in.Stance,
				TriggeringNodeID: in.TriggeringNodeID,
				Rationale:        rationale,
				CruxSatisfied:    in.CruxSatisfied,
				Tick:             useTick,
				CreatedAt:        now,
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO opinion_transitions (
					id, bill_id, citizen_id, from_stance, to_stance,
					triggering_node_id, rationale, crux_satisfied, tick, created_at
				) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				tr.ID, tr.BillID, tr.CitizenID, string(tr.FromStance), string(tr.ToStance),
				trigNullable, tr.Rationale, boolToInt(tr.CruxSatisfied), tr.Tick, now.Format(time.RFC3339Nano),
			); err != nil {
				return err
			}
			transition = &tr

			// Index genuine revealed polar flips (SUPPORT <-> OPPOSE) atomically into public RAG.
			if revealed && isPolarFlip {
				if _, err := tx.ExecContext(ctx, `
					INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
					VALUES (?, '', 'public', ?, ?, ?, ?, ?, ?, ?)`,
					"doc-"+tr.ID, string(models.RAGDocTransition), tr.ID,
					fmt.Sprintf("Mind Changed (%s -> %s) on %s", lastPolar, tr.ToStance, billTitle),
					fmt.Sprintf("Citizen %s moved %s -> %s triggered by %s: %s", tr.CitizenID, lastPolar, tr.ToStance, tr.TriggeringNodeID, tr.Rationale),
					fmt.Sprintf("transition,%s,%s", tr.BillID, tr.CitizenID),
					useTick, now.Format(time.RFC3339Nano),
				); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return models.Opinion{}, nil, err
	}
	return resultOp, transition, nil
}

// RequestExtension allows participating citizens to request +4 more debate ticks before debate_end_tick.
// Enforces participant eligibility, a participant floor, and at most 1 extension triggered per tick
// so a lone citizen cannot triple-filibuster a bill.
func (e *Engine) RequestExtension(ctx context.Context, billID, citizenID string, tick int64) (extended bool, newEndTick int64, err error) {
	err = e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			var err error
			useTick, err = readTickTx(ctx, tx)
			if err != nil {
				return err
			}
		}
		if err := requireActiveCitizenTx(ctx, tx, citizenID); err != nil {
			return err
		}

		var status, proposerID string
		var endTick, lastExtTick int64
		var extCount int
		if err := tx.QueryRowContext(ctx, `
			SELECT status, proposer_id, debate_end_tick, last_extended_tick, extended_count
			FROM bills WHERE id = ?`, billID).Scan(&status, &proposerID, &endTick, &lastExtTick, &extCount); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return store.ErrNotFound
			}
			return err
		}
		if status != string(models.BillStatusDebating) || useTick >= endTick {
			return fmt.Errorf("%w: extensions only allowed during active debate before debate_end_tick", ErrBillClosed)
		}

		// Require citizenID to be an active participant on this bill.
		var isParticipant int
		if err := tx.QueryRowContext(ctx, `
			SELECT CASE WHEN ? = ? OR EXISTS (SELECT 1 FROM opinions WHERE bill_id = ? AND citizen_id = ?)
			            OR EXISTS (SELECT 1 FROM argument_nodes WHERE bill_id = ? AND author_id = ?)
			            OR EXISTS (SELECT 1 FROM argument_endorsements ae JOIN argument_nodes an ON an.id = ae.node_id WHERE an.bill_id = ? AND ae.citizen_id = ?)
			            THEN 1 ELSE 0 END`,
			citizenID, proposerID, billID, citizenID, billID, citizenID, billID, citizenID,
		).Scan(&isParticipant); err != nil {
			return err
		}
		if isParticipant == 0 {
			return fmt.Errorf("%w: only participating citizens may request a debate extension", ErrForbiddenAction)
		}

		if extCount >= MaxExtensions || lastExtTick >= useTick {
			newEndTick = endTick
			return nil
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO bill_extensions (bill_id, citizen_id, round, tick)
			VALUES (?, ?, ?, ?)`, billID, citizenID, extCount, useTick); err != nil {
			return err
		}

		var participants int
		if err := tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT cid) FROM (
				SELECT proposer_id AS cid FROM bills WHERE id = ?
				UNION SELECT citizen_id AS cid FROM opinions WHERE bill_id = ?
				UNION SELECT author_id AS cid FROM argument_nodes WHERE bill_id = ?
				UNION SELECT ae.citizen_id AS cid FROM argument_endorsements ae JOIN argument_nodes an ON an.id = ae.node_id WHERE an.bill_id = ?
			) WHERE cid != 'GOD'`, billID, billID, billID, billID).Scan(&participants); err != nil {
			return err
		}

		var activeCitizens int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizens WHERE status = 'active'`).Scan(&activeCitizens); err != nil {
			return err
		}
		quorumFloor := int(math.Ceil(float64(activeCitizens) * float64(QuorumPercent) / 100.0))
		denom := participants
		if quorumFloor > denom {
			denom = quorumFloor
		}
		if denom < 1 {
			denom = 1
		}

		var reqCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM bill_extensions WHERE bill_id = ? AND round = ?`, billID, extCount).Scan(&reqCount); err != nil {
			return err
		}

		if reqCount*100 >= denom*ExtensionPctRequired {
			endTick += ExtensionTicks
			extCount++
			if _, err := tx.ExecContext(ctx, `
				UPDATE bills SET debate_end_tick = ?, last_extended_tick = ?, extended_count = ? WHERE id = ?`,
				endTick, useTick, extCount, billID); err != nil {
				return err
			}
			extended = true
		}
		newEndTick = endTick
		return nil
	})
	return extended, newEndTick, err
}

// RecordCrowdfund adds personal citizen co-funding credits toward a bill's cost.
func (e *Engine) RecordCrowdfund(ctx context.Context, billID string, amount int64) error {
	if amount <= 0 {
		return fmt.Errorf("%w: crowdfund amount must be positive", store.ErrInvalidInput)
	}
	return e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE bills SET crowdfunded_credits = crowdfunded_credits + ?
			WHERE id = ? AND status IN ('blind_opening', 'debating', 'voting')`, amount, billID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrBillClosed
		}
		return nil
	})
}

// BillResolution captures the outcome when a bill transitions to PASSED or FAILED.
type BillResolution struct {
	Bill           models.Bill
	Passed         bool
	QuorumMet      bool
	SupportPercent float64
	BurnDeposit    bool // True when support < 25% of max(activeVotes, quorumRequired)
}

// AdvanceTickAndBills atomically increments the society's global tick counter and advances bill lifecycles
// in a single SQLite write transaction (no split-transaction drift!).
func (e *Engine) AdvanceTickAndBills(ctx context.Context) (int64, []BillResolution, error) {
	var nextTick int64
	var resolutions []BillResolution
	err := e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		cur, err := readTickTx(ctx, tx)
		if err != nil {
			return err
		}
		nextTick = cur + 1
		if _, err := tx.ExecContext(ctx, `UPDATE meta SET value = ? WHERE key = 'current_tick'`, fmt.Sprintf("%d", nextTick)); err != nil {
			return err
		}
		resolutions, err = advanceBillLifecyclesTx(ctx, tx, nextTick)
		return err
	})
	return nextTick, resolutions, err
}

// AdvanceBillLifecycles progresses all open bills for currentTick inside a single write tx.
// Each bill advances by at most ONE lifecycle phase per call, guaranteeing a full >=1 tick VOTING phase.
func (e *Engine) AdvanceBillLifecycles(ctx context.Context, currentTick int64) ([]BillResolution, error) {
	var resolutions []BillResolution
	err := e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var err error
		resolutions, err = advanceBillLifecyclesTx(ctx, tx, currentTick)
		return err
	})
	return resolutions, err
}

func advanceBillLifecyclesTx(ctx context.Context, tx *sql.Tx, currentTick int64) ([]BillResolution, error) {
	var resolutions []BillResolution
	var activeCitizens int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizens WHERE status = 'active'`).Scan(&activeCitizens); err != nil {
		return nil, err
	}
	quorumRequired := int(math.Ceil(float64(activeCitizens) * float64(QuorumPercent) / 100.0))
	if quorumRequired < 1 {
		quorumRequired = 1
	}

	// Execute stages in REVERSE order (VOTING -> PASSED/FAILED, then DEBATING -> VOTING,
	// then BLIND_OPENING -> DEBATING) so no bill ever cascades through two stages in one tick!

	// Stage 3: VOTING -> PASSED / FAILED once voting_end_tick is reached.
	vRows, err := tx.QueryContext(ctx, `
		SELECT id, proposer_id, title, summary, spec_md, bill_type, status,
		       estimated_credits, funding_source, funding_detail, deposit_credits,
		       crowdfunded_credits, opened_tick, debate_end_tick, extended_count,
		       con_brief_submitted, assigned_skeptic_id, is_divine_decree,
		       yes_votes, no_votes, defer_votes, enacted_commit, created_at
		FROM bills
		WHERE status = 'voting' AND voting_end_tick <= ?`, currentTick)
	if err != nil {
		return nil, err
	}
	var votingBills []models.Bill
	for vRows.Next() {
		b, err := scanBill(vRows)
		if err != nil {
			_ = vRows.Close()
			return nil, err
		}
		votingBills = append(votingBills, b)
	}
	if err := vRows.Close(); err != nil {
		return nil, err
	}

	for _, b := range votingBills {
		// Count ONLY active citizens' votes so hibernated citizens cannot skew quorum or 75% tally.
		var yes, no, def int
		if err := tx.QueryRowContext(ctx, `
			SELECT
				COALESCE(SUM(CASE WHEN o.stance = 'support' THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.stance = 'oppose'  THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN o.stance = 'defer'   THEN 1 ELSE 0 END), 0)
			FROM opinions o
			JOIN citizens c ON c.id = o.citizen_id
			WHERE o.bill_id = ? AND c.status = 'active'`, b.ID).Scan(&yes, &no, &def); err != nil {
			return nil, err
		}

		activeVotes := yes + no
		quorumMet := activeVotes >= quorumRequired
		passed := quorumMet && activeVotes > 0 && (yes*100 >= activeVotes*PassagePercent)

		supportPct := 0.0
		if activeVotes > 0 {
			supportPct = float64(yes) * 100.0 / float64(activeVotes)
		}

		newStatus := models.BillStatusFailed
		if passed {
			if b.BillType == models.BillTypeCodeChange {
				newStatus = models.BillStatusExecuting
			} else {
				newStatus = models.BillStatusPassed
			}
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE bills SET status = ?, yes_votes = ?, no_votes = ?, defer_votes = ? WHERE id = ?`,
			string(newStatus), yes, no, def, b.ID); err != nil {
			return nil, err
		}

		b.Status = newStatus
		b.YesVotes = yes
		b.NoVotes = no
		b.DeferVotes = def

		// Burn anti-spam deposit if failed and YES < 25% of max(activeVotes, quorumRequired).
		burnDenom := activeVotes
		if quorumRequired > burnDenom {
			burnDenom = quorumRequired
		}
		burnDeposit := !passed && (yes*100 < burnDenom*25)

		resolutions = append(resolutions, BillResolution{
			Bill:           b,
			Passed:         passed,
			QuorumMet:      quorumMet,
			SupportPercent: supportPct,
			BurnDeposit:    burnDeposit,
		})
	}

	// Stage 2: DEBATING -> VOTING (sets voting_end_tick = currentTick + 1 so VOTING always lasts >=1 tick).
	if _, err := tx.ExecContext(ctx, `
		UPDATE bills
		SET status = 'voting', voting_end_tick = ?
		WHERE status = 'debating'
		  AND (
		      (con_brief_submitted = 1 AND debate_end_tick <= ?)
		      OR (con_brief_submitted = 0 AND debate_end_tick + ? <= ?)
		  )`, currentTick+1, currentTick, ConBriefGraceTicks, currentTick); err != nil {
		return nil, err
	}

	// Stage 1: BLIND_OPENING -> DEBATING after 1 tick; reveal committed initial stances.
	rows, err := tx.QueryContext(ctx, `SELECT id FROM bills WHERE status = 'blind_opening' AND opened_tick < ?`, currentTick)
	if err != nil {
		return nil, err
	}
	var toDebate []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		toDebate = append(toDebate, id)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, id := range toDebate {
		if _, err := tx.ExecContext(ctx, `UPDATE bills SET status = 'debating' WHERE id = ?`, id); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE opinions SET revealed = 1 WHERE bill_id = ?`, id); err != nil {
			return nil, err
		}
	}

	return resolutions, nil
}

// MarkBillEnacted marks a PASSED/EXECUTING bill as ENACTED with an optional Git commit hash.
func (e *Engine) MarkBillEnacted(ctx context.Context, billID, commitHash string) error {
	return e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE bills SET status = 'enacted', enacted_commit = ?
			WHERE id = ? AND status IN ('passed', 'executing')`, commitHash, billID)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return store.ErrNotFound
		}
		return nil
	})
}

// WithdrawBill allows a bill's proposer to voluntarily withdraw a duplicate or superseded bill
// during BLIND_OPENING or DEBATING (returning the bill's deposit amount for ESCROW refund).
func (e *Engine) WithdrawBill(ctx context.Context, billID, citizenID string) (int64, error) {
	var deposit int64
	err := e.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var proposerID, status string
		var isDivine int
		if err := tx.QueryRowContext(ctx, `
			SELECT proposer_id, status, deposit_credits, is_divine_decree
			FROM bills WHERE id = ?`, billID).Scan(&proposerID, &status, &deposit, &isDivine); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return store.ErrNotFound
			}
			return err
		}
		if isDivine != 0 {
			return fmt.Errorf("%w: divine decrees cannot be withdrawn", ErrForbiddenAction)
		}
		if proposerID != citizenID {
			return fmt.Errorf("%w: only the bill proposer may withdraw bill %s", ErrForbiddenAction, billID)
		}
		if status != string(models.BillStatusBlindOpening) && status != string(models.BillStatusDebating) {
			return fmt.Errorf("%w: cannot withdraw bill in status %s", ErrBillClosed, status)
		}
		_, err := tx.ExecContext(ctx, `UPDATE bills SET status = 'withdrawn' WHERE id = ?`, billID)
		return err
	})
	return deposit, err
}

// BillDetail bundles a bill with its Canonical Argument Graph, visible opinions, and transitions.
type BillDetail struct {
	Bill        models.Bill                `json:"bill"`
	Arguments   []models.ArgumentNode      `json:"arguments"`
	Opinions    []models.Opinion           `json:"opinions"`
	Transitions []models.OpinionTransition `json:"transitions"`
}

// GetBillDetail loads a bill and its debate graph.
// When observerMode is false, unrevealed opinions during BLIND_OPENING are masked except for viewerCitizenID.
func (e *Engine) GetBillDetail(ctx context.Context, billID, viewerCitizenID string, observerMode bool) (BillDetail, error) {
	row := e.st.QueryRowReader(ctx, `
		SELECT id, proposer_id, title, summary, spec_md, bill_type, status,
		       estimated_credits, funding_source, funding_detail, deposit_credits,
		       crowdfunded_credits, opened_tick, debate_end_tick, extended_count,
		       con_brief_submitted, assigned_skeptic_id, is_divine_decree,
		       yes_votes, no_votes, defer_votes, enacted_commit, created_at
		FROM bills WHERE id = ?`, billID)
	bill, err := scanBill(row)
	if err != nil {
		return BillDetail{}, err
	}

	args, err := e.listArguments(ctx, billID)
	if err != nil {
		return BillDetail{}, err
	}
	ops, err := e.listOpinions(ctx, billID, viewerCitizenID, observerMode)
	if err != nil {
		return BillDetail{}, err
	}
	trs, err := e.listTransitions(ctx, billID, bill.Status == models.BillStatusBlindOpening && !observerMode, viewerCitizenID)
	if err != nil {
		return BillDetail{}, err
	}

	return BillDetail{
		Bill:        bill,
		Arguments:   args,
		Opinions:    ops,
		Transitions: trs,
	}, nil
}

// ListBills returns bills filtered by optional status (empty = all bills, newest first).
func (e *Engine) ListBills(ctx context.Context, statusFilter string, limit int) ([]models.Bill, error) {
	if limit <= 0 {
		limit = 50
	}
	q := `
		SELECT id, proposer_id, title, summary, spec_md, bill_type, status,
		       estimated_credits, funding_source, funding_detail, deposit_credits,
		       crowdfunded_credits, opened_tick, debate_end_tick, extended_count,
		       con_brief_submitted, assigned_skeptic_id, is_divine_decree,
		       yes_votes, no_votes, defer_votes, enacted_commit, created_at
		FROM bills`
	var args []any
	if statusFilter != "" {
		q += ` WHERE status = ?`
		args = append(args, statusFilter)
	}
	q += ` ORDER BY opened_tick DESC, created_at DESC LIMIT ?`
	args = append(args, limit)

	rows, err := e.st.QueryReader(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Bill
	for rows.Next() {
		b, err := scanBill(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// ListCitizenOpenOpinions returns a citizen's current stances on open bills so they know
// what they have already voted on without repeating votes across ticks.
func (e *Engine) ListCitizenOpenOpinions(ctx context.Context, citizenID string) ([]models.Opinion, error) {
	rows, err := e.st.QueryReader(ctx, `
		SELECT o.bill_id, o.citizen_id, o.stance, o.crux_condition, o.confidence,
		       o.revealed, o.last_flip_tick, o.updated_tick, o.updated_at
		FROM opinions o
		JOIN bills b ON b.id = o.bill_id
		WHERE o.citizen_id = ? AND b.status IN ('blind_opening', 'debating', 'voting')
		ORDER BY o.updated_tick DESC`, citizenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Opinion
	for rows.Next() {
		var o models.Opinion
		var stance, updatedStr string
		var revInt int
		if err := rows.Scan(&o.BillID, &o.CitizenID, &stance, &o.CruxCondition, &o.Confidence, &revInt, &o.LastFlipTick, &o.UpdatedTick, &updatedStr); err != nil {
			return nil, err
		}
		o.Stance = models.OpinionStance(stance)
		o.Revealed = revInt != 0
		o.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedStr)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// ListRecentTransitions returns the most recent mind-changes across non-blind-opening bills.
func (e *Engine) ListRecentTransitions(ctx context.Context, limit int) ([]models.OpinionTransition, error) {
	if limit <= 0 {
		limit = 30
	}
	rows, err := e.st.QueryReader(ctx, `
		SELECT t.id, t.bill_id, t.citizen_id, t.from_stance, t.to_stance,
		       t.triggering_node_id, t.rationale, t.crux_satisfied, t.tick, t.created_at
		FROM opinion_transitions t
		JOIN bills b ON b.id = t.bill_id
		WHERE b.status != 'blind_opening'
		ORDER BY t.tick DESC, t.created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.OpinionTransition
	for rows.Next() {
		tr, err := scanTransition(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, tr)
	}
	return out, rows.Err()
}

func readTickTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	var tick int64
	err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&tick)
	return tick, err
}

func requireActiveCitizenTx(ctx context.Context, tx *sql.Tx, citizenID string) error {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM citizens WHERE id = ?`, citizenID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != string(models.StatusActive)) {
		return ErrInactiveCitizen
	}
	return err
}

// uniqueBillSlugTx returns baseSlug if unused in bills, or appends a 2-word English cypher on collision.
func uniqueBillSlugTx(ctx context.Context, tx *sql.Tx, baseSlug string) (string, error) {
	candidate := baseSlug
	for attempt := 0; attempt < 20; attempt++ {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM bills WHERE id = ?`, candidate).Scan(&exists)
		if err != nil {
			return "", err
		}
		if exists == 0 {
			return candidate, nil
		}
		candidate = baseSlug + "-" + slugid.WordCypher(2)
	}
	return baseSlug + "-" + slugid.WordCypher(3), nil
}

// uniqueArgCypherTx generates a crisp, collision-free 3-word English cypher (e.g. arg-walrus-cedar-prism).
func uniqueArgCypherTx(ctx context.Context, tx *sql.Tx) (string, error) {
	for attempt := 0; attempt < 20; attempt++ {
		candidate := "arg-" + slugid.WordCypher(3)
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM argument_nodes WHERE id = ?`, candidate).Scan(&exists)
		if err != nil {
			return "", err
		}
		if exists == 0 {
			return candidate, nil
		}
	}
	return "arg-" + slugid.WordCypher(4), nil
}

func pickSkepticTx(ctx context.Context, tx *sql.Tx, proposerID string, tick int64) (string, error) {
	// Pick the least-assigned active auditor (falling back to least-assigned active citizen)
	// so Con-Brief assignments balance evenly even when multiple bills open on the same tick.
	rows, err := tx.QueryContext(ctx, `
		SELECT c.id, c.role,
		       (SELECT COUNT(*) FROM bills b WHERE b.assigned_skeptic_id = c.id AND b.status IN ('blind_opening', 'debating')) AS load
		FROM citizens c
		WHERE c.status = 'active' AND c.id != ?
		ORDER BY load ASC, c.handle ASC`, proposerID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	var auditors, others []string
	for rows.Next() {
		var id, role string
		var load int
		if err := rows.Scan(&id, &role, &load); err != nil {
			return "", err
		}
		if role == string(models.RoleAuditor) {
			auditors = append(auditors, id)
		} else {
			others = append(others, id)
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(auditors) > 0 {
		return auditors[0], nil
	}
	if len(others) > 0 {
		return others[0], nil
	}
	return "", nil
}

func pushInboxTx(ctx context.Context, tx *sql.Tx, citizenID string, tick int64, kind models.InboxKind, senderID, subject, body, metaJSON string, now time.Time) error {
	_, err := tx.ExecContext(ctx, `
		INSERT INTO inbox_messages (id, citizen_id, tick, kind, sender_id, subject, body, metadata_json, read_at_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)`,
		"msg-"+uuid.NewString(), citizenID, tick, string(kind), senderID,
		subject, body, metaJSON, now.Format(time.RFC3339Nano),
	)
	return err
}

func (e *Engine) listArguments(ctx context.Context, billID string) ([]models.ArgumentNode, error) {
	rows, err := e.st.QueryReader(ctx, `
		SELECT id, bill_id, parent_id, author_id, kind, title, body,
		       citations_json, endorsements, potion_enhanced, tick, created_at
		FROM argument_nodes
		WHERE bill_id = ?
		ORDER BY endorsements DESC, tick ASC`, billID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.ArgumentNode
	for rows.Next() {
		var a models.ArgumentNode
		var parent sql.NullString
		var kind, citStr, createdStr string
		var potionInt int
		if err := rows.Scan(&a.ID, &a.BillID, &parent, &a.AuthorID, &kind, &a.Title, &a.Body, &citStr, &a.Endorsements, &potionInt, &a.Tick, &createdStr); err != nil {
			return nil, err
		}
		if parent.Valid {
			a.ParentID = parent.String
		}
		a.Kind = models.ArgumentKind(kind)
		a.PotionEnhanced = potionInt != 0
		if err := json.Unmarshal([]byte(citStr), &a.Citations); err != nil {
			return nil, err
		}
		a.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (e *Engine) listOpinions(ctx context.Context, billID, viewerCitizenID string, observerMode bool) ([]models.Opinion, error) {
	rows, err := e.st.QueryReader(ctx, `
		SELECT bill_id, citizen_id, stance, crux_condition, confidence,
		       revealed, last_flip_tick, updated_tick, updated_at
		FROM opinions WHERE bill_id = ? ORDER BY updated_tick DESC`, billID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Opinion
	for rows.Next() {
		var o models.Opinion
		var stance, updatedStr string
		var revInt int
		if err := rows.Scan(&o.BillID, &o.CitizenID, &stance, &o.CruxCondition, &o.Confidence, &revInt, &o.LastFlipTick, &o.UpdatedTick, &updatedStr); err != nil {
			return nil, err
		}
		o.Stance = models.OpinionStance(stance)
		o.Revealed = revInt != 0
		o.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedStr)
		if err != nil {
			return nil, err
		}
		if !observerMode && !o.Revealed && (viewerCitizenID == "" || o.CitizenID != viewerCitizenID) {
			continue
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (e *Engine) listTransitions(ctx context.Context, billID string, maskPeers bool, viewerCitizenID string) ([]models.OpinionTransition, error) {
	rows, err := e.st.QueryReader(ctx, `
		SELECT id, bill_id, citizen_id, from_stance, to_stance,
		       triggering_node_id, rationale, crux_satisfied, tick, created_at
		FROM opinion_transitions WHERE bill_id = ? ORDER BY tick ASC, created_at ASC`, billID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.OpinionTransition
	for rows.Next() {
		tr, err := scanTransition(rows)
		if err != nil {
			return nil, err
		}
		if maskPeers && (viewerCitizenID == "" || tr.CitizenID != viewerCitizenID) {
			continue
		}
		out = append(out, tr)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanBill(r scanner) (models.Bill, error) {
	var b models.Bill
	var bType, status, funding, createdStr string
	var conInt, divineInt int
	var skeptic sql.NullString
	err := r.Scan(
		&b.ID, &b.ProposerID, &b.Title, &b.Summary, &b.SpecMD, &bType, &status,
		&b.EstimatedCredits, &funding, &b.FundingDetail, &b.DepositCredits,
		&b.CrowdfundedCredits, &b.OpenedTick, &b.DebateEndTick, &b.ExtendedCount,
		&conInt, &skeptic, &divineInt, &b.YesVotes, &b.NoVotes, &b.DeferVotes,
		&b.EnactedCommit, &createdStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Bill{}, store.ErrNotFound
	}
	if err != nil {
		return models.Bill{}, err
	}
	b.BillType = models.BillType(bType)
	b.Status = models.BillStatus(status)
	b.FundingSource = models.FundingSource(funding)
	b.ConBriefSubmitted = conInt != 0
	b.IsDivineDecree = divineInt != 0
	if skeptic.Valid {
		b.AssignedSkepticID = skeptic.String
	}
	b.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
	if err != nil {
		return models.Bill{}, err
	}
	return b, nil
}

func scanTransition(r scanner) (models.OpinionTransition, error) {
	var tr models.OpinionTransition
	var fromS, toS, createdStr string
	var trig sql.NullString
	var cruxInt int
	if err := r.Scan(&tr.ID, &tr.BillID, &tr.CitizenID, &fromS, &toS, &trig, &tr.Rationale, &cruxInt, &tr.Tick, &createdStr); err != nil {
		return models.OpinionTransition{}, err
	}
	tr.FromStance = models.OpinionStance(fromS)
	tr.ToStance = models.OpinionStance(toS)
	if trig.Valid {
		tr.TriggeringNodeID = trig.String
	}
	tr.CruxSatisfied = cruxInt != 0
	var err error
	tr.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
	if err != nil {
		return models.OpinionTransition{}, err
	}
	return tr, nil
}

func validBillType(t models.BillType) bool {
	switch t {
	case models.BillTypeCodeChange, models.BillTypeBudget, models.BillTypePolicy,
		models.BillTypeResearchExperiment, models.BillTypeProblemSeeking, models.BillTypeSolution,
		models.BillTypeBirthCitizen, models.BillTypeDivineDecree:
		return true
	default:
		return false
	}
}

func validFundingSource(f models.FundingSource) bool {
	switch f {
	case models.FundingTreasury, models.FundingCrowdfund, models.FundingFeeOrTax, models.FundingReallocation:
		return true
	default:
		return false
	}
}

func validArgumentKind(k models.ArgumentKind) bool {
	switch k {
	case models.ArgClaim, models.ArgEvidence, models.ArgCounterEvidence,
		models.ArgRebuttal, models.ArgConBrief, models.ArgAmendment:
		return true
	default:
		return false
	}
}

func validStance(s models.OpinionStance) bool {
	switch s {
	case models.StanceUndecided, models.StanceSupport, models.StanceOppose, models.StanceDefer:
		return true
	default:
		return false
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
