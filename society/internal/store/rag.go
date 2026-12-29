package store

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/self-governing-society/society/internal/models"
)

// RAGSearchOptions tunes retrieval over society's central FTS5 store.
type RAGSearchOptions struct {
	DocTypes    []models.RAGDocType
	Limit       int
	CurrentTick int64
}

// IndexDocument inserts a new RAG document or updates an existing one owned by the same OwnerID.
// Private documents MUST specify a non-empty OwnerID.
func (s *Store) IndexDocument(ctx context.Context, doc models.RAGDocument) (models.RAGDocument, error) {
	if strings.TrimSpace(doc.Title) == "" && strings.TrimSpace(doc.Content) == "" {
		return models.RAGDocument{}, fmt.Errorf("%w: title or content required", ErrInvalidInput)
	}
	if doc.Scope == "" {
		doc.Scope = models.RAGScopePublic
	}
	if !models.ValidRAGScope(doc.Scope) {
		return models.RAGDocument{}, fmt.Errorf("%w: invalid scope %q", ErrInvalidInput, doc.Scope)
	}
	doc.OwnerID = strings.TrimSpace(doc.OwnerID)
	if doc.Scope == models.RAGScopePrivate && doc.OwnerID == "" {
		return models.RAGDocument{}, fmt.Errorf("%w: private RAG documents require non-empty owner_id", ErrInvalidInput)
	}
	if doc.DocType == "" {
		doc.DocType = models.RAGDocMemory
	}
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = time.Now().UTC()
	}

	isFreshID := doc.ID == ""
	if isFreshID {
		doc.ID = "doc-" + uuid.NewString()
	}

	if isFreshID {
		_, err := s.writer.ExecContext(ctx, `
			INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			doc.ID, doc.OwnerID, string(doc.Scope), string(doc.DocType), doc.RefID,
			doc.Title, doc.Content, doc.Tags, doc.Tick, doc.CreatedAt.Format(time.RFC3339Nano),
		)
		if err != nil {
			return models.RAGDocument{}, fmt.Errorf("insert rag doc: %w", err)
		}
		return doc, nil
	}

	res, err := s.writer.ExecContext(ctx, `
		INSERT INTO rag_docs (id, owner_id, scope, doc_type, ref_id, title, content, tags, tick, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			scope = excluded.scope,
			doc_type = excluded.doc_type,
			ref_id = excluded.ref_id,
			title = excluded.title,
			content = excluded.content,
			tags = excluded.tags,
			tick = excluded.tick
		WHERE rag_docs.owner_id = excluded.owner_id`,
		doc.ID, doc.OwnerID, string(doc.Scope), string(doc.DocType), doc.RefID,
		doc.Title, doc.Content, doc.Tags, doc.Tick, doc.CreatedAt.Format(time.RFC3339Nano),
	)
	if err != nil {
		return models.RAGDocument{}, fmt.Errorf("upsert rag doc: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return models.RAGDocument{}, ErrOwnershipConflict
	}
	return doc, nil
}

// GrantRAGAccess attaches a private RAG document (e.g., purchased Knowledge Scroll, Dossier, or Newsletter)
// to a buyer citizen's retrieval scope.
func (s *Store) GrantRAGAccess(ctx context.Context, docID, citizenID string, tick int64) error {
	if strings.TrimSpace(docID) == "" || strings.TrimSpace(citizenID) == "" {
		return fmt.Errorf("%w: doc_id and citizen_id required", ErrInvalidInput)
	}
	_, err := s.writer.ExecContext(ctx, `
		INSERT OR IGNORE INTO rag_access (doc_id, citizen_id, granted_tick)
		VALUES (?, ?, ?)`, docID, citizenID, tick)
	return err
}

// SearchRAG performs visibility-enforced FTS5 BM25 search with SQL-level recency boosting
// and deferred snippet generation so it stays fast and unbiased at 1,000+ citizens.
func (s *Store) SearchRAG(ctx context.Context, citizenID, query string, opts RAGSearchOptions) ([]models.RAGSearchResult, error) {
	if opts.Limit <= 0 {
		opts.Limit = 10
	}
	if opts.Limit > 50 {
		opts.Limit = 50
	}
	citizenID = strings.TrimSpace(citizenID)

	ftsQuery := sanitizeFTSQuery(query)
	if ftsQuery == "" {
		return nil, nil
	}

	currentTick := opts.CurrentTick
	if currentTick <= 0 {
		if t, err := s.CurrentTick(ctx); err == nil {
			currentTick = t
		}
	}

	// Stage 1 (CTE): Score BM25 + hyperbolic recency boost in SQL without computing expensive snippets.
	// Stage 2 (outer SELECT): Compute snippet() only for the final top-K rows.
	var sb strings.Builder
	args := []any{
		currentTick,
		ftsQuery,
		citizenID, citizenID,
		citizenID, citizenID,
	}

	sb.WriteString(`
		WITH ranked AS (
			SELECT d.rowid AS rid,
			       MAX(0.0, -bm25(rag_docs_fts, 2.5, 1.0, 1.5)) *
			       (1.0 + 0.25 / (1.0 + MAX(0.0, CAST(? - d.tick AS REAL)) / 24.0)) AS score,
			       d.tick AS tick
			FROM rag_docs_fts
			JOIN rag_docs d ON d.rowid = rag_docs_fts.rowid
			WHERE rag_docs_fts MATCH ?
			  AND (
			      d.scope = 'public'
			      OR (? != '' AND d.owner_id = ?)
			      OR (? != '' AND EXISTS (SELECT 1 FROM rag_access a WHERE a.doc_id = d.id AND a.citizen_id = ?))
			  )`)

	if len(opts.DocTypes) > 0 {
		sb.WriteString(` AND d.doc_type IN (`)
		for i, dt := range opts.DocTypes {
			if i > 0 {
				sb.WriteString(",")
			}
			sb.WriteString("?")
			args = append(args, string(dt))
		}
		sb.WriteString(`)`)
	}

	sb.WriteString(`
			ORDER BY score DESC, d.tick DESC
			LIMIT ?
		)
		SELECT d.id, d.owner_id, d.scope, d.doc_type, d.ref_id, d.title, d.content, d.tags, d.tick, d.created_at,
		       r.score,
		       (SELECT snippet(rag_docs_fts, 1, '[', ']', '...', 20)
		        FROM rag_docs_fts WHERE rag_docs_fts MATCH ? AND rag_docs_fts.rowid = r.rid) AS snip
		FROM ranked r
		JOIN rag_docs d ON d.rowid = r.rid
		ORDER BY r.score DESC, d.tick DESC`)
	args = append(args, opts.Limit, ftsQuery)

	rows, err := s.reader.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("search rag fts5: %w", err)
	}
	defer rows.Close()

	var results []models.RAGSearchResult
	for rows.Next() {
		var d models.RAGDocument
		var scope, docType, createdStr string
		var snip *string
		var score float64
		if err := rows.Scan(
			&d.ID, &d.OwnerID, &scope, &docType, &d.RefID,
			&d.Title, &d.Content, &d.Tags, &d.Tick, &createdStr,
			&score, &snip,
		); err != nil {
			return nil, err
		}
		d.Scope = models.RAGScope(scope)
		d.DocType = models.RAGDocType(docType)
		createdAt, err := time.Parse(time.RFC3339Nano, createdStr)
		if err != nil {
			return nil, fmt.Errorf("parse rag_doc created_at for %s: %w", d.ID, err)
		}
		d.CreatedAt = createdAt
		snippetStr := ""
		if snip != nil {
			snippetStr = *snip
		}
		results = append(results, models.RAGSearchResult{
			Document: d,
			Score:    score,
			Snippet:  snippetStr,
		})
	}
	return results, rows.Err()
}

var ftsStopwords = map[string]struct{}{
	"a": {}, "an": {}, "the": {}, "and": {}, "or": {}, "but": {}, "if": {}, "in": {}, "on": {},
	"at": {}, "to": {}, "of": {}, "by": {}, "as": {}, "is": {}, "it": {}, "be": {}, "we": {},
	"us": {}, "do": {}, "so": {}, "no": {}, "up": {}, "my": {}, "me": {}, "he": {}, "she": {},
	"for": {}, "not": {}, "can": {}, "all": {}, "are": {}, "was": {}, "were": {}, "has": {},
	"have": {}, "had": {}, "with": {}, "that": {}, "this": {}, "from": {}, "into": {}, "about": {},
	"who": {}, "how": {}, "why": {}, "what": {}, "when": {}, "where": {}, "which": {},
	"would": {}, "could": {}, "should": {}, "will": {}, "may": {}, "our": {}, "your": {}, "their": {},
}

// sanitizeFTSQuery safely converts freeform LLM/user queries into valid FTS5 syntax.
// Strips common function words, treats underscores as separators (matching unicode61),
// and prioritizes longer/higher-information terms before capping.
func sanitizeFTSQuery(raw string) string {
	tokens := strings.FieldsFunc(raw, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	seen := make(map[string]struct{}, len(tokens))
	var informative []string
	for _, tok := range tokens {
		low := strings.ToLower(tok)
		if utf8.RuneCountInString(low) < 2 {
			continue
		}
		if _, stop := ftsStopwords[low]; stop {
			continue
		}
		if _, ok := seen[low]; ok {
			continue
		}
		seen[low] = struct{}{}
		informative = append(informative, low)
	}
	if len(informative) == 0 {
		for _, tok := range tokens {
			low := strings.ToLower(tok)
			if low != "" {
				return `"` + low + `"`
			}
		}
		return ""
	}
	// If query has many terms, prioritize longer (higher-specificity) tokens before capping at 16.
	if len(informative) > 16 {
		sort.SliceStable(informative, func(i, j int) bool {
			return utf8.RuneCountInString(informative[i]) > utf8.RuneCountInString(informative[j])
		})
		informative = informative[:16]
	}
	quoted := make([]string, len(informative))
	for i, tok := range informative {
		quoted[i] = `"` + tok + `"`
	}
	return strings.Join(quoted, " OR ")
}
