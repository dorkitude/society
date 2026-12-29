package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lux-society/society/internal/models"
)

// CitizenProfileUpdate updates a citizen's fantasy race, house, profession, and optionally soul/worldview.
type CitizenProfileUpdate struct {
	Race        string `json:"race"`
	HouseID     string `json:"house_id"`
	HouseName   string `json:"house_name"`
	EstateTier  string `json:"estate_tier"`
	Profession  string `json:"profession"`
	GuildName   string `json:"guild_name"`
	SoulMD      string `json:"soul_md,omitempty"`
	WorldviewMD string `json:"worldview_md,omitempty"`
}

// UpsertHouse creates or updates a Great House, Merchant Dynasty, Academic College, or Clan.
func (s *Store) UpsertHouse(ctx context.Context, h models.House) (models.House, error) {
	h.ID = strings.TrimSpace(h.ID)
	h.Name = strings.TrimSpace(h.Name)
	if h.ID == "" || h.Name == "" {
		return models.House{}, fmt.Errorf("%w: house id and name required", ErrInvalidInput)
	}
	if h.CreatedAt.IsZero() {
		h.CreatedAt = time.Now().UTC()
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO houses (id, name, kind, estate_tier, head_citizen_id, motto, rivalry_note, created_tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			kind = excluded.kind,
			estate_tier = excluded.estate_tier,
			head_citizen_id = CASE WHEN excluded.head_citizen_id != '' THEN excluded.head_citizen_id ELSE houses.head_citizen_id END,
			motto = excluded.motto,
			rivalry_note = excluded.rivalry_note`,
		h.ID, h.Name, h.Kind, h.EstateTier, h.HeadCitizenID, h.Motto, h.RivalryNote,
		h.CreatedTick, h.CreatedAt.Format(time.RFC3339Nano),
	)
	return h, err
}

// ListHouses returns all registered Houses, Dynasties, Colleges, and Clans.
func (s *Store) ListHouses(ctx context.Context) ([]models.House, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT id, name, kind, estate_tier, head_citizen_id, motto, rivalry_note, created_tick, created_at
		FROM houses ORDER BY estate_tier ASC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.House
	for rows.Next() {
		var h models.House
		var createdStr string
		if err := rows.Scan(&h.ID, &h.Name, &h.Kind, &h.EstateTier, &h.HeadCitizenID, &h.Motto, &h.RivalryNote, &h.CreatedTick, &createdStr); err != nil {
			return nil, err
		}
		h.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		out = append(out, h)
	}
	return out, rows.Err()
}

// GetHouse fetches a House by ID.
func (s *Store) GetHouse(ctx context.Context, id string) (models.House, error) {
	var h models.House
	var createdStr string
	err := s.reader.QueryRowContext(ctx, `
		SELECT id, name, kind, estate_tier, head_citizen_id, motto, rivalry_note, created_tick, created_at
		FROM houses WHERE id = ?`, id).Scan(
		&h.ID, &h.Name, &h.Kind, &h.EstateTier, &h.HeadCitizenID, &h.Motto, &h.RivalryNote, &h.CreatedTick, &createdStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.House{}, ErrNotFound
	}
	if err != nil {
		return models.House{}, err
	}
	h.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
	return h, nil
}

// UpdateCitizenProfile updates fantasy identity fields and keeps the FTS5 worldview index in sync.
func (s *Store) UpdateCitizenProfile(ctx context.Context, citizenID string, up CitizenProfileUpdate) error {
	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE citizens
			SET race = COALESCE(NULLIF(?, ''), race),
			    house_id = ?,
			    house_name = COALESCE(NULLIF(?, ''), house_name),
			    estate_tier = COALESCE(NULLIF(?, ''), estate_tier),
			    profession = COALESCE(NULLIF(?, ''), profession),
			    guild_name = COALESCE(NULLIF(?, ''), guild_name),
			    soul_md = CASE WHEN ? != '' THEN ? ELSE soul_md END,
			    worldview_md = CASE WHEN ? != '' THEN ? ELSE worldview_md END
			WHERE id = ?`,
			up.Race, up.HouseID, up.HouseName, up.EstateTier, up.Profession, up.GuildName,
			up.SoulMD, up.SoulMD, up.WorldviewMD, up.WorldviewMD, citizenID,
		)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if n == 0 {
			return ErrNotFound
		}
		if up.WorldviewMD != "" {
			var displayName, handle, role string
			if err := tx.QueryRowContext(ctx, `SELECT display_name, handle, role FROM citizens WHERE id = ?`, citizenID).Scan(&displayName, &handle, &role); err == nil {
				docID := "doc-wv-" + citizenID
				_, _ = tx.ExecContext(ctx, `
					INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
					VALUES (?, ?, 'public', ?, ?, ?, ?, ?, 0, ?)
					ON CONFLICT(id) DO UPDATE SET content = excluded.content, tags = excluded.tags`,
					docID, citizenID, string(models.RAGDocWorldview), citizenID,
					fmt.Sprintf("%s (%s) Public Credo", displayName, handle),
					up.WorldviewMD, role+",worldview,"+handle+","+up.Race+","+up.Profession,
					time.Now().UTC().Format(time.RFC3339Nano),
				)
			}
		}
		return nil
	})
}

