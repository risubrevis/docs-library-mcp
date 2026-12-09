package core

import (
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/parser"
	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

// impSvcDoc is a two-level documentation fixture for the import service; the
// reimport document keeps the same id but swaps metadata and section tree, so
// conflict-mode outcomes are observable.
const impSvcDoc = `---
id: vue-core
name: Vue Core
version: "3.4"
description: Shared import service fixture
tags: [vue]
active: true
---

# Guide

Start here.

## Setup

Install the toolchain.
`

const impSvcReimportDoc = `---
id: vue-core
name: Vue Core Revised
version: "3.5"
description: Revised fixture
tags: [vue, reactive]
active: true
---

# Overview

Refreshed overview content.
`

func impSvcParse(t *testing.T, doc string) *parser.ParseResult {
	t.Helper()

	parsed, err := parser.Parse("fixture.md", doc, false)
	if err != nil {
		t.Fatalf("parse import fixture: %v", err)
	}
	if len(parsed.Errors) > 0 {
		t.Fatalf("fixture must parse clean, got errors: %v", parsed.Errors)
	}
	return parsed
}

// impSvcStored captures stored sections for comparison by identity fields.
type impSvcStored struct {
	Title        string
	Breadcrumb   string
	HeadingLevel int
	Content      string
	SortOrder    int
}

func impSvcSnapshot(t *testing.T, db *storage.DB, libraryID string) []impSvcStored {
	t.Helper()

	records, err := db.ListSectionTree(serviceCtx, libraryID)
	if err != nil {
		t.Fatalf("list section tree of library %q: %v", libraryID, err)
	}
	stored := make([]impSvcStored, 0, len(records))
	for _, record := range records {
		stored = append(stored, impSvcStored{
			Title:        record.Title,
			Breadcrumb:   record.Breadcrumb,
			HeadingLevel: record.HeadingLevel,
			Content:      record.Content,
			SortOrder:    record.SortOrder,
		})
	}
	return stored
}

func impSvcAssertTree(t *testing.T, got, want []impSvcStored) {
	t.Helper()

	if len(got) != len(want) {
		t.Fatalf("stored %d sections, want %d\nstored: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("stored section %d mismatch\nwant: %+v\ngot:  %+v", i, want[i], got[i])
		}
	}
}

var impSvcSections = []impSvcStored{
	{Title: "Guide", Breadcrumb: "Guide", HeadingLevel: 1, Content: "Start here.", SortOrder: 0},
	{Title: "Setup", Breadcrumb: "Guide > Setup", HeadingLevel: 2, Content: "Install the toolchain.", SortOrder: 1},
}

func TestImportServiceCreateStoresLibraryAndTree(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	parsed := impSvcParse(t, impSvcDoc)

	replaced, err := NewImportService(db).Import(serviceCtx, parsed.Library, parsed.Sections, ImportCreate)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if replaced {
		t.Error("fresh import must not report replaced")
	}

	library, err := db.GetLibrary(serviceCtx, "vue-core")
	if err != nil {
		t.Fatalf("imported library missing: %v", err)
	}
	if library.Name != "Vue Core" || library.Version != "3.4" ||
		library.Description != "Shared import service fixture" || !library.IsActive {
		t.Errorf("library metadata mismatch: %+v", library)
	}
	if len(library.Tags) != 1 || library.Tags[0] != "vue" {
		t.Errorf("tags mismatch: %v", library.Tags)
	}
	impSvcAssertTree(t, impSvcSnapshot(t, db, "vue-core"), impSvcSections)
}

func TestImportServiceCreateConflictsAndKeepsExisting(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	parsed := impSvcParse(t, impSvcDoc)
	im := NewImportService(db)
	if _, err := im.Import(serviceCtx, parsed.Library, parsed.Sections, ImportCreate); err != nil {
		t.Fatalf("initial import: %v", err)
	}
	beforeLibrary, err := db.GetLibrary(serviceCtx, "vue-core")
	if err != nil {
		t.Fatalf("load library: %v", err)
	}
	beforeSections := impSvcSnapshot(t, db, "vue-core")

	reimported := impSvcParse(t, impSvcReimportDoc)
	_, err = im.Import(serviceCtx, reimported.Library, reimported.Sections, ImportCreate)
	if !IsConflict(err) {
		t.Fatalf("create on existing id must conflict, got: %v", err)
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Errorf("conflict error must state the existing id: %v", err)
	}

	stored, err := db.GetLibrary(serviceCtx, "vue-core")
	if err != nil {
		t.Fatalf("reload library: %v", err)
	}
	if stored.Name != beforeLibrary.Name || stored.Version != beforeLibrary.Version {
		t.Errorf("failed import rewrote the library\nbefore: %+v\nafter:  %+v", beforeLibrary, stored)
	}
	impSvcAssertTree(t, impSvcSnapshot(t, db, "vue-core"), beforeSections)
}

func TestImportServiceUpsertModes(t *testing.T) {
	t.Run("updates existing", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		parsed := impSvcParse(t, impSvcDoc)
		im := NewImportService(db)
		if _, err := im.Import(serviceCtx, parsed.Library, parsed.Sections, ImportCreate); err != nil {
			t.Fatalf("initial import: %v", err)
		}

		reimported := impSvcParse(t, impSvcReimportDoc)
		replaced, err := im.Import(serviceCtx, reimported.Library, reimported.Sections, ImportUpsert)
		if err != nil {
			t.Fatalf("upsert import: %v", err)
		}
		if !replaced {
			t.Error("upsert of an existing library must report replaced")
		}

		library, err := db.GetLibrary(serviceCtx, "vue-core")
		if err != nil {
			t.Fatalf("reload library: %v", err)
		}
		if library.Name != "Vue Core Revised" || library.Version != "3.5" {
			t.Errorf("upsert metadata did not apply: %+v", library)
		}
		impSvcAssertTree(t, impSvcSnapshot(t, db, "vue-core"), []impSvcStored{
			{Title: "Overview", Breadcrumb: "Overview", HeadingLevel: 1, Content: "Refreshed overview content.", SortOrder: 0},
		})
	})

	t.Run("creates missing", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		parsed := impSvcParse(t, impSvcDoc)

		replaced, err := NewImportService(db).Import(serviceCtx, parsed.Library, parsed.Sections, ImportUpsert)
		if err != nil {
			t.Fatalf("upsert import: %v", err)
		}
		if replaced {
			t.Error("upsert of a missing library must not report replaced")
		}
		impSvcAssertTree(t, impSvcSnapshot(t, db, "vue-core"), impSvcSections)
	})
}

