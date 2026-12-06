package core

import (
	"testing"
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
	"github.com/risubrevis/docs-library-mcp/internal/testutil"
)

func newLibraryService(t *testing.T) (*LibraryService, *storage.DB) {
	t.Helper()
	db := testutil.NewMemoryDB(t)
	return NewLibraryService(db), db
}

func createLibrary(t *testing.T, service *LibraryService, name string) *Library {
	t.Helper()
	library, err := service.Create(serviceCtx, LibraryInput{Name: strPtr(name)})
	if err != nil {
		t.Fatalf("create library %q: %v", name, err)
	}
	return library
}

func TestCreateGeneratesSlugID(t *testing.T) {
	tests := []struct {
		name    string
		version string
		wantID  string
	}{
		{"Vue.js", "3.5", "vue-js-3-5"},
		{"PostgreSQL Handbook", "", "postgresql-handbook"},
		{"Go", "1.23", "go-1-23"},
	}

	for _, tt := range tests {
		t.Run(tt.name+"|"+tt.version, func(t *testing.T) {
			service, _ := newLibraryService(t)

			library, err := service.Create(serviceCtx, LibraryInput{
				Name:    strPtr(tt.name),
				Version: strPtr(tt.version),
			})
			if err != nil {
				t.Fatalf("create library: %v", err)
			}
			if library.ID != tt.wantID {
				t.Fatalf("generated id = %q, want %q", library.ID, tt.wantID)
			}
			if !library.IsActive {
				t.Error("created library should default to active")
			}
			if library.Tags == nil || len(library.Tags) != 0 {
				t.Errorf("created library tags = %#v, want an empty non-nil slice", library.Tags)
			}
			if library.CreatedAt.IsZero() || library.UpdatedAt.IsZero() {
				t.Error("created library should carry non-zero timestamps")
			}
		})
	}
}

func TestCreateValidatesInput(t *testing.T) {
	service, _ := newLibraryService(t)

	if _, err := service.Create(serviceCtx, LibraryInput{}); !IsValidation(err) {
		t.Fatalf("missing name: want validation error, got %v", err)
	}
	if _, err := service.Create(serviceCtx, LibraryInput{Name: strPtr("!!!")}); !IsValidation(err) {
		t.Fatalf("unsluggable name: want validation error, got %v", err)
	}
	if _, err := service.CreateWithID(serviceCtx, "", LibraryInput{Name: strPtr("Go")}); !IsValidation(err) {
		t.Fatalf("empty explicit id: want validation error, got %v", err)
	}
}

func TestCreateUsesExplicitID(t *testing.T) {
	service, _ := newLibraryService(t)

	library, err := service.CreateWithID(serviceCtx, "custom-lib", LibraryInput{Name: strPtr("Custom")})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	if library.ID != "custom-lib" {
		t.Fatalf("id = %q, want %q", library.ID, "custom-lib")
	}
}

func TestCreateRejectsDuplicateID(t *testing.T) {
	service, _ := newLibraryService(t)
	createLibrary(t, service, "vue")

	_, err := service.CreateWithID(serviceCtx, "vue", LibraryInput{Name: strPtr("Another")})
	requireDomainError(t, err, KindConflict, "library", "vue")
}

func TestGetReturnsStoredLibrary(t *testing.T) {
	service, _ := newLibraryService(t)

	created, err := service.Create(serviceCtx, LibraryInput{
		Name:        strPtr("Go"),
		Version:     strPtr("1.23"),
		Description: strPtr("standard library docs"),
		Tags:        &[]string{"backend"},
	})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}

	got, err := service.Get(serviceCtx, created.ID)
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if got.Name != "Go" || got.Version != "1.23" || got.Description != "standard library docs" {
		t.Fatalf("library fields drifted: %#v", got)
	}
	if len(got.Tags) != 1 || got.Tags[0] != "backend" {
		t.Fatalf("tags = %v, want [backend]", got.Tags)
	}
	if !got.IsActive {
		t.Error("library should stay active")
	}
}

func TestGetMissingLibrary(t *testing.T) {
	service, _ := newLibraryService(t)

	_, err := service.Get(serviceCtx, "ghost")
	requireDomainError(t, err, KindNotFound, "library", "ghost")
}

