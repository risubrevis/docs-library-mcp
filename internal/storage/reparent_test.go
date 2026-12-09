package storage

import (
	"context"
	"database/sql"
	"slices"
	"strings"
	"testing"
	"time"
)

// The tests drive the internal reparent transaction through a WriteTx the way
// the service layer does; core commits this call together with the breadcrumb
// rewrite it triggers, and no exported wrapper exists anymore.

// reparentTx runs the internal reparent transaction against db.
func reparentTx(ctx context.Context, db *DB, id int64, newParentID *int64) error {
	return db.WriteTx(ctx, func(tx *sql.Tx) error {
		return reparentSectionTx(ctx, tx, id, newParentID)
	})
}

func reparentFixtureLibrary(id string) Library {
	return Library{
		ID:          id,
		Name:        "Library " + id,
		Version:     "1.0.0",
		Description: "reparent fixture library " + id,
		Tags:        []string{"docs", id},
		IsActive:    true,
	}
}

func reparentFixtureSection(libraryID, title string, parentID *int64, sortOrder int) Section {
	return Section{
		LibraryID:     libraryID,
		ParentID:      parentID,
		Title:         title,
		Breadcrumb:    title,
		HeadingLevel:  2,
		Content:       "content of " + title,
		TokenEstimate: len("content of "+title) / 4,
		SortOrder:     sortOrder,
		IsActive:      true,
	}
}

// seedReparentLibrary inserts the fixture library directly through storage.
// testutil cannot be imported here: it already imports this package.
func seedReparentLibrary(t *testing.T, db *DB, id string) string {
	t.Helper()
	if err := db.InsertLibrary(context.Background(), reparentFixtureLibrary(id)); err != nil {
		t.Fatalf("seed library %q: %v", id, err)
	}
	return id
}

func seedReparentSection(t *testing.T, db *DB, libraryID, title string, parentID *int64, order int) int64 {
	t.Helper()
	id, err := db.InsertSection(context.Background(), reparentFixtureSection(libraryID, title, parentID, order))
	if err != nil {
		t.Fatalf("seed section %q: %v", title, err)
	}
	return id
}

func reparentChildSections(sections []Section, parentID int64) []Section {
	var children []Section
	for _, sec := range sections {
		if sec.ParentID != nil && *sec.ParentID == parentID {
			children = append(children, sec)
		}
	}
	return children
}

func reparentSectionIDs(sections []Section) []int64 {
	ids := make([]int64, len(sections))
	for i, sec := range sections {
		ids[i] = sec.ID
	}
	return ids
}

func reparentSectionOrders(sections []Section) []int {
	orders := make([]int, len(sections))
	for i, sec := range sections {
		orders[i] = sec.SortOrder
	}
	return orders
}

func int64Ptr(v int64) *int64 { return &v }

