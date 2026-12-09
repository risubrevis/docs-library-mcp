package core

import (
	"context"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// ExportedDocument carries a rendered export together with the library it
// came from, so adapters can derive transport-specific metadata (attachment
// names) without loading the library twice.
type ExportedDocument struct {
	Library  Library
	Document string
}

// ExportService renders stored libraries back into the canonical Markdown
// document: one rendering shared by the CLI export command and the REST
// export endpoint, and one that imports back unchanged.
type ExportService struct {
	db *storage.DB
}

func NewExportService(db *storage.DB) *ExportService {
	return &ExportService{db: db}
}

// Document loads the library and its sections and renders the export
// document. Unknown ids raise the transport-neutral not-found error;
// storage failures carry the domain storage error.
func (s *ExportService) Document(ctx context.Context, id string) (*ExportedDocument, error) {
	record, err := s.db.GetLibrary(ctx, id)
	if err != nil {
		return nil, wrapStorageError(err, "library", id)
	}
	library := libraryFromStorage(*record)

	records, err := s.db.ListSections(ctx, id)
	if err != nil {
		return nil, wrapStorageError(err, "library", id)
	}

	document, err := exportDocument(library, records)
	if err != nil {
		return nil, err
	}
	return &ExportedDocument{Library: library, Document: document}, nil
}

// exportDocument converts the stored records into the parser export shapes
// it round-trips through, keeping all mapping knowledge in one place.
func exportDocument(library Library, records []storage.Section) (string, error) {
	meta := parser.LibraryMeta{
		ID:          library.ID,
		Name:        library.Name,
		Version:     library.Version,
		Description: library.Description,
		Tags:        library.Tags,
		IsActive:    library.IsActive,
	}
	sections := make([]parser.ExportSection, 0, len(records))
	for _, record := range records {
		sections = append(sections, parser.ExportSection{
			Title:        record.Title,
			HeadingLevel: record.HeadingLevel,
			Content:      record.Content,
			SortOrder:    record.SortOrder,
		})
	}
	return parser.Export(meta, sections)
}
