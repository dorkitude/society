package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/models"
)

const (
	// WorldviewWindowTicks defines a 1-day society window (4 ticks/day) for worldview edit rate-limiting.
	WorldviewWindowTicks = 4
	// MaxWorldviewEditsPerWindow prevents rapid persona drift / homogenization.
	MaxWorldviewEditsPerWindow = 2
	// MaxWorldviewDeltaRunes caps how drastically worldview.md can mutate in a single routine edit.
	MaxWorldviewDeltaRunes = 1500
	// MaxWorldviewTotalRunes caps total worldview size across all edits (including paid reflections).
	MaxWorldviewTotalRunes = 10000
)

var validHandleRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

// CreateCitizen inserts a new citizen and indexes their initial public worldview into RAG.
func (s *Store) CreateCitizen(ctx context.Context, c models.Citizen) (models.Citizen, error) {
	c.Handle = strings.ToLower(strings.TrimSpace(c.Handle))
	c.DisplayName = strings.TrimSpace(c.DisplayName)
	if !validHandleRe.MatchString(c.Handle) || c.DisplayName == "" {
		return models.Citizen{}, fmt.Errorf("%w: handle must match %s and display_name is required", ErrInvalidInput, validHandleRe.String())
	}
	if c.Role == "" {
		c.Role = models.RoleGeneral
	}
	if !models.ValidCitizenRole(c.Role) {
		return models.Citizen{}, fmt.Errorf("%w: invalid role %q", ErrInvalidInput, c.Role)
	}
	if c.Race == "" {
		c.Race = "Vesperian Human"
	}
	if c.HouseName == "" {
		c.HouseName = "Freeholder"
	}
	if c.EstateTier == "" {
		c.EstateTier = "freeholder"
	}
	if c.Profession == "" {
		c.Profession = "charter_legist"
	}
	if c.GuildName == "" {
		c.GuildName = "Civic Assembly"
	}
	if c.Status == "" {
		c.Status = models.StatusActive
	}
	if !models.ValidCitizenStatus(c.Status) {
		return models.Citizen{}, fmt.Errorf("%w: invalid status %q", ErrInvalidInput, c.Status)
	}
	if utf8.RuneCountInString(c.WorldviewMD) > MaxWorldviewTotalRunes {
		return models.Citizen{}, fmt.Errorf("%w: worldview exceeds %d runes", ErrInvalidInput, MaxWorldviewTotalRunes)
	}
	if c.ID == "" {
		c.ID = "cit-" + uuid.NewString()
	}
	if c.WorkingMemory.OpenCruxLocks == nil {
		c.WorkingMemory.OpenCruxLocks = map[string]string{}
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}

	genomeJSON, err := json.Marshal(c.Genome)
	if err != nil {
		return models.Citizen{}, fmt.Errorf("marshal genome: %w", err)
	}
	wmJSON, err := json.Marshal(c.WorkingMemory)
	if err != nil {
		return models.Citizen{}, fmt.Errorf("marshal working_memory: %w", err)
	}

	err = s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO citizens (
				id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name,
				status, genome_json, soul_md, worldview_md,
				working_memory_json, created_tick, updated_tick, last_woken_tick, last_action_tick, worldview_edits_in_window,
				worldview_window_start, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, c.Handle, c.DisplayName, string(c.Role), c.Race, c.HouseID, c.HouseName, c.EstateTier, c.Profession, c.GuildName,
			string(c.Status), string(genomeJSON), c.SoulMD, c.WorldviewMD, string(wmJSON),
			c.CreatedTick, c.UpdatedTick, c.LastWokenTick, c.LastActionTick, c.WorldviewEditsInWindow, c.WorldviewWindowStart,
			c.CreatedAt.Format(time.RFC3339Nano),
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed: citizens.handle") {
				return ErrDuplicateHandle
			}
			return fmt.Errorf("insert citizen: %w", err)
		}

		// Index only the citizen's in-universe public worldview (never SoulMD or Genome) into RAG.
		docID := "doc-wv-" + c.ID
		_, err = tx.ExecContext(ctx, `
			INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
			VALUES (?, ?, 'public', ?, ?, ?, ?, ?, ?, ?)`,
			docID, c.ID, string(models.RAGDocWorldview), c.ID,
			fmt.Sprintf("%s (%s) Worldview", c.DisplayName, c.Handle),
			c.WorldviewMD, string(c.Role)+",worldview,"+c.Handle, c.CreatedTick,
			c.CreatedAt.Format(time.RFC3339Nano),
		)
		if err != nil {
			return fmt.Errorf("index initial worldview: %w", err)
		}
		return nil
	})
	if err != nil {
		return models.Citizen{}, err
	}
	return c, nil
}

