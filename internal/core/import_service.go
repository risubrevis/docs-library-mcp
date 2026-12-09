package core

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// ImportMode selects how an import treats a library id that already exists in
// storage: create refuses the import, upsert overwrites the existing library
// (and creates it when missing), replace deletes it first.
type ImportMode string

const (
	// ImportCreate insists on a fresh id and refuses an existing one.
	ImportCreate ImportMode = "create"
	// ImportUpsert updates an existing library to match the file, or
	// creates it when the id is missing.
	ImportUpsert ImportMode = "upsert"
	// ImportReplace deletes the existing library and stores the file in
	// its place.
	ImportReplace ImportMode = "replace"
)

// ImportService implements the transactional import of parsed documentation
// (design D4): library metadata and the whole section tree land in one write
// transaction, so a failed import leaves the database untouched. CLI and REST
// adapters call it instead of duplicating the flow per surface (design D1).
type ImportService struct {
	db *storage.DB
}

func NewImportService(db *storage.DB) *ImportService {
	return &ImportService{db: db}
}

// Import applies the parsed document under the requested conflict mode and
// reports whether an existing library was replaced. Replace and upsert delete
// the existing library first; the foreign-key cascade wipes its sections with
// it.
//
// The existence probe, the delete, and every section insert share one
// transaction. An id conflict raises the transport-neutral domain error
// adapters render (HTTP 409; the CLI re-phrases it in flag terms); every
// other failure surfaces as the raw storage error, matching what the
// adapters have always shown beyond the conflict case.
func (s *ImportService) Import(ctx context.Context, meta parser.LibraryMeta, sections []parser.ParsedSection, mode ImportMode) (bool, error) {
	var replaced bool
	err := s.db.WriteTx(ctx, func(tx *sql.Tx) error {
		var txErr error
		replaced, txErr = importTx(ctx, tx, meta, sections, mode)
		return txErr
	})
	if err != nil {
		return false, err
	}
	return replaced, nil
}

// importTx resolves the conflict mode and writes the library plus all its
// sections inside the caller's transaction.
func importTx(ctx context.Context, tx *sql.Tx, meta parser.LibraryMeta, sections []parser.ParsedSection, mode ImportMode) (bool, error) {
	existing, err := storage.GetLibraryTx(ctx, tx, meta.ID)
	switch {
	case err == nil && mode == ImportCreate:
		return false, NewConflictError("library", meta.ID,
			"already exists; import with upsert or replace mode")
	case err == nil:
		if delErr := storage.DeleteLibraryTx(ctx, tx, meta.ID); delErr != nil {
			return false, fmt.Errorf("delete existing library %q: %w", meta.ID, delErr)
		}
	case storage.IsNotFound(err):
		// Fresh insert; nothing to clean up.
	default:
		return false, fmt.Errorf("load existing library %q: %w", meta.ID, err)
	}

	if err := storage.InsertLibraryTx(ctx, tx, storage.Library{
		ID:          meta.ID,
		Name:        meta.Name,
		Version:     meta.Version,
		Description: meta.Description,
		Tags:        importTags(meta.Tags),
		IsActive:    meta.IsActive,
	}); err != nil {
		return false, err
	}
	if err := insertImportedSections(ctx, tx, meta.ID, sections); err != nil {
		return false, err
	}
	return existing != nil, nil
}

// importTags keeps empty tag lists explicit so stored metadata stays an
// empty list rather than a JSON null.
func importTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// insertImportedSections stores every parsed section in document order,
// resolving each parent by heading depth, so parents land before their
// children and sort_order values follow the document exactly.
func insertImportedSections(ctx context.Context, tx *sql.Tx, libraryID string, sections []parser.ParsedSection) error {
	parents := resolveParentIndexes(sections)
	ids := make([]int64, len(sections))
	for i, section := range sections {
		id, err := storage.InsertSectionTx(ctx, tx, storage.Section{
			LibraryID:     libraryID,
			ParentID:      parentIDAt(ids, parents[i]),
			Title:         section.Title,
			Breadcrumb:    section.Breadcrumb,
			HeadingLevel:  section.HeadingLevel,
			Content:       section.Content,
			TokenEstimate: section.TokenEstimate,
			SortOrder:     i,
			IsActive:      true,
		})
		if err != nil {
			return err
		}
		ids[i] = id
	}
	return nil
}

// resolveParentIndexes maps each section to the index of the nearest
// preceding shallower heading, or -1 when the section is a root.
func resolveParentIndexes(sections []parser.ParsedSection) []int {
	parents := make([]int, len(sections))
	var stack []int
	for i, section := range sections {
		for len(stack) > 0 && sections[stack[len(stack)-1]].HeadingLevel >= section.HeadingLevel {
			stack = stack[:len(stack)-1]
		}
		parents[i] = -1
		if len(stack) > 0 {
			parents[i] = stack[len(stack)-1]
		}
		stack = append(stack, i)
	}
	return parents
}

func parentIDAt(ids []int64, parentIndex int) *int64 {
	if parentIndex < 0 {
		return nil
	}
	return &ids[parentIndex]
}
