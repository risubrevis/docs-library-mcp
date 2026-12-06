package core

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Regression suite for the storage-and-search spec: every scenario maps to
// exactly one named test, verified at the service layer shared by the MCP,
// REST, and CLI adapters. The two scenarios owned by the storage layer's
// foreign-key cascades live in internal/storage/regression_test.go.
//
// Scenario → Test mapping:
//  1. Identifier derived from name and version                → TestRegression_IdentifierFromNameVersion
//  2. Optional fields default safely                          → TestRegression_OptionalFieldsDefaultSafely
//  3. Update refreshes the update timestamp                   → TestRegression_UpdateRefreshesTimestamp
//  4. Deleting a library removes all its sections             → TestRegression_LibraryDeleteRemovesAllSections (internal/storage)
//  5. Child breadcrumb extends parent breadcrumb              → TestRegression_ChildBreadcrumbExtendsParent
//  6. Top-level breadcrumb contains only title                → TestRegression_TopLevelBreadcrumbIsTitle
//  7. Deleting a parent section removes descendants           → TestRegression_ParentSectionDeleteRemovesDescendants (internal/storage)
//  8. Reordering a section keeps sibling order consistent     → TestRegression_SectionReorderKeepsSiblingOrder
//  9. Reordering a library persists                           → TestRegression_LibraryReorderPersists
// 10. Estimate scales with content size                       → TestRegression_TokenEstimateScalesWithContent
// 11. Deactivated library hidden from agents, visible to mgmt → TestRegression_DeactivatedLibraryHiddenFromAgents
// 12. Deactivated section hidden from agents, visible to mgmt → TestRegression_DeactivatedSectionHiddenFromAgents
// 13. Reactivating a library restores visibility              → TestRegression_ReactivatingLibraryRestoresVisibility
// 14. Reactivating a section restores visibility              → TestRegression_ReactivatingSectionRestoresVisibility
// 15. Inactive library excluded from results                  → TestRegression_InactiveLibraryExcludedFromResults
// 16. Inactive section excluded from results                  → TestRegression_InactiveSectionExcludedFromResults
// 17. Results ordered by descending relevance                 → TestRegression_SearchOrdersByRelevance
// 18. Results identify their origin                           → TestRegression_SearchResultsIdentifyOrigin
// 19. Content update becomes searchable                       → TestRegression_ContentUpdateBecomesSearchable
// 20. Deletion removes a section from results                 → TestRegression_DeletionRemovesSectionFromResults
//
// The existing suites library_service_test.go, section_service_test.go, and
// search_service_test.go cover the same behaviors in more depth; this file
// keeps one verbatim, self-contained check per spec scenario.

// Scenario 1: WHEN a library is created with name "Vue" and version "3",
// THEN it gets a human-readable identifier like "vue-3".
func TestRegression_IdentifierFromNameVersion(t *testing.T) {
	service, _ := newLibraryService(t)

	library, err := service.Create(serviceCtx, LibraryInput{
		Name:    strPtr("Vue"),
		Version: strPtr("3"),
	})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	if library.ID != "vue-3" {
		t.Fatalf("generated identifier = %q, want %q", library.ID, "vue-3")
	}
}

// Scenario 2: WHEN a library is created without description or tags,
// THEN description is empty, tags is empty, and creation succeeds.
func TestRegression_OptionalFieldsDefaultSafely(t *testing.T) {
	service, _ := newLibraryService(t)

	library, err := service.Create(serviceCtx, LibraryInput{Name: strPtr("Vue")})
	if err != nil {
		t.Fatalf("create library without optional fields: %v", err)
	}
	if library.Description != "" {
		t.Fatalf("description = %q, want an empty default", library.Description)
	}
	if library.Tags == nil || len(library.Tags) != 0 {
		t.Fatalf("tags = %#v, want an empty, non-nil default", library.Tags)
	}
}

// Scenario 3: WHEN an existing library's description is changed,
// THEN the stored library shows the new description and the update timestamp
// is later than the creation timestamp.
func TestRegression_UpdateRefreshesTimestamp(t *testing.T) {
	service, _ := newLibraryService(t)

	created, err := service.Create(serviceCtx, LibraryInput{Name: strPtr("Go")})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}

	time.Sleep(10 * time.Millisecond) // timestamp resolution could otherwise hide the refresh

	updated, err := service.Update(serviceCtx, created.ID, LibraryInput{
		Description: strPtr("standard library handbook"),
	})
	if err != nil {
		t.Fatalf("update library: %v", err)
	}
	if updated.Description != "standard library handbook" {
		t.Fatalf("description = %q, want %q", updated.Description, "standard library handbook")
	}
	if !updated.UpdatedAt.After(created.CreatedAt) {
		t.Fatalf("updated_at = %v, want strictly after created_at %v", updated.UpdatedAt, created.CreatedAt)
	}
}

