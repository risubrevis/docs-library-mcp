package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// BM25 column weights, one per indexed column in table order (title,
// breadcrumb, content): title and breadcrumb carry a stronger relevance
// signal than body text (D5). Constants in code keep the ranking tunable
// without a schema change.
const (
	bm25TitleWeight      = 2.0
	bm25BreadcrumbWeight = 1.5
	bm25ContentWeight    = 1.0
)

// searchSectionsSQL lists active-library, active-section matches ranked by
// weighted BM25. FTS5 ranks matches with negative scores where more relevant
// documents are more negative, so ascending order yields best-first.
var searchSectionsSQL = fmt.Sprintf(`
SELECT s.id, s.library_id, s.title, s.breadcrumb, s.content,
       l.name AS library_name,
       bm25(sections_fts, %g, %g, %g) AS score
FROM sections_fts
JOIN sections s ON s.id = sections_fts.section_id
JOIN libraries l ON l.id = s.library_id
WHERE sections_fts MATCH ?
  AND l.is_active = 1
  AND s.is_active = 1`, bm25TitleWeight, bm25BreadcrumbWeight, bm25ContentWeight)

const searchSectionsLibraryFilter = " AND s.library_id = ?"

// Ties in BM25 are broken by section id so result order is deterministic.
const searchSectionsTail = `
ORDER BY score ASC, s.id ASC
LIMIT ?`

// SearchService runs budgeted full-text search over the FTS5 index. It is the
// single implementation shared by MCP query_docs and REST POST /api/search so
// ranking, activation filtering, and budgeting cannot drift between surfaces
// (D1, D7).
type SearchService struct {
	db *storage.DB
}

// NewSearchService builds a SearchService on top of the storage layer.
func NewSearchService(db *storage.DB) *SearchService {
	return &SearchService{db: db}
}

// Search resolves the query within the output budget and returns the packed
// results only.
func (s *SearchService) Search(ctx context.Context, libraryID string, query string, limit int, maxChars int) ([]SearchResult, error) {
	budgeted, err := s.SearchBudgeted(ctx, libraryID, query, BudgetOptions{Limit: limit, MaxChars: maxChars})
	if err != nil {
		return nil, err
	}
	return budgeted.Results, nil
}

// SearchBudgeted resolves the query within the output budget and returns the
// packed results together with their Markdown rendering.
func (s *SearchService) SearchBudgeted(ctx context.Context, libraryID string, query string, options BudgetOptions) (*BudgetResult, error) {
	matchExpr := strings.TrimSpace(query)
	if matchExpr == "" {
		return nil, NewValidationError("query", "", "search query must not be empty")
	}
	if libraryID != "" {
		if err := s.ensureLibrarySearchable(ctx, libraryID); err != nil {
			return nil, err
		}
	}

	limit := normalizeLimit(options.Limit)
	maxChars := normalizeMaxChars(options.MaxChars)

	results, err := s.querySections(ctx, libraryID, matchExpr, limit)
	if err != nil {
		return nil, err
	}

	packed, truncated := packResults(results, maxChars)
	return &BudgetResult{
		Results:          packed,
		TotalFound:       len(results),
		Truncated:        truncated,
		RenderedMarkdown: RenderMarkdown(packed),
	}, nil
}

// ensureLibrarySearchable rejects unknown or inactive library ids up front so
// callers get an actionable error instead of silently empty results. The
// activation check also makes deactivation take effect instantly even though
// the FTS index still holds the sections (D5 filters at query time).
func (s *SearchService) ensureLibrarySearchable(ctx context.Context, libraryID string) error {
	var active int
	err := s.db.QueryRowContext(ctx, `SELECT is_active FROM libraries WHERE id = ?`, libraryID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) {
		return NewNotFoundError("library", libraryID, "unknown or inactive library; discover libraries first")
	}
	if err != nil {
		return NewStorageError("search", fmt.Sprintf("check library %q before searching", libraryID), err)
	}
	if active == 0 {
		return NewNotFoundError("library", libraryID, "unknown or inactive library; discover libraries first")
	}
	return nil
}

// querySections runs the FTS5 MATCH query, optionally scoped to one library,
// and caps rows at the normalized limit before budget packing happens.
func (s *SearchService) querySections(ctx context.Context, libraryID string, matchExpr string, limit int) ([]SearchResult, error) {
	query := searchSectionsSQL
	args := []any{matchExpr}
	if libraryID != "" {
		query += searchSectionsLibraryFilter
		args = append(args, libraryID)
	}
	query += searchSectionsTail
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, NewStorageError("search", "run full-text search query", err)
	}
	defer rows.Close()

	results := make([]SearchResult, 0, limit)
	for rows.Next() {
		var result SearchResult
		if err := rows.Scan(
			&result.SectionID,
			&result.LibraryID,
			&result.Title,
			&result.Breadcrumb,
			&result.Content,
			&result.LibraryName,
			&result.Score,
		); err != nil {
			return nil, NewStorageError("search", "scan search result row", err)
		}
		results = append(results, result)
	}
	if err := rows.Err(); err != nil {
		return nil, NewStorageError("search", "iterate search results", err)
	}
	return results, nil
}