// TouchCitizenActionTick updates last_woken_tick always, and last_action_tick ONLY when acted=true
// so Circadian Watch rotation never conflates noop/rejected wakes with earned merit activity!
func (s *Store) TouchCitizenActionTick(ctx context.Context, citizenID string, tick int64, acted bool) error {
	if acted {
		_, err := s.writer.ExecContext(ctx, `UPDATE citizens SET last_woken_tick = MAX(last_woken_tick, ?), last_action_tick = MAX(last_action_tick, ?) WHERE id = ?`, tick, tick, citizenID)
		return err
	}
	_, err := s.writer.ExecContext(ctx, `UPDATE citizens SET last_woken_tick = MAX(last_woken_tick, ?) WHERE id = ?`, tick, citizenID)
	return err
}

// UpsertPublicConstitution refreshes the canonical public Constitution scroll in RAG (pure in-world text).
func (s *Store) UpsertPublicConstitution(ctx context.Context, text string, tick int64) error {
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
		VALUES ('doc-lux-constitution-v1', 'CONSTITUTION', 'public', 'bill', 'constitution', 'Constitution of the Republic of Lux', ?, 'constitution,rules,voting,lux,charter', ?, ?)
		ON CONFLICT(id) DO UPDATE SET content = excluded.content, tick = excluded.tick`,
		text, tick, time.Now().UTC().Format(time.RFC3339Nano),
	)
	return err
}

// CreateRetainer inserts a merit-gated Academy Chair, House Patronage, or Guild Stipend contract.
func (s *Store) CreateRetainer(ctx context.Context, r models.Retainer) (models.Retainer, error) {
	if r.ID == "" {
		r.ID = "ret-" + uuid.NewString()[:12]
	}
	if r.PatronAccount == "" || r.WorkerID == "" || r.AmountCredits <= 0 || r.IntervalTicks <= 0 {
		return models.Retainer{}, fmt.Errorf("%w: invalid retainer fields", ErrInvalidInput)
	}
	if r.CreatedAt.IsZero() {
		r.CreatedAt = time.Now().UTC()
	}
	activeInt := 0
	if r.Active {
		activeInt = 1
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT INTO retainers (id, patron_account, patron_name, worker_id, title, amount_credits, interval_ticks, last_paid_tick, active, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO NOTHING`,
		r.ID, r.PatronAccount, r.PatronName, r.WorkerID, r.Title, r.AmountCredits, r.IntervalTicks, r.LastPaidTick, activeInt, r.CreatedAt.Format(time.RFC3339Nano),
	)
	return r, err
}

// DueRetainer joins a due retainer with the worker's recent activity count to enforce merit-only payouts.
type DueRetainer struct {
	models.Retainer
	WorkerLastActionTick int64 `json:"worker_last_action_tick"`
}