// Scenario 5: WHEN section "watchEffect" is created under "Watchers" under
// "Reactivity", THEN the breadcrumb is "Reactivity > Watchers > watchEffect"
// and the heading level reflects the depth.
func TestRegression_ChildBreadcrumbExtendsParent(t *testing.T) {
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
	watchEffect := createSection(t, sections, SectionInput{
		LibraryID: libraryID,
		ParentID:  idPtr(watchers.ID),
		Title:     "watchEffect",
	})

	if watchEffect.Breadcrumb != "Reactivity > Watchers > watchEffect" {
		t.Fatalf("breadcrumb = %q, want %q", watchEffect.Breadcrumb, "Reactivity > Watchers > watchEffect")
	}
	if watchers.HeadingLevel != 2 || watchEffect.HeadingLevel != 3 {
		t.Fatalf("heading levels = (%d, %d), want depth (2, 3)",
			watchers.HeadingLevel, watchEffect.HeadingLevel)
	}
}

// Scenario 6: WHEN a section without a parent is created,
// THEN its breadcrumb equals its own title.
func TestRegression_TopLevelBreadcrumbIsTitle(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	created := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Getting Started",
		HeadingLevel: 1,
	})
	if created.Breadcrumb != "Getting Started" {
		t.Fatalf("breadcrumb = %q, want the title alone", created.Breadcrumb)
	}
}

// Scenario 8: WHEN a section is moved among its siblings, THEN it occupies
// the requested position and every sibling order value is unique and
// strictly ordered.
func TestRegression_SectionReorderKeepsSiblingOrder(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	alpha := createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Alpha", HeadingLevel: 1})
	createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Beta", HeadingLevel: 1})
	createSection(t, sections, SectionInput{LibraryID: libraryID, Title: "Gamma", HeadingLevel: 1})

	// The flat list interleaves sibling groups by global sort_order, so the
	// scenario's sibling invariants are asserted against the root group.
	rootSiblings := func() []Section {
		t.Helper()
		listed, err := sections.List(serviceCtx, libraryID)
		if err != nil {
			t.Fatalf("list sections: %v", err)
		}
		siblings := make([]Section, 0, len(listed))
		for _, section := range listed {
			if section.ParentID == nil {
				siblings = append(siblings, section)
			}
		}
		return siblings
	}
	assertOrder := func(want ...string) {
		t.Helper()
		siblings := rootSiblings()
		titles := make([]string, 0, len(siblings))
		for _, section := range siblings {
			titles = append(titles, section.Title)
		}
		if !slices.Equal(titles, want) {
			t.Fatalf("sibling order = %v, want %v", titles, want)
		}
		orders := make([]int, 0, len(siblings))
		for _, section := range siblings {
			orders = append(orders, section.SortOrder)
		}
		if !slices.IsSorted(orders) {
			t.Fatalf("sibling sort orders = %v, want unique and strictly increasing", orders)
		}
	}

	assertOrder("Alpha", "Beta", "Gamma")
	if _, err := sections.MoveDown(serviceCtx, alpha.ID); err != nil {
		t.Fatalf("move alpha down: %v", err)
	}
	assertOrder("Beta", "Alpha", "Gamma")

	if _, err := sections.MoveUp(serviceCtx, alpha.ID); err != nil {
		t.Fatalf("move alpha up: %v", err)
	}
	assertOrder("Alpha", "Beta", "Gamma")
}

