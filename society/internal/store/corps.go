package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/self-governing-society/society/internal/slugid"
)

// Corporation is a privately chartered organization.
type Corporation struct {
	ID             string `json:"id"`
	FounderID      string `json:"founder_id"`
	Name           string `json:"name"`
	Purpose        string `json:"purpose"`
	InitialCapital int64  `json:"initial_capital"`
	CreatedTick    int64  `json:"created_tick"`
	CreatedAt      string `json:"created_at"`
}

// CorporationInput contains the fields accepted when chartering a corporation.
type CorporationInput struct {
	FounderID      string `json:"founder_id"`
	Name           string `json:"name"`
	Purpose        string `json:"purpose"`
	InitialCapital int64  `json:"initial_capital"`
}

// PredictionMarket is a corporation-associated binary prediction market.
type PredictionMarket struct {
	ID          string `json:"id"`
	CorpID      string `json:"corp_id"`
	CreatorID   string `json:"creator_id"`
	Question    string `json:"question"`
	Category    string `json:"category"`
	Status      string `json:"status"`
	Outcome     string `json:"outcome"`
	YesPool     int64  `json:"yes_pool"`
	NoPool      int64  `json:"no_pool"`
	ResolveTick int64  `json:"resolve_tick"`
	CreatedTick int64  `json:"created_tick"`
	CreatedAt   string `json:"created_at"`
}

// PredictionMarketInput contains the fields accepted when opening a market.
type PredictionMarketInput struct {
	CorpID      string `json:"corp_id"`
	CreatorID   string `json:"creator_id"`
	Question    string `json:"question"`
	Category    string `json:"category"`
	ResolveTick int64  `json:"resolve_tick"`
}

// PredictionBet records one citizen's stake on a binary outcome.
type PredictionBet struct {
	ID        string `json:"id"`
	MarketID  string `json:"market_id"`
	CitizenID string `json:"citizen_id"`
	Side      string `json:"side"`
	Amount    int64  `json:"amount"`
	Tick      int64  `json:"tick"`
	CreatedAt string `json:"created_at"`
}

// PredictionPayout is the integer credit amount owed to a citizen.
type PredictionPayout struct {
	CitizenID string `json:"citizen_id"`
	Amount    int64  `json:"amount"`
}