// ListDueRetainers returns active retainers whose interval has elapsed at currentTick AND whose worker
// was active since last_paid_tick (merit-gated — zero sinecures!).
func (s *Store) ListDueRetainers(ctx context.Context, currentTick int64) ([]DueRetainer, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT r.id, r.patron_account, r.patron_name, r.worker_id, r.title, r.amount_credits,
		       r.interval_ticks, r.last_paid_tick, r.active, r.created_at, c.last_action_tick
		FROM retainers r
		JOIN citizens c ON c.id = r.worker_id
		WHERE r.active = 1
		  AND c.status = 'active'
		  AND (? - r.last_paid_tick) >= r.interval_ticks
		  AND c.last_action_tick > r.last_paid_tick`, currentTick)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DueRetainer
	for rows.Next() {
		var dr DueRetainer
		var activeInt int
		var createdStr string
		if err := rows.Scan(
			&dr.ID, &dr.PatronAccount, &dr.PatronName, &dr.WorkerID, &dr.Title, &dr.AmountCredits,
			&dr.IntervalTicks, &dr.LastPaidTick, &activeInt, &createdStr, &dr.WorkerLastActionTick,
		); err != nil {
			return nil, err
		}
		dr.Active = activeInt == 1
		dr.CreatedAt, _ = time.Parse(time.RFC3339Nano, createdStr)
		out = append(out, dr)
	}
	return out, rows.Err()
}

// MarkRetainerPaid advances a retainer's last_paid_tick after genesisd settles the transfer.
func (s *Store) MarkRetainerPaid(ctx context.Context, retainerID string, tick int64) error {
	_, err := s.writer.ExecContext(ctx, `UPDATE retainers SET last_paid_tick = ? WHERE id = ?`, tick, retainerID)
	return err
}

// ScrollReviewResult summarizes a newly filed independent peer review of a treatise/scroll.
type ScrollReviewResult struct {
	Review        models.ScrollReview `json:"review"`
	ListingID     string              `json:"listing_id"`
	AuthorID      string              `json:"author_id"`
	ListingKind   string              `json:"listing_kind"`
	VerifiedCount int                 `json:"verified_count"`
}

// CreateScrollReview records an independent peer review of a marketplace listing (scroll/dossier/newsletter).
func (s *Store) CreateScrollReview(ctx context.Context, listingID, reviewerID, verdict, notes string, tick int64) (ScrollReviewResult, error) {
	verdict = strings.ToLower(strings.TrimSpace(verdict))
	notes = strings.TrimSpace(notes)
	if verdict != "verified" && verdict != "needs_revision" {
		return ScrollReviewResult{}, fmt.Errorf("%w: verdict must be 'verified' or 'needs_revision'", ErrInvalidInput)
	}
	if notes == "" {
		return ScrollReviewResult{}, fmt.Errorf("%w: peer review notes required", ErrInvalidInput)
	}
	if len([]rune(notes)) > 1200 {
		notes = string([]rune(notes)[:1200])
	}
	var res ScrollReviewResult
	now := time.Now().UTC()

	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var revStatus string
		if err := tx.QueryRowContext(ctx, `SELECT status FROM citizens WHERE id = ?`, reviewerID).Scan(&revStatus); err != nil || revStatus != "active" {
			return fmt.Errorf("%w: reviewer must be an active citizen", ErrInvalidInput)
		}
		var authorID, kind, title string
		var active int
		if err := tx.QueryRowContext(ctx, `SELECT seller_id, kind, title, active FROM market_listings WHERE id = ?`, listingID).Scan(&authorID, &kind, &title, &active); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if active != 1 {
			return fmt.Errorf("%w: listing is inactive", ErrInvalidInput)
		}
		if authorID == reviewerID {
			return fmt.Errorf("%w: cannot peer-review your own scroll", ErrInvalidInput)
		}
		var totalReviews int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM scroll_reviews WHERE listing_id = ?`, listingID).Scan(&totalReviews); err != nil {
			return err
		}
		if totalReviews >= 3 {
			return fmt.Errorf("%w: scroll has already completed peer review (3/3)", ErrInvalidInput)
		}
		if tick < 0 {
			_ = tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&tick)
		}

		rev := models.ScrollReview{
			ID:         "rev-" + uuid.NewString()[:12],
			ListingID:  listingID,
			ReviewerID: reviewerID,
			Verdict:    verdict,
			Notes:      notes,
			Tick:       tick,
			CreatedAt:  now,
		}
		_, err := tx.ExecContext(ctx, `
			INSERT INTO scroll_reviews (id, listing_id, reviewer_id, verdict, notes, tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			rev.ID, rev.ListingID, rev.ReviewerID, rev.Verdict, rev.Notes, rev.Tick, rev.CreatedAt.Format(time.RFC3339Nano),
		)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return fmt.Errorf("%w: citizen already peer-reviewed this scroll", ErrInvalidInput)
			}
			return err
		}
		var verifiedCount int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM scroll_reviews WHERE listing_id = ? AND verdict = 'verified'`, listingID).Scan(&verifiedCount); err != nil {
			return err
		}

		// Notify author of the peer review in their inbox!
		_, _ = tx.ExecContext(ctx, `
			INSERT INTO inbox_messages (id, citizen_id, tick, kind, sender_id, subject, body, metadata_json, read_at_tick, created_at)
			VALUES (?, ?, ?, 'system', ?, ?, ?, '{}', NULL, ?)`,
			"msg-"+uuid.NewString(), authorID, tick, reviewerID,
			fmt.Sprintf("Peer Review (%s): %s", verdict, title),
			notes, now.Format(time.RFC3339Nano),
		)

		res = ScrollReviewResult{
			Review:        rev,
			ListingID:     listingID,
			AuthorID:      authorID,
			ListingKind:   kind,
			VerifiedCount: verifiedCount,
		}
		return nil
	})
	return res, err
}