func TestListHidesInactiveByDefault(t *testing.T) {
	service, _ := newLibraryService(t)
	active := createLibrary(t, service, "active")
	inactive := createLibrary(t, service, "inactive")
	if _, err := service.Disable(serviceCtx, inactive.ID); err != nil {
		t.Fatalf("disable library: %v", err)
	}

	visible, err := service.List(serviceCtx, false)
	if err != nil {
		t.Fatalf("list libraries: %v", err)
	}
	if len(visible) != 1 || visible[0].ID != active.ID {
		t.Fatalf("default list = %v, want only [%s]", libraryIDs(visible), active.ID)
	}

	all, err := service.List(serviceCtx, true)
	if err != nil {
		t.Fatalf("list all libraries: %v", err)
	}
	if len(all) != 2 || all[0].ID != active.ID || all[1].ID != inactive.ID {
		t.Fatalf("full list = %v, want [%s %s]", libraryIDs(all), active.ID, inactive.ID)
	}
}

func libraryIDs(libraries []Library) []string {
	ids := make([]string, len(libraries))
	for i, library := range libraries {
		ids[i] = library.ID
	}
	return ids
}

func TestListPopulatesActiveSectionCount(t *testing.T) {
	service, db := newLibraryService(t)
	active := createLibrary(t, service, "active")
	disabled := createLibrary(t, service, "disabled")

	seedSectionRow(t, db, active.ID, "one", true)
	seedSectionRow(t, db, active.ID, "two", true)
	seedSectionRow(t, db, active.ID, "hidden", false)
	seedSectionRow(t, db, disabled.ID, "kept", true)
	seedSectionRow(t, db, disabled.ID, "dropped", false)
	if _, err := service.Disable(serviceCtx, disabled.ID); err != nil {
		t.Fatalf("disable library: %v", err)
	}

	all, err := service.List(serviceCtx, true)
	if err != nil {
		t.Fatalf("list all libraries: %v", err)
	}
	counts := map[string]int{}
	for _, library := range all {
		counts[library.ID] = library.SectionCount
	}
	if counts[active.ID] != 2 {
		t.Fatalf("active library count = %d, want 2 (only active sections)", counts[active.ID])
	}
	if counts[disabled.ID] != 1 {
		t.Fatalf("disabled library count = %d, want 1 (active sections regardless of library state)", counts[disabled.ID])
	}

	visible, err := service.List(serviceCtx, false)
	if err != nil {
		t.Fatalf("list active libraries: %v", err)
	}
	if len(visible) != 1 || visible[0].ID != active.ID || visible[0].SectionCount != 2 {
		t.Fatalf("default list entry = %#v, want only the active library with count 2", visible)
	}
}

func TestUpdateAppliesProvidedFieldsOnly(t *testing.T) {
	service, _ := newLibraryService(t)
	library, err := service.Create(serviceCtx, LibraryInput{
		Name:        strPtr("Go"),
		Version:     strPtr("1.23"),
		Description: strPtr("intro"),
		Tags:        &[]string{"lang"},
	})
	if err != nil {
		t.Fatalf("create library: %v", err)
	}
	before, err := service.Get(serviceCtx, library.ID)
	if err != nil {
		t.Fatalf("get library: %v", err)
	}

	time.Sleep(10 * time.Millisecond) // timestamp granularity could hide the refresh otherwise
	updated, err := service.Update(serviceCtx, library.ID, LibraryInput{Description: strPtr("handbook")})
	if err != nil {
		t.Fatalf("update library: %v", err)
	}
	if updated.Description != "handbook" {
		t.Fatalf("description = %q, want %q", updated.Description, "handbook")
	}
	if updated.Name != "Go" || updated.Version != "1.23" {
		t.Fatalf("untouched fields drifted: name=%q version=%q", updated.Name, updated.Version)
	}
	if len(updated.Tags) != 1 || updated.Tags[0] != "lang" {
		t.Fatalf("tags drifted: %v", updated.Tags)
	}
	if !updated.UpdatedAt.After(before.UpdatedAt) {
		t.Fatalf("updated_at = %v, want strictly after %v", updated.UpdatedAt, before.UpdatedAt)
	}
}

func TestUpdateWithoutFieldsIsNoop(t *testing.T) {
	service, _ := newLibraryService(t)
	library := createLibrary(t, service, "go")
	before, err := service.Get(serviceCtx, library.ID)
	if err != nil {
		t.Fatalf("get library: %v", err)
	}

	updated, err := service.Update(serviceCtx, library.ID, LibraryInput{})
	if err != nil {
		t.Fatalf("no-op update: %v", err)
	}
	if !updated.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("no-op update refreshed updated_at: %v != %v", updated.UpdatedAt, before.UpdatedAt)
	}
}

