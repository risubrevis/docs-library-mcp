package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

const libraryColumns = `id, name, version, description, tags, is_active, sort_order, created_at, updated_at`

const insertLibrarySQL = `INSERT INTO libraries (` + libraryColumns + `)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

const selectLibrarySQL = `SELECT ` + libraryColumns + ` FROM libraries WHERE id = ?`

const deleteLibrarySQL = `DELETE FROM libraries WHERE id = ?`

// Active-state filter values accepted by LibraryQuery.Active. The empty value
// behaves like LibraryActiveOnly, matching the list endpoint's default.
const (
	LibraryActiveOnly   = "active"
	LibraryInactiveOnly = "inactive"
	LibraryAllStates    = "all"
)

// Library listing sort keys. Every key maps to one fixed ORDER BY clause.
const (
	LibrarySortManual       = "manual"
	LibrarySortNameAsc      = "name"
	LibrarySortNameDesc     = "-name"
	LibrarySortCreatedAsc   = "created"
	LibrarySortCreatedDesc  = "-created"
	LibrarySortSectionsAsc  = "sections"
	LibrarySortSectionsDesc = "-sections"
)

// libraryActiveSectionCount counts a library's active sections from inside
// the listing's ORDER BY; sections live in their own table, so the count is
// a correlated scalar subquery.
const libraryActiveSectionCount = `(SELECT COUNT(*) FROM sections` +
	` WHERE sections.library_id = libraries.id AND sections.is_active = 1)`

// librarySortClauses is the sort whitelist: every accepted sort key maps to a
// fixed ORDER BY clause, so user-supplied values can never enter the SQL
// text. Non-manual clauses tie-break on LOWER(name) and then id so result
// order is deterministic.
var librarySortClauses = map[string]string{
	LibrarySortManual:       `sort_order, created_at, id`,
	LibrarySortNameAsc:      `LOWER(name) ASC, id ASC`,
	LibrarySortNameDesc:     `LOWER(name) DESC, id ASC`,
	LibrarySortCreatedAsc:   `created_at ASC, LOWER(name) ASC, id ASC`,
	LibrarySortCreatedDesc:  `created_at DESC, LOWER(name) ASC, id ASC`,
	LibrarySortSectionsAsc:  libraryActiveSectionCount + ` ASC, LOWER(name) ASC, id ASC`,
	LibrarySortSectionsDesc: libraryActiveSectionCount + ` DESC, LOWER(name) ASC, id ASC`,
}

// maxLibraryPageSize caps the page size a listing query may return in one
// call, mirroring the REST layer's per_page bound.
const maxLibraryPageSize = 100

// LibraryQuery carries the filtered and paged library-listing parameters of
// ListLibrariesPage. Every value binds as a query parameter only; fixed
// clause tables exist solely for the enumerated sort and active states.
type LibraryQuery struct {
	NameQuery string // case-insensitive substring match on name and description; empty disables it
	Tag       string // exact tag match over the JSON tag array; empty disables it
	Active    string // LibraryActiveOnly, LibraryInactiveOnly, or LibraryAllStates; empty = LibraryActiveOnly
	Sort      string // a librarySortClauses key
	Limit     int    // rows to return; <= 0 returns every match unpaginated
	Offset    int    // rows to skip; negative values clamp to 0
}

// filters assembles the shared WHERE fragment and its bind values, so the
// page SELECT and its COUNT cannot drift apart. The exact-tag clause needs
// SQLite's JSON1, which the embedded modernc.org/sqlite build ships with
// (pinned by TestJSONEachSupportedByEmbeddedDriver).
func (q LibraryQuery) filters() (string, []any, error) {
	var clauses []string
	var args []any

	if q.NameQuery != "" {
		pattern := "%" + escapeLikePattern(q.NameQuery) + "%"
		clauses = append(clauses,
			`(LOWER(name) LIKE ? ESCAPE '\' OR LOWER(description) LIKE ? ESCAPE '\')`)
		args = append(args, pattern, pattern)
	}
	if q.Tag != "" {
		clauses = append(clauses,
			`EXISTS (SELECT 1 FROM json_each(libraries.tags) WHERE json_each.value = ?)`)
		args = append(args, q.Tag)
	}

	switch q.Active {
	case "", LibraryActiveOnly:
		clauses = append(clauses, `is_active = 1`)
	case LibraryInactiveOnly:
		clauses = append(clauses, `is_active = 0`)
	case LibraryAllStates:
		// No activation clause.
	default:
		return "", nil, fmt.Errorf("list libraries: unsupported active filter %q", q.Active)
	}

	if len(clauses) == 0 {
		return "", args, nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args, nil
}