func TestImportServiceReplaceModes(t *testing.T) {
	t.Run("replaces existing", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		parsed := impSvcParse(t, impSvcDoc)
		im := NewImportService(db)
		if _, err := im.Import(serviceCtx, parsed.Library, parsed.Sections, ImportCreate); err != nil {
			t.Fatalf("initial import: %v", err)
		}

		reimported := impSvcParse(t, impSvcReimportDoc)
		replaced, err := im.Import(serviceCtx, reimported.Library, reimported.Sections, ImportReplace)
		if err != nil {
			t.Fatalf("replace import: %v", err)
		}
		if !replaced {
			t.Error("replace of an existing library must report replaced")
		}
		impSvcAssertTree(t, impSvcSnapshot(t, db, "vue-core"), []impSvcStored{
			{Title: "Overview", Breadcrumb: "Overview", HeadingLevel: 1, Content: "Refreshed overview content.", SortOrder: 0},
		})
	})

	t.Run("creates missing", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		parsed := impSvcParse(t, impSvcDoc)

		replaced, err := NewImportService(db).Import(serviceCtx, parsed.Library, parsed.Sections, ImportReplace)
		if err != nil {
			t.Fatalf("replace import: %v", err)
		}
		if replaced {
			t.Error("replace of a missing library must not report replaced")
		}
		impSvcAssertTree(t, impSvcSnapshot(t, db, "vue-core"), impSvcSections)
	})
}

// TestImportServiceRollsBackWhenSectionWriteFails holds the transactional
// guarantee (design D4): a failed section insert must roll back the library
// row that already landed in the same transaction.
func TestImportServiceRollsBackWhenSectionWriteFails(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	if _, err := db.Exec(`CREATE TRIGGER fail_imported_sections
		BEFORE INSERT ON sections
		WHEN NEW.library_id = 'vue-core'
		BEGIN
			SELECT RAISE(ABORT, 'injected failure');
		END`); err != nil {
		t.Fatalf("create abort trigger: %v", err)
	}

	parsed := impSvcParse(t, impSvcDoc)
	if _, err := NewImportService(db).Import(serviceCtx, parsed.Library, parsed.Sections, ImportCreate); err == nil {
		t.Fatal("import blocked by the injected failure must fail, got success")
	}

	if _, err := db.GetLibrary(serviceCtx, "vue-core"); !storage.IsNotFound(err) {
		t.Errorf("library row must roll back with its failed sections, got: %v", err)
	}
}
