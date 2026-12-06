package storage_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

func TestSectionInsertGetRoundTrip(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	topID := testutil.SeedSection(t, db, testSection(libraryID, "Top", nil, 0))
	top, err := db.GetSection(ctx, topID)
	if err != nil {
		t.Fatalf("get seeded section: %v", err)
	}

	nested := testSection(libraryID, "Nested", &top.ID, 0)
	nested.Breadcrumb = "Top > Nested"
	nested.HeadingLevel = 3
	nestedID, err := db.InsertSection(ctx, nested)
	if err != nil {
		t.Fatalf("insert nested section: %v", err)
	}

	got, err := db.GetSection(ctx, nestedID)
	if err != nil {
		t.Fatalf("get nested section: %v", err)
	}
	if got.ID != nestedID ||
		got.LibraryID != nested.LibraryID ||
		got.ParentID == nil || *got.ParentID != top.ID ||
		got.Title != nested.Title ||
		got.Breadcrumb != nested.Breadcrumb ||
		got.HeadingLevel != nested.HeadingLevel ||
		got.Content != nested.Content ||
		got.TokenEstimate != nested.TokenEstimate ||
		got.SortOrder != nested.SortOrder ||
		got.IsActive != nested.IsActive {
		t.Fatalf("round trip mismatch:\nwant %+v\ngot  %+v", nested, *got)
	}

	explicit := testSection(libraryID, "Explicit", nil, 0)
	explicit.ID = 5000
	if gotID, insertErr := db.InsertSection(ctx, explicit); insertErr != nil || gotID != 5000 {
		t.Fatalf("insert with explicit ID: got (%d, %v), want (5000, <nil>)", gotID, insertErr)
	}
}

func TestSectionInsertFillsDefaultTimestamps(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	sec := testSection(libraryID, "Fresh", nil, 0)
	sec.CreatedAt, sec.UpdatedAt = time.Time{}, time.Time{}
	secID, err := db.InsertSection(ctx, sec)
	if err != nil {
		t.Fatalf("insert section: %v", err)
	}
	got, err := db.GetSection(ctx, secID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("zero timestamps must default to now, got created=%v updated=%v", got.CreatedAt, got.UpdatedAt)
	}
}