func TestReparentSection(t *testing.T) {
	ctx := context.Background()

	t.Run("moves under another parent and appends as last child", func(t *testing.T) {
		db := testMemoryDB(t)
		libraryID := seedReparentLibrary(t, db, "vue-3")

		alphaID := seedReparentSection(t, db, libraryID, "alpha", nil, 0)
		betaID := seedReparentSection(t, db, libraryID, "beta", nil, 1)
		deltaID := seedReparentSection(t, db, libraryID, "delta", &betaID, 0)
		gammaID := seedReparentSection(t, db, libraryID, "gamma", &alphaID, 0)

		if err := reparentTx(ctx, db, gammaID, &betaID); err != nil {
			t.Fatalf("reparent gamma under beta: %v", err)
		}
		gamma, err := db.GetSection(ctx, gammaID)
		if err != nil {
			t.Fatalf("get gamma: %v", err)
		}
		if gamma.ParentID == nil || *gamma.ParentID != betaID {
			t.Fatalf("gamma parent = %v, want section %d", gamma.ParentID, betaID)
		}
		if gamma.SortOrder != 1 {
			t.Fatalf("gamma should become the last child of beta with sort_order 1, got %d", gamma.SortOrder)
		}

		all, err := db.ListSections(ctx, libraryID)
		if err != nil {
			t.Fatalf("list sections: %v", err)
		}
		if want := []int64{deltaID, gammaID}; !slices.Equal(reparentSectionIDs(reparentChildSections(all, betaID)), want) {
			t.Fatalf("beta children = %v, want %v", reparentSectionIDs(reparentChildSections(all, betaID)), want)
		}
		assertReparentFTSSync(t, ctx, db, gammaID, "gamma")
	})

	t.Run("reparents back to root", func(t *testing.T) {
		db := testMemoryDB(t)
		libraryID := seedReparentLibrary(t, db, "vue-3")

		rootID := seedReparentSection(t, db, libraryID, "root", nil, 0)
		childID := seedReparentSection(t, db, libraryID, "child", &rootID, 0)

		if err := reparentTx(ctx, db, childID, nil); err != nil {
			t.Fatalf("reparent child to root: %v", err)
		}
		child, err := db.GetSection(ctx, childID)
		if err != nil {
			t.Fatalf("get child: %v", err)
		}
		if child.ParentID != nil {
			t.Fatalf("child parent = %v, want nil", child.ParentID)
		}
	})

	t.Run("renumbers new siblings without leaving ties", func(t *testing.T) {
		db := testMemoryDB(t)
		libraryID := seedReparentLibrary(t, db, "vue-3")

		alphaID := seedReparentSection(t, db, libraryID, "alpha", nil, 0)
		betaID := seedReparentSection(t, db, libraryID, "beta", nil, 1)
		deltaID := seedReparentSection(t, db, libraryID, "delta", &betaID, 0)
		echoID := seedReparentSection(t, db, libraryID, "echo", &betaID, 3)
		movedID := seedReparentSection(t, db, libraryID, "moved", &alphaID, 0)

		if err := reparentTx(ctx, db, movedID, &betaID); err != nil {
			t.Fatalf("reparent moved under beta: %v", err)
		}
		all, err := db.ListSections(ctx, libraryID)
		if err != nil {
			t.Fatalf("list sections: %v", err)
		}
		betaChildren := reparentChildSections(all, betaID)
		if want := []int64{deltaID, echoID, movedID}; !slices.Equal(reparentSectionIDs(betaChildren), want) {
			t.Fatalf("beta children = %v, want %v", reparentSectionIDs(betaChildren), want)
		}
		if want := []int{0, 1, 2}; !slices.Equal(reparentSectionOrders(betaChildren), want) {
			t.Fatalf("renumbered orders = %v, want %v", reparentSectionOrders(betaChildren), want)
		}
	})

	t.Run("rejects cycles into own descendants", func(t *testing.T) {
		db := testMemoryDB(t)
		libraryID := seedReparentLibrary(t, db, "vue-3")

		rootID := seedReparentSection(t, db, libraryID, "root", nil, 0)
		childID := seedReparentSection(t, db, libraryID, "child", &rootID, 0)

		err := reparentTx(ctx, db, rootID, &childID)
		if err == nil || !strings.Contains(err.Error(), "own descendant") {
			t.Fatalf("reparenting a section under its own descendant = %v, want descendant error", err)
		}
	})

	t.Run("rejects cross-library parents", func(t *testing.T) {
		db := testMemoryDB(t)
		libraryA := seedReparentLibrary(t, db, "lib-a")
		libraryB := seedReparentLibrary(t, db, "lib-b")

		rootAID := seedReparentSection(t, db, libraryA, "root-a", nil, 0)
		rootBID := seedReparentSection(t, db, libraryB, "root-b", nil, 0)

		err := reparentTx(ctx, db, rootAID, &rootBID)
		if err == nil || !strings.Contains(err.Error(), "parent belongs to library") {
			t.Fatalf("cross-library re-parent = %v, want library mismatch error", err)
		}
	})

	t.Run("same parent is a no-op", func(t *testing.T) {
		db := testMemoryDB(t)
		libraryID := seedReparentLibrary(t, db, "vue-3")

		rootID := seedReparentSection(t, db, libraryID, "root", nil, 0)
		childID := seedReparentSection(t, db, libraryID, "child", &rootID, 0)

		if err := reparentTx(ctx, db, childID, &rootID); err != nil {
			t.Fatalf("reparent under the current parent must be a no-op success, got %v", err)
		}
	})

	t.Run("missing ids return ErrNotFound", func(t *testing.T) {
		db := testMemoryDB(t)
		libraryID := seedReparentLibrary(t, db, "vue-3")

		gammaID := seedReparentSection(t, db, libraryID, "gamma", nil, 0)

		if err := reparentTx(ctx, db, 999999, nil); !IsNotFound(err) {
			t.Fatalf("reparent missing section = %v, want ErrNotFound", err)
		}
		if err := reparentTx(ctx, db, gammaID, int64Ptr(999999)); !IsNotFound(err) {
			t.Fatalf("reparent under missing parent = %v, want ErrNotFound", err)
		}
	})
}