// escapeLikePattern escapes the LIKE wildcards so the name query matches as a
// literal substring: a searched "100%" must not turn into a pattern.
func escapeLikePattern(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

// ListLibrariesPage returns one page of libraries matching the query together
// with the absolute number of matching rows, independent of Limit and Offset;
// the COUNT runs over the same filter the page SELECT does. Limit <= 0 returns
// every match unpaginated, in the sort's order.
func (db *DB) ListLibrariesPage(ctx context.Context, query LibraryQuery) ([]Library, int, error) {
	where, args, err := query.filters()
	if err != nil {
		return nil, 0, err
	}
	sort := query.Sort
	if sort == "" {
		sort = LibrarySortManual
	}
	orderBy, ok := librarySortClauses[sort]
	if !ok {
		return nil, 0, fmt.Errorf("list libraries: unsupported sort %q", query.Sort)
	}

	limit := query.Limit
	if limit > maxLibraryPageSize {
		limit = maxLibraryPageSize
	}
	offset := query.Offset
	if offset < 0 {
		offset = 0
	}

	selectSQL := `SELECT ` + libraryColumns + ` FROM libraries` + where +
		` ORDER BY ` + orderBy
	selectArgs := args
	if limit > 0 {
		selectSQL += ` LIMIT ? OFFSET ?`
		selectArgs = append(selectArgs, limit, offset)
	}

	rows, err := db.QueryContext(ctx, selectSQL, selectArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list libraries page: %w", err)
	}
	libraries, err := collectRows(rows, scanLibrary)
	if err != nil {
		return nil, 0, fmt.Errorf("list libraries page: %w", err)
	}

	var total int
	countSQL := `SELECT COUNT(*) FROM libraries` + where
	if err := db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count libraries: %w", err)
	}
	return libraries, total, nil
}

// InsertLibrary stores a new library. Zero timestamps default to now; the ID
// must be provided (it is the human-readable slug).
func (db *DB) InsertLibrary(ctx context.Context, lib Library) error {
	return insertLibrary(ctx, db.DB, lib)
}

// InsertLibraryTx inserts a library inside a caller-managed transaction so
// multi-record operations such as imports stay atomic (design D4).
func InsertLibraryTx(ctx context.Context, tx *sql.Tx, lib Library) error {
	return insertLibrary(ctx, tx, lib)
}

func insertLibrary(ctx context.Context, q executor, lib Library) error {
	tags, err := encodeTags(lib.Tags)
	if err != nil {
		return err
	}
	createdAt, updatedAt := fillTimestamps(lib.CreatedAt, lib.UpdatedAt)

	if _, err := q.ExecContext(ctx, insertLibrarySQL,
		lib.ID, lib.Name, lib.Version, lib.Description, tags,
		boolToInt(lib.IsActive), lib.SortOrder,
		formatTime(createdAt), formatTime(updatedAt),
	); err != nil {
		return fmt.Errorf("insert library %q: %w", lib.ID, err)
	}
	return nil
}

// GetLibrary returns the library with the given ID, or ErrNotFound.
func (db *DB) GetLibrary(ctx context.Context, id string) (*Library, error) {
	return getLibrary(ctx, db, id)
}

// GetLibraryTx loads a library inside a caller-managed transaction, so
// conflict checks observe exactly the state the transaction modifies.
func GetLibraryTx(ctx context.Context, tx *sql.Tx, id string) (*Library, error) {
	return getLibrary(ctx, tx, id)
}

func getLibrary(ctx context.Context, q queryer, id string) (*Library, error) {
	lib, err := scanLibrary(q.QueryRowContext(ctx, selectLibrarySQL, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("library", id)
	}
	if err != nil {
		return nil, fmt.Errorf("get library %q: %w", id, err)
	}
	return &lib, nil
}

// ListLibraries returns libraries ordered by sort_order; inactive ones are
// skipped unless includeInactive is set.
func (db *DB) ListLibraries(ctx context.Context, includeInactive bool) ([]Library, error) {
	query := `SELECT ` + libraryColumns + ` FROM libraries`
	if !includeInactive {
		query += ` WHERE is_active = 1`
	}
	query += ` ORDER BY sort_order, created_at, id`

	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list libraries: %w", err)
	}
	libraries, err := collectRows(rows, scanLibrary)
	if err != nil {
		return nil, fmt.Errorf("list libraries: %w", err)
	}
	return libraries, nil
}