func TestSectionInsertRejectsBadParent(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryA := testutil.SeedLibrary(t, db, testLibrary("lib-a"))
	libraryB := testutil.SeedLibrary(t, db, testLibrary("lib-b"))

	parentID := testutil.SeedSection(t, db, testSection(libraryA, "Parent", nil, 0))

	if _, err := db.InsertSection(ctx, testSection(libraryB, "Cross", &parentID, 0)); err == nil || !strings.Contains(err.Error(), "belongs to library") {
		t.Fatalf("inserting a section whose parent lives in another library = %v, want library mismatch error", err)
	}
	remaining, err := db.ListSections(ctx, libraryB)
	if err != nil {
		t.Fatalf("list sections of library B: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("rejected insert must not persist, got %d section(s)", len(remaining))
	}

	if _, err := db.InsertSection(ctx, testSection(libraryA, "Orphan", intPtr(424242), 0)); !storage.IsNotFound(err) {
		t.Fatalf("inserting with a missing parent = %v, want ErrNotFound", err)
	}
	if _, err := db.ListSections(ctx, libraryA); err != nil {
		t.Fatalf("list sections of library A: %v", err)
	} else if remaining, listErr := db.ListSections(ctx, libraryA); listErr != nil {
		t.Fatalf("list sections of library A: %v", listErr)
	} else if len(remaining) != 1 {
		t.Fatalf("rejected inserts must not persist, got %d section(s)", len(remaining))
	}
}

func TestListSectionsOrdersBySortOrder(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	for title, order := range map[string]int{"b": 0, "a": 2, "c": 1} {
		testutil.SeedSection(t, db, testSection(libraryID, title, nil, order))
	}
	testutil.SeedSection(t, db, testSection(libraryID, "z", nil, 0))

	sections, err := db.ListSections(ctx, libraryID)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	want := []string{"b", "z", "c", "a"}
	if got := sectionTitles(sections); !slices.Equal(got, want) {
		t.Fatalf("sections = %v, want %v", got, want)
	}
	if !slices.IsSorted(sectionOrders(sections)) {
		t.Fatalf("sort_order values %v are not non-decreasing", sectionOrders(sections))
	}
}

func TestListSectionTreeOrdersParentsBeforeChildren(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	rootA := testutil.SeedSection(t, db, testSection(libraryID, "getting-started", nil, 0))
	_ = testutil.SeedSection(t, db, testSection(libraryID, "api", nil, 4))
	install := testutil.SeedSection(t, db, testSection(libraryID, "install", &rootA, 1))
	advanced := testutil.SeedSection(t, db, testSection(libraryID, "advanced", &rootA, 2))
	npm := testutil.SeedSection(t, db, testSection(libraryID, "npm", &install, 3))

	tree, err := db.ListSectionTree(ctx, libraryID)
	if err != nil {
		t.Fatalf("list section tree: %v", err)
	}
	want := []string{"getting-started", "install", "npm", "advanced", "api"}
	if got := sectionTitles(tree); !slices.Equal(got, want) {
		t.Fatalf("tree order = %v, want %v", got, want)
	}

	position := make(map[int64]int, len(tree))
	for i, sec := range tree {
		position[sec.ID] = i
	}
	for child, parent := range map[int64]int64{install: rootA, advanced: rootA, npm: install} {
		if position[child] <= position[parent] {
			t.Fatalf("section %d (position %d) must come after its parent %d (position %d)",
				child, position[child], parent, position[parent])
		}
	}
}

func TestMoveSectionReordersSiblings(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	ids := make(map[string]int64, 4)
	for i, title := range []string{"a", "b", "c", "d"} {
		ids[title] = testutil.SeedSection(t, db, testSection(libraryID, title, nil, i))
	}
	titlesOf := func() []string {
		sections, err := db.ListSections(ctx, libraryID)
		if err != nil {
			t.Fatalf("list sections: %v", err)
		}
		return sectionTitles(sections)
	}

	if err := db.MoveSection(ctx, ids["b"], storage.DirectionUp); err != nil {
		t.Fatalf("move b up: %v", err)
	}
	if got := titlesOf(); !slices.Equal(got, []string{"b", "a", "c", "d"}) {
		t.Fatalf("after moving b up: %v, want [b a c d]", got)
	}
	if err := db.MoveSection(ctx, ids["b"], storage.DirectionDown); err != nil {
		t.Fatalf("move b down: %v", err)
	}
	if got := titlesOf(); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("after moving b down: %v, want [a b c d]", got)
	}

	if err := db.MoveSection(ctx, ids["a"], storage.DirectionUp); err != nil {
		t.Fatalf("move first sibling up: %v", err)
	}
	if got := titlesOf(); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("moving the first sibling up must be a no-op, got %v", got)
	}
	if err := db.MoveSection(ctx, ids["d"], storage.DirectionDown); err != nil {
		t.Fatalf("move last sibling down: %v", err)
	}
	if got := titlesOf(); !slices.Equal(got, []string{"a", "b", "c", "d"}) {
		t.Fatalf("moving the last sibling down must be a no-op, got %v", got)
	}

	if err := db.MoveSection(ctx, ids["a"], "sideways"); err == nil || !strings.Contains(err.Error(), "invalid move direction") {
		t.Fatalf("invalid direction error = %v, want 'invalid move direction'", err)
	}
}

func TestMoveSectionNormalizesSiblingOrders(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	ids := make(map[string]int64, 3)
	for title, order := range map[string]int{"a": 5, "b": 7, "c": 9} {
		ids[title] = testutil.SeedSection(t, db, testSection(libraryID, title, nil, order))
	}

	if err := db.MoveSection(ctx, ids["b"], storage.DirectionUp); err != nil {
		t.Fatalf("move middle sibling up: %v", err)
	}
	sections, err := db.ListSections(ctx, libraryID)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	if got := sectionTitles(sections); !slices.Equal(got, []string{"b", "a", "c"}) {
		t.Fatalf("after moving b up: %v, want [b a c]", got)
	}
	if want := []int{0, 1, 2}; !slices.Equal(sectionOrders(sections), want) {
		t.Fatalf("normalized orders = %v, want %v", sectionOrders(sections), want)
	}

	if err := db.MoveSection(ctx, ids["a"], storage.DirectionDown); err != nil {
		t.Fatalf("move a down: %v", err)
	}
	sections, err = db.ListSections(ctx, libraryID)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	if got := sectionTitles(sections); !slices.Equal(got, []string{"b", "c", "a"}) {
		t.Fatalf("after moving a down: %v, want [b c a]", got)
	}
	for _, sec := range sections {
		if !sec.UpdatedAt.After(seedTime) {
			t.Fatalf("section %q must have refreshed updated_at, got %v", sec.Title, sec.UpdatedAt)
		}
	}
}