// CitizenCircle summarizes a citizen's personal House, kin, guild peers, active retainers, and unreviewed scrolls.
type CitizenCircle struct {
	House             *models.House     `json:"house,omitempty"`
	IsHouseHead       bool              `json:"is_house_head"`
	KinHandles        []string          `json:"kin_handles,omitempty"`
	RecentKinStances  []string          `json:"recent_kin_stances,omitempty"`
	ActiveRetainers   []models.Retainer `json:"active_retainers,omitempty"`
	UnreviewedScrolls []string          `json:"unreviewed_scrolls,omitempty"`
	UnreadPriority    int               `json:"unread_priority"`
}

// GetCitizenCircle builds the compact "Three-Circle" social context (House Hearth + Guild Hall + Retainers).
func (s *Store) GetCitizenCircle(ctx context.Context, citizenID string) (CitizenCircle, error) {
	var circle CitizenCircle
	var houseID string
	err := s.reader.QueryRowContext(ctx, `SELECT house_id FROM citizens WHERE id = ?`, citizenID).Scan(&houseID)
	if errors.Is(err, sql.ErrNoRows) {
		return circle, ErrNotFound
	}
	if err != nil {
		return circle, err
	}

	if houseID != "" {
		if h, herr := s.GetHouse(ctx, houseID); herr == nil {
			circle.House = &h
			circle.IsHouseHead = h.HeadCitizenID == citizenID
		}
		rows, rerr := s.reader.QueryContext(ctx, `
			SELECT id, handle, profession, race FROM citizens
			WHERE house_id = ? AND id != ? AND status = 'active'
			ORDER BY id ASC LIMIT 8`, houseID, citizenID)
		if rerr == nil {
			for rows.Next() {
				var cid, h, prof, race string
				if rows.Scan(&cid, &h, &prof, &race) == nil {
					circle.KinHandles = append(circle.KinHandles, fmt.Sprintf("%s @%s (%s, %s)", cid, h, prof, race))
				}
			}
			_ = rows.Close()
		}
		// Recent stances of blood kin on currently open bills!
		srows, serr := s.reader.QueryContext(ctx, `
			SELECT c.handle, o.bill_id, o.stance
			FROM opinions o
			JOIN citizens c ON c.id = o.citizen_id
			JOIN bills b ON b.id = o.bill_id
			WHERE c.house_id = ? AND c.id != ? AND o.revealed = 1 AND b.status IN ('debating', 'voting')
			ORDER BY o.updated_tick DESC LIMIT 5`, houseID, citizenID)
		if serr == nil {
			for srows.Next() {
				var h, bid, st string
				if srows.Scan(&h, &bid, &st) == nil {
					circle.RecentKinStances = append(circle.RecentKinStances, fmt.Sprintf("@%s -> %s on %s", h, st, bid))
				}
			}
			_ = srows.Close()
		}
	}

	// Active retainers held by this citizen.
	rrows, err := s.reader.QueryContext(ctx, `
		SELECT id, patron_account, patron_name, worker_id, title, amount_credits, interval_ticks, last_paid_tick, active, created_at
		FROM retainers WHERE worker_id = ? AND active = 1`, citizenID)
	if err == nil {
		for rrows.Next() {
			var r models.Retainer
			var act int
			var cs string
			if rrows.Scan(&r.ID, &r.PatronAccount, &r.PatronName, &r.WorkerID, &r.Title, &r.AmountCredits, &r.IntervalTicks, &r.LastPaidTick, &act, &cs) == nil {
				r.Active = act == 1
				circle.ActiveRetainers = append(circle.ActiveRetainers, r)
			}
		}
		_ = rrows.Close()
	}

	// Up to 3 recent scrolls/dossiers/newsletters still needing peer review (<3 reviews) and not authored/reviewed by this citizen.
	scRows, err := s.reader.QueryContext(ctx, `
		SELECT m.id, m.kind, m.title, m.description, c.handle,
		       (SELECT COUNT(*) FROM scroll_reviews sr WHERE sr.listing_id = m.id AND sr.verdict = 'verified') AS vcnt
		FROM market_listings m
		JOIN citizens c ON c.id = m.seller_id
		WHERE m.active = 1
		  AND m.seller_id != ?
		  AND (SELECT COUNT(*) FROM scroll_reviews sr WHERE sr.listing_id = m.id) < 3
		  AND NOT EXISTS (SELECT 1 FROM scroll_reviews sr WHERE sr.listing_id = m.id AND sr.reviewer_id = ?)
		ORDER BY m.created_tick DESC LIMIT 3`, citizenID, citizenID)
	if err == nil {
		for scRows.Next() {
			var id, kind, title, desc, handle string
			var vcnt int
			if scRows.Scan(&id, &kind, &title, &desc, &handle, &vcnt) == nil {
				rdesc := []rune(strings.TrimSpace(desc))
				if len(rdesc) > 140 {
					desc = string(rdesc[:140]) + "..."
				}
				circle.UnreviewedScrolls = append(circle.UnreviewedScrolls, fmt.Sprintf("%s [%s by @%s, %d verifications]: %s — %s", id, kind, handle, vcnt, title, desc))
			}
		}
		_ = scRows.Close()
	}

	_ = s.reader.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM inbox_messages
		WHERE citizen_id = ? AND read_at_tick IS NULL AND kind IN ('divine_inspiration', 'con_brief_assignment', 'mention', 'reply')`,
		citizenID).Scan(&circle.UnreadPriority)

	return circle, nil
}

// ListPriorityCitizenIDs returns IDs of active citizens with unread high-priority civic interrupts
// (excludes bulk divine_decree & market_sale so quiet citizens aren't starved).
func (s *Store) ListPriorityCitizenIDs(ctx context.Context) ([]string, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT DISTINCT m.citizen_id
		FROM inbox_messages m
		JOIN citizens c ON c.id = m.citizen_id
		WHERE c.status = 'active'
		  AND m.read_at_tick IS NULL
		  AND m.kind IN ('divine_inspiration', 'con_brief_assignment', 'mention', 'reply')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// CensusSummary returns compact counts by race and estate tier for the scalable Town Square Gazette.
type CensusSummary struct {
	TotalActive int            `json:"total_active"`
	ByRace      map[string]int `json:"by_race"`
	ByEstate    map[string]int `json:"by_estate"`
}

func (s *Store) GetCensusSummary(ctx context.Context) (CensusSummary, error) {
	sum := CensusSummary{
		ByRace:   map[string]int{},
		ByEstate: map[string]int{},
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT race, COUNT(*) FROM citizens WHERE status = 'active' GROUP BY race`)
	if err != nil {
		return sum, err
	}
	for rows.Next() {
		var r string
		var n int
		if rows.Scan(&r, &n) == nil {
			sum.ByRace[r] = n
			sum.TotalActive += n
		}
	}
	_ = rows.Close()

	erows, err := s.reader.QueryContext(ctx, `SELECT estate_tier, COUNT(*) FROM citizens WHERE status = 'active' GROUP BY estate_tier`)
	if err == nil {
		for erows.Next() {
			var e string
			var n int
			if erows.Scan(&e, &n) == nil {
				sum.ByEstate[e] = n
			}
		}
		_ = erows.Close()
	}
	return sum, nil
}