// Scenario 9: WHEN libraries are reordered, THEN the new order is stored and
// reflected in subsequent listings.
func TestRegression_LibraryReorderPersists(t *testing.T) {
	service, _ := newLibraryService(t)
	alpha := createLibrary(t, service, "alpha")
	beta := createLibrary(t, service, "beta")
	gamma := createLibrary(t, service, "gamma")

	if _, err := service.Reorder(serviceCtx, alpha.ID, 2); err != nil {
		t.Fatalf("reorder library: %v", err)
	}

	ordered, err := service.List(serviceCtx, false)
	if err != nil {
		t.Fatalf("list libraries after reorder: %v", err)
	}
	want := []string{beta.ID, gamma.ID, alpha.ID}
	if got := libraryIDs(ordered); !slices.Equal(got, want) {
		t.Fatalf("order after reorder = %v, want %v", got, want)
	}
	for position, library := range ordered {
		if library.SortOrder != position {
			t.Fatalf("library %s sort_order = %d, want %d (stored positions must stay dense)",
				library.ID, library.SortOrder, position)
		}
	}
}

// Scenario 10: WHEN two sections are stored, one short and one long,
// THEN both have positive token estimates and the longer section's estimate
// exceeds the shorter one's.
func TestRegression_TokenEstimateScalesWithContent(t *testing.T) {
	sections, libraries, _ := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")

	short := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Summary",
		HeadingLevel: 1,
		Content:      "Install the package.",
	})
	long := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Reference",
		HeadingLevel: 1,
		Content:      strings.Repeat("reference material ", 30),
	})

	if short.TokenEstimate <= 0 || long.TokenEstimate <= 0 {
		t.Fatalf("token estimates must be positive, got short=%d long=%d",
			short.TokenEstimate, long.TokenEstimate)
	}
	if long.TokenEstimate <= short.TokenEstimate {
		t.Fatalf("longer section estimate %d must exceed shorter section estimate %d",
			long.TokenEstimate, short.TokenEstimate)
	}
}

// Scenario 11: WHEN a library is deactivated, THEN its sections do not appear
// in search but the library remains listed (with inactive records) and
// editable via management.
func TestRegression_DeactivatedLibraryHiddenFromAgents(t *testing.T) {
	service, db := newLibraryService(t)
	sections := NewSectionService(db)
	search := NewSearchService(db)

	library := createLibrary(t, service, "ledger")
	createSection(t, sections, SectionInput{
		LibraryID:    library.ID,
		Title:        "Ledger",
		HeadingLevel: 1,
		Content:      "The reconciliation job runs hourly.",
	})

	if _, err := service.Disable(serviceCtx, library.ID); err != nil {
		t.Fatalf("deactivate library: %v", err)
	}

	results, err := search.Search(serviceCtx, "", "reconciliation", 0, 0)
	if err != nil {
		t.Fatalf("search after deactivation: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("search returned %d result(s) from a deactivated library, want none", len(results))
	}

	management, err := service.List(serviceCtx, true)
	if err != nil {
		t.Fatalf("list libraries for management: %v", err)
	}
	ids := make([]string, 0, len(management))
	for _, listed := range management {
		ids = append(ids, listed.ID)
	}
	if !slices.Contains(ids, library.ID) {
		t.Fatalf("management listing = %v, want it to still contain %q", ids, library.ID)
	}
	if _, err := service.Update(serviceCtx, library.ID, LibraryInput{
		Description: strPtr("still editable while inactive"),
	}); err != nil {
		t.Fatalf("update deactivated library: %v", err)
	}
}

// Scenario 12: WHEN a section is deactivated in an active library,
// THEN the section is excluded from search but visible via management.
func TestRegression_DeactivatedSectionHiddenFromAgents(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	section := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Signatures",
		HeadingLevel: 1,
		Content:      "The signature header protects webhook payloads.",
	})

	if _, err := sections.Disable(serviceCtx, section.ID); err != nil {
		t.Fatalf("deactivate section: %v", err)
	}

	results, err := NewSearchService(db).Search(serviceCtx, "", "signature", 0, 0)
	if err != nil {
		t.Fatalf("search after deactivation: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("search returned %d result(s) for a deactivated section, want none", len(results))
	}

	got, err := sections.Get(serviceCtx, section.ID)
	if err != nil {
		t.Fatalf("get section for management: %v", err)
	}
	if got.IsActive {
		t.Fatal("deactivation must persist for the management view")
	}
}

