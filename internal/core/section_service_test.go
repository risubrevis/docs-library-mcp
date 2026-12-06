package core

import (
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

func newSectionService(t *testing.T) (*SectionService, *LibraryService, *storage.DB) {
	t.Helper()
	db := testutil.NewMemoryDB(t)
	return NewSectionService(db), NewLibraryService(db), db
}

func createServiceLibrary(t *testing.T, service *LibraryService, id string) string {
	t.Helper()
	name := id
	library, err := service.CreateWithID(serviceCtx, id, LibraryInput{Name: strPtr(name)})
	if err != nil {
		t.Fatalf("create library %q: %v", id, err)
	}
	return library.ID
}

func createSection(t *testing.T, service *SectionService, input SectionInput) *Section {
	t.Helper()
	section, err := service.Create(serviceCtx, input)
	if err != nil {
		t.Fatalf("create section %q: %v", input.Title, err)
	}
	return section
}

func sectionIDsOf(nodes []*SectionNode) []int64 {
	ids := make([]int64, len(nodes))
	for i, node := range nodes {
		ids[i] = node.Section.ID
	}
	return ids
}

func TestCreateTopLevelSection(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	created := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Getting Started",
		HeadingLevel: 1,
		Content:      "hello",
	})
	if created.Breadcrumb != "Getting Started" {
		t.Fatalf("breadcrumb = %q, want the title alone", created.Breadcrumb)
	}
	if created.HeadingLevel != 1 {
		t.Fatalf("heading level = %d, want 1", created.HeadingLevel)
	}
	if created.ParentID != nil {
		t.Fatalf("parent = %v, want nil", created.ParentID)
	}
	if !created.IsActive {
		t.Error("created section should default to active")
	}
	if created.TokenEstimate != len("hello")/4 {
		t.Fatalf("token estimate = %d, want %d", created.TokenEstimate, len("hello")/4)
	}
	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Error("created section should carry non-zero timestamps")
	}

	second := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Setup",
		HeadingLevel: 1,
	})
	if second.SortOrder != 1 {
		t.Fatalf("second top-level section sort_order = %d, want 1 (appended after existing roots)", second.SortOrder)
	}
}

func TestCreateChildDerivesFromParent(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	reactivity := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Reactivity",
		HeadingLevel: 1,
	})
	watchers := createSection(t, sections, SectionInput{
		LibraryID: libraryID,
		ParentID:  idPtr(reactivity.ID),
		Title:     "Watchers",
	})
	if watchers.HeadingLevel != 2 {
		t.Fatalf("derived heading level = %d, want parent+1 = 2", watchers.HeadingLevel)
	}
	if watchers.Breadcrumb != "Reactivity > Watchers" {
		t.Fatalf("breadcrumb = %q, want %q", watchers.Breadcrumb, "Reactivity > Watchers")
	}

	watchEffect := createSection(t, sections, SectionInput{
		LibraryID: libraryID,
		ParentID:  idPtr(watchers.ID),
		Title:     "watchEffect",
	})
	if watchEffect.HeadingLevel != 3 || watchEffect.Breadcrumb != "Reactivity > Watchers > watchEffect" {
		t.Fatalf("grandchild = (level %d, %q), want (3, %q)",
			watchEffect.HeadingLevel, watchEffect.Breadcrumb, "Reactivity > Watchers > watchEffect")
	}

	explicit := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		ParentID:     idPtr(reactivity.ID),
		Title:        "Deep Dive",
		HeadingLevel: 5,
	})
	if explicit.HeadingLevel != 5 {
		t.Fatalf("explicit heading level = %d, want 5", explicit.HeadingLevel)
	}
	if explicit.Breadcrumb != "Reactivity > Deep Dive" {
		t.Fatalf("breadcrumb = %q, want %q", explicit.Breadcrumb, "Reactivity > Deep Dive")
	}
}

