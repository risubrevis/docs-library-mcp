package core

import (
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// wrapStorageError classifies raw storage failures into the domain taxonomy:
// absent records map to NotFound so adapters can answer 404-style, and every
// other failure stays a Storage error carrying its cause.
func wrapStorageError(err error, resource, id string) error {
	if storage.IsNotFound(err) {
		return NewNotFoundError(resource, id, "not found")
	}
	return NewStorageError(resource, "storage operation failed", err)
}

func libraryFromStorage(record storage.Library) Library {
	tags := record.Tags
	if tags == nil {
		tags = []string{}
	}
	return Library{
		ID:          record.ID,
		Name:        record.Name,
		Version:     record.Version,
		Description: record.Description,
		Tags:        tags,
		IsActive:    record.IsActive,
		SortOrder:   record.SortOrder,
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}
}

func sectionFromStorage(record storage.Section) Section {
	return Section{
		ID:            record.ID,
		LibraryID:     record.LibraryID,
		ParentID:      record.ParentID,
		Title:         record.Title,
		Breadcrumb:    record.Breadcrumb,
		HeadingLevel:  record.HeadingLevel,
		Content:       record.Content,
		TokenEstimate: record.TokenEstimate,
		SortOrder:     record.SortOrder,
		IsActive:      record.IsActive,
		CreatedAt:     record.CreatedAt,
		UpdatedAt:     record.UpdatedAt,
	}
}

func sectionsFromStorage(records []storage.Section) []Section {
	sections := make([]Section, len(records))
	for i, record := range records {
		sections[i] = sectionFromStorage(record)
	}
	return sections
}

func derefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