// testMemoryDB is the memory-database fixture for this file; testutil cannot
// be imported (it already imports this package), so the two-step open/migrate
// runs here.
func testMemoryDB(t *testing.T) *DB {
	t.Helper()
	db, err := OpenMemory()
	if err != nil {
		t.Fatalf("open in-memory database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := RunMigrations(db); err != nil {
		t.Fatalf("migrate in-memory database: %v", err)
	}
	return db
}

// assertReparentFTSSync asserts the FTS row still mirrors the section row
// after a reparent; the transaction must not desynchronize the index.
func assertReparentFTSSync(t *testing.T, ctx context.Context, db *DB, sectionID int64, title string) {
	t.Helper()
	var ftsTitle, ftsContent string
	scanErr := db.QueryRowContext(ctx,
		`SELECT title, content FROM sections_fts WHERE section_id = ?`, sectionID,
	).Scan(&ftsTitle, &ftsContent)
	if scanErr != nil {
		t.Fatalf("read FTS row of section %d: %v", sectionID, scanErr)
	}
	if ftsTitle != title || ftsContent != "content of "+title {
		t.Fatalf("FTS row of section %d went stale: title %q content %q", sectionID, ftsTitle, ftsContent)
	}
}

// TestReparentSectionRefusesUnreadableAncestorChain pins the fail-closed cycle
// guard: when the new parent's ancestor chain cannot be read (a dangling
// parent_id, only possible with foreign keys disabled), the move is refused
// instead of being treated as "not a descendant". The pool is capped to one
// connection so the FK-off pragma stays effective for every statement.
func TestReparentSectionRefusesUnreadableAncestorChain(t *testing.T) {
	ctx := context.Background()
	const danglingParentID = 999999

	db, err := OpenMemory()
	if err != nil {
		t.Fatalf("open in-memory database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatalf("disable foreign keys: %v", err)
	}
	if err := RunMigrations(db); err != nil {
		t.Fatalf("migrate in-memory database: %v", err)
	}

	libraryID := seedReparentLibrary(t, db, "vue-3")
	movedID := seedReparentSection(t, db, libraryID, "moved", nil, 0)

	// The parent row itself resolves, but its own parent_id points at a
	// missing section, so walking its ancestry stops with sql.ErrNoRows.
	now := time.Now().UTC().Format(TimestampFormat)
	var poisonID int64
	if err := db.QueryRowContext(ctx,
		`INSERT INTO sections (
			library_id, parent_id, title, breadcrumb, heading_level,
			content, token_estimate, sort_order, is_active, created_at, updated_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id`,
		libraryID, danglingParentID, "poison", "poison", 2,
		"poison content", 3, 0, 1, now, now,
	).Scan(&poisonID); err != nil {
		t.Fatalf("seed parent with dangling parent_id: %v", err)
	}

	err = reparentTx(ctx, db, movedID, &poisonID)
	if err == nil || !strings.Contains(err.Error(), "verify ancestry") {
		t.Fatalf("reparent under a parent with an unreadable ancestor chain = %v, want refusal error", err)
	}
	moved, err := db.GetSection(ctx, movedID)
	if err != nil {
		t.Fatalf("get moved section: %v", err)
	}
	if moved.ParentID != nil {
		t.Fatalf("moved parent = %v, want nil (the move must be refused, not applied)", moved.ParentID)
	}
}

// TestReparentSectionRefusesParentChainCycle covers the visited-set guard of
// the ancestry walk: a self-parenting row (hand-corrupted data — the foreign
// keys reject it through the normal API) makes the walk revisit the section
// it already saw. The move must be refused with a cycle error instead of
// walking the same ancestors forever, and it must not be applied.
func TestReparentSectionRefusesParentChainCycle(t *testing.T) {
	ctx := context.Background()

	db, err := OpenMemory()
	if err != nil {
		t.Fatalf("open in-memory database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)

	if _, err := db.ExecContext(ctx, `PRAGMA foreign_keys=OFF`); err != nil {
		t.Fatalf("disable foreign keys: %v", err)
	}
	if err := RunMigrations(db); err != nil {
		t.Fatalf("migrate in-memory database: %v", err)
	}

	libraryID := seedReparentLibrary(t, db, "vue-3")
	movedID := seedReparentSection(t, db, libraryID, "moved", nil, 0)

	// Seed a section whose parent_id points at itself; the row's own id is
	// only known after the insert, so the cycle is closed in a second step.
	now := time.Now().UTC().Format(TimestampFormat)
	var poisonID int64
	if err := db.QueryRowContext(ctx,
		`INSERT INTO sections (
			library_id, parent_id, title, breadcrumb, heading_level,
			content, token_estimate, sort_order, is_active, created_at, updated_at
		)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		RETURNING id`,
		libraryID, nil, "poison", "poison", 2,
		"poison content", 3, 0, 1, now, now,
	).Scan(&poisonID); err != nil {
		t.Fatalf("seed self-parenting section: %v", err)
	}
	if _, err := db.ExecContext(ctx,
		`UPDATE sections SET parent_id = ? WHERE id = ?`, poisonID, poisonID,
	); err != nil {
		t.Fatalf("corrupt parent chain into a self cycle: %v", err)
	}

	err = reparentTx(ctx, db, movedID, &poisonID)
	if err == nil || !strings.Contains(err.Error(), "parent chain cycle at section") {
		t.Fatalf("reparent under a self-parenting section = %v, want cycle refusal", err)
	}
	moved, err := db.GetSection(ctx, movedID)
	if err != nil {
		t.Fatalf("get moved section: %v", err)
	}
	if moved.ParentID != nil {
		t.Fatalf("moved parent = %v, want nil (the move must be refused, not applied)", moved.ParentID)
	}
}
