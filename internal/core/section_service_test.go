package core

import (
	"database/sql"
	"fmt"
	"strings"
	"sync"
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

func TestJoinBreadcrumbGolden(t *testing.T) {
	tests := []struct {
		name   string
		parent string
		title  string
		want   string
	}{
		{"joins with the shared separator", "Reactivity", "Watchers", "Reactivity > Watchers"},
		{"empty parent returns the title alone", "", "Getting Started", "Getting Started"},
		{"empty title keeps the trailing separator", "Getting Started", "", "Getting Started > "},
		{"multi-byte parent and title", "Руководство", "Установка", "Руководство > Установка"},
		{"multi-byte emoji title", "Docs", "Release 🚀", "Docs > Release 🚀"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := joinBreadcrumb(tt.parent, tt.title); got != tt.want {
				t.Fatalf("joinBreadcrumb(%q, %q) = %q, want %q", tt.parent, tt.title, got, tt.want)
			}
		})
	}
}

func TestCreateSortOrderAfterSiblingDeletion(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "First", HeadingLevel: 1})
	second := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Second", HeadingLevel: 1})
	third := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Third", HeadingLevel: 1})

	if err := sections.Delete(serviceCtx, second.ID); err != nil {
		t.Fatalf("delete section: %v", err)
	}
	replacement := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Replacement", HeadingLevel: 1})
	if replacement.SortOrder != third.SortOrder+1 {
		t.Fatalf("replacement sort_order = %d, want highest remaining (gap left by deletion) + 1 = %d",
			replacement.SortOrder, third.SortOrder+1)
	}
}

func TestConcurrentCreatesAssignUniqueSiblingSortOrders(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	parent := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Parent", HeadingLevel: 1})

	const roots = 8
	const children = 6
	// The serially created parent is an extra member of the root group.
	creates := roots + children + 1
	errCh := make(chan error, creates)
	var wg sync.WaitGroup
	for i := 0; i < roots; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			_, err := sections.Create(serviceCtx, SectionInput{
				LibraryID:    libraryID,
				Title:        fmt.Sprintf("Root %d", slot),
				HeadingLevel: 1,
			})
			errCh <- err
		}(i)
	}
	for i := 0; i < children; i++ {
		wg.Add(1)
		go func(slot int) {
			defer wg.Done()
			_, err := sections.Create(serviceCtx, SectionInput{
				LibraryID:    libraryID,
				ParentID:     idPtr(parent.ID),
				Title:        fmt.Sprintf("Child %d", slot),
				HeadingLevel: 2,
			})
			errCh <- err
		}(i)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatalf("concurrent create: %v", err)
		}
	}

	listed, err := sections.List(serviceCtx, libraryID)
	if err != nil {
		t.Fatalf("list sections: %v", err)
	}
	if len(listed) != creates {
		t.Fatalf("listed %d sections, want %d", len(listed), creates)
	}

	// Roots and children each form a sibling group: every group must come out
	// with unique sort_orders in a plain 0..n-1 sequence.
	ordersByGroup := func(parentID *int64) []int {
		var orders []int
		for _, section := range listed {
			if storage.SameParentID(section.ParentID, parentID) {
				orders = append(orders, section.SortOrder)
			}
		}
		return orders
	}
	assertUniqueSequence := func(name string, parentID *int64, size int) {
		t.Helper()
		orders := ordersByGroup(parentID)
		if len(orders) != size {
			t.Fatalf("%s group holds %d sections, want %d", name, len(orders), size)
		}
		seen := make(map[int]bool, size)
		for _, order := range orders {
			if seen[order] {
				t.Fatalf("%s group: duplicate sort_order %d (probe must run inside the insert transaction)", name, order)
			}
			seen[order] = true
		}
		for order := 0; order < size; order++ {
			if !seen[order] {
				t.Fatalf("%s group: sort_order %d missing, orders = %v", name, order, orders)
			}
		}
	}
	assertUniqueSequence("root", nil, roots+1)
	assertUniqueSequence("child", idPtr(parent.ID), children)
}

// sectionSnapshot is the row projection asserted equal across a failed
// multi-step write: a rolled-back transaction must change none of it.
// The timestamps come out of ListSections too, so equality checking those
// fields separately is unnecessary.
type sectionSnapshot struct {
	id         int64
	parentID   *int64
	title      string
	breadcrumb string
	sortOrder  int
	isActive   bool
}

func snapshotSections(t *testing.T, db *storage.DB, libraryID string) []sectionSnapshot {
	t.Helper()
	records, err := db.ListSections(serviceCtx, libraryID)
	if err != nil {
		t.Fatalf("list sections for snapshot: %v", err)
	}
	snapshots := make([]sectionSnapshot, 0, len(records))
	for _, record := range records {
		snapshots = append(snapshots, sectionSnapshot{
			id:         record.ID,
			parentID:   record.ParentID,
			title:      record.Title,
			breadcrumb: record.Breadcrumb,
			sortOrder:  record.SortOrder,
			isActive:   record.IsActive,
		})
	}
	return snapshots
}

func assertSnapshotUnchanged(t *testing.T, before, after []sectionSnapshot) {
	t.Helper()
	if len(before) != len(after) {
		t.Fatalf("snapshot size changed: %d rows before, %d rows after", len(before), len(after))
	}
	for i := range before {
		b, a := &before[i], &after[i]
		if b.id != a.id || !storage.SameParentID(b.parentID, a.parentID) || b.title != a.title ||
			b.breadcrumb != a.breadcrumb || b.sortOrder != a.sortOrder || b.isActive != a.isActive {
			t.Fatalf("row %d changed despite the mid-rewrite failure: before %+v, after %+v", i, *b, *a)
		}
	}
}

