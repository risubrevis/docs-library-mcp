package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// TimestampFormat is the layout of every SQLite timestamp column. Timestamps
// are stored as ISO 8601 text (SQLite has no datetime type): writes go
// through formatTime and reads through parseTimestamp. Exported so
// transaction-scoped writers in the core layer can persist updated_at in
// exactly the representation storage's own statements use.
const TimestampFormat = time.RFC3339Nano

// rowScanner matches both *sql.Row and *sql.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

// queryer matches *sql.DB and *sql.Tx for reads, letting helpers run against
// either.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// executor matches *sql.DB and *sql.Tx for writes, letting helpers run against
// either.
type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// collectRows drains rows with the given scan function and closes them.
func collectRows[T any](rows *sql.Rows, scan func(rowScanner) (T, error)) ([]T, error) {
	defer rows.Close()

	var items []T
	for rows.Next() {
		item, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("scan row: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate rows: %w", err)
	}
	return items, nil
}

func insertAt[T any](items []T, value T, index int) []T {
	out := make([]T, 0, len(items)+1)
	out = append(out, items[:index]...)
	out = append(out, value)
	out = append(out, items[index:]...)
	return out
}

func removeAt[T any](items []T, index int) []T {
	out := make([]T, 0, len(items)-1)
	out = append(out, items[:index]...)
	out = append(out, items[index+1:]...)
	return out
}

type columnUpdate struct {
	clauses []string
	args    []any
}

func newColumnUpdate() *columnUpdate {
	return &columnUpdate{clauses: make([]string, 0, 4)}
}

func (u *columnUpdate) add(column string, value any) {
	u.clauses = append(u.clauses, column+" = ?")
	u.args = append(u.args, value)
}

func (u *columnUpdate) sql() string {
	return strings.Join(u.clauses, ", ")
}

func scanLibrary(row rowScanner) (Library, error) {
	var lib Library
	var tags, createdAt, updatedAt string
	var active int

	if err := row.Scan(
		&lib.ID, &lib.Name, &lib.Version, &lib.Description,
		&tags, &active, &lib.SortOrder, &createdAt, &updatedAt,
	); err != nil {
		return Library{}, err
	}

	parsedTags, err := decodeTags(tags)
	if err != nil {
		return Library{}, fmt.Errorf("decode tags for library %q: %w", lib.ID, err)
	}
	createdAtTime, err := parseTimestamp(createdAt, "created_at", lib.ID)
	if err != nil {
		return Library{}, err
	}
	updatedAtTime, err := parseTimestamp(updatedAt, "updated_at", lib.ID)
	if err != nil {
		return Library{}, err
	}

	lib.Tags = parsedTags
	lib.IsActive = active != 0
	lib.CreatedAt = createdAtTime
	lib.UpdatedAt = updatedAtTime
	return lib, nil
}

func scanSection(row rowScanner) (Section, error) {
	var sec Section
	var parentID sql.NullInt64
	var active int
	var createdAt, updatedAt string

	if err := row.Scan(
		&sec.ID, &sec.LibraryID, &parentID,
		&sec.Title, &sec.Breadcrumb, &sec.HeadingLevel, &sec.Content,
		&sec.TokenEstimate, &sec.SortOrder, &active, &createdAt, &updatedAt,
	); err != nil {
		return Section{}, err
	}

	createdAtTime, err := parseTimestamp(createdAt, "created_at", sec.ID)
	if err != nil {
		return Section{}, err
	}
	updatedAtTime, err := parseTimestamp(updatedAt, "updated_at", sec.ID)
	if err != nil {
		return Section{}, err
	}

	if parentID.Valid {
		parent := parentID.Int64
		sec.ParentID = &parent
	}
	sec.IsActive = active != 0
	sec.CreatedAt = createdAtTime
	sec.UpdatedAt = updatedAtTime
	return sec, nil
}

func fetchSection(ctx context.Context, q queryer, id int64) (Section, error) {
	return scanSection(q.QueryRowContext(ctx, selectSectionSQL, id))
}

func decodeTags(raw string) ([]string, error) {
	if raw == "" || raw == "[]" {
		return nil, nil
	}
	var tags []string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil {
		return nil, err
	}
	return tags, nil
}

func encodeTags(tags []string) (string, error) {
	if len(tags) == 0 {
		return "[]", nil
	}
	encoded, err := json.Marshal(tags)
	if err != nil {
		return "", fmt.Errorf("encode library tags: %w", err)
	}
	return string(encoded), nil
}

func parseTimestamp(value, column string, recordID any) (time.Time, error) {
	parsed, err := time.Parse(TimestampFormat, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse %s %q for record %v: %w", column, value, recordID, err)
	}
	return parsed, nil
}

func formatTime(t time.Time) string {
	return t.Format(TimestampFormat)
}

// fillTimestamps replaces zero timestamps with the current wall clock so
// callers may submit incomplete records.
func fillTimestamps(created, updated time.Time) (time.Time, time.Time) {
	current := time.Now().UTC()
	if created.IsZero() {
		created = current
	}
	if updated.IsZero() {
		updated = current
	}
	return created, updated
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func requireRowsAffected(result sql.Result, resource string, id any) error {
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read rows affected for %s %v: %w", resource, id, err)
	}
	if affected == 0 {
		return notFound(resource, id)
	}
	return nil
}

func clampIndex(index, bound int) int {
	if index < 0 {
		return 0
	}
	if index > bound {
		return bound
	}
	return index
}