func TestCreateSectionValidation(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	for _, level := range []int{0, 7, -1} {
		if _, err := sections.Create(serviceCtx, SectionInput{
			LibraryID:    libraryID,
			Title:        "Bad Level",
			HeadingLevel: level,
		}); !IsValidation(err) {
			t.Fatalf("top-level heading level %d: want validation error, got %v", level, err)
		}
	}
	if _, err := sections.Create(serviceCtx, SectionInput{
		LibraryID: libraryID,
		Title:     "",
	}); !IsValidation(err) {
		t.Fatalf("empty title: want validation error, got %v", err)
	}

	six := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Level Six",
		HeadingLevel: 6,
	})
	if _, err := sections.Create(serviceCtx, SectionInput{
		LibraryID: libraryID,
		ParentID:  idPtr(six.ID),
		Title:     "derived-too-deep",
	}); !IsValidation(err) {
		t.Fatalf("derived level 7: want validation error, got %v", err)
	}
	if _, err := sections.Create(serviceCtx, SectionInput{
		LibraryID:    libraryID,
		ParentID:     idPtr(six.ID),
		Title:        "explicit-too-deep",
		HeadingLevel: 7,
	}); !IsValidation(err) {
		t.Fatalf("explicit level 7 under parent: want validation error, got %v", err)
	}

	if _, err := sections.Create(serviceCtx, SectionInput{
		LibraryID: "ghost",
		Title:     "Orphaned",
	}); !IsNotFound(err) {
		t.Fatalf("unknown library: want not-found error, got %v", err)
	}
	_, err := sections.Create(serviceCtx, SectionInput{
		LibraryID: libraryID,
		ParentID:  idPtr(999),
		Title:     "Missing Parent",
	})
	requireDomainError(t, err, KindNotFound, "parent section", "999")
}

func TestCreateRejectsCrossLibraryParent(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	otherID := createServiceLibrary(t, libraries, "other")
	foreign := createSection(t, sections, SectionInput{
		LibraryID:    otherID,
		Title:        "Foreign",
		HeadingLevel: 1,
	})

	_, err := sections.Create(serviceCtx, SectionInput{
		LibraryID: libraryID,
		ParentID:  idPtr(foreign.ID),
		Title:     "Adopted",
	})
	requireDomainError(t, err, KindValidation, "section", "")
}

func TestGetSection(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	created := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Docs",
		HeadingLevel: 2,
		Content:      "body text",
	})

	got, err := sections.Get(serviceCtx, created.ID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	if got.Title != "Docs" || got.HeadingLevel != 2 || got.Content != "body text" || got.LibraryID != libraryID {
		t.Fatalf("section fields drifted: %#v", got)
	}
}

func TestGetMissingSection(t *testing.T) {
	sections, _, _ := newSectionService(t)

	_, err := sections.Get(serviceCtx, 999)
	requireDomainError(t, err, KindNotFound, "section", "999")
}

func TestListOrderedBySortOrder(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	// Insert out of order on purpose; List must still sort by sort_order.
	testutil.SeedSection(t, db, storage.Section{
		LibraryID: libraryID, Title: "Third", Breadcrumb: "Third",
		HeadingLevel: 1, Content: "c", IsActive: true, SortOrder: 2,
	})
	testutil.SeedSection(t, db, storage.Section{
		LibraryID: libraryID, Title: "First", Breadcrumb: "First",
		HeadingLevel: 1, Content: "a", IsActive: true, SortOrder: 0,
	})
	testutil.SeedSection(t, db, storage.Section{
		LibraryID: libraryID, Title: "Second", Breadcrumb: "Second",
		HeadingLevel: 1, Content: "b", IsActive: true, SortOrder: 1,
	})

	listed, err := sections.List(serviceCtx, libraryID)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	want := []string{"First", "Second", "Third"}
	if len(listed) != len(want) {
		t.Fatalf("listed %d sections, want %d", len(listed), len(want))
	}
	for i, section := range listed {
		if section.Title != want[i] {
			t.Fatalf("position %d lists %q, want %q", i, section.Title, want[i])
		}
	}

	if _, err := sections.List(serviceCtx, "ghost"); !IsNotFound(err) {
		t.Fatalf("unknown library: want not-found error, got %v", err)
	}
}

