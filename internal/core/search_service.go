package core

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"modernc.org/sqlite"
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

// searchSectionsFrom filters matches to active libraries and active sections
// (D5 filters at query time). The ranked SELECT and the COUNT query share it
// so TotalFound counts exactly the rows the unlimited SELECT would return.
const searchSectionsFrom = `
FROM sections_fts
JOIN sections s ON s.id = sections_fts.section_id
JOIN libraries l ON l.id = s.library_id
WHERE sections_fts MATCH ?
  AND l.is_active = 1
  AND s.is_active = 1`

// searchSectionsSelect is the ranked projection of a search row. FTS5 ranks
// matches with negative scores where more relevant documents are more
// negative, so ascending order yields best-first.
var searchSectionsSelect = fmt.Sprintf(`SELECT s.id, s.library_id, s.title, s.breadcrumb, s.content,
       l.name AS library_name,
       bm25(sections_fts, %g, %g, %g) AS score`,
	bm25TitleWeight, bm25BreadcrumbWeight, bm25ContentWeight)

const searchSectionsLibraryFilter = " AND s.library_id = ?"

// Ties in BM25 are broken by section id so result order is deterministic.
// The offset variant appends the row-skip parameter for offset pagination.
const (
	searchSectionsTail = `
ORDER BY score ASC, s.id ASC
LIMIT ?`

	searchSectionsOffsetTail = `
ORDER BY score ASC, s.id ASC
LIMIT ?
OFFSET ?`
)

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

// searchFilter carries the user-supplied parts of a search execution and
// assembles the SQL fragments and bind values shared by the ranked SELECT and
// the COUNT query, so the two cannot drift apart.
type searchFilter struct {
	matchExpr string
	libraryID string
}

// fromClause returns the shared FROM/WHERE fragment, narrowed to one library
// when a library scope was requested.
func (f searchFilter) fromClause() string {
	if f.libraryID == "" {
		return searchSectionsFrom
	}
	return searchSectionsFrom + searchSectionsLibraryFilter
}