// CreateCorporation charters a corporation with a readable, collision-resistant ID.
func (s *Store) CreateCorporation(ctx context.Context, in CorporationInput) (Corporation, error) {
	in.FounderID = strings.TrimSpace(in.FounderID)
	in.Name = strings.TrimSpace(in.Name)
	in.Purpose = strings.TrimSpace(in.Purpose)
	if in.FounderID == "" {
		return Corporation{}, fmt.Errorf("%w: founder_id is required", ErrInvalidInput)
	}
	if in.Name == "" {
		return Corporation{}, fmt.Errorf("%w: name is required", ErrInvalidInput)
	}
	if in.InitialCapital < 0 {
		return Corporation{}, fmt.Errorf("%w: initial_capital must be nonnegative", ErrInvalidInput)
	}

	c := Corporation{
		ID:             slugid.TitleSlug(in.Name, 4) + "-" + slugid.WordCypher(2),
		FounderID:      in.FounderID,
		Name:           in.Name,
		Purpose:        in.Purpose,
		InitialCapital: in.InitialCapital,
		CreatedAt:      time.Now().UTC().Format(time.RFC3339Nano),
	}
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		tick, err := corpsCurrentTick(ctx, tx)
		if err != nil {
			return err
		}
		c.CreatedTick = tick
		_, err = tx.ExecContext(ctx, `INSERT INTO corporations
			(id, founder_id, name, purpose, initial_capital, created_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, c.ID, c.FounderID, c.Name, c.Purpose,
			c.InitialCapital, c.CreatedTick, c.CreatedAt)
		return err
	})
	return c, err
}

// ListCorporations returns all chartered corporations in creation order.
func (s *Store) ListCorporations(ctx context.Context) ([]Corporation, error) {
	rows, err := s.QueryReader(ctx, `SELECT id, founder_id, name, purpose, initial_capital,
		created_tick, created_at FROM corporations ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	corps := make([]Corporation, 0)
	for rows.Next() {
		var c Corporation
		if err := rows.Scan(&c.ID, &c.FounderID, &c.Name, &c.Purpose, &c.InitialCapital,
			&c.CreatedTick, &c.CreatedAt); err != nil {
			return nil, err
		}
		corps = append(corps, c)
	}
	return corps, rows.Err()
}

// CreatePredictionMarket opens a market after verifying its corporation exists.
func (s *Store) CreatePredictionMarket(ctx context.Context, in PredictionMarketInput) (PredictionMarket, error) {
	in.CorpID = strings.TrimSpace(in.CorpID)
	in.CreatorID = strings.TrimSpace(in.CreatorID)
	in.Question = strings.TrimSpace(in.Question)
	in.Category = strings.TrimSpace(in.Category)
	if in.CorpID == "" || in.CreatorID == "" || in.Question == "" {
		return PredictionMarket{}, fmt.Errorf("%w: corp_id, creator_id, and question are required", ErrInvalidInput)
	}
	if in.ResolveTick < 0 {
		return PredictionMarket{}, fmt.Errorf("%w: resolve_tick must be nonnegative", ErrInvalidInput)
	}
	if in.Category == "" {
		in.Category = "general"
	}

	m := PredictionMarket{
		ID:          slugid.TitleSlug(in.Question, 4) + "-" + slugid.WordCypher(2),
		CorpID:      in.CorpID,
		CreatorID:   in.CreatorID,
		Question:    in.Question,
		Category:    in.Category,
		Status:      "open",
		Outcome:     "",
		ResolveTick: in.ResolveTick,
		CreatedAt:   time.Now().UTC().Format(time.RFC3339Nano),
	}
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var exists int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM corporations WHERE id = ?`, m.CorpID).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: corporation %s", ErrNotFound, m.CorpID)
		}
		if err != nil {
			return err
		}
		tick, err := corpsCurrentTick(ctx, tx)
		if err != nil {
			return err
		}
		m.CreatedTick = tick
		_, err = tx.ExecContext(ctx, `INSERT INTO prediction_markets
			(id, corp_id, creator_id, question, category, status, outcome, yes_pool, no_pool,
			 resolve_tick, created_tick, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, 0, 0, ?, ?, ?)`,
			m.ID, m.CorpID, m.CreatorID, m.Question, m.Category, m.Status, m.Outcome,
			m.ResolveTick, m.CreatedTick, m.CreatedAt)
		return err
	})
	return m, err
}

// ListPredictionMarkets returns all markets in creation order.
func (s *Store) ListPredictionMarkets(ctx context.Context) ([]PredictionMarket, error) {
	rows, err := s.QueryReader(ctx, `SELECT id, corp_id, creator_id, question, category, status,
		outcome, yes_pool, no_pool, resolve_tick, created_tick, created_at
		FROM prediction_markets ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	markets := make([]PredictionMarket, 0)
	for rows.Next() {
		var m PredictionMarket
		if err := rows.Scan(&m.ID, &m.CorpID, &m.CreatorID, &m.Question, &m.Category,
			&m.Status, &m.Outcome, &m.YesPool, &m.NoPool, &m.ResolveTick, &m.CreatedTick,
			&m.CreatedAt); err != nil {
			return nil, err
		}
		markets = append(markets, m)
	}
	return markets, rows.Err()
}

// PlacePredictionBet atomically records a bet and updates its market pool.
func (s *Store) PlacePredictionBet(ctx context.Context, marketID, citizenID, side string, amount int64) (PredictionBet, error) {
	citizenID = strings.TrimSpace(citizenID)
	side = strings.ToLower(strings.TrimSpace(side))
	if citizenID == "" {
		return PredictionBet{}, fmt.Errorf("%w: citizen_id is required", ErrInvalidInput)
	}
	if side != "yes" && side != "no" {
		return PredictionBet{}, fmt.Errorf("%w: side must be yes or no", ErrInvalidInput)
	}
	if amount <= 0 {
		return PredictionBet{}, fmt.Errorf("%w: amount must be greater than zero", ErrInvalidInput)
	}

	b := PredictionBet{
		ID:        "bet-" + slugid.WordCypher(4),
		MarketID:  marketID,
		CitizenID: citizenID,
		Side:      side,
		Amount:    amount,
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var status string
		var yesPool, noPool int64
		err := tx.QueryRowContext(ctx, `SELECT status, yes_pool, no_pool
			FROM prediction_markets WHERE id = ?`, marketID).Scan(&status, &yesPool, &noPool)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: prediction market %s", ErrNotFound, marketID)
		}
		if err != nil {
			return err
		}
		if status != "open" {
			return fmt.Errorf("%w: prediction market is not open", ErrInvalidInput)
		}
		if amount > math.MaxInt64-yesPool-noPool {
			return fmt.Errorf("%w: prediction pool overflow", ErrInvalidInput)
		}
		tick, err := corpsCurrentTick(ctx, tx)
		if err != nil {
			return err
		}
		b.Tick = tick
		if _, err := tx.ExecContext(ctx, `INSERT INTO prediction_bets
			(id, market_id, citizen_id, side, amount, tick, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			b.ID, b.MarketID, b.CitizenID, b.Side, b.Amount, b.Tick, b.CreatedAt); err != nil {
			return err
		}
		column := "yes_pool"
		if side == "no" {
			column = "no_pool"
		}
		_, err = tx.ExecContext(ctx, `UPDATE prediction_markets SET `+column+` = `+column+` + ? WHERE id = ?`, amount, marketID)
		return err
	})
	return b, err
}

// ResolvePredictionMarket resolves an open market once and computes deterministic payouts.
// Winning citizens are paid pro-rata from both pools using integer division. If the winning
// pool is empty, every bettor receives a full refund. Multiple bets by one citizen are aggregated.
func (s *Store) ResolvePredictionMarket(ctx context.Context, marketID, resolverID, outcome string) ([]PredictionPayout, error) {
	resolverID = strings.TrimSpace(resolverID)
	outcome = strings.ToLower(strings.TrimSpace(outcome))
	if resolverID == "" {
		return nil, fmt.Errorf("%w: resolver_id is required", ErrInvalidInput)
	}
	if outcome != "yes" && outcome != "no" {
		return nil, fmt.Errorf("%w: outcome must be yes or no", ErrInvalidInput)
	}

	payouts := make([]PredictionPayout, 0)
	err := s.WithWriteTx(ctx, func(tx *sql.Tx) error {
		var status string
		var yesPool, noPool int64
		err := tx.QueryRowContext(ctx, `SELECT status, yes_pool, no_pool
			FROM prediction_markets WHERE id = ?`, marketID).Scan(&status, &yesPool, &noPool)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("%w: prediction market %s", ErrNotFound, marketID)
		}
		if err != nil {
			return err
		}
		if status != "open" {
			return fmt.Errorf("%w: prediction market is already resolved", ErrInvalidInput)
		}

		rows, err := tx.QueryContext(ctx, `SELECT citizen_id, side, amount
			FROM prediction_bets WHERE market_id = ? ORDER BY rowid`, marketID)
		if err != nil {
			return err
		}
		type betRow struct {
			citizenID string
			side      string
			amount    int64
		}
		bets := make([]betRow, 0)
		for rows.Next() {
			var b betRow
			if err := rows.Scan(&b.citizenID, &b.side, &b.amount); err != nil {
				_ = rows.Close()
				return err
			}
			bets = append(bets, b)
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}

		winningPool := yesPool
		if outcome == "no" {
			winningPool = noPool
		}
		refund := winningPool == 0
		indexes := make(map[string]int)
		for _, b := range bets {
			if !refund && b.side != outcome {
				continue
			}
			if i, ok := indexes[b.citizenID]; ok {
				payouts[i].Amount += b.amount
				continue
			}
			indexes[b.citizenID] = len(payouts)
			payouts = append(payouts, PredictionPayout{CitizenID: b.citizenID, Amount: b.amount})
		}
		if !refund {
			totalPoolInt := yesPool + noPool
			totalPool := big.NewInt(totalPoolInt)
			divisor := big.NewInt(winningPool)
			type remEntry struct {
				idx int
				rem *big.Int
			}
			rems := make([]remEntry, len(payouts))
			var distributed int64
			for i := range payouts {
				stake := big.NewInt(payouts[i].Amount)
				num := new(big.Int).Mul(stake, totalPool)
				q, r := new(big.Int).QuoRem(num, divisor, new(big.Int))
				payouts[i].Amount = q.Int64()
				distributed += payouts[i].Amount
				rems[i] = remEntry{idx: i, rem: r}
			}
			// Largest-Remainder Method: distribute exact leftover Lumens so sum(payouts) == yesPool + noPool (zero ESCROW dust!).
			leftover := totalPoolInt - distributed
			if leftover > 0 && len(rems) > 0 {
				for a := 0; a < len(rems); a++ {
					for b := a + 1; b < len(rems); b++ {
						cmp := rems[b].rem.Cmp(rems[a].rem)
						if cmp > 0 || (cmp == 0 && rems[b].idx < rems[a].idx) {
							rems[a], rems[b] = rems[b], rems[a]
						}
					}
				}
				for k := int64(0); k < leftover; k++ {
					payouts[rems[int(k)%len(rems)].idx].Amount++
				}
			}
		}

		_, err = tx.ExecContext(ctx, `UPDATE prediction_markets
			SET status = 'resolved', outcome = ? WHERE id = ? AND status = 'open'`, outcome, marketID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return payouts, nil
}

func corpsCurrentTick(ctx context.Context, tx *sql.Tx) (int64, error) {
	var tick int64
	err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&tick)
	return tick, err
}