// GetCitizenPrivate returns the full Citizen record including immutable Genome and SoulMD
// (for genesisd/God/Observer only).
func (s *Store) GetCitizenPrivate(ctx context.Context, id string) (models.Citizen, error) {
	row := s.reader.QueryRowContext(ctx, `
		SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name,
		       status, genome_json, soul_md, worldview_md,
		       working_memory_json, created_tick, updated_tick, last_woken_tick, last_action_tick, worldview_edits_in_window,
		       worldview_window_start, created_at
		FROM citizens WHERE id = ?`, id)
	return scanCitizenPrivate(row)
}

// GetCitizenByHandlePrivate fetches a full Citizen record by normalized handle.
func (s *Store) GetCitizenByHandlePrivate(ctx context.Context, handle string) (models.Citizen, error) {
	norm := strings.ToLower(strings.TrimSpace(handle))
	row := s.reader.QueryRowContext(ctx, `
		SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name,
		       status, genome_json, soul_md, worldview_md,
		       working_memory_json, created_tick, updated_tick, last_woken_tick, last_action_tick, worldview_edits_in_window,
		       worldview_window_start, created_at
		FROM citizens WHERE handle = ?`, norm)
	return scanCitizenPrivate(row)
}

// GetCitizenPublic returns the peer-safe PublicCitizen record directly from public columns
// without ever reading genome_json, soul_md, or working_memory_json.
func (s *Store) GetCitizenPublic(ctx context.Context, id string) (models.PublicCitizen, error) {
	row := s.reader.QueryRowContext(ctx, `
		SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name,
		       status, worldview_md, created_tick, updated_tick, created_at
		FROM citizens WHERE id = ?`, id)
	return scanCitizenPublic(row)
}

