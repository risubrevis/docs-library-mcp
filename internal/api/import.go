package api

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strings"

	"github.com/risubrevis/docs-library-mcp/internal/core"
	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

// defaultImportFilename labels pasted markdown in parse errors, mirroring the
// file-name context the CLI import flow provides.
const defaultImportFilename = "import.md"

// importMode mirrors the CLI import conflict flags: create refuses existing
// ids, upsert updates an existing library to match the file (or creates it),
// replace deletes the existing library first.
type importMode string

const (
	modeCreate  importMode = "create"
	modeUpsert  importMode = "upsert"
	modeReplace importMode = "replace"
)

// importRequest accepts either a single pasted document (content) or a bulk
// submission (files); mode and filename apply to the single-file form.
type importRequest struct {
	Mode     string              `json:"mode"`
	Filename string              `json:"filename"`
	Content  string              `json:"content"`
	Files    []importFileRequest `json:"files"`
}

type importFileRequest struct {
	Filename string `json:"filename"`
	Content  string `json:"content"`
}

// importFileResult reports one file's outcome: either a stored import or the
// errors that kept it out. The unexported status carries the HTTP mapping the
// bulk endpoint aggregates.
type importFileResult struct {
	Filename     string   `json:"filename"`
	OK           bool     `json:"ok"`
	LibraryID    string   `json:"library_id,omitempty"`
	SectionCount int      `json:"section_count,omitempty"`
	Replaced     bool     `json:"replaced"`
	Warnings     []string `json:"warnings"`
	Errors       []string `json:"errors,omitempty"`

	status int
}

func (res importFileResult) failed() bool {
	return !res.OK
}

// importResultResponse is the single-file import response.
type importResultResponse struct {
	LibraryID    string   `json:"library_id"`
	SectionCount int      `json:"section_count"`
	Warnings     []string `json:"warnings"`
	Replaced     bool     `json:"replaced"`
}

// importFailureResponse keeps structured errors alongside the regular error
// shape: single-file validation failures list every parser message.
type importFailureResponse struct {
	Error    string   `json:"error"`
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
}

type importBulkResponse struct {
	Error   string             `json:"error,omitempty"`
	Results []importFileResult `json:"results"`
}

func (h *Handler) handleImport(w http.ResponseWriter, r *http.Request) {
	req := importRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	mode, ok := parseImportMode(w, req.Mode)
	if !ok {
		return
	}
	files, ok := resolveImportFiles(w, req)
	if !ok {
		return
	}

	if len(files) == 1 {
		h.importSingleFile(w, r.Context(), files[0], mode)
		return
	}
	h.importBulk(w, r.Context(), files, mode)
}

func (h *Handler) importSingleFile(w http.ResponseWriter, ctx context.Context, file importFileRequest, mode importMode) {
	result := h.importFile(ctx, file, mode)
	if result.failed() {
		writeJSON(w, result.status, failureResponse(result))
		return
	}
	writeJSON(w, result.status, importResultResponse{
		LibraryID:    result.LibraryID,
		SectionCount: result.SectionCount,
		Warnings:     result.Warnings,
		Replaced:     result.Replaced,
	})
}

// importBulk reports the outcome for every file individually (spec: per-file
// bulk results). The submission as a whole answers 400 when any file failed
// to apply, 500 when a file failed for a server-side reason.
func (h *Handler) importBulk(w http.ResponseWriter, ctx context.Context, files []importFileRequest, mode importMode) {
	results := make([]importFileResult, 0, len(files))
	for _, file := range files {
		results = append(results, h.importFile(ctx, file, mode))
	}

	status, summary := bulkOutcome(results)
	writeJSON(w, status, importBulkResponse{Error: summary, Results: results})
}

func bulkOutcome(results []importFileResult) (int, string) {
	failed := 0
	status := http.StatusOK
	for _, result := range results {
		if !result.failed() {
			continue
		}
		failed++
		if result.status >= http.StatusInternalServerError {
			return http.StatusInternalServerError, "import failed for a server-side reason"
		}
		status = http.StatusBadRequest
	}
	if failed == 0 {
		return status, ""
	}
	return status, fmt.Sprintf("%d of %d file(s) failed to import", failed, len(results))
}

