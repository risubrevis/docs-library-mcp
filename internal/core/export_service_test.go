package core

import (
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// expSvcSeedDoc is the fixture stored through the import service so the
// export service tests observe exactly the production write path.
const expSvcSeedDoc = `---
id: exp-fix
name: Export Fixture
version: "1.2"
description: Round trip subject
tags: [fixture]
active: true
---

# Roots

Trunk content.

## Branch

Leaf content.
`

func expSvcStore(t *testing.T, db *storage.DB, doc string) {
	t.Helper()

	parsed := impSvcParse(t, doc)
	if _, err := NewImportService(db).Import(serviceCtx, parsed.Library, parsed.Sections, ImportCreate); err != nil {
		t.Fatalf("seed import: %v", err)
	}
}

func TestExportServiceRendersStoredLibrary(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	expSvcStore(t, db, expSvcSeedDoc)

	exported, err := NewExportService(db).Document(serviceCtx, "exp-fix")
	if err != nil {
		t.Fatalf("export: %v", err)
	}

	if exported.Library.ID != "exp-fix" || exported.Library.Name != "Export Fixture" || !exported.Library.IsActive {
		t.Errorf("exported library mismatch: %+v", exported.Library)
	}
	document := exported.Document
	for _, want := range []string{
		"---\nid: exp-fix\n",
		"name: Export Fixture\n",
		"version: \"1.2\"\n",
		"description: Round trip subject\n",
		"tags: [fixture]\n",
		"active: true\n",
		"\n# Roots\n\nTrunk content.\n",
		"\n## Branch\n\nLeaf content.\n",
	} {
		if !strings.Contains(document, want) {
			t.Errorf("exported document missing %q\ndocument:\n%s", want, document)
		}
	}
	if at := strings.Index(document, "# Roots"); strings.Index(document, "## Branch") < at {
		t.Errorf("exported headings out of document order:\n%s", document)
	}
}

func TestExportServiceUnknownLibraryIsNotFound(t *testing.T) {
	db := testutil.NewMemoryDB(t)

	if _, err := NewExportService(db).Document(serviceCtx, "no-such"); !IsNotFound(err) {
		t.Fatalf("unknown library must raise the not-found domain error, got: %v", err)
	}
}

// TestExportImportRoundTripPreservesSectionTree holds the round-trip fidelity
// contract: storing, exporting, re-parsing, and re-importing reproduces the
// section tree without drift.
func TestExportImportRoundTripPreservesSectionTree(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	expSvcStore(t, db, expSvcSeedDoc)
	before := impSvcSnapshot(t, db, "exp-fix")
	beforeLibrary, err := db.GetLibrary(serviceCtx, "exp-fix")
	if err != nil {
		t.Fatalf("load stored library: %v", err)
	}

	exported, err := NewExportService(db).Document(serviceCtx, "exp-fix")
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	reimported, err := parser.Parse("exported.md", exported.Document, false)
	if err != nil {
		t.Fatalf("re-parse exported document: %v", err)
	}
	if _, err := NewImportService(db).Import(serviceCtx, reimported.Library, reimported.Sections, ImportReplace); err != nil {
		t.Fatalf("re-import exported document: %v", err)
	}

	impSvcAssertTree(t, impSvcSnapshot(t, db, "exp-fix"), before)
	afterLibrary, err := db.GetLibrary(serviceCtx, "exp-fix")
	if err != nil {
		t.Fatalf("reload library after round trip: %v", err)
	}
	if afterLibrary.Name != beforeLibrary.Name || afterLibrary.Version != beforeLibrary.Version ||
		afterLibrary.Description != beforeLibrary.Description || afterLibrary.IsActive != beforeLibrary.IsActive {
		t.Errorf("re-imported library metadata diverged\nbefore: %+v\nafter:  %+v", beforeLibrary, afterLibrary)
	}
}