func TestUpdateValidationAndMissingLibrary(t *testing.T) {
	service, _ := newLibraryService(t)

	if _, err := service.Update(serviceCtx, "go", LibraryInput{Name: strPtr("")}); !IsValidation(err) {
		t.Fatalf("empty name: want validation error, got %v", err)
	}
	if _, err := service.Update(serviceCtx, "ghost", LibraryInput{Name: strPtr("renamed")}); !IsNotFound(err) {
		t.Fatalf("unknown library: want not-found error, got %v", err)
	}
}

func TestReorderNormalizesPositions(t *testing.T) {
	service, _ := newLibraryService(t)
	alpha := createLibrary(t, service, "alpha")
	beta := createLibrary(t, service, "beta")
	gamma := createLibrary(t, service, "gamma")

	if _, err := service.Reorder(serviceCtx, alpha.ID, 2); err != nil {
		t.Fatalf("reorder library: %v", err)
	}
	ordered, err := service.List(serviceCtx, false)
	if err != nil {
		t.Fatalf("list libraries: %v", err)
	}
	got := libraryIDs(ordered)
	want := []string{beta.ID, gamma.ID, alpha.ID}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] {
		t.Fatalf("order = %v, want %v", got, want)
	}
	for position, library := range ordered {
		if library.SortOrder != position {
			t.Fatalf("library %s sort_order = %d, want %d", library.ID, library.SortOrder, position)
		}
	}

	// Positions beyond the list clamp to the last slot.
	if _, err := service.Reorder(serviceCtx, gamma.ID, 100); err != nil {
		t.Fatalf("reorder beyond the end: %v", err)
	}
	afterClamp, err := service.List(serviceCtx, false)
	if err != nil {
		t.Fatalf("list libraries: %v", err)
	}
	final := libraryIDs(afterClamp)
	if len(final) != 3 || final[0] != beta.ID || final[1] != alpha.ID || final[2] != gamma.ID {
		t.Fatalf("order after clamp = %v, want [%s %s %s]", final, beta.ID, alpha.ID, gamma.ID)
	}
}

func TestReorderMissingLibrary(t *testing.T) {
	service, _ := newLibraryService(t)

	_, err := service.Reorder(serviceCtx, "ghost", 0)
	requireDomainError(t, err, KindNotFound, "library", "ghost")
}

func TestEnableDisableToggle(t *testing.T) {
	service, _ := newLibraryService(t)
	library := createLibrary(t, service, "go")

	disabled, err := service.Disable(serviceCtx, library.ID)
	if err != nil {
		t.Fatalf("disable library: %v", err)
	}
	if disabled.IsActive {
		t.Fatal("library should be inactive after disable")
	}
	got, err := service.Get(serviceCtx, library.ID)
	if err != nil {
		t.Fatalf("get library: %v", err)
	}
	if got.IsActive {
		t.Fatal("disable should persist")
	}

	enabled, err := service.Enable(serviceCtx, library.ID)
	if err != nil {
		t.Fatalf("enable library: %v", err)
	}
	if !enabled.IsActive {
		t.Fatal("library should be active again after enable")
	}
}

func TestEnableDisableMissingLibrary(t *testing.T) {
	service, _ := newLibraryService(t)

	if _, err := service.Disable(serviceCtx, "ghost"); !IsNotFound(err) {
		t.Fatalf("disable: want not-found error, got %v", err)
	}
	if _, err := service.Enable(serviceCtx, "ghost"); !IsNotFound(err) {
		t.Fatalf("enable: want not-found error, got %v", err)
	}
}

func TestDeleteCascadesToSections(t *testing.T) {
	service, db := newLibraryService(t)
	library := createLibrary(t, service, "go")
	seedSectionRow(t, db, library.ID, "intro", true)
	seedSectionRow(t, db, library.ID, "deep", true)

	if err := service.Delete(serviceCtx, library.ID); err != nil {
		t.Fatalf("delete library: %v", err)
	}
	if _, err := service.Get(serviceCtx, library.ID); !IsNotFound(err) {
		t.Fatalf("library still retrievable after delete: %v", err)
	}
	remaining, err := db.ListSections(serviceCtx, library.ID)
	if err != nil {
		t.Fatalf("list sections of deleted library: %v", err)
	}
	if len(remaining) != 0 {
		t.Fatalf("delete left %d section(s) behind", len(remaining))
	}
	if err := service.Delete(serviceCtx, library.ID); !IsNotFound(err) {
		t.Fatalf("second delete: want not-found error, got %v", err)
	}
}