// importFile parses and stores one document inside its own transaction
// (design D4: a failed import leaves the database untouched).
func (h *Handler) importFile(ctx context.Context, file importFileRequest, mode importMode) importFileResult {
	result := importFileResult{Filename: file.Filename, Warnings: []string{}}

	parsed, err := parser.Parse(file.Filename, file.Content, false)
	if err != nil {
		result.status = http.StatusBadRequest
		result.Errors = []string{err.Error()}
		return result
	}
	result.Warnings = nonNilStrings(parsed.Warnings)
	if len(parsed.Errors) > 0 {
		result.status = http.StatusBadRequest
		result.Errors = nonNilStrings(parsed.Errors)
		return result
	}
	result.LibraryID = parsed.Library.ID

	replaced, err := importTree(ctx, h.db, *parsed, mode)
	if err != nil {
		result.status = importFailureStatus(err)
		result.Errors = []string{err.Error()}
		return result
	}
	result.OK = true
	result.Replaced = replaced
	result.SectionCount = len(parsed.Sections)
	result.status = http.StatusOK
	if !replaced {
		result.status = http.StatusCreated
	}
	return result
}

// failureResponse converts a failed per-file result into the error body,
// naming the first failure for single-file callers.
func failureResponse(result importFileResult) importFailureResponse {
	body := importFailureResponse{
		Error:    "markdown import failed",
		Errors:   nonNilStrings(result.Errors),
		Warnings: nonNilStrings(result.Warnings),
	}
	if len(body.Errors) > 0 {
		body.Error = body.Errors[0]
	}
	return body
}

func importFailureStatus(err error) int {
	if core.IsConflict(err) {
		return http.StatusConflict
	}
	return http.StatusInternalServerError
}

func parseImportMode(w http.ResponseWriter, raw string) (importMode, bool) {
	if raw == "" {
		return modeCreate, true
	}
	mode := importMode(strings.ToLower(raw))
	switch mode {
	case modeCreate, modeUpsert, modeReplace:
		return mode, true
	default:
		writeJSONError(w, http.StatusBadRequest,
			fmt.Sprintf("unknown import mode %q, want create, upsert, or replace", raw))
		return "", false
	}
}

// resolveImportFiles normalizes the single-file content form into the bulk
// file list; the two forms are mutually exclusive.
func resolveImportFiles(w http.ResponseWriter, req importRequest) ([]importFileRequest, bool) {
	switch {
	case req.Content != "" && req.Files != nil:
		writeJSONError(w, http.StatusBadRequest, "content and files are mutually exclusive")
		return nil, false
	case req.Content != "":
		filename := req.Filename
		if filename == "" {
			filename = defaultImportFilename
		}
		return []importFileRequest{{Filename: filename, Content: req.Content}}, true
	case len(req.Files) > 0:
		return req.Files, true
	default:
		writeJSONError(w, http.StatusBadRequest, "content or files is required")
		return nil, false
	}
}

// importTree runs one file import inside a single write transaction.
func importTree(ctx context.Context, db *storage.DB, parsed parser.ParseResult, mode importMode) (bool, error) {
	var replaced bool
	err := db.WriteTx(ctx, func(tx *sql.Tx) error {
		var txErr error
		replaced, txErr = importIntoTx(ctx, tx, parsed.Library, parsed.Sections, mode)
		return txErr
	})
	if err != nil {
		return false, err
	}
	return replaced, nil
}

// importIntoTx resolves the conflict mode and writes the library plus all its
// sections inside one transaction. Replace and upsert delete the existing
// library first; the foreign-key cascade wipes its sections. The returned
// flag reports whether an existing library was replaced.
func importIntoTx(ctx context.Context, tx *sql.Tx, meta parser.LibraryMeta, sections []parser.ParsedSection, mode importMode) (bool, error) {
	existing, err := storage.GetLibraryTx(ctx, tx, meta.ID)
	switch {
	case err == nil && mode == modeCreate:
		return false, core.NewConflictError("library", meta.ID,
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
		Tags:        nonNilStrings(meta.Tags),
		IsActive:    meta.IsActive,
	}); err != nil {
		return false, err
	}
	if err := insertImportedSections(ctx, tx, meta.ID, sections); err != nil {
		return false, err
	}
	return existing != nil, nil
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

func (h *Handler) handleVerifyImport(w http.ResponseWriter, r *http.Request) {
	req := importRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if req.Content == "" {
		writeJSONError(w, http.StatusBadRequest, "content is required")
		return
	}
	filename := req.Filename
	if filename == "" {
		filename = defaultImportFilename
	}

	parsed, err := parser.Parse(filename, req.Content, false)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, newVerifyReport(parsed))
}

