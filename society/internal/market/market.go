package market

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/models"
	"github.com/self-governing-society/society/internal/slugid"
	"github.com/self-governing-society/society/internal/store"
)

const (
	MaxAdDurationTicks = 120 // Max 30 society days at 4 ticks/day (prevents int64 overflow & permanent ads)
	MaxAdHeadlineRunes = 140
	MaxAdBodyRunes     = 500
	MaxListingTitle    = 200
	MaxListingDesc     = 1000
	MaxListingContent  = 64000
)

var (
	ErrSelfPurchase     = errors.New("citizens cannot purchase their own listing")
	ErrListingInactive  = errors.New("listing is not active")
	ErrAlreadyPurchased = errors.New("citizen already purchased this listing")
	ErrInactiveCitizen  = errors.New("citizen does not exist or is hibernated")
)

// Service manages the society's P2P knowledge/service marketplace and Town Square advertising.
type Service struct {
	st *store.Store
}

// NewService constructs a marketplace & ads service.
func NewService(st *store.Store) *Service {
	return &Service{st: st}
}

// CreateListingInput defines a new P2P listing (Dossier, Red-Team Audit, Knowledge Scroll, Newsletter, etc.).
type CreateListingInput struct {
	SellerID     string             `json:"seller_id"`
	Kind         models.ListingKind `json:"kind"`
	Title        string             `json:"title"`
	Description  string             `json:"description"`
	Content      string             `json:"content"`
	PriceCredits int64              `json:"price_credits"`
}

// CreateListing atomically validates the active seller, creates the private RAG document, and inserts
// the listing inside a single transaction (no orphaned RAG docs!). If tick < 0, reads current_tick inside tx.
func (m *Service) CreateListing(ctx context.Context, in CreateListingInput, tick int64) (models.MarketListing, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Content = strings.TrimSpace(in.Content)
	if in.SellerID == "" || in.Title == "" || in.Content == "" {
		return models.MarketListing{}, fmt.Errorf("%w: seller_id, title, and content required", store.ErrInvalidInput)
	}
	if utf8.RuneCountInString(in.Title) > MaxListingTitle || utf8.RuneCountInString(in.Description) > MaxListingDesc || utf8.RuneCountInString(in.Content) > MaxListingContent {
		return models.MarketListing{}, fmt.Errorf("%w: listing text exceeds rune limits", store.ErrInvalidInput)
	}
	if in.PriceCredits <= 0 {
		return models.MarketListing{}, fmt.Errorf("%w: price_credits must be positive", store.ErrInvalidInput)
	}
	if !validListingKind(in.Kind) {
		return models.MarketListing{}, fmt.Errorf("%w: invalid listing kind %q", store.ErrInvalidInput, in.Kind)
	}

	now := time.Now().UTC()
	var listing models.MarketListing

	err := m.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			var err error
			if err = tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&useTick); err != nil {
				return err
			}
		}
		if err := requireActiveCitizenTx(ctx, tx, in.SellerID); err != nil {
			return err
		}

		docID := "doc-" + uuid.NewString()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
			VALUES (?, ?, 'private', ?, '', ?, ?, ?, ?, ?)`,
			docID, in.SellerID, string(docTypeForListing(in.Kind)), in.Title, in.Content,
			fmt.Sprintf("market,%s,%s", in.Kind, in.SellerID), useTick, now.Format(time.RFC3339Nano),
		); err != nil {
			return fmt.Errorf("index listing rag doc: %w", err)
		}

		baseSlug := slugid.TitleSlug(in.Title, 4)
		listID := baseSlug
		for attempt := 0; attempt < 20; attempt++ {
			var exists int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM market_listings WHERE id = ?`, listID).Scan(&exists); err != nil {
				return err
			}
			if exists == 0 {
				break
			}
			listID = baseSlug + "-" + slugid.WordCypher(2)
		}

		listing = models.MarketListing{
			ID:           listID,
			SellerID:     in.SellerID,
			Kind:         in.Kind,
			Title:        in.Title,
			Description:  in.Description,
			Content:      in.Content,
			PriceCredits: in.PriceCredits,
			RAGDocID:     docID,
			Active:       true,
			CreatedTick:  useTick,
			CreatedAt:    now,
		}

		_, err := tx.ExecContext(ctx, `
			INSERT INTO market_listings (
				id, seller_id, kind, title, description, content,
				price_credits, rag_doc_id, active, sales_count, created_tick, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, 0, ?, ?)`,
			listing.ID, listing.SellerID, string(listing.Kind), listing.Title,
			listing.Description, listing.Content, listing.PriceCredits,
			listing.RAGDocID, listing.CreatedTick, now.Format(time.RFC3339Nano),
		)
		return err
	})
	if err != nil {
		return models.MarketListing{}, err
	}
	return listing, nil
}