func TestReparentSection(t *testing.T) {
	ctx := context.Background()

	t.Run("moves under another parent and appends as last child", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

		alphaID := testutil.SeedSection(t, db, testSection(libraryID, "alpha", nil, 0))
		betaID := testutil.SeedSection(t, db, testSection(libraryID, "beta", nil, 1))
		deltaID := testutil.SeedSection(t, db, testSection(libraryID, "delta", &betaID, 0))
		gammaID := testutil.SeedSection(t, db, testSection(libraryID, "gamma", &alphaID, 0))

		if err := db.ReparentSection(ctx, gammaID, &betaID); err != nil {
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
		if want := []int64{deltaID, gammaID}; !slices.Equal(sectionIDs(sectionsWithParent(all, betaID)), want) {
			t.Fatalf("beta children = %v, want %v", sectionIDs(sectionsWithParent(all, betaID)), want)
		}
		testutil.AssertFTSSync(t, db, gammaID)
	})

	t.Run("reparents back to root", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

		rootID := testutil.SeedSection(t, db, testSection(libraryID, "root", nil, 0))
		childID := testutil.SeedSection(t, db, testSection(libraryID, "child", &rootID, 0))

		if err := db.ReparentSection(ctx, childID, nil); err != nil {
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
		db := testutil.NewMemoryDB(t)
		libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

		alphaID := testutil.SeedSection(t, db, testSection(libraryID, "alpha", nil, 0))
		betaID := testutil.SeedSection(t, db, testSection(libraryID, "beta", nil, 1))
		deltaID := testutil.SeedSection(t, db, testSection(libraryID, "delta", &betaID, 0))
		echoID := testutil.SeedSection(t, db, testSection(libraryID, "echo", &betaID, 3))
		movedID := testutil.SeedSection(t, db, testSection(libraryID, "moved", &alphaID, 0))

		if err := db.ReparentSection(ctx, movedID, &betaID); err != nil {
			t.Fatalf("reparent moved under beta: %v", err)
		}
		all, err := db.ListSections(ctx, libraryID)
		if err != nil {
			t.Fatalf("list sections: %v", err)
		}
		betaChildren := sectionsWithParent(all, betaID)
		if want := []int64{deltaID, echoID, movedID}; !slices.Equal(sectionIDs(betaChildren), want) {
			t.Fatalf("beta children = %v, want %v", sectionIDs(betaChildren), want)
		}
		if want := []int{0, 1, 2}; !slices.Equal(sectionOrders(betaChildren), want) {
			t.Fatalf("renumbered orders = %v, want %v", sectionOrders(betaChildren), want)
		}
	})

	t.Run("rejects cycles into own descendants", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

		rootID := testutil.SeedSection(t, db, testSection(libraryID, "root", nil, 0))
		childID := testutil.SeedSection(t, db, testSection(libraryID, "child", &rootID, 0))

		err := db.ReparentSection(ctx, rootID, &childID)
		if err == nil || !strings.Contains(err.Error(), "own descendant") {
			t.Fatalf("reparenting a section under its own descendant = %v, want descendant error", err)
		}
	})

	t.Run("rejects cross-library parents", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		libraryA := testutil.SeedLibrary(t, db, testLibrary("lib-a"))
		libraryB := testutil.SeedLibrary(t, db, testLibrary("lib-b"))

		rootAID := testutil.SeedSection(t, db, testSection(libraryA, "root-a", nil, 0))
		rootBID := testutil.SeedSection(t, db, testSection(libraryB, "root-b", nil, 0))

		err := db.ReparentSection(ctx, rootAID, &rootBID)
		if err == nil || !strings.Contains(err.Error(), "parent belongs to library") {
			t.Fatalf("cross-library re-parent = %v, want library mismatch error", err)
		}
	})

	t.Run("same parent is a no-op", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

		rootID := testutil.SeedSection(t, db, testSection(libraryID, "root", nil, 0))
		childID := testutil.SeedSection(t, db, testSection(libraryID, "child", &rootID, 0))

		if err := db.ReparentSection(ctx, childID, &rootID); err != nil {
			t.Fatalf("reparent under the current parent must be a no-op success, got %v", err)
		}
	})

	t.Run("missing ids return ErrNotFound", func(t *testing.T) {
		db := testutil.NewMemoryDB(t)
		libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

		gammaID := testutil.SeedSection(t, db, testSection(libraryID, "gamma", nil, 0))

		if err := db.ReparentSection(ctx, 999999, nil); !storage.IsNotFound(err) {
			t.Fatalf("reparent missing section = %v, want ErrNotFound", err)
		}
		if err := db.ReparentSection(ctx, gammaID, intPtr(999999)); !storage.IsNotFound(err) {
			t.Fatalf("reparent under missing parent = %v, want ErrNotFound", err)
		}
	})
}