// verifyReport is the dry-run picture: the prospective metadata, section
// tree, validation outcome, and statistics — without any stored write.
type verifyReport struct {
	OK       bool            `json:"ok"`
	Library  verifyLibrary   `json:"library"`
	Sections []verifySection `json:"sections"`
	Errors   []string        `json:"errors"`
	Warnings []string        `json:"warnings"`
	Stats    verifyStats     `json:"stats"`
}

type verifyLibrary struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	IsActive    bool     `json:"is_active"`
}

type verifySection struct {
	Title         string `json:"title"`
	Breadcrumb    string `json:"breadcrumb"`
	HeadingLevel  int    `json:"heading_level"`
	Content       string `json:"content"`
	TokenEstimate int    `json:"token_estimate"`
	SortOrder     int    `json:"sort_order"`
}

type verifyStats struct {
	SectionCount    int    `json:"section_count"`
	HeadingTree     string `json:"heading_tree"`
	AvgChunkSize    int    `json:"avg_chunk_size"`
	MaxChunkSize    int    `json:"max_chunk_size"`
	MaxNestingDepth int    `json:"max_nesting_depth"`
}

func newVerifyReport(parsed *parser.ParseResult) verifyReport {
	library := verifyLibrary{
		ID:          parsed.Library.ID,
		Name:        parsed.Library.Name,
		Version:     parsed.Library.Version,
		Description: parsed.Library.Description,
		Tags:        nonNilStrings(parsed.Library.Tags),
		IsActive:    parsed.Library.IsActive,
	}
	sections := make([]verifySection, len(parsed.Sections))
	for i, section := range parsed.Sections {
		sections[i] = verifySection{
			Title:         section.Title,
			Breadcrumb:    section.Breadcrumb,
			HeadingLevel:  section.HeadingLevel,
			Content:       section.Content,
			TokenEstimate: section.TokenEstimate,
			SortOrder:     section.SortOrder,
		}
	}
	return verifyReport{
		OK:       len(parsed.Errors) == 0,
		Library:  library,
		Sections: sections,
		Errors:   nonNilStrings(parsed.Errors),
		Warnings: nonNilStrings(parsed.Warnings),
		Stats: verifyStats{
			SectionCount:    parsed.Stats.SectionCount,
			HeadingTree:     parsed.Stats.HeadingTree,
			AvgChunkSize:    parsed.Stats.AvgChunkSize,
			MaxChunkSize:    parsed.Stats.MaxChunkSize,
			MaxNestingDepth: parsed.Stats.MaxNestingDepth,
		},
	}
}

func (h *Handler) handleExportLibrary(w http.ResponseWriter, r *http.Request) {
	library, err := h.libraries.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, err)
		return
	}
	sections, err := h.sections.List(r.Context(), library.ID)
	if err != nil {
		writeDomainError(w, err)
		return
	}

	document, err := parser.Export(exportMeta(library), exportSections(sections))
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safeFilename(library.ID)+".md"))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(document))
}

func exportMeta(library *core.Library) parser.LibraryMeta {
	return parser.LibraryMeta{
		ID:          library.ID,
		Name:        library.Name,
		Version:     library.Version,
		Description: library.Description,
		Tags:        library.Tags,
		IsActive:    library.IsActive,
	}
}

func exportSections(sections []core.Section) []parser.ExportSection {
	exportable := make([]parser.ExportSection, len(sections))
	for i, section := range sections {
		exportable[i] = parser.ExportSection{
			Title:        section.Title,
			HeadingLevel: section.HeadingLevel,
			Content:      section.Content,
			SortOrder:    section.SortOrder,
		}
	}
	return exportable
}

// safeFilename keeps library ids from smuggling header syntax into the
// Content-Disposition attachment name.
func safeFilename(id string) string {
	var builder strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.':
			builder.WriteRune(r)
		default:
			builder.WriteByte('_')
		}
	}
	if builder.Len() == 0 {
		return "export"
	}
	return builder.String()
}