// PurchaseResult returns the purchased listing content and order ID.
type PurchaseResult struct {
	OrderID      string               `json:"order_id"`
	Listing      models.MarketListing `json:"listing"`
	RAGDocID     string               `json:"rag_doc_id"`
	PriceCredits int64                `json:"price_credits"`
}

// RecordPurchase atomically records a P2P purchase (enforcing 1 purchase per buyer per listing
// to prevent wash-trading), grants RAG access, and pushes the seller inbox notification.
func (m *Service) RecordPurchase(ctx context.Context, listingID, buyerID string, tick int64) (PurchaseResult, error) {
	if listingID == "" || buyerID == "" {
		return PurchaseResult{}, fmt.Errorf("%w: listing_id and buyer_id required", store.ErrInvalidInput)
	}

	var res PurchaseResult
	now := time.Now().UTC()

	err := m.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			if err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&useTick); err != nil {
				return err
			}
		}
		if err := requireActiveCitizenTx(ctx, tx, buyerID); err != nil {
			return err
		}

		var l models.MarketListing
		var kind, createdStr string
		var ragDoc sql.NullString
		var activeInt int
		err := tx.QueryRowContext(ctx, `
			SELECT id, seller_id, kind, title, description, content, price_credits,
			       rag_doc_id, active, sales_count, created_tick, created_at
			FROM market_listings WHERE id = ?`, listingID).Scan(
			&l.ID, &l.SellerID, &kind, &l.Title, &l.Description, &l.Content,
			&l.PriceCredits, &ragDoc, &activeInt, &l.SalesCount, &l.CreatedTick, &createdStr,
		)
		if errors.Is(err, sql.ErrNoRows) {
			return store.ErrNotFound
		}
		if err != nil {
			return err
		}
		l.Kind = models.ListingKind(kind)
		l.Active = activeInt != 0
		if ragDoc.Valid {
			l.RAGDocID = ragDoc.String
		}
		l.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			return err
		}

		if !l.Active {
			return ErrListingInactive
		}
		if l.SellerID == buyerID {
			return ErrSelfPurchase
		}

		orderID := "ord-" + uuid.NewString()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO market_orders (id, listing_id, buyer_id, price_credits, tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			orderID, l.ID, buyerID, l.PriceCredits, useTick, now.Format(time.RFC3339Nano),
		); err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return ErrAlreadyPurchased
			}
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE market_listings SET sales_count = sales_count + 1 WHERE id = ?`, l.ID); err != nil {
			return err
		}
		if l.RAGDocID != "" {
			if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO rag_access (doc_id, citizen_id, granted_tick) VALUES (?, ?, ?)`, l.RAGDocID, buyerID, useTick); err != nil {
				return err
			}
		}

		metaJSON, _ := json.Marshal(map[string]string{"listing_id": l.ID, "order_id": orderID})
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO inbox_messages (id, citizen_id, tick, kind, sender_id, subject, body, metadata_json, read_at_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)`,
			"msg-"+uuid.NewString(), l.SellerID, useTick, string(models.InboxMarketSale), buyerID,
			fmt.Sprintf("Sold %q for %d credits", l.Title, l.PriceCredits),
			fmt.Sprintf("Citizen %s purchased your %s (%s).", buyerID, l.Kind, l.Title),
			string(metaJSON), now.Format(time.RFC3339Nano),
		); err != nil {
			return err
		}

		l.SalesCount++
		res = PurchaseResult{
			OrderID:      orderID,
			Listing:      l,
			RAGDocID:     l.RAGDocID,
			PriceCredits: l.PriceCredits,
		}
		return nil
	})
	if err != nil {
		return PurchaseResult{}, err
	}
	return res, nil
}

// GetListingMeta returns public metadata for a single listing (omitting paid Content).
func (m *Service) GetListingMeta(ctx context.Context, listingID string) (models.MarketListing, error) {
	var l models.MarketListing
	var kind, createdStr string
	var ragDoc sql.NullString
	var activeInt int
	err := m.st.QueryRowReader(ctx, `
		SELECT id, seller_id, kind, title, description, price_credits,
		       rag_doc_id, active, sales_count, created_tick, created_at
		FROM market_listings WHERE id = ?`, listingID).Scan(
		&l.ID, &l.SellerID, &kind, &l.Title, &l.Description, &l.PriceCredits,
		&ragDoc, &activeInt, &l.SalesCount, &l.CreatedTick, &createdStr,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return models.MarketListing{}, store.ErrNotFound
	}
	if err != nil {
		return models.MarketListing{}, err
	}
	l.Kind = models.ListingKind(kind)
	l.Active = activeInt != 0
	if ragDoc.Valid {
		l.RAGDocID = ragDoc.String
	}
	l.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
	if err != nil {
		return models.MarketListing{}, err
	}
	return l, nil
}

// ListCatalog returns active marketplace listings WITHOUT exposing paid Content to non-buyers.
func (m *Service) ListCatalog(ctx context.Context, limit int) ([]models.MarketListing, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := m.st.QueryReader(ctx, `
		SELECT id, seller_id, kind, title, description, price_credits,
		       rag_doc_id, active, sales_count, created_tick, created_at
		FROM market_listings
		WHERE active = 1
		ORDER BY sales_count DESC, created_tick DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MarketListing
	for rows.Next() {
		var l models.MarketListing
		var kind, createdStr string
		var ragDoc sql.NullString
		var activeInt int
		if err := rows.Scan(&l.ID, &l.SellerID, &kind, &l.Title, &l.Description, &l.PriceCredits, &ragDoc, &activeInt, &l.SalesCount, &l.CreatedTick, &createdStr); err != nil {
			return nil, err
		}
		l.Kind = models.ListingKind(kind)
		l.Active = activeInt != 0
		if ragDoc.Valid {
			l.RAGDocID = ragDoc.String
		}
		l.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// CreateAdInput places a labeled Town Square advertisement active over [StartTick, EndTick].
type CreateAdInput struct {
	SponsorID   string `json:"sponsor_id"`
	Headline    string `json:"headline"`
	Body        string `json:"body"`
	BillID      string `json:"bill_id"`
	ListingID   string `json:"listing_id"`
	CostCredits int64  `json:"cost_credits"`
	Duration    int64  `json:"duration"`
}

// CreateAdBanner creates a transparent Town Square ad banner injected into citizen wake digests.
func (m *Service) CreateAdBanner(ctx context.Context, in CreateAdInput, tick int64) (models.AdBanner, error) {
	in.Headline = strings.TrimSpace(in.Headline)
	in.Body = strings.TrimSpace(in.Body)
	if in.SponsorID == "" || in.Headline == "" || in.Body == "" {
		return models.AdBanner{}, fmt.Errorf("%w: sponsor_id, headline, and body required", store.ErrInvalidInput)
	}
	if utf8.RuneCountInString(in.Headline) > MaxAdHeadlineRunes || utf8.RuneCountInString(in.Body) > MaxAdBodyRunes {
		return models.AdBanner{}, fmt.Errorf("%w: ad headline or body exceeds max runes", store.ErrInvalidInput)
	}
	if in.CostCredits <= 0 {
		return models.AdBanner{}, fmt.Errorf("%w: cost_credits must be positive", store.ErrInvalidInput)
	}
	dur := in.Duration
	if dur <= 0 {
		dur = 4 // Default 1 society day (4 ticks)
	}
	if dur > MaxAdDurationTicks {
		return models.AdBanner{}, fmt.Errorf("%w: ad duration cannot exceed %d ticks", store.ErrInvalidInput, MaxAdDurationTicks)
	}

	now := time.Now().UTC()
	var ad models.AdBanner

	err := m.st.WithWriteTx(ctx, func(tx *sql.Tx) error {
		useTick := tick
		if useTick < 0 {
			if err := tx.QueryRowContext(ctx, `SELECT CAST(value AS INTEGER) FROM meta WHERE key = 'current_tick'`).Scan(&useTick); err != nil {
				return err
			}
		}
		if err := requireActiveCitizenTx(ctx, tx, in.SponsorID); err != nil {
			return err
		}

		ad = models.AdBanner{
			ID:          "ad-" + uuid.NewString(),
			SponsorID:   in.SponsorID,
			Headline:    in.Headline,
			Body:        in.Body,
			BillID:      strings.TrimSpace(in.BillID),
			ListingID:   strings.TrimSpace(in.ListingID),
			CostCredits: in.CostCredits,
			StartTick:   useTick,
			EndTick:     useTick + dur,
			CreatedAt:   now,
		}

		var billNull, listNull sql.NullString
		if ad.BillID != "" {
			billNull = sql.NullString{String: ad.BillID, Valid: true}
		}
		if ad.ListingID != "" {
			listNull = sql.NullString{String: ad.ListingID, Valid: true}
		}

		_, err := tx.ExecContext(ctx, `
			INSERT INTO ad_banners (id, sponsor_id, headline, body, bill_id, listing_id, cost_credits, start_tick, end_tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			ad.ID, ad.SponsorID, ad.Headline, ad.Body, billNull, listNull,
			ad.CostCredits, ad.StartTick, ad.EndTick, now.Format(time.RFC3339Nano),
		)
		return err
	})
	if err != nil {
		return models.AdBanner{}, err
	}
	return ad, nil
}

// ListActiveAds returns labeled ads active at currentTick, ordered by sponsorship spend.
func (m *Service) ListActiveAds(ctx context.Context, currentTick int64, limit int) ([]models.AdBanner, error) {
	if limit <= 0 {
		limit = 5
	}
	rows, err := m.st.QueryReader(ctx, `
		SELECT id, sponsor_id, headline, body, bill_id, listing_id, cost_credits, start_tick, end_tick, created_at
		FROM ad_banners
		WHERE start_tick <= ? AND end_tick >= ?
		ORDER BY cost_credits DESC, created_at DESC
		LIMIT ?`, currentTick, currentTick, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.AdBanner
	for rows.Next() {
		var a models.AdBanner
		var billNull, listNull sql.NullString
		var createdStr string
		if err := rows.Scan(&a.ID, &a.SponsorID, &a.Headline, &a.Body, &billNull, &listNull, &a.CostCredits, &a.StartTick, &a.EndTick, &createdStr); err != nil {
			return nil, err
		}
		if billNull.Valid {
			a.BillID = billNull.String
		}
		if listNull.Valid {
			a.ListingID = listNull.String
		}
		a.CreatedAt, err = time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func requireActiveCitizenTx(ctx context.Context, tx *sql.Tx, citizenID string) error {
	var status string
	err := tx.QueryRowContext(ctx, `SELECT status FROM citizens WHERE id = ?`, citizenID).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && status != string(models.StatusActive)) {
		return ErrInactiveCitizen
	}
	return err
}

func validListingKind(k models.ListingKind) bool {
	switch k {
	case models.ListingDossier, models.ListingRedTeamAudit, models.ListingSpecConsulting,
		models.ListingKnowledgeScroll, models.ListingNewsletter:
		return true
	default:
		return false
	}
}

func docTypeForListing(k models.ListingKind) models.RAGDocType {
	switch k {
	case models.ListingDossier:
		return models.RAGDocDossier
	case models.ListingNewsletter:
		return models.RAGDocNewsletter
	default:
		return models.RAGDocScroll
	}
}
