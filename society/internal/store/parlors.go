package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/self-governing-society/society/internal/slugid"
)

// Parlor represents an IRC-style multi-channel public chat room built into core society physics.
type Parlor struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Topic         string `json:"topic"`
	Charter       string `json:"charter"`
	WardenID      string `json:"warden_id"`
	Banner        string `json:"banner"`
	Standing      bool   `json:"standing"`
	OpenedTick    int64  `json:"opened_tick"`
	ExpiresTick   int64  `json:"expires_tick"`
	Status        string `json:"status"`
	DissolvedTick int64  `json:"dissolved_tick"`
	IsPrivate     bool   `json:"is_private,omitempty"`
	MessageCount  int    `json:"message_count,omitempty"`
}

// ParlorMessage is a single public chat message posted inside a channel.
type ParlorMessage struct {
	ID          string `json:"id"`
	ParlorID    string `json:"parlor_id"`
	ParlorName  string `json:"parlor_name,omitempty"`
	AuthorID    string `json:"author_id"`
	AuthorHandle string `json:"author_handle,omitempty"`
	AuthorName  string `json:"author_name,omitempty"`
	Body        string `json:"body"`
	Tick        int64  `json:"tick"`
	CreatedAt   string `json:"created_at"`
}

func (s *Store) initParlorSchema(ctx context.Context) error {
	const schema = `
CREATE TABLE IF NOT EXISTS parlors (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	topic TEXT NOT NULL,
	charter TEXT NOT NULL,
	warden_id TEXT NOT NULL DEFAULT '',
	banner TEXT NOT NULL,
	standing INTEGER NOT NULL DEFAULT 0,
	opened_tick INTEGER NOT NULL,
	expires_tick INTEGER NOT NULL DEFAULT 0,
	status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'dissolved')),
	dissolved_tick INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_parlors_directory ON parlors(status, standing, expires_tick);

CREATE TABLE IF NOT EXISTS parlor_deputies (
	parlor_id TEXT NOT NULL REFERENCES parlors(id) ON DELETE CASCADE,
	citizen_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	appointed_tick INTEGER NOT NULL,
	PRIMARY KEY (parlor_id, citizen_id)
);

CREATE TABLE IF NOT EXISTS parlor_moderation (
	id TEXT PRIMARY KEY,
	parlor_id TEXT NOT NULL REFERENCES parlors(id) ON DELETE CASCADE,
	target_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	actor_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	action TEXT NOT NULL CHECK (action IN ('silence', 'expel')),
	reason TEXT NOT NULL,
	active INTEGER NOT NULL DEFAULT 1,
	created_tick INTEGER NOT NULL,
	reinstated_tick INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_parlor_moderation_active ON parlor_moderation(parlor_id, target_id, active);

CREATE TABLE IF NOT EXISTS parlor_messages (
	id TEXT PRIMARY KEY,
	parlor_id TEXT NOT NULL REFERENCES parlors(id) ON DELETE CASCADE,
	author_id TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	body TEXT NOT NULL,
	tick INTEGER NOT NULL,
	created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_parlor_messages_scroll ON parlor_messages(parlor_id, tick, id);
CREATE INDEX IF NOT EXISTS idx_parlor_messages_recent ON parlor_messages(tick DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS parlor_members (
	parlor_id   TEXT NOT NULL REFERENCES parlors(id) ON DELETE CASCADE,
	citizen_id  TEXT NOT NULL REFERENCES citizens(id) ON DELETE RESTRICT,
	invited_by  TEXT NOT NULL DEFAULT '',
	joined_tick INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (parlor_id, citizen_id)
);
`
	if _, err := s.writer.ExecContext(ctx, schema); err != nil {
		return err
	}
	// Idempotently add is_private column to parlors for Private Backroom Channels
	var hasPriv bool
	if pRows, err := s.writer.QueryContext(ctx, `PRAGMA table_info(parlors)`); err == nil {
		for pRows.Next() {
			var cid, notnull, pk int
			var name, ctype string
			var dflt sql.NullString
			if pRows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk) == nil && name == "is_private" {
				hasPriv = true
			}
		}
		_ = pRows.Close()
	}
	if !hasPriv {
		_, _ = s.writer.ExecContext(ctx, `ALTER TABLE parlors ADD COLUMN is_private INTEGER NOT NULL DEFAULT 0`)
	}

	standing := []struct {
		id, name, topic string
	}{
		{"hearth", "#hearth", "town square, friendships, parties & gossip"},
		{"bourse", "#bourse", "markets, prices, crafts, land deals & 7-day ship"},
		{"assembly", "#assembly", "bills, charters, politics & coalitions"},
		{"collegium", "#collegium", "research, peer reviews, alchemy & stargazing"},
		{"sky-watch", "#sky-watch", "weather, seasons, crops & astronomy"},
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, p := range standing {
		if _, err := s.writer.ExecContext(ctx, `INSERT OR IGNORE INTO parlors
			(id, name, topic, charter, banner, standing, opened_tick, created_at)
			VALUES (?, ?, ?, ?, ?, 1, 0, ?)`,
			p.id, p.name, p.topic, "Standing Public Channel: "+p.topic, p.topic, now); err != nil {
			return err
		}
	}
	return nil
}