func TestTreeNestsHierarchy(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	beta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Beta"})
	gamma := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Gamma"})
	delta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(beta.ID), Title: "Delta"})

	nodes, err := sections.Tree(serviceCtx, libraryID)
	if err != nil {
		t.Fatalf("build tree: %v", err)
	}
	if len(nodes) != 1 {
		t.Fatalf("roots = %v, want only Alpha", sectionIDsOf(nodes))
	}
	root := nodes[0]
	if root.Section.ID != alpha.ID || root.Section.Title != "Alpha" {
		t.Fatalf("root = (%d, %q), want Alpha", root.Section.ID, root.Section.Title)
	}
	children := sectionIDsOf(root.Children)
	if len(children) != 2 || children[0] != beta.ID || children[1] != gamma.ID {
		t.Fatalf("Alpha children = %v, want [Beta Gamma]", children)
	}
	if len(root.Children[0].Children) != 1 || root.Children[0].Children[0].Section.ID != delta.ID {
		t.Fatalf("Beta children = %v, want [Delta]", sectionIDsOf(root.Children[0].Children))
	}
	if len(root.Children[1].Children) != 0 {
		t.Fatal("Gamma should have no children")
	}

	if _, err := sections.Tree(serviceCtx, "ghost"); !IsNotFound(err) {
		t.Fatalf("unknown library: want not-found error, got %v", err)
	}
}

func TestUpdateRecalculatesTokenEstimate(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	section := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Doc",
		HeadingLevel: 1,
		Content:      "12345678",
	})
	if section.TokenEstimate != 2 {
		t.Fatalf("initial token estimate = %d, want 2", section.TokenEstimate)
	}

	longerContent := strings.Repeat("x", 16)
	updated, err := sections.Update(serviceCtx, section.ID, SectionUpdateInput{Content: strPtr(longerContent)})
	if err != nil {
		t.Fatalf("update content: %v", err)
	}
	if updated.TokenEstimate != 4 {
		t.Fatalf("token estimate = %d, want 4", updated.TokenEstimate)
	}
	if updated.Title != "Doc" || updated.Breadcrumb != "Doc" {
		t.Fatalf("title-only-nil update drifted title/breadcrumb: %q %q", updated.Title, updated.Breadcrumb)
	}

	before, err := sections.Get(serviceCtx, section.ID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	// A no-op update neither writes nor refreshes updated_at.
	noOp, err := sections.Update(serviceCtx, section.ID, SectionUpdateInput{})
	if err != nil {
		t.Fatalf("no-op update: %v", err)
	}
	if !noOp.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("no-op update refreshed updated_at: %v != %v", noOp.UpdatedAt, before.UpdatedAt)
	}
}

func TestUpdateTitleRewritesSubtreeBreadcrumbs(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	beta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Beta"})
	gamma := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(beta.ID), Title: "Gamma"})
	epsilon := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Epsilon", HeadingLevel: 1})

	renamed, err := sections.Update(serviceCtx, alpha.ID, SectionUpdateInput{Title: strPtr("Alphabet")})
	if err != nil {
		t.Fatalf("update title: %v", err)
	}
	if renamed.Breadcrumb != "Alphabet" || renamed.Title != "Alphabet" {
		t.Fatalf("renamed section = (%q, %q), want title and breadcrumb %q", renamed.Title, renamed.Breadcrumb, "Alphabet")
	}
	assertBreadcrumb(t, sections, beta.ID, "Alphabet > Beta")
	assertBreadcrumb(t, sections, gamma.ID, "Alphabet > Beta > Gamma")
	assertBreadcrumb(t, sections, epsilon.ID, "Epsilon")
	testutil.AssertFTSSync(t, db, beta.ID)

	// A mid-tree rename only touches its own subtree.
	if _, err := sections.Update(serviceCtx, beta.ID, SectionUpdateInput{Title: strPtr("Watchers")}); err != nil {
		t.Fatalf("update child title: %v", err)
	}
	assertBreadcrumb(t, sections, beta.ID, "Alphabet > Watchers")
	assertBreadcrumb(t, sections, gamma.ID, "Alphabet > Watchers > Gamma")
	assertBreadcrumb(t, sections, alpha.ID, "Alphabet")
	assertBreadcrumb(t, sections, epsilon.ID, "Epsilon")

	if _, err := sections.Update(serviceCtx, alpha.ID, SectionUpdateInput{Title: strPtr("")}); !IsValidation(err) {
		t.Fatalf("empty title: want validation error, got %v", err)
	}
	if _, err := sections.Update(serviceCtx, 999, SectionUpdateInput{Title: strPtr("x")}); !IsNotFound(err) {
		t.Fatalf("unknown section: want not-found error, got %v", err)
	}
}