func TestDeleteSectionCascadesChildren(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	siblingID := testutil.SeedSection(t, db, testSection(libraryID, "sibling", nil, 1))
	parentID := testutil.SeedSection(t, db, testSection(libraryID, "parent", nil, 0))
	childID := testutil.SeedSection(t, db, testSection(libraryID, "child", &parentID, 0))
	grandchildID := testutil.SeedSection(t, db, testSection(libraryID, "grandchild", &childID, 0))

	if err := db.DeleteSection(ctx, parentID); err != nil {
		t.Fatalf("delete parent section: %v", err)
	}
	for _, id := range []int64{parentID, childID, grandchildID} {
		if _, err := db.GetSection(ctx, id); !storage.IsNotFound(err) {
			t.Fatalf("descendant section %d should be gone after %d was deleted, got error: %v", id, parentID, err)
		}
	}
	remaining, err := db.ListSections(ctx, libraryID)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	if !slices.Equal(sectionIDs(remaining), []int64{siblingID}) {
		t.Fatalf("unrelated sibling must survive, got %v", sectionIDs(remaining))
	}
}

func TestUpdateSectionRecalculatesTokenEstimate(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	sectionID := testutil.SeedSection(t, db, testSection(libraryID, "doc", nil, 0))

	newContent := "much longer content that should produce a bigger token estimate"
	if err := db.UpdateSection(ctx, sectionID, storage.SectionUpdate{Content: &newContent}); err != nil {
		t.Fatalf("update section content: %v", err)
	}
	got, err := db.GetSection(ctx, sectionID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	if got.Content != newContent {
		t.Fatalf("content = %q, want %q", got.Content, newContent)
	}
	if got.TokenEstimate != len(newContent)/4 {
		t.Fatalf("token_estimate = %d, want %d", got.TokenEstimate, len(newContent)/4)
	}
	if !got.UpdatedAt.After(seedTime) {
		t.Fatalf("updated_at = %v, want after %v", got.UpdatedAt, seedTime)
	}

	if err := db.UpdateSection(ctx, sectionID, storage.SectionUpdate{Title: strPtr("renamed")}); err != nil {
		t.Fatalf("update section title: %v", err)
	}
	got, err = db.GetSection(ctx, sectionID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	if got.Content != newContent || got.TokenEstimate != len(newContent)/4 {
		t.Fatalf("title-only update must leave content and token_estimate untouched, got %+v", *got)
	}
}

func TestSetSectionActivePersistsAndRefreshesTimestamp(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))

	sectionID := testutil.SeedSection(t, db, testSection(libraryID, "doc", nil, 0))

	if err := db.SetSectionActive(ctx, sectionID, false); err != nil {
		t.Fatalf("deactivate section: %v", err)
	}
	got, err := db.GetSection(ctx, sectionID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	if got.IsActive {
		t.Fatal("section must be inactive after SetSectionActive(false)")
	}
	if !got.UpdatedAt.After(seedTime) {
		t.Fatalf("updated_at = %v, want after %v", got.UpdatedAt, seedTime)
	}

	if err := db.SetSectionActive(ctx, sectionID, true); err != nil {
		t.Fatalf("reactivate section: %v", err)
	}
	got, err = db.GetSection(ctx, sectionID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	if !got.IsActive {
		t.Fatal("section must be active again after SetSectionActive(true)")
	}
}

func TestSectionOperationsOnMissingIDReturnNotFound(t *testing.T) {
	db := testutil.NewMemoryDB(t)
	ctx := context.Background()
	libraryID := testutil.SeedLibrary(t, db, testLibrary("vue-3"))
	sectionID := testutil.SeedSection(t, db, testSection(libraryID, "doc", nil, 0))

	const missingID = int64(999999)
	if _, err := db.GetSection(ctx, missingID); !storage.IsNotFound(err) {
		t.Fatalf("GetSection(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.UpdateSection(ctx, missingID, storage.SectionUpdate{Title: strPtr("x")}); !storage.IsNotFound(err) {
		t.Fatalf("UpdateSection(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.SetSectionActive(ctx, missingID, true); !storage.IsNotFound(err) {
		t.Fatalf("SetSectionActive(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.MoveSection(ctx, missingID, storage.DirectionUp); !storage.IsNotFound(err) {
		t.Fatalf("MoveSection(missing) error = %v, want ErrNotFound", err)
	}
	if err := db.DeleteSection(ctx, missingID); !storage.IsNotFound(err) {
		t.Fatalf("DeleteSection(missing) error = %v, want ErrNotFound", err)
	}
	if _, err := db.GetSection(ctx, sectionID); err != nil {
		t.Fatalf("existing section must be unaffected: %v", err)
	}
}
