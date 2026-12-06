package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

const libraryColumns = `id, name, version, description, tags, is_active, sort_order, created_at, updated_at`

const insertLibrarySQL = `INSERT INTO libraries (` + libraryColumns + `)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`

const selectLibrarySQL = `SELECT ` + libraryColumns + ` FROM libraries WHERE id = ?`

const deleteLibrarySQL = `DELETE FROM libraries WHERE id = ?`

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