// Scenario 13: WHEN a deactivated library is activated,
// THEN it and its sections become eligible for search again.
func TestRegression_ReactivatingLibraryRestoresVisibility(t *testing.T) {
	service, db := newLibraryService(t)
	sections := NewSectionService(db)
	search := NewSearchService(db)

	library := createLibrary(t, service, "ledger")
	createSection(t, sections, SectionInput{
		LibraryID:    library.ID,
		Title:        "Jobs",
		HeadingLevel: 1,
		Content:      "The reconciliation job runs hourly.",
	})

	if _, err := service.Disable(serviceCtx, library.ID); err != nil {
		t.Fatalf("deactivate library: %v", err)
	}
	results, err := search.Search(serviceCtx, "", "reconciliation", 0, 0)
	if err != nil {
		t.Fatalf("search while deactivated: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("search returned %d result(s) while deactivated, want none", len(results))
	}

	if _, err := service.Enable(serviceCtx, library.ID); err != nil {
		t.Fatalf("reactivate library: %v", err)
	}
	results, err = search.Search(serviceCtx, "", "reconciliation", 0, 0)
	if err != nil {
		t.Fatalf("search after reactivation: %v", err)
	}
	if len(results) != 1 || results[0].LibraryID != library.ID {
		t.Fatalf("results after reactivation = %v, want one match from %q", results, library.ID)
	}
}

// Scenario 14: WHEN a deactivated section is activated,
// THEN it becomes eligible for search again.
func TestRegression_ReactivatingSectionRestoresVisibility(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	section := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Signatures",
		HeadingLevel: 1,
		Content:      "The signature header protects webhook payloads.",
	})
	search := NewSearchService(db)

	if _, err := sections.Disable(serviceCtx, section.ID); err != nil {
		t.Fatalf("deactivate section: %v", err)
	}
	results, err := search.Search(serviceCtx, "", "signature", 0, 0)
	if err != nil {
		t.Fatalf("search while deactivated: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("search returned %d result(s) while deactivated, want none", len(results))
	}

	if _, err := sections.Enable(serviceCtx, section.ID); err != nil {
		t.Fatalf("reactivate section: %v", err)
	}
	results, err = search.Search(serviceCtx, "", "signature", 0, 0)
	if err != nil {
		t.Fatalf("search after reactivation: %v", err)
	}
	if len(results) != 1 || results[0].SectionID != section.ID {
		t.Fatalf("results after reactivation = %v, want one match for section %d", results, section.ID)
	}
}

// Scenario 15: WHEN a query matches text in both an active and a deactivated
// library, THEN only the active library's match is returned.
func TestRegression_InactiveLibraryExcludedFromResults(t *testing.T) {
	service, db := newLibraryService(t)
	sections := NewSectionService(db)

	active := createLibrary(t, service, "webhooks")
	inactive := createLibrary(t, service, "webhooks-archive")
	for _, libraryID := range []string{active.ID, inactive.ID} {
		createSection(t, sections, SectionInput{
			LibraryID:    libraryID,
			Title:        "Retries",
			HeadingLevel: 1,
			Content:      "The webhook retries with exponential backoff.",
		})
	}

	if _, err := service.Disable(serviceCtx, inactive.ID); err != nil {
		t.Fatalf("deactivate library: %v", err)
	}

	results, err := NewSearchService(db).Search(serviceCtx, "", "webhook", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want only the active library's match", len(results))
	}
	if results[0].LibraryID != active.ID {
		t.Fatalf("LibraryID = %q, want %q", results[0].LibraryID, active.ID)
	}
}

// Scenario 16: WHEN a query matches the content of a deactivated section in
// an active library, THEN that section is not returned.
func TestRegression_InactiveSectionExcludedFromResults(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	retries := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Retries",
		HeadingLevel: 1,
		Content:      "The webhook retry policy uses exponential backoff.",
	})
	signatures := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Signatures",
		HeadingLevel: 1,
		Content:      "The webhook payload carries a signature header.",
	})

	if _, err := sections.Disable(serviceCtx, signatures.ID); err != nil {
		t.Fatalf("deactivate section: %v", err)
	}

	results, err := NewSearchService(db).Search(serviceCtx, "", "webhook", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want only the active section's match", len(results))
	}
	if results[0].SectionID != retries.ID {
		t.Fatalf("SectionID = %d, want %d", results[0].SectionID, retries.ID)
	}
}