func assertBreadcrumb(t *testing.T, sections *SectionService, id int64, want string) {
	t.Helper()
	section, err := sections.Get(serviceCtx, id)
	if err != nil {
		t.Fatalf("get section %d: %v", id, err)
	}
	if section.Breadcrumb != want {
		t.Fatalf("breadcrumb of section %d = %q, want %q", id, section.Breadcrumb, want)
	}
}

func TestMoveUpAndMoveDownReorderSiblings(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	beta := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Beta", HeadingLevel: 1})
	gamma := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Gamma", HeadingLevel: 1})

	// The flat list interleaves sibling groups by global sort_order, so
	// sibling reordering is asserted against the root group only.
	rootTitles := func() []string {
		listed, err := sections.List(serviceCtx, libraryID)
		if err != nil {
			t.Fatalf("list sections: %v", err)
		}
		names := make([]string, 0, len(listed))
		for _, section := range listed {
			if section.ParentID == nil {
				names = append(names, section.Title)
			}
		}
		return names
	}
	assertRoots := func(want ...string) {
		t.Helper()
		if got := rootTitles(); strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("root order = %v, want %v", got, want)
		}
	}

	assertRoots("Alpha", "Beta", "Gamma")

	if _, err := sections.MoveDown(serviceCtx, alpha.ID); err != nil {
		t.Fatalf("move down: %v", err)
	}
	assertRoots("Beta", "Alpha", "Gamma")

	if _, err := sections.MoveUp(serviceCtx, gamma.ID); err != nil {
		t.Fatalf("move up: %v", err)
	}
	assertRoots("Beta", "Gamma", "Alpha")

	if _, err := sections.MoveUp(serviceCtx, beta.ID); err != nil {
		t.Fatalf("move up at the top: %v", err)
	}
	if _, err := sections.MoveDown(serviceCtx, alpha.ID); err != nil {
		t.Fatalf("move down at the bottom: %v", err)
	}
	assertRoots("Beta", "Gamma", "Alpha")

	// Moves among an empty sibling group are no-ops, not errors.
	onlyChild := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(gamma.ID), Title: "Only"})
	before, err := sections.Get(serviceCtx, onlyChild.ID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	moved, err := sections.MoveUp(serviceCtx, onlyChild.ID)
	if err != nil {
		t.Fatalf("move only child: %v", err)
	}
	if moved.SortOrder != before.SortOrder || !moved.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("moving a lone child changed the section: %#v (was %#v)", moved, before)
	}

	if _, err := sections.MoveUp(serviceCtx, 999); !IsNotFound(err) {
		t.Fatalf("move up unknown: want not-found error, got %v", err)
	}
	if _, err := sections.MoveDown(serviceCtx, 999); !IsNotFound(err) {
		t.Fatalf("move down unknown: want not-found error, got %v", err)
	}
}