// ListCitizensPrivate lists all citizens with full private state (genesisd/God/Observer only).
func (s *Store) ListCitizensPrivate(ctx context.Context, onlyActive bool) ([]models.Citizen, error) {
	q := `
		SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name,
		       status, genome_json, soul_md, worldview_md,
		       working_memory_json, created_tick, updated_tick, last_woken_tick, last_action_tick, worldview_edits_in_window,
		       worldview_window_start, created_at
		FROM citizens`
	if onlyActive {
		q += ` WHERE status = 'active'`
	}
	q += ` ORDER BY created_tick ASC, handle ASC`

	rows, err := s.reader.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Citizen
	for rows.Next() {
		c, err := scanCitizenPrivate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListCitizensPublic lists all citizens projecting only public columns (fast at 1,000 citizens).
func (s *Store) ListCitizensPublic(ctx context.Context, onlyActive bool) ([]models.PublicCitizen, error) {
	q := `
		SELECT id, handle, display_name, role, race, house_id, house_name, estate_tier, profession, guild_name,
		       status, worldview_md, created_tick, updated_tick, created_at
		FROM citizens`
	if onlyActive {
		q += ` WHERE status = 'active'`
	}
	q += ` ORDER BY created_tick ASC, handle ASC`

	rows, err := s.reader.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.PublicCitizen
	for rows.Next() {
		c, err := scanCitizenPublic(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CountActiveCitizens returns the number of active citizens.
func (s *Store) CountActiveCitizens(ctx context.Context) (int, error) {
	var n int
	err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizens WHERE status = 'active'`).Scan(&n)
	return n, err
}

// CountAllCitizens returns the total number of citizens (active + hibernated).
func (s *Store) CountAllCitizens(ctx context.Context) (int, error) {
	var n int
	err := s.reader.QueryRowContext(ctx, `SELECT COUNT(*) FROM citizens`).Scan(&n)
	return n, err
}

// UpdateWorldview updates a citizen's mutable worldview.md with rate-limit, real content-diff
// budget, total-length cap, and monotonic tick guardrails.
// Set paidReflection=true when the citizen spent credits on a Deep Reflection ("Soul Craft") turn.
func (s *Store) UpdateWorldview(ctx context.Context, citizenID, newWorldview string, tick int64, paidReflection bool) error {
	newWorldview = strings.TrimSpace(newWorldview)
	if newWorldview == "" {
		return fmt.Errorf("%w: worldview cannot be empty", ErrInvalidInput)
	}
	if utf8.RuneCountInString(newWorldview) > MaxWorldviewTotalRunes {
		return fmt.Errorf("%w: worldview exceeds maximum %d runes", ErrWorldviewBudgetExceeded, MaxWorldviewTotalRunes)
	}

	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var oldWorldview, displayName, handle, role string
		var editsInWindow int
		var windowStart, updatedTick int64
		err := tx.QueryRowContext(ctx, `
			SELECT worldview_md, display_name, handle, role, worldview_edits_in_window, worldview_window_start, updated_tick
			FROM citizens WHERE id = ?`, citizenID).Scan(
			&oldWorldview, &displayName, &handle, &role, &editsInWindow, &windowStart, &updatedTick,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		if tick < windowStart || tick < updatedTick {
			return fmt.Errorf("%w: tick %d cannot regress below updated_tick=%d / window_start=%d", ErrInvalidInput, tick, updatedTick, windowStart)
		}

		if tick-windowStart >= WorldviewWindowTicks {
			windowStart = tick
			editsInWindow = 0
		}
		if !paidReflection {
			if editsInWindow >= MaxWorldviewEditsPerWindow {
				return ErrWorldviewBudgetExceeded
			}
			delta := contentDiffRunes(oldWorldview, newWorldview)
			if delta > MaxWorldviewDeltaRunes {
				return fmt.Errorf("%w: content diff %d runes exceeds limit %d", ErrWorldviewBudgetExceeded, delta, MaxWorldviewDeltaRunes)
			}
			editsInWindow++
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE citizens
			SET worldview_md = ?, updated_tick = ?, worldview_edits_in_window = ?, worldview_window_start = ?
			WHERE id = ?`,
			newWorldview, tick, editsInWindow, windowStart, citizenID,
		)
		if err != nil {
			return err
		}

		docID := "doc-wv-" + citizenID
		_, err = tx.ExecContext(ctx, `
			INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
			VALUES (?, ?, 'public', ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				content = excluded.content,
				tick = excluded.tick`,
			docID, citizenID, string(models.RAGDocWorldview), citizenID,
			fmt.Sprintf("%s (%s) Worldview", displayName, handle),
			newWorldview, role+",worldview,"+handle, tick, time.Now().UTC().Format(time.RFC3339Nano),
		)
		return err
	})
}

// contentDiffRunes computes true content churn (insertions + deletions in runes) via word-level LCS,
// catching same-length total rewrites that naive |len(a)-len(b)| checks miss.
func contentDiffRunes(oldText, newText string) int {
	oldWords := strings.Fields(oldText)
	newWords := strings.Fields(newText)
	if len(oldWords) == 0 {
		return utf8.RuneCountInString(newText)
	}
	if len(newWords) == 0 {
		return utf8.RuneCountInString(oldText)
	}

	// Weighted LCS where matching word w saves utf8.RuneCountInString(w) runes on each side.
	// Using 2 rolling rows keeps memory O(len(newWords)).
	n := len(newWords)
	prev := make([]int, n+1)
	curr := make([]int, n+1)
	totalOld := 0
	for _, w := range oldWords {
		totalOld += utf8.RuneCountInString(w)
	}
	totalNew := 0
	newLens := make([]int, n)
	for j, w := range newWords {
		l := utf8.RuneCountInString(w)
		newLens[j] = l
		totalNew += l
	}

	for _, ow := range oldWords {
		for j := 0; j < n; j++ {
			if ow == newWords[j] {
				curr[j+1] = prev[j] + newLens[j]
			} else if prev[j+1] >= curr[j] {
				curr[j+1] = prev[j+1]
			} else {
				curr[j+1] = curr[j]
			}
		}
		prev, curr = curr, prev
		clear(curr)
	}
	common := prev[n]
	return (totalOld - common) + (totalNew - common)
}

// UpdateWorkingMemory persists a citizen's compact operational state (capped at 4 KiB to prevent prompt bloat).
func (s *Store) UpdateWorkingMemory(ctx context.Context, citizenID string, wm models.WorkingMemory, tick int64) error {
	if wm.OpenCruxLocks == nil {
		wm.OpenCruxLocks = map[string]string{}
	}
	raw, err := json.Marshal(wm)
	if err != nil {
		return err
	}
	if len(raw) > 4096 {
		return fmt.Errorf("%w: working_memory exceeds 4096 bytes", ErrInvalidInput)
	}
	res, err := s.writer.ExecContext(ctx, `UPDATE citizens SET working_memory_json = ?, updated_tick = MAX(updated_tick, ?) WHERE id = ?`, string(raw), tick, citizenID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateCitizenModel updates a citizen's Fireworks model_id and/or adapter_id (for v2 LoRA upgrades).
// Passing nil for either pointer preserves the existing value; passing a pointer to "" explicitly clears AdapterID.
func (s *Store) UpdateCitizenModel(ctx context.Context, citizenID string, modelID, adapterID *string, tick int64) error {
	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var rawGenome string
		if err := tx.QueryRowContext(ctx, `SELECT genome_json FROM citizens WHERE id = ?`, citizenID).Scan(&rawGenome); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		var g models.Genome
		if err := json.Unmarshal([]byte(rawGenome), &g); err != nil {
			return err
		}
		if modelID != nil && strings.TrimSpace(*modelID) != "" {
			g.ModelID = strings.TrimSpace(*modelID)
		}
		if adapterID != nil {
			g.AdapterID = strings.TrimSpace(*adapterID)
		}
		updated, err := json.Marshal(g)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE citizens SET genome_json = ?, updated_tick = MAX(updated_tick, ?) WHERE id = ?`, string(updated), tick, citizenID)
		return err
	})
}

// PushInbox appends an event-sourced notification to a citizen's inbox.
func (s *Store) PushInbox(ctx context.Context, msg models.InboxMessage) (models.InboxMessage, error) {
	if msg.CitizenID == "" || strings.TrimSpace(msg.Subject) == "" {
		return models.InboxMessage{}, fmt.Errorf("%w: citizen_id and subject required", ErrInvalidInput)
	}
	if msg.ID == "" {
		msg.ID = "msg-" + uuid.NewString()
	}
	if msg.CreatedAt.IsZero() {
		msg.CreatedAt = time.Now().UTC()
	}
	if msg.Metadata == nil {
		msg.Metadata = map[string]string{}
	}
	metaJSON, err := json.Marshal(msg.Metadata)
	if err != nil {
		return models.InboxMessage{}, err
	}

	_, err = s.writer.ExecContext(ctx, `
		INSERT INTO inbox_messages (id, citizen_id, tick, kind, sender_id, subject, body, metadata_json, read_at_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)`,
		msg.ID, msg.CitizenID, msg.Tick, string(msg.Kind), msg.SenderID,
		msg.Subject, msg.Body, string(metaJSON), msg.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return models.InboxMessage{}, err
	}
	return msg, nil
}

// ListUnreadInbox returns unread notifications for a citizen in chronological order.
func (s *Store) ListUnreadInbox(ctx context.Context, citizenID string, limit int) ([]models.InboxMessage, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, citizen_id, tick, kind, sender_id, subject, body, metadata_json, read_at_tick, created_at
		FROM inbox_messages
		WHERE citizen_id = ? AND read_at_tick IS NULL
		ORDER BY tick ASC, created_at ASC
		LIMIT ?`, citizenID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.InboxMessage
	for rows.Next() {
		var m models.InboxMessage
		var kind, metaStr, createdStr string
		var readTick sql.NullInt64
		if err := rows.Scan(&m.ID, &m.CitizenID, &m.Tick, &kind, &m.SenderID, &m.Subject, &m.Body, &metaStr, &readTick, &createdStr); err != nil {
			return nil, err
		}
		m.Kind = models.InboxKind(kind)
		if readTick.Valid {
			v := readTick.Int64
			m.ReadAtTick = &v
		}
		if err := json.Unmarshal([]byte(metaStr), &m.Metadata); err != nil {
			return nil, fmt.Errorf("unmarshal inbox metadata for %s: %w", m.ID, err)
		}
		createdAt, err := time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			return nil, fmt.Errorf("parse inbox created_at for %s: %w", m.ID, err)
		}
		m.CreatedAt = createdAt
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListRecentProvidence returns recent divine_inspiration and divine_decree messages for a citizen
// within [minTick, ∞) regardless of read status, so God's whispers remain active epiphanies!
func (s *Store) ListRecentProvidence(ctx context.Context, citizenID string, minTick int64) ([]models.InboxMessage, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, citizen_id, tick, kind, sender_id, subject, body, metadata_json, read_at_tick, created_at
		FROM inbox_messages
		WHERE citizen_id = ? AND kind IN ('divine_inspiration', 'divine_decree') AND tick >= ?
		ORDER BY tick DESC, created_at DESC
		LIMIT 10`, citizenID, minTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.InboxMessage
	for rows.Next() {
		var m models.InboxMessage
		var kind, metaStr, createdStr string
		var readTick sql.NullInt64
		if err := rows.Scan(&m.ID, &m.CitizenID, &m.Tick, &kind, &m.SenderID, &m.Subject, &m.Body, &metaStr, &readTick, &createdStr); err != nil {
			return nil, err
		}
		m.Kind = models.InboxKind(kind)
		if readTick.Valid {
			v := readTick.Int64
			m.ReadAtTick = &v
		}
		if err := json.Unmarshal([]byte(metaStr), &m.Metadata); err != nil {
			return nil, err
		}
		m.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// MarkInboxRead marks specific inbox message IDs as read at the given tick.
func (s *Store) MarkInboxRead(ctx context.Context, citizenID string, msgIDs []string, tick int64) error {
	if len(msgIDs) == 0 {
		return nil
	}
	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		for _, id := range msgIDs {
			if _, err := tx.ExecContext(ctx, `UPDATE inbox_messages SET read_at_tick = ? WHERE id = ? AND citizen_id = ? AND read_at_tick IS NULL`, tick, id, citizenID); err != nil {
				return err
			}
		}
		return nil
	})
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanCitizenPrivate(r rowScanner) (models.Citizen, error) {
	var c models.Citizen
	var role, status, genomeStr, wmStr, createdStr string
	err := r.Scan(
		&c.ID, &c.Handle, &c.DisplayName, &role,
		&c.Race, &c.HouseID, &c.HouseName, &c.EstateTier, &c.Profession, &c.GuildName,
		&status, &genomeStr, &c.SoulMD, &c.WorldviewMD, &wmStr,
		&c.CreatedTick, &c.UpdatedTick, &c.LastWokenTick, &c.LastActionTick, &c.WorldviewEditsInWindow,
		&c.WorldviewWindowStart, &createdStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.Citizen{}, ErrNotFound
	}
	if err != nil {
		return models.Citizen{}, err
	}
	c.Role = models.CitizenRole(role)
	c.Status = models.CitizenStatus(status)
	if err := json.Unmarshal([]byte(genomeStr), &c.Genome); err != nil {
		return models.Citizen{}, fmt.Errorf("unmarshal genome for %s: %w", c.ID, err)
	}
	if err := json.Unmarshal([]byte(wmStr), &c.WorkingMemory); err != nil {
		return models.Citizen{}, fmt.Errorf("unmarshal working_memory for %s: %w", c.ID, err)
	}
	if c.WorkingMemory.OpenCruxLocks == nil {
		c.WorkingMemory.OpenCruxLocks = map[string]string{}
	}
	createdAt, err := time.Parse(time.RFC3339Nano, createdStr)
	if err != nil {
		return models.Citizen{}, fmt.Errorf("parse citizen created_at for %s: %w", c.ID, err)
	}
	c.CreatedAt = createdAt
	return c, nil
}

func scanCitizenPublic(r rowScanner) (models.PublicCitizen, error) {
	var c models.PublicCitizen
	var role, status, createdStr string
	err := r.Scan(
		&c.ID, &c.Handle, &c.DisplayName, &role,
		&c.Race, &c.HouseID, &c.HouseName, &c.EstateTier, &c.Profession, &c.GuildName,
		&status, &c.WorldviewMD, &c.CreatedTick, &c.UpdatedTick, &createdStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.PublicCitizen{}, ErrNotFound
	}
	if err != nil {
		return models.PublicCitizen{}, err
	}
	c.Role = models.CitizenRole(role)
	c.Status = models.CitizenStatus(status)
	createdAt, err := time.Parse(time.RFC3339Nano, createdStr)
	if err != nil {
		return models.PublicCitizen{}, fmt.Errorf("parse public citizen created_at for %s: %w", c.ID, err)
	}
	c.CreatedAt = createdAt
	return c, nil
}