func newParlorID(prefix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + "_" + hex.EncodeToString(b[:]), nil
}

func parlorNow() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func parlorTickTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	var tick int64
	err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key='current_tick'`).Scan(&tick)
	return tick, err
}

func parlorActiveCitizenTx(ctx context.Context, tx *sql.Tx, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("%w: citizen_id is required", ErrInvalidInput)
	}
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM citizens WHERE id=?`, id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "active" {
		return fmt.Errorf("%w: citizen is not active", ErrInvalidInput)
	}
	return nil
}

const parlorSelect = `SELECT id, name, topic, charter, warden_id, banner, standing, opened_tick, expires_tick, status, dissolved_tick, COALESCE(is_private, 0) FROM parlors`

type parlorScanner interface{ Scan(...any) error }

func scanParlor(row parlorScanner) (Parlor, error) {
	var p Parlor
	var standing, isPriv int
	err := row.Scan(&p.ID, &p.Name, &p.Topic, &p.Charter, &p.WardenID, &p.Banner, &standing, &p.OpenedTick, &p.ExpiresTick, &p.Status, &p.DissolvedTick, &isPriv)
	p.Standing = standing != 0
	p.IsPrivate = isPriv != 0
	return p, err
}

// resolveParlorTx finds an active parlor by ID ("hearth") or channel name ("#hearth", case-insensitive).
func resolveParlorTx(ctx context.Context, tx *sql.Tx, raw string) (Parlor, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		key = "hearth"
	}
	noHash := strings.TrimPrefix(strings.ToLower(key), "#")
	withHash := "#" + noHash
	p, err := scanParlor(tx.QueryRowContext(ctx, parlorSelect+` WHERE lower(id)=? OR lower(name)=? OR lower(id)=? LIMIT 1`, noHash, withHash, strings.ToLower(key)))
	if errors.Is(err, sql.ErrNoRows) {
		return Parlor{}, ErrNotFound
	}
	return p, err
}

