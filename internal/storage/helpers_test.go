package storage_test

import (
	"time"

	"github.com/risubrevis/docs-library-mcp/internal/storage"
)

var seedTime = time.Date(2025, 6, 15, 10, 30, 0, 0, time.UTC)

func testLibrary(id string) storage.Library {
	return storage.Library{
		ID:          id,
		Name:        "Library " + id,
		Version:     "1.0.0",
		Description: "Test library " + id,
		Tags:        []string{"docs", id},
		IsActive:    true,
		CreatedAt:   seedTime,
		UpdatedAt:   seedTime,
	}
}

func testSection(libraryID, title string, parentID *int64, sortOrder int) storage.Section {
	return storage.Section{
		LibraryID:     libraryID,
		ParentID:      parentID,
		Title:         title,
		Breadcrumb:    title,
		HeadingLevel:  2,
		Content:       "content of " + title,
		TokenEstimate: len("content of "+title) / 4,
		SortOrder:     sortOrder,
		IsActive:      true,
		CreatedAt:     seedTime,
		UpdatedAt:     seedTime,
	}
}

func intPtr(v int64) *int64 { return &v }

func strPtr(v string) *string { return &v }

func libraryIDs(libraries []storage.Library) []string {
	ids := make([]string, 0, len(libraries))
	for _, lib := range libraries {
		ids = append(ids, lib.ID)
	}
	return ids
}

func libraryOrders(libraries []storage.Library) []int {
	orders := make([]int, 0, len(libraries))
	for _, lib := range libraries {
		orders = append(orders, lib.SortOrder)
	}
	return orders
}

func sectionIDs(sections []storage.Section) []int64 {
	ids := make([]int64, 0, len(sections))
	for _, sec := range sections {
		ids = append(ids, sec.ID)
	}
	return ids
}

func sectionTitles(sections []storage.Section) []string {
	titles := make([]string, 0, len(sections))
	for _, sec := range sections {
		titles = append(titles, sec.Title)
	}
	return titles
}

func sectionOrders(sections []storage.Section) []int {
	orders := make([]int, 0, len(sections))
	for _, sec := range sections {
		orders = append(orders, sec.SortOrder)
	}
	return orders
}

func sectionsWithParent(sections []storage.Section, parentID int64) []storage.Section {
	children := make([]storage.Section, 0, len(sections))
	for _, sec := range sections {
		if sec.ParentID != nil && *sec.ParentID == parentID {
			children = append(children, sec)
		}
	}
	return children
}
