package core

import (
	"context"
	"strings"
	"testing"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

func newSearchTestService(t *testing.T) (*storage.DB, *SearchService) {
	t.Helper()

	db := testutil.NewMemoryDB(t)
	return db, NewSearchService(db)
}

func seedSearchLibrary(t *testing.T, db *storage.DB, id, name string) {
	t.Helper()
	testutil.SeedLibrary(t, db, storage.Library{ID: id, Name: name, Version: "1", IsActive: true})
}

func seedSearchSection(t *testing.T, db *storage.DB, libraryID, title, breadcrumb, content string) int64 {
	t.Helper()
	return testutil.SeedSection(t, db, storage.Section{
		LibraryID:     libraryID,
		Title:         title,
		Breadcrumb:    breadcrumb,
		HeadingLevel:  2,
		Content:       content,
		TokenEstimate: len(content) / 4,
		IsActive:      true,
	})
}

func TestSearchFindsMatchingSections(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	seedSearchLibrary(t, db, "go-guide", "Go Guide")
	runtimeID := seedSearchSection(t, db, "vue-guide", "Runtime", "Architecture > Runtime",
		"The Vue runtime mounts the application on a container element.")
	seedSearchSection(t, db, "go-guide", "Channels", "Concurrency > Channels",
		"Channels carry values between goroutines.")

	results, err := svc.Search(context.Background(), "", "runtime", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if results[0].SectionID != runtimeID {
		t.Errorf("SectionID = %d, want %d", results[0].SectionID, runtimeID)
	}
	if results[0].Score >= 0 {
		t.Errorf("Score = %f, want a negative BM25 rank", results[0].Score)
	}
}

func TestSearchReturnsValidationErrorForEmptyQuery(t *testing.T) {
	_, svc := newSearchTestService(t)

	for _, query := range []string{"", "   ", "\t\n"} {
		_, err := svc.Search(context.Background(), "vue-guide", query, 0, 0)
		if !IsValidation(err) {
			t.Errorf("Search(%q) error = %v, want a validation error", query, err)
		}
	}
}

// TestSearchRejectsInvalidFTS5QuerySyntax pins the mapping of FTS5 parser
// rejections to the validation error kind. The MATCH expression is
// user-controlled, so an invalid expression is a caller mistake (HTTP 400,
// MCP invalid params) even though the SQL string itself is parameterized.
func TestSearchRejectsInvalidFTS5QuerySyntax(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	seedSearchSection(t, db, "vue-guide", "Reactivity", "Reactivity",
		"reactivity tracks state changes")

	for _, query := range []string{
		"reactivity AND",        // dangling operator
		"reactivity OR (",       // unbalanced bracket
		"reactivity OR ( state", // unbalanced bracket around a term
		"reactivity -setup",     // column exclusion outside the index
		"hello:world",           // column filter outside the index
		`"reactivity`,           // dangling quote character
		`NEAR(reactivity, x)`,   // NEAR argument that is not an integer
	} {
		_, err := svc.Search(context.Background(), "vue-guide", query, 0, 0)
		if !IsValidation(err) {
			t.Errorf("Search(%q) error = %v, want a validation error", query, err)
			continue
		}
		if domainErr := AsError(err); domainErr == nil ||
			!strings.Contains(domainErr.Reason, "not valid full-text query syntax") {
			t.Errorf("Search(%q) error = %v, want an explicit query-syntax reason", query, err)
		}
	}

	_, err := svc.Search(context.Background(), "vue-guide", "hello:world", 0, 0)
	if domainErr := AsError(err); domainErr == nil || !strings.Contains(domainErr.Reason, "no such column: hello") {
		t.Errorf("error reason = %v, want the SQLite detail naming the offending column", err)
	}
}

// TestSearchAcceptsValidFTS5Syntax guards the FTS5 error classification
// against over-eager rejection: every expression family the index legitimately
// supports must keep returning results.
func TestSearchAcceptsValidFTS5Syntax(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	seedSearchSection(t, db, "vue-guide", "Reactivity", "Reactivity",
		"reactivity tracks state changes automatically")

	for _, query := range []string{
		"reactivity",
		"reactivity AND state",
		"reactivity OR unavailable",
		`"reactivity"`,
		`content:reactivity`,
		`title:Reactivity`,
		"NEAR(reactivity state, 3)",
		"react*",
	} {
		results, err := svc.Search(context.Background(), "vue-guide", query, 0, 0)
		if err != nil {
			t.Errorf("Search(%q) error = %v, want a clean match", query, err)
			continue
		}
		if len(results) != 1 {
			t.Errorf("Search(%q) results = %d, want the one matching section", query, len(results))
		}
	}
}

func TestSearchReturnsNotFoundErrorForUnknownOrInactiveLibrary(t *testing.T) {
	db, svc := newSearchTestService(t)

	_, err := svc.Search(context.Background(), "does-not-exist", "anything", 0, 0)
	if !IsNotFound(err) {
		t.Fatalf("unknown library error = %v, want a not-found error", err)
	}

	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	if err := db.SetLibraryActive(context.Background(), "vue-guide", false); err != nil {
		t.Fatalf("deactivate library: %v", err)
	}
	_, err = svc.Search(context.Background(), "vue-guide", "anything", 0, 0)
	if !IsNotFound(err) {
		t.Fatalf("inactive library error = %v, want a not-found error", err)
	}
	if domainErr := AsError(err); domainErr == nil || domainErr.ID != "vue-guide" {
		t.Errorf("error ID = %v, want the library id", domainErr)
	}
}

func TestSearchRestrictedToLibrary(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	seedSearchLibrary(t, db, "go-guide", "Go Guide")
	seedSearchSection(t, db, "vue-guide", "Deployment", "Workflow > Deployment",
		"Deploy the build output with the publish pipeline.")
	seedSearchSection(t, db, "go-guide", "Deployment", "Workflow > Deployment",
		"Deploy the server binary to the fleet.")

	results, err := svc.Search(context.Background(), "vue-guide", "deploy", 0, 0)
	if err != nil {
		t.Fatalf("scoped search: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1", len(results))
	}
	if results[0].LibraryID != "vue-guide" {
		t.Errorf("LibraryID = %q, want %q", results[0].LibraryID, "vue-guide")

	}

	results, err = svc.Search(context.Background(), "go-guide", "deploy", 0, 0)
	if err != nil {
		t.Fatalf("scoped search: %v", err)
	}
	if len(results) != 1 || results[0].LibraryID != "go-guide" {
		t.Fatalf("results = %v, want one go-guide match", results)
	}
}

func TestSearchExcludesInactiveLibrary(t *testing.T) {
	db, svc := newSearchTestService(t)
	ctx := context.Background()
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	seedSearchLibrary(t, db, "go-guide", "Go Guide")
	seedSearchSection(t, db, "vue-guide", "Runtime", "Runtime",
		"Goroutines are cheap to spawn at runtime.")
	seedSearchSection(t, db, "go-guide", "Scheduler", "Concurrency > Scheduler",
		"Goroutines multiplex onto operating system threads.")

	results, err := svc.Search(ctx, "", "goroutines", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2 before deactivation", len(results))
	}

	if err := db.SetLibraryActive(ctx, "go-guide", false); err != nil {
		t.Fatalf("deactivate library: %v", err)
	}
	results, err = svc.Search(ctx, "", "goroutines", 0, 0)
	if err != nil {
		t.Fatalf("search after deactivation: %v", err)
	}
	if len(results) != 1 || results[0].LibraryID != "vue-guide" {
		t.Fatalf("results = %v, want only the active library", results)
	}

	if err := db.SetLibraryActive(ctx, "go-guide", true); err != nil {
		t.Fatalf("reactivate library: %v", err)
	}
	results, err = svc.Search(ctx, "", "goroutines", 0, 0)
	if err != nil {
		t.Fatalf("search after reactivation: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2 after reactivation", len(results))
	}
}

func TestSearchExcludesInactiveSection(t *testing.T) {
	db, svc := newSearchTestService(t)
	ctx := context.Background()
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	retriesID := seedSearchSection(t, db, "vue-guide", "Retries", "Webhooks > Retries",
		"Webhook deliveries retry with backoff.")
	signaturesID := seedSearchSection(t, db, "vue-guide", "Signatures", "Webhooks > Signatures",
		"Webhook payloads carry a signature header.")

	results, err := svc.Search(ctx, "", "webhook", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2 before deactivation", len(results))
	}

	if err := db.SetSectionActive(ctx, signaturesID, false); err != nil {
		t.Fatalf("deactivate section: %v", err)
	}
	results, err = svc.Search(ctx, "", "webhook", 0, 0)
	if err != nil {
		t.Fatalf("search after deactivation: %v", err)
	}
	if len(results) != 1 || results[0].SectionID != retriesID {
		t.Fatalf("results = %v, want only the active section", results)
	}

	if err := db.SetSectionActive(ctx, signaturesID, true); err != nil {
		t.Fatalf("reactivate section: %v", err)
	}
	results, err = svc.Search(ctx, "", "webhook", 0, 0)
	if err != nil {
		t.Fatalf("search after reactivation: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2 after reactivation", len(results))
	}
}

func TestSearchOrdersResultsByRelevance(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedSearchLibrary(t, db, "scale-guide", "Scaling Guide")
	titleMatch := seedSearchSection(t, db, "scale-guide", "Kubernetes", "Kubernetes",
		"Kubernetes orchestrates containerized workloads.")
	bodyMatch := seedSearchSection(t, db, "scale-guide", "Deployment Guide", "Operations > Deployment Guide",
		"Teams ship nightly and the kubernetes control plane reconciles state while operators drain nodes "+
			"and verify probes before closing the maintenance window with a short written report.")

	results, err := svc.Search(context.Background(), "", "kubernetes", 0, 0)
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}
	if results[0].SectionID != titleMatch || results[1].SectionID != bodyMatch {
		t.Errorf("order = [%d, %d], want title match first ([%d, %d])",
			results[0].SectionID, results[1].SectionID, titleMatch, bodyMatch)
	}
	if results[0].Score >= results[1].Score {
		t.Errorf("scores = [%f, %f], want descending relevance (more negative rank first)",
			results[0].Score, results[1].Score)
	}
}

func TestSearchCarriesOriginFields(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	sectionID := seedSearchSection(t, db, "vue-guide", "Watchers", "Reactivity > Watchers",
		"Watchers observe reactive values.")

	results, err := svc.Search(context.Background(), "", "observe", 0, 0)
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
	if got.SectionID != sectionID {
		t.Errorf("SectionID = %d, want %d", got.SectionID, sectionID)
	}
	if got.Breadcrumb != "Reactivity > Watchers" {
		t.Errorf("Breadcrumb = %q, want %q", got.Breadcrumb, "Reactivity > Watchers")
	}
	if got.Title != "Watchers" {
		t.Errorf("Title = %q, want %q", got.Title, "Watchers")
	}
	if !strings.Contains(got.Content, "observe") {
		t.Errorf("Content = %q, want the stored section content", got.Content)
	}
}

func TestSearchSeesContentUpdates(t *testing.T) {
	db, svc := newSearchTestService(t)
	ctx := context.Background()
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	sectionID := seedSearchSection(t, db, "vue-guide", "Reactivity", "Reactivity", "Tracks reactive state.")

	results, err := svc.Search(ctx, "", "memoization", 0, 0)
	if err != nil {
		t.Fatalf("search before update: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("len(results) = %d, want 0 before the content update", len(results))
	}

	updated := "Tracks reactive state and uses memoization for computed values."
	if err := db.UpdateSection(ctx, sectionID, storage.SectionUpdate{Content: &updated}); err != nil {
		t.Fatalf("update section content: %v", err)
	}

	results, err = svc.Search(ctx, "", "memoization", 0, 0)
	if err != nil {
		t.Fatalf("search after update: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1 after the content update", len(results))
	}
	if results[0].Content != updated {
		t.Errorf("Content = %q, want the updated content %q", results[0].Content, updated)
	}
}

func TestSearchDropsDeletedSections(t *testing.T) {
	db, svc := newSearchTestService(t)
	ctx := context.Background()
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	sectionID := seedSearchSection(t, db, "vue-guide", "Hardening", "Build > Hardening",
		"Obfuscation of build outputs stays configurable.")

	results, err := svc.Search(ctx, "", "obfuscation", 0, 0)
	if err != nil {
		t.Fatalf("search before deletion: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("len(results) = %d, want 1 before deletion", len(results))
	}

	if err := db.DeleteSection(ctx, sectionID); err != nil {
		t.Fatalf("delete section: %v", err)
	}

	results, err = svc.Search(ctx, "", "obfuscation", 0, 0)
	if err != nil {
		t.Fatalf("search after deletion: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("len(results) = %d, want 0 after deletion", len(results))
	}
}

func seedProvisioningSections(t *testing.T, db *storage.DB, count int) {
	t.Helper()
	seedSearchLibrary(t, db, "ops-guide", "Ops Guide")
	for i := 1; i <= count; i++ {
		seedSearchSection(t, db, "ops-guide", "Provisioning "+string(rune('A'+i-1)), "Setup > Provisioning "+string(rune('A'+i-1)),
			"Provisioning step "+string(rune('0'+i))+" prepares the host.")
	}
}

func TestSearchClampsLimit(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedProvisioningSections(t, db, 6)
	ctx := context.Background()

	results, err := svc.Search(ctx, "", "provisioning", 0, 0)
	if err != nil {
		t.Fatalf("search with default limit: %v", err)
	}
	if len(results) != 5 {
		t.Fatalf("len(results) = %d, want the default limit 5", len(results))
	}

	results, err = svc.Search(ctx, "", "provisioning", 2, 0)
	if err != nil {
		t.Fatalf("search with explicit limit: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}

	results, err = svc.Search(ctx, "", "provisioning", 1000, 0)
	if err != nil {
		t.Fatalf("search with oversized limit: %v (clamping must not error)", err)
	}
	if len(results) != 6 {
		t.Fatalf("len(results) = %d, want 6 (clamped to max 10, returning all matches)", len(results))
	}
}

func TestSearchAppliesCharBudget(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedSearchLibrary(t, db, "budget-guide", "Budget Guide")
	for i := 1; i <= 3; i++ {
		seedSearchSection(t, db, "budget-guide", "Budget Chunk "+string(rune('0'+i)), "Sizing > Budget Chunk "+string(rune('0'+i)),
			strings.Repeat("budget ", 20))
	}
	budget := 340

	result, err := svc.SearchBudgeted(context.Background(), "", "budget", BudgetOptions{MaxChars: budget})
	if err != nil {
		t.Fatalf("budgeted search: %v", err)
	}
	if result.TotalFound != 3 {
		t.Errorf("TotalFound = %d, want 3", result.TotalFound)
	}
	if !result.Truncated {
		t.Error("Truncated = false, want true when content exceeds the budget")
	}
	if len(result.Results) != 3 {
		t.Fatalf("len(Results) = %d, want 3 (last chunk truncated, not dropped)", len(result.Results))
	}

	total := 0
	for _, packed := range result.Results {
		total += len(packed.Content)
	}
	if total != budget {
		t.Errorf("packed content length = %d, want exactly the budget %d", total, budget)
	}
	if !strings.Contains(result.RenderedMarkdown, TruncationMarker) {
		t.Errorf("RenderedMarkdown missing truncation marker:\n%s", result.RenderedMarkdown)
	}
}

// TestSearchBudgetedCountsMatchesBeyondTheLimit pins TotalFound semantics: it
// reports how many sections actually match, not how many survived the limit,
// so consumers can react to more matches being available than were returned.
func TestSearchBudgetedCountsMatchesBeyondTheLimit(t *testing.T) {
	db, svc := newSearchTestService(t)
	seedProvisioningSections(t, db, 6)

	result, err := svc.SearchBudgeted(context.Background(), "", "provisioning", BudgetOptions{Limit: 2})
	if err != nil {
		t.Fatalf("budgeted search: %v", err)
	}
	if len(result.Results) != 2 {
		t.Fatalf("len(Results) = %d, want the capped limit 2", len(result.Results))
	}
	if result.TotalFound != 6 {
		t.Errorf("TotalFound = %d, want the real match count 6", result.TotalFound)
	}
}

// TestSearchBudgetedTotalHonorsActivationFilters asserts the COUNT shares the
// ranked query's activation scoping: counts react to library-scope, library
// activation, and section activation exactly like the returned results.
func TestSearchBudgetedTotalHonorsActivationFilters(t *testing.T) {
	db, svc := newSearchTestService(t)
	ctx := context.Background()
	seedSearchLibrary(t, db, "vue-guide", "Vue Guide")
	seedSearchLibrary(t, db, "go-guide", "Go Guide")
	seedSearchSection(t, db, "vue-guide", "Deployment A", "Deployment A",
		"Deployment pipelines build the artifact.")
	seedSearchSection(t, db, "vue-guide", "Deployment B", "Deployment B",
		"Deployment pipelines run the smoke tests.")
	sectionC := seedSearchSection(t, db, "vue-guide", "Deployment C", "Deployment C",
		"Deployment pipelines publish the release.")
	seedSearchSection(t, db, "go-guide", "Deployment Go", "Deployment Go",
		"Deployment of the server binary is scripted.")

	// Scoped to one library the total counts only that library's matches.
	scoped, err := svc.SearchBudgeted(ctx, "vue-guide", "deployment", BudgetOptions{Limit: 2})
	if err != nil {
		t.Fatalf("scoped budgeted search: %v", err)
	}
	if scoped.TotalFound != 3 {
		t.Errorf("scoped TotalFound = %d, want 3 vue-guide matches", scoped.TotalFound)
	}
	if len(scoped.Results) != 2 {
		t.Errorf("scoped Results = %d, want the cap 2", len(scoped.Results))
	}

	if err := db.SetLibraryActive(ctx, "go-guide", false); err != nil {
		t.Fatalf("deactivate library: %v", err)
	}
	global, err := svc.SearchBudgeted(ctx, "", "deployment", BudgetOptions{Limit: 2})
	if err != nil {
		t.Fatalf("budgeted search after library deactivation: %v", err)
	}
	if global.TotalFound != 3 {
		t.Errorf("TotalFound = %d, want 3 (inactive library excluded from the count)", global.TotalFound)
	}

	if err := db.SetSectionActive(ctx, sectionC, false); err != nil {
		t.Fatalf("deactivate section: %v", err)
	}
	afterSectionToggle, err := svc.SearchBudgeted(ctx, "", "deployment", BudgetOptions{Limit: 2})
	if err != nil {
		t.Fatalf("budgeted search after section deactivation: %v", err)
	}
	if afterSectionToggle.TotalFound != 2 {
		t.Errorf("TotalFound = %d, want 2 (inactive section excluded from the count)", afterSectionToggle.TotalFound)
	}

	if err := db.SetSectionActive(ctx, sectionC, true); err != nil {
		t.Fatalf("reactivate section: %v", err)
	}
	recovered, err := svc.SearchBudgeted(ctx, "", "deployment", BudgetOptions{Limit: 2})
	if err != nil {
		t.Fatalf("budgeted search after reactivation: %v", err)
	}
	if recovered.TotalFound != 3 {
		t.Errorf("TotalFound = %d, want 3 after reactivation", recovered.TotalFound)
	}
}