// UpdateLibrary applies the non-nil fields to the library and refreshes
// updated_at.
func (db *DB) UpdateLibrary(ctx context.Context, id string, fields LibraryUpdate) error {
	upd := newColumnUpdate()
	upd.add("updated_at", formatTime(time.Now().UTC()))
	if fields.Name != nil {
		upd.add("name", *fields.Name)
	}
	if fields.Version != nil {
		upd.add("version", *fields.Version)
	}
	if fields.Description != nil {
		upd.add("description", *fields.Description)
	}
	if fields.Tags != nil {
		tags, err := encodeTags(*fields.Tags)
		if err != nil {
			return err
		}
		upd.add("tags", tags)
	}

	query := `UPDATE libraries SET ` + upd.sql() + ` WHERE id = ?`
	result, err := db.ExecContext(ctx, query, append(upd.args, id)...)
	if err != nil {
		return fmt.Errorf("update library %q: %w", id, err)
	}
	return requireRowsAffected(result, "library", id)
}

// UpdateLibraryOrder moves the library to the requested display position and
// renumbers all sort_order values into a unique, strictly ordered 0..n-1
// sequence. Positions beyond the current size clamp to the last slot.
func (db *DB) UpdateLibraryOrder(ctx context.Context, id string, newOrder int) error {
	return db.WriteTx(ctx, func(tx *sql.Tx) error {
		return updateLibraryOrderTx(ctx, tx, id, newOrder)
	})
}

func updateLibraryOrderTx(ctx context.Context, tx *sql.Tx, id string, newOrder int) error {
	ordered, err := fetchLibraryOrder(ctx, tx)
	if err != nil {
		return err
	}

	currentIndex := -1
	for index, entry := range ordered {
		if entry.id == id {
			currentIndex = index
			break
		}
	}
	if currentIndex < 0 {
		return notFound("library", id)
	}

	position := clampIndex(newOrder, len(ordered)-1)
	target := ordered[currentIndex]
	reordered := insertAt(removeAt(ordered, currentIndex), target, position)

	for pos, entry := range reordered {
		if entry.order == pos {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE libraries SET sort_order = ?, updated_at = ? WHERE id = ?`,
			pos, formatTime(time.Now().UTC()), entry.id,
		); err != nil {
			return fmt.Errorf("renumber library %q: %w", entry.id, err)
		}
	}
	return nil
}

// SetLibraryActive enables or disables the library.
func (db *DB) SetLibraryActive(ctx context.Context, id string, active bool) error {
	result, err := db.ExecContext(ctx,
		`UPDATE libraries SET is_active = ?, updated_at = ? WHERE id = ?`,
		boolToInt(active), formatTime(time.Now().UTC()), id,
	)
	if err != nil {
		return fmt.Errorf("set active on library %q: %w", id, err)
	}
	return requireRowsAffected(result, "library", id)
}

// DeleteLibrary removes the library; all its sections and their FTS entries
// disappear through the foreign-key cascade.
func (db *DB) DeleteLibrary(ctx context.Context, id string) error {
	return deleteLibrary(ctx, db.DB, id)
}

// DeleteLibraryTx deletes a library inside a caller-managed transaction; the
// foreign-key cascade removes its sections and their FTS entries.
func DeleteLibraryTx(ctx context.Context, tx *sql.Tx, id string) error {
	return deleteLibrary(ctx, tx, id)
}

func deleteLibrary(ctx context.Context, q executor, id string) error {
	result, err := q.ExecContext(ctx, deleteLibrarySQL, id)
	if err != nil {
		return fmt.Errorf("delete library %q: %w", id, err)
	}
	return requireRowsAffected(result, "library", id)
}

type libraryOrder struct {
	id    string
	order int
}

func scanLibraryOrder(row rowScanner) (libraryOrder, error) {
	var entry libraryOrder
	if err := row.Scan(&entry.id, &entry.order); err != nil {
		return libraryOrder{}, err
	}
	return entry, nil
}

func fetchLibraryOrder(ctx context.Context, q queryer) ([]libraryOrder, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT id, sort_order FROM libraries ORDER BY sort_order, created_at, id`,
	)
	if err != nil {
		return nil, fmt.Errorf("load library order: %w", err)
	}
	ordered, err := collectRows(rows, scanLibraryOrder)
	if err != nil {
		return nil, fmt.Errorf("load library order: %w", err)
	}
	return ordered, nil
}