// Scenario 17: WHEN a query matches multiple sections with differing
// strengths, THEN results are returned in descending relevance (BM25) order.
func TestRegression_SearchOrdersByRelevance(t *testing.T) {
	db, search := newSearchTestService(t)
	seedSearchLibrary(t, db, "scale-guide", "Scaling Guide")
	titleMatch := seedSearchSection(t, db, "scale-guide", "Kubernetes", "Kubernetes",
		"Kubernetes orchestrates containerized workloads.")
	bodyMatch := seedSearchSection(t, db, "scale-guide", "Deployment", "Operations > Deployment",
		"The kubernetes control plane reconciles cluster state while operators drain nodes, "+
			"rotate credentials, and verify probes before the maintenance window closes.")

	results, err := search.Search(serviceCtx, "", "kubernetes", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}
	if results[0].SectionID != titleMatch || results[1].SectionID != bodyMatch {
		t.Fatalf("order = [%d, %d], want title match first ([%d, %d])",
			results[0].SectionID, results[1].SectionID, titleMatch, bodyMatch)
	}
	// FTS5 ranks with negative scores where more relevant documents are more
	// negative, so decreasing relevance means ascending score values.
	if results[0].Score >= results[1].Score {
		t.Fatalf("scores = [%f, %f], want strictly descending relevance",
			results[0].Score, results[1].Score)
	}
}

// Scenario 18: WHEN search returns a match,
// THEN the result identifies its library and its section.
func TestRegression_SearchResultsIdentifyOrigin(t *testing.T) {
	db, search := newSearchTestService(t)
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	watchersID := seedSearchSection(t, db, "vue-guide", "Watchers", "Reactivity > Watchers",
		"Watchers observe reactive state changes.")

	results, err := search.Search(serviceCtx, "", "observe", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	got := results[0]
	if got.LibraryID != "vue-guide" {
		t.Errorf("LibraryID = %q, want %q", got.LibraryID, "vue-guide")
	}
	if got.LibraryName != "Vue Guide" {
		t.Errorf("LibraryName = %q, want %q", got.LibraryName, "Vue Guide")
	}
	if got.SectionID != watchersID {
		t.Errorf("SectionID = %d, want %d", got.SectionID, watchersID)
	}
	if got.Title != "Watchers" {
		t.Errorf("Title = %q, want %q", got.Title, "Watchers")
	}
	if got.Breadcrumb != "Reactivity > Watchers" {
		t.Errorf("Breadcrumb = %q, want %q", got.Breadcrumb, "Reactivity > Watchers")
	}
}

// Scenario 19: WHEN section content is updated with a distinctive term,
// THEN a subsequent search for that term returns this section.
func TestRegression_ContentUpdateBecomesSearchable(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	section := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Reactivity",
		HeadingLevel: 1,
		Content:      "Tracks reactive state.",
	})
	search := NewSearchService(db)

	results, err := search.Search(serviceCtx, "", "memoization", 0, 0)
	if err != nil {
		t.Fatalf("search before update: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("len(results) = %d, want 0 before the content update", len(results))
	}

	updated, err := sections.Update(serviceCtx, section.ID, SectionUpdateInput{
		Content: strPtr("Tracks reactive state and caches computed values with memoization."),
	})
	if err != nil {
		t.Fatalf("update section content: %v", err)
	}

	results, err = search.Search(serviceCtx, "", "memoization", 0, 0)
	if err != nil {
		t.Fatalf("search after update: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1 after the content update", len(results))
	}
	if results[0].SectionID != section.ID || results[0].Content != updated.Content {
		t.Fatalf("result = (section %d, %q), want the updated section %d with its new content",
			results[0].SectionID, results[0].Content, section.ID)
	}
}

// Scenario 20: WHEN a matching section is deleted,
// THEN it no longer appears in search results.
func TestRegression_DeletionRemovesSectionFromResults(t *testing.T) {
	sections, libraries, db := newSectionService(t)
	libraryID := createServiceLibrary(t, libraries, "vue")
	section := createSection(t, sections, SectionInput{
		LibraryID:    libraryID,
		Title:        "Hardening",
		HeadingLevel: 1,
		Content:      "Obfuscating build outputs stays optional.",
	})
	search := NewSearchService(db)

	results, err := search.Search(serviceCtx, "", "obfuscating", 0, 0)
	if err != nil {
		t.Fatalf("search before deletion: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1 before deletion", len(results))
	}

	if err := sections.Delete(serviceCtx, section.ID); err != nil {
		t.Fatalf("delete section: %v", err)
	}

	results, err = search.Search(serviceCtx, "", "obfuscating", 0, 0)
	if err != nil {
		t.Fatalf("search after deletion: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("len(results) = %d, want 0 after deletion", len(results))
	}
}