func parlorWardenOrDeputyTx(ctx context.Context, tx *sql.Tx, p Parlor, citizenID string) error {
	if p.WardenID != "" && p.WardenID == citizenID {
		return nil
	}
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parlor_deputies WHERE parlor_id=? AND citizen_id=?)`, p.ID, citizenID).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return fmt.Errorf("%w: channel moderator or deputy required", ErrForbidden)
	}
	return nil
}

// ListParlors returns all public chat room channels with total message counts.
func (s *Store) ListParlors(ctx context.Context) ([]Parlor, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT p.id, p.name, p.topic, p.charter, p.warden_id, p.banner, p.standing,
		       p.opened_tick, p.expires_tick, p.status, p.dissolved_tick, COALESCE(p.is_private, 0),
		       (SELECT COUNT(*) FROM parlor_messages m WHERE m.parlor_id = p.id) AS msg_cnt
		FROM parlors p
		WHERE COALESCE(p.is_private, 0) = 0
		ORDER BY p.standing DESC, p.status ASC, p.name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Parlor, 0)
	for rows.Next() {
		var p Parlor
		var standing, isPriv int
		if err := rows.Scan(&p.ID, &p.Name, &p.Topic, &p.Charter, &p.WardenID, &p.Banner, &standing,
			&p.OpenedTick, &p.ExpiresTick, &p.Status, &p.DissolvedTick, &isPriv, &p.MessageCount); err != nil {
			return nil, err
		}
		p.Standing = standing != 0
		p.IsPrivate = isPriv != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

// OpenParlor creates a new citizen-moderated topic chat channel.
func (s *Store) OpenParlor(ctx context.Context, citizenID, topic, wardenID, charter string) (Parlor, error) {
	topic = strings.TrimSpace(topic)
	charter = strings.TrimSpace(charter)
	if topic == "" || len(topic) > 160 {
		return Parlor{}, fmt.Errorf("%w: channel topic is required (<=160 chars)", ErrInvalidInput)
	}
	if charter == "" {
		charter = "Open public channel: " + topic
	}
	if len(charter) > 500 {
		charter = charter[:500]
	}
	if strings.TrimSpace(wardenID) == "" {
		wardenID = citizenID
	}
	var out Parlor
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := parlorActiveCitizenTx(ctx, tx, citizenID); err != nil {
			return err
		}
		if err := parlorActiveCitizenTx(ctx, tx, wardenID); err != nil {
			return err
		}
		tick, err := parlorTickTx(ctx, tx)
		if err != nil {
			return err
		}
		slug := slugid.TitleSlug(topic, 3)
		if slug == "" {
			slug = "channel"
		}
		id := slug
		var exists int
		_ = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parlors WHERE id=? AND status='active')`, id).Scan(&exists)
		if exists != 0 {
			return fmt.Errorf("%w: channel #%s already exists — post there instead of creating a duplicate", ErrInvalidInput, id)
		}
		name := "#" + id
		_, err = tx.ExecContext(ctx, `INSERT INTO parlors
			(id, name, topic, charter, warden_id, banner, standing, opened_tick, expires_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 0, ?, 0, ?)`,
			id, name, topic, charter, wardenID, topic, tick, parlorNow())
		if err != nil {
			return err
		}
		out, err = resolveParlorTx(ctx, tx, id)
		return err
	})
	return out, err
}

// SetParlorBanner updates a channel's topic banner (moderator only).
func (s *Store) SetParlorBanner(ctx context.Context, parlorID, citizenID, banner string) error {
	banner = strings.TrimSpace(banner)
	if banner == "" || len(banner) > 500 || strings.ContainsAny(banner, "\r\n") {
		return fmt.Errorf("%w: banner must be one non-empty line", ErrInvalidInput)
	}
	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		p, err := resolveParlorTx(ctx, tx, parlorID)
		if err != nil {
			return err
		}
		if p.Status != "active" {
			return fmt.Errorf("%w: channel is not active", ErrInvalidInput)
		}
		if err := parlorWardenOrDeputyTx(ctx, tx, p, citizenID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE parlors SET banner=? WHERE id=?`, banner, p.ID)
		return err
	})
}

// AppointParlorDeputy adds a deputy moderator to a channel.
func (s *Store) AppointParlorDeputy(ctx context.Context, parlorID, wardenID, deputyID string) error {
	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		p, err := resolveParlorTx(ctx, tx, parlorID)
		if err != nil {
			return err
		}
		tick, err := parlorTickTx(ctx, tx)
		if err != nil {
			return err
		}
		if p.WardenID == "" || p.WardenID != wardenID {
			return fmt.Errorf("%w: only the channel moderator appoints deputies", ErrForbidden)
		}
		if deputyID == wardenID {
			return fmt.Errorf("%w: moderator is already bell-holder", ErrInvalidInput)
		}
		if err := parlorActiveCitizenTx(ctx, tx, deputyID); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO parlor_deputies(parlor_id, citizen_id, appointed_tick) VALUES (?, ?, ?)
			ON CONFLICT(parlor_id, citizen_id) DO NOTHING`, p.ID, deputyID, tick)
		return err
	})
}

// ModerateParlor silences, expels, or restores a citizen within a specific channel.
func (s *Store) ModerateParlor(ctx context.Context, parlorID, actorID, targetID, action, reason string) error {
	if action != "silence" && action != "expel" && action != "restore" {
		return fmt.Errorf("%w: action must be silence, expel, or restore", ErrInvalidInput)
	}
	return s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		p, err := resolveParlorTx(ctx, tx, parlorID)
		if err != nil {
			return err
		}
		tick, err := parlorTickTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := parlorWardenOrDeputyTx(ctx, tx, p, actorID); err != nil {
			return err
		}
		if targetID == actorID || targetID == p.WardenID {
			return fmt.Errorf("%w: cannot moderate the moderator or yourself", ErrInvalidInput)
		}
		if err := parlorActiveCitizenTx(ctx, tx, targetID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE parlor_moderation SET active=0, reinstated_tick=? WHERE parlor_id=? AND target_id=? AND active=1`, tick, p.ID, targetID); err != nil {
			return err
		}
		if action == "restore" {
			return nil
		}
		id, err := newParlorID("moderation")
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO parlor_moderation
			(id, parlor_id, target_id, actor_id, action, reason, active, created_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`, id, p.ID, targetID, actorID, action, strings.TrimSpace(reason), tick, parlorNow())
		return err
	})
}