func TestReparentRewritesSubtreeBreadcrumbs(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	beta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Beta"})
	gamma := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(beta.ID), Title: "Gamma"})
	delta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(gamma.ID), Title: "Delta"})
	standalone := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Standalone", HeadingLevel: 1})

	if _, err := sections.Reparent(serviceCtx, beta.ID, idPtr(gamma.ID)); !IsValidation(err) {
		t.Fatalf("reparent under own descendant: want validation error, got %v", err)
	}
	if _, err := sections.Reparent(serviceCtx, beta.ID, idPtr(beta.ID)); !IsValidation(err) {
		t.Fatalf("reparent under itself: want validation error, got %v", err)
	}

	moved, err := sections.Reparent(serviceCtx, beta.ID, idPtr(standalone.ID))
	if err != nil {
		t.Fatalf("reparent: %v", err)
	}
	if moved.ParentID == nil || *moved.ParentID != standalone.ID {
		t.Fatalf("parent = %v, want %d", moved.ParentID, standalone.ID)
	}
	assertBreadcrumb(t, sections, beta.ID, "Standalone > Beta")
	assertBreadcrumb(t, sections, gamma.ID, "Standalone > Beta > Gamma")
	assertBreadcrumb(t, sections, delta.ID, "Standalone > Beta > Gamma > Delta")
	assertBreadcrumb(t, sections, alpha.ID, "Alpha")

	nodes, err := sections.Tree(serviceCtx, libraryID)
	if err != nil {
		t.Fatalf("build tree: %v", err)
	}
	if len(nodes) != 2 || nodes[0].Section.ID != alpha.ID || nodes[1].Section.ID != standalone.ID {
		t.Fatalf("roots = %v, want [Alpha Standalone]", sectionIDsOf(nodes))
	}
	if len(nodes[1].Children) != 1 || nodes[1].Children[0].Section.ID != beta.ID {
		t.Fatalf("Standalone children = %v, want [Beta]", sectionIDsOf(nodes[1].Children))
	}

	// Promoting to a root rewrites only the promoted subtree.
	if _, err := sections.Reparent(serviceCtx, gamma.ID, nil); err != nil {
		t.Fatalf("promote to root: %v", err)
	}
	assertBreadcrumb(t, sections, gamma.ID, "Gamma")
	assertBreadcrumb(t, sections, delta.ID, "Gamma > Delta")
	assertBreadcrumb(t, sections, beta.ID, "Standalone > Beta")

	before, err := sections.Get(serviceCtx, gamma.ID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	unchanged, err := sections.Reparent(serviceCtx, gamma.ID, nil)
	if err != nil {
		t.Fatalf("reparent to same parent: %v", err)
	}
	if !unchanged.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("same-parent reparent refreshed updated_at: %v != %v", unchanged.UpdatedAt, before.UpdatedAt)
	}

	otherID := createServiceLibrary(t, libraries, "other")
	foreign := createSection(t, sections, SectionInput{LibraryID: otherID, Title: "Foreign", HeadingLevel: 1})
	if _, err := sections.Reparent(serviceCtx, gamma.ID, idPtr(foreign.ID)); !IsValidation(err) {
		t.Fatalf("cross-library reparent: want validation error, got %v", err)
	}

	if _, err := sections.Reparent(serviceCtx, 999, nil); !IsNotFound(err) {
		t.Fatalf("unknown section: want not-found error, got %v", err)
	}
	_, reparentErr := sections.Reparent(serviceCtx, gamma.ID, idPtr(999))
	requireDomainError(t, reparentErr, KindNotFound, "parent section", "999")
}

func TestEnableDisableSection(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	section := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Docs", HeadingLevel: 1})

	disabled, err := sections.Disable(serviceCtx, section.ID)
	if err != nil {
		t.Fatalf("disable section: %v", err)
	}
	if disabled.IsActive {
		t.Fatal("section should be inactive after disable")
	}
	got, err := sections.Get(serviceCtx, section.ID)
	if err != nil {
		t.Fatalf("get section: %v", err)
	}
	if got.IsActive {
		t.Fatal("disable should persist")
	}

	enabled, err := sections.Enable(serviceCtx, section.ID)
	if err != nil {
		t.Fatalf("enable section: %v", err)
	}
	if !enabled.IsActive {
		t.Fatal("section should be active again after enable")
	}

	if _, err := sections.Disable(serviceCtx, 999); !IsNotFound(err) {
		t.Fatalf("disable unknown: want not-found error, got %v", err)
	}
}

func TestDeleteSectionCascades(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	beta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Beta"})
	gamma := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(beta.ID), Title: "Gamma"})

	if err := sections.Delete(serviceCtx, alpha.ID); err != nil {
		t.Fatalf("delete section: %v", err)
	}
	for _, id := range []int64{alpha.ID, beta.ID, gamma.ID} {
		if _, err := sections.Get(serviceCtx, id); !IsNotFound(err) {
			t.Fatalf("section %d still retrievable after cascade delete: %v", id, err)
		}
	}
	testutil.AssertFTSSync(t, db, gamma.ID)

	if err := sections.Delete(serviceCtx, 999); !IsNotFound(err) {
		t.Fatalf("unknown section: want not-found error, got %v", err)
	}
}