// blockSectionUpdates installs a BEFORE UPDATE trigger that aborts exactly
// the update of the given section, giving the breadcrumb rewrites a failure
// point that only fires after the triggering change already landed inside
// the same transaction.
func blockSectionUpdates(t *testing.T, db *storage.DB, targetID int64) {
	t.Helper()
	triggerSQL := fmt.Sprintf(
		`CREATE TRIGGER core_block_rewrite BEFORE UPDATE ON sections
		WHEN new.id = %d
		BEGIN
			SELECT RAISE(ABORT, 'injected mid-rewrite failure');
		END`, targetID)
	if err := db.WriteTx(serviceCtx, func(tx *sql.Tx) error {
		_, err := tx.Exec(triggerSQL)
		return err
	}); err != nil {
		t.Fatalf("create blocking trigger on section %d: %v", targetID, err)
	}
}

func TestUpdateFailureMidRewriteLeavesTreeIntact(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	beta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Beta"})
	gamma := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(beta.ID), Title: "Gamma"})

	// The abort fires at the grandchild, after the renamed root and the child
	// breadcrumb already updated inside the same transaction: only a rollback
	// can keep the tree consistent.
	blockSectionUpdates(t, db, gamma.ID)
	before := snapshotSections(t, db, libraryID)

	if _, err := sections.Update(serviceCtx, alpha.ID, SectionUpdateInput{Title: strPtr("Alphabet")}); err == nil {
		t.Fatal("update with injected mid-rewrite failure: want error, got nil")
	}
	assertSnapshotUnchanged(t, before, snapshotSections(t, db, libraryID))
}

func TestReparentFailureMidWriteLeavesTreeIntact(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	beta := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Beta"})
	gamma := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(beta.ID), Title: "Gamma"})
	standalone := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Standalone", HeadingLevel: 1})

	blockSectionUpdates(t, db, gamma.ID)
	before := snapshotSections(t, db, libraryID)

	if _, err := sections.Reparent(serviceCtx, beta.ID, idPtr(standalone.ID)); err == nil {
		t.Fatal("reparent with injected mid-rewrite failure: want error, got nil")
	}
	assertSnapshotUnchanged(t, before, snapshotSections(t, db, libraryID))

	// The parent move itself rolled back, not just the descendants.
	moved, err := sections.Get(serviceCtx, beta.ID)
	if err != nil {
		t.Fatalf("get section %d: %v", beta.ID, err)
	}
	if moved.ParentID == nil || *moved.ParentID != alpha.ID {
		t.Fatalf("moved parent = %v, want the original %d", moved.ParentID, alpha.ID)
	}
	assertBreadcrumb(t, sections, beta.ID, "Alpha > Beta")
	assertBreadcrumb(t, sections, gamma.ID, "Alpha > Beta > Gamma")
	testutil.AssertFTSSync(t, db, beta.ID)
}

// TestReparentRevalidatesInsideTransaction pins the TOCTOU guard: the
// structural invariants are re-checked inside the transaction, because the
// pre-transaction reads may have gone stale by the time the write lock is
// taken. Each sub-test corrupts the in-transaction state exactly the way a
// concurrent writer between the pre-tx reads and the lock would; without
// the re-validation the move would commit a parent cycle and the breadcrumb
// rewrite would recurse into it without end.
func TestReparentRevalidatesInsideTransaction(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	moved := createSection(t, sections, SectionInput{LibraryID: libraryID, ParentID: idPtr(alpha.ID), Title: "Moved"})
	target := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Target", HeadingLevel: 1})
	before := snapshotSections(t, db, libraryID)

	t.Run("refuses a parent that moved into the section's subtree", func(t *testing.T) {
		err := db.WriteTx(serviceCtx, func(tx *sql.Tx) error {
			// The concurrent writer's move: the target became a child of the
			// moved section after the pre-tx reads.
			if _, execErr := tx.ExecContext(serviceCtx,
				`UPDATE sections SET parent_id = ? WHERE id = ?`, moved.ID, target.ID); execErr != nil {
				t.Errorf("simulate concurrent re-parent: %v", execErr)
				return execErr
			}
			return reparentSectionTx(serviceCtx, tx, libraryID, moved.ID, idPtr(target.ID), "Alpha > Moved")
		})
		if !IsValidation(err) || !strings.Contains(err.Error(), "own descendant") {
			t.Fatalf("in-tx reparent under a parent that entered the subtree = %v, want validation error naming the descendant", err)
		}
		assertSnapshotUnchanged(t, before, snapshotSections(t, db, libraryID))
		assertBreadcrumb(t, sections, target.ID, "Target")
	})

	t.Run("refuses a parent that left the library", func(t *testing.T) {
		err := db.WriteTx(serviceCtx, func(tx *sql.Tx) error {
			// The concurrent writer's move: the target row vanished — deleted,
			// or taken to another library — before the lock was taken.
			if _, execErr := tx.ExecContext(serviceCtx,
				`DELETE FROM sections WHERE id = ?`, target.ID); execErr != nil {
				t.Errorf("simulate concurrent parent removal: %v", execErr)
				return execErr
			}
			return reparentSectionTx(serviceCtx, tx, libraryID, moved.ID, idPtr(target.ID), "Alpha > Moved")
		})
		if !IsValidation(err) || !strings.Contains(err.Error(), "is no longer part of library") {
			t.Fatalf("in-tx reparent under a vanished parent = %v, want validation error naming the library", err)
		}
		assertSnapshotUnchanged(t, before, snapshotSections(t, db, libraryID))
	})
}