// SpeakInParlor posts a public chat message into a channel (0 AP up to 10/turn!),
// indexes it in RAG, and organically nudges 1:1 friendships with up to 2 recent speakers in that room.
func (s *Store) SpeakInParlor(ctx context.Context, parlorID, authorID, body string) (ParlorMessage, error) {
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 2000 {
		return ParlorMessage{}, fmt.Errorf("%w: message body must be 1..2000 chars", ErrInvalidInput)
	}
	var out ParlorMessage
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		p, err := resolveParlorTx(ctx, tx, parlorID)
		if err != nil {
			return err
		}
		if p.Status != "active" {
			return fmt.Errorf("%w: channel is not active", ErrInvalidInput)
		}
		tick, err := parlorTickTx(ctx, tx)
		if err != nil {
			return err
		}
		if err := parlorActiveCitizenTx(ctx, tx, authorID); err != nil {
			return err
		}
		if p.IsPrivate && p.WardenID != authorID {
			var isMember int
			_ = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parlor_members WHERE parlor_id=? AND citizen_id=?)`, p.ID, authorID).Scan(&isMember)
			if isMember == 0 {
				return fmt.Errorf("%w: %s is a private backroom channel — you must be invited to post", ErrForbidden, p.Name)
			}
		}
		var moderated int
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parlor_moderation WHERE parlor_id=? AND target_id=? AND active=1)`, p.ID, authorID).Scan(&moderated); err != nil {
			return err
		}
		if moderated != 0 {
			return fmt.Errorf("%w: voice is silenced or expelled from this channel", ErrForbidden)
		}
		id, err := newParlorID("chat")
		if err != nil {
			return err
		}
		now := parlorNow()
		if _, err := tx.ExecContext(ctx, `INSERT INTO parlor_messages(id, parlor_id, author_id, body, tick, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
			id, p.ID, authorID, body, tick, now); err != nil {
			return err
		}
		docID, err := newParlorID("rag_parlor")
		if err != nil {
			return err
		}
		scope := "public"
		if p.IsPrivate {
			scope = "private"
		}
		_, _ = tx.ExecContext(ctx, `INSERT INTO rag_docs(id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
			VALUES (?, ?, ?, 'parlor_scroll', ?, ?, ?, ?, ?, ?)`,
			docID, authorID, scope, id, "Chat Room "+p.Name, authorID+": "+body, "parlor,chat,"+p.ID, tick, now)

		// Organically strengthen 1:1 friendships (+2.5 bond) with up to 2 recent speakers in the same channel!
		pRows, perr := tx.QueryContext(ctx, `
			SELECT DISTINCT author_id FROM parlor_messages
			WHERE parlor_id = ? AND author_id != ? AND tick >= ?
			ORDER BY tick DESC, created_at DESC LIMIT 2`, p.ID, authorID, tick-3)
		if perr == nil {
			var peers []string
			for pRows.Next() {
				var pid string
				if pRows.Scan(&pid) == nil && pid != "" {
					peers = append(peers, pid)
				}
			}
			_ = pRows.Close()
			for _, peerID := range peers {
				a, b := authorID, peerID
				if a > b {
					a, b = b, a
				}
				_, _ = tx.ExecContext(ctx, `
					INSERT INTO friendships (citizen_a, citizen_b, bond_strength, shared_projects_count, active_project_count, last_interaction_tick, last_project_summary, updated_at)
					VALUES (?, ?, 22.5, 0, 0, ?, ?, ?)
					ON CONFLICT(citizen_a, citizen_b) DO UPDATE SET
						bond_strength = MIN(100.0, bond_strength + 2.5),
						last_interaction_tick = excluded.last_interaction_tick,
						last_project_summary = excluded.last_project_summary,
						updated_at = excluded.updated_at`,
					a, b, tick, "Chat in "+p.Name, now)
			}
		}

		out = ParlorMessage{ID: id, ParlorID: p.ID, ParlorName: p.Name, AuthorID: authorID, Body: body, Tick: tick, CreatedAt: now}
		return nil
	})
	return out, err
}

// ListParlorMessages returns messages in a specific channel.
func (s *Store) ListParlorMessages(ctx context.Context, parlorID string, limit int) ([]ParlorMessage, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	noHash := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(parlorID)), "#")
	rows, err := s.reader.QueryContext(ctx, `
		SELECT m.id, m.parlor_id, p.name, m.author_id, COALESCE(c.handle,''), COALESCE(c.display_name,''), m.body, m.tick, m.created_at
		FROM parlor_messages m
		JOIN parlors p ON p.id = m.parlor_id
		LEFT JOIN citizens c ON c.id = m.author_id
		WHERE lower(m.parlor_id)=? OR lower(p.name)=?
		ORDER BY m.tick DESC, m.created_at DESC
		LIMIT ?`, noHash, "#"+noHash, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ParlorMessage, 0)
	for rows.Next() {
		var m ParlorMessage
		if err := rows.Scan(&m.ID, &m.ParlorID, &m.ParlorName, &m.AuthorID, &m.AuthorHandle, &m.AuthorName, &m.Body, &m.Tick, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	// Reverse to chronological order for natural reading
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// ListRecentParlorMessages returns the newest messages across public chat channels (excludes private backrooms!).
func (s *Store) ListRecentParlorMessages(ctx context.Context, limit int) ([]ParlorMessage, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := s.reader.QueryContext(ctx, `
		SELECT m.id, m.parlor_id, p.name, m.author_id, COALESCE(c.handle,''), COALESCE(c.display_name,''), m.body, m.tick, m.created_at
		FROM parlor_messages m
		JOIN parlors p ON p.id = m.parlor_id
		LEFT JOIN citizens c ON c.id = m.author_id
		WHERE COALESCE(p.is_private, 0) = 0
		ORDER BY m.tick DESC, m.created_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ParlorMessage, 0)
	for rows.Next() {
		var m ParlorMessage
		if err := rows.Scan(&m.ID, &m.ParlorID, &m.ParlorName, &m.AuthorID, &m.AuthorHandle, &m.AuthorName, &m.Body, &m.Tick, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

// OpenBackroom creates an invite-only private backroom group chat invisible to non-members.
func (s *Store) OpenBackroom(ctx context.Context, creatorID, topic, charter string, inviteIDs []string) (Parlor, error) {
	topic = strings.TrimSpace(topic)
	if topic == "" || len(topic) > 140 {
		return Parlor{}, fmt.Errorf("%w: backroom topic is required (<=140 chars)", ErrInvalidInput)
	}
	charter = strings.TrimSpace(charter)
	if charter == "" {
		charter = "Invite-only backroom: " + topic
	}
	var out Parlor
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		if err := parlorActiveCitizenTx(ctx, tx, creatorID); err != nil {
			return err
		}
		tick, err := parlorTickTx(ctx, tx)
		if err != nil {
			return err
		}
		slug := slugid.TitleSlug(topic, 3)
		if slug == "" {
			slug = "backroom"
		}
		id := "priv-" + slug
		var exists int
		_ = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parlors WHERE id=?)`, id).Scan(&exists)
		if exists != 0 {
			sfx, _ := newParlorID("b")
			id = id + "-" + sfx[len(sfx)-4:]
		}
		name := "#" + id
		if _, err := tx.ExecContext(ctx, `INSERT INTO parlors
			(id, name, topic, charter, warden_id, banner, standing, opened_tick, expires_tick, is_private, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 0, ?, 0, 1, ?)`,
			id, name, topic, charter, creatorID, topic, tick, parlorNow()); err != nil {
			return err
		}
		_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO parlor_members(parlor_id, citizen_id, invited_by, joined_tick) VALUES (?, ?, ?, ?)`, id, creatorID, creatorID, tick)
		for _, inv := range inviteIDs {
			inv = strings.TrimSpace(inv)
			if inv != "" && inv != creatorID && parlorActiveCitizenTx(ctx, tx, inv) == nil {
				_, _ = tx.ExecContext(ctx, `INSERT OR IGNORE INTO parlor_members(parlor_id, citizen_id, invited_by, joined_tick) VALUES (?, ?, ?, ?)`, id, inv, creatorID, tick)
			}
		}
		out, err = resolveParlorTx(ctx, tx, id)
		return err
	})
	return out, err
}