// bindValues returns the bind parameters for the shared fragment followed by
// any extra trailing parameters (the LIMIT of the ranked query).
func (f searchFilter) bindValues(extra ...any) []any {
	values := []any{f.matchExpr}
	if f.libraryID != "" {
		values = append(values, f.libraryID)
	}
	return append(values, extra...)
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
	offset := normalizeOffset(options.Offset)

	filter := searchFilter{matchExpr: matchExpr, libraryID: libraryID}
	results, err := s.querySections(ctx, filter, limit, offset)
	if err != nil {
		return nil, err
	}

	totalFound, err := s.totalSections(ctx, filter, len(results), limit, offset)
	if err != nil {
		return nil, err
	}

	packed, truncated := packResults(results, maxChars)
	return &BudgetResult{
		Results:          packed,
		TotalFound:       totalFound,
		Offset:           offset,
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
// skips the first offset ranked matches, and caps rows at the normalized
// limit before budget packing happens. User-supplied MATCH strings can be
// rejected by FTS5's parser, so execution failures are classified by
// newSearchQueryError instead of assuming the server is at fault.
func (s *SearchService) querySections(ctx context.Context, filter searchFilter, limit, offset int) ([]SearchResult, error) {
	tail := searchSectionsTail
	args := filter.bindValues(limit)
	if offset > 0 {
		tail = searchSectionsOffsetTail
		args = append(args, offset)
	}

	rows, err := s.db.QueryContext(ctx,
		searchSectionsSelect+filter.fromClause()+tail,
		args...)
	if err != nil {
		return nil, newSearchQueryError(err, "run full-text search query")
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

// totalSections returns the absolute number of active-library,
// active-section matches for the filter, independent of limit, offset, and
// packing. A short non-empty page is the unambiguous end of the result set,
// so its row count plus the skipped offset is the total and the COUNT query
// is skipped. When the page is full, empty, or empty-beyond-a-non-zero-offset
// the ranked row count cannot pin the total, so a LIMIT-free COUNT over the
// same filter supplies it — TotalFound stays truthful in all these cases.
func (s *SearchService) totalSections(ctx context.Context, filter searchFilter, returned, limit, offset int) (int, error) {
	if returned < limit && (returned > 0 || offset == 0) {
		return offset + returned, nil
	}
	countSQL := "SELECT COUNT(*)\n" + filter.fromClause()
	var total int
	if err := s.db.QueryRowContext(ctx, countSQL, filter.bindValues()...).Scan(&total); err != nil {
		return 0, NewStorageError("search", "count full-text search matches", err)
	}
	return total, nil
}

// The search bindings are parameterized, so SQL injection is not possible,
// but the FTS5 MATCH expression itself is user-controlled and SQLite rejects
// invalid expressions with a parse error. Those rejections are caller
// mistakes, not server failures, so newSearchQueryError maps them to the
// validation error kind: the REST adapter answers 400 and the MCP adapter
// answers invalid params, because both route on the shared error taxonomy of
// internal/core/errors.go.

// sqliteErrorCodeError is the SQLITE_ERROR primary result code (1) from
// sqlite3.h under which FTS5 reports bad query syntax; modernc.org/sqlite
// exposes it through (*sqlite.Error).Code.
const sqliteErrorCodeError = 1

// fts5SyntaxErrorMarkers are the SQLite error texts that a syntactically
// invalid FTS5 MATCH expression produces on the bundled modernc.org/sqlite
// driver (verified against the production schema: unicode61 tokenizer over
// the title, breadcrumb, and content columns):
//
//	"fts5: syntax error near ..."  dangling operators, unbalanced
//	                               brackets, stray punctuation
//	"no such column: ..."          column filters (`col:term`, `-col`)
//	                               naming a column outside the index
//	"unterminated string"          dangling quote character
//	"expected integer, got ..."    NEAR argument that is not an integer
//
// "no such column" is shared with generic SQL wording, but the SELECT that
// runs the MATCH is a fixed fragment (searchSectionsSelect +
// searchSectionsFrom + searchSectionsTail) no user input can alter. The pin
// is behavioral, not syntactic: the successful-search tests
// (TestSearchFindsMatchingSections and siblings) execute exactly these
// fragments against the real schema, so a drifted table or column reference
// fails them loudly, and on this path "no such column" can then only
// originate from the user-controlled expression.
var fts5SyntaxErrorMarkers = []string{
	"fts5: syntax error",
	"no such column",
	"unterminated string",
	"expected integer, got",
}

// newSearchQueryError classifies a failed search execution: a MATCH
// expression rejected by FTS5's parser becomes a validation error that
// carries the SQLite detail message, everything else stays a storage error.
func newSearchQueryError(err error, op string) error {
	if detail, ok := fts5SyntaxRejection(err); ok {
		return NewValidationError("query", "",
			fmt.Sprintf("the search query is not valid full-text query syntax: %s", detail))
	}
	return NewStorageError("search", op, err)
}

// fts5SyntaxRejection reports whether the driver rejected the MATCH
// expression itself (SQLITE_ERROR plus one of the syntax error markers) and
// returns the actionable SQLite-side detail, e.g. "no such column: hello".
func fts5SyntaxRejection(err error) (string, bool) {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) || sqliteErr.Code() != sqliteErrorCodeError {
		return "", false
	}
	msg := sqliteErr.Error()
	for _, marker := range fts5SyntaxErrorMarkers {
		if strings.Contains(msg, marker) {
			return sqliteDetail(sqliteErr), true
		}
	}
	return "", false
}

// sqliteDetail extracts the SQLite-side message from a modernc.org/sqlite
// error. The driver formats every runtime error as "<errstr>: <errmsg>
// (<result code>)"; the errmsg part is the actionable detail, while the
// errstr prefix is boilerplate. If the driver format ever changes, the full
// text is returned unchanged, only noisier.
func sqliteDetail(err *sqlite.Error) string {
	msg := strings.TrimSuffix(err.Error(), fmt.Sprintf(" (%d)", err.Code()))
	if _, detail, found := strings.Cut(msg, ": "); found {
		return detail
	}
	return msg
}