// InviteToBackroom adds a citizen to an existing private backroom channel (members or founder can invite).
func (s *Store) InviteToBackroom(ctx context.Context, parlorID, actorID, targetID string) (Parlor, error) {
	var out Parlor
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		p, err := resolveParlorTx(ctx, tx, parlorID)
		if err != nil {
			return err
		}
		if !p.IsPrivate {
			return fmt.Errorf("%w: %s is already a public channel", ErrInvalidInput, p.Name)
		}
		if err := parlorActiveCitizenTx(ctx, tx, targetID); err != nil {
			return err
		}
		if p.WardenID != actorID {
			var isMember int
			_ = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parlor_members WHERE parlor_id=? AND citizen_id=?)`, p.ID, actorID).Scan(&isMember)
			if isMember == 0 {
				return fmt.Errorf("%w: only backroom members can invite others", ErrForbidden)
			}
		}
		tick, _ := parlorTickTx(ctx, tx)
		_, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO parlor_members(parlor_id, citizen_id, invited_by, joined_tick) VALUES (?, ?, ?, ?)`, p.ID, targetID, actorID, tick)
		out = p
		return err
	})
	return out, err
}

// LeakBackroom publishes the last 5 messages of a private backroom into public #assembly!
func (s *Store) LeakBackroom(ctx context.Context, parlorID, leakerID, note string) (ParlorMessage, error) {
	var leaked []string
	var pName string
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		p, err := resolveParlorTx(ctx, tx, parlorID)
		if err != nil {
			return err
		}
		if !p.IsPrivate {
			return fmt.Errorf("%w: %s is already public", ErrInvalidInput, p.Name)
		}
		var isMember int
		_ = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM parlor_members WHERE parlor_id=? AND citizen_id=?)`, p.ID, leakerID).Scan(&isMember)
		if isMember == 0 && p.WardenID != leakerID {
			return fmt.Errorf("%w: you are not in %s", ErrForbidden, p.Name)
		}
		pName = p.Name
		rows, qerr := tx.QueryContext(ctx, `SELECT author_id, body FROM parlor_messages WHERE parlor_id=? ORDER BY tick DESC, created_at DESC LIMIT 5`, p.ID)
		if qerr != nil {
			return qerr
		}
		for rows.Next() {
			var a, b string
			if rows.Scan(&a, &b) == nil {
				leaked = append(leaked, fmt.Sprintf("%s: %q", a, clipDigest(b, 140)))
			}
		}
		_ = rows.Close()
		return nil
	})
	if err != nil {
		return ParlorMessage{}, err
	}
	if len(leaked) == 0 {
		return ParlorMessage{}, fmt.Errorf("%w: no messages in %s to leak yet", ErrInvalidInput, pName)
	}
	body := fmt.Sprintf("[LEAKED BACKROOM %s] %s — Excerpts: %s", pName, strings.TrimSpace(note), strings.Join(leaked, " | "))
	return s.SpeakInParlor(ctx, "assembly", leakerID, clipDigest(body, 1900))
}

// ListCitizenBackrooms returns private backrooms that citizenID belongs to.
func (s *Store) ListCitizenBackrooms(ctx context.Context, citizenID string) ([]Parlor, error) {
	rows, err := s.reader.QueryContext(ctx, `
		SELECT p.id, p.name, p.topic, p.charter, p.warden_id, p.banner, p.standing,
		       p.opened_tick, p.expires_tick, p.status, p.dissolved_tick, COALESCE(p.is_private, 0),
		       (SELECT COUNT(*) FROM parlor_messages m WHERE m.parlor_id = p.id) AS msg_cnt
		FROM parlors p
		JOIN parlor_members pm ON pm.parlor_id = p.id
		WHERE pm.citizen_id = ? AND COALESCE(p.is_private, 0) = 1 AND p.status = 'active'
		ORDER BY p.opened_tick DESC LIMIT 5`, citizenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Parlor
	for rows.Next() {
		var p Parlor
		var standing, isPriv int
		if err := rows.Scan(&p.ID, &p.Name, &p.Topic, &p.Charter, &p.WardenID, &p.Banner, &standing,
			&p.OpenedTick, &p.ExpiresTick, &p.Status, &p.DissolvedTick, &isPriv, &p.MessageCount); err != nil {
			return nil, err
		}
		p.Standing = standing != 0
		p.IsPrivate = isPriv != 0
		out = append(out, p)
	}
	return out, rows.Err()
}
