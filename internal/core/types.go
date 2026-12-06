package core

import "time"

// Library is the domain representation of a documentation library.
type Library struct {
	ID           string
	Name         string
	Version      string
	Description  string
	Tags         []string
	IsActive     bool
	SortOrder    int
	SectionCount int // active_sections_count, populated by ListLibraries
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Section is the domain representation of a documentation section.
type Section struct {
	ID            int64
	LibraryID     string
	ParentID      *int64
	Title         string
	Breadcrumb    string
	HeadingLevel  int
	Content       string
	TokenEstimate int
	SortOrder     int
	IsActive      bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// SectionNode is a tree node used when rendering section hierarchies.
type SectionNode struct {
	Section  *Section
	Children []*SectionNode
}

// SearchResult is one match returned by the search service.
type SearchResult struct {
	LibraryID   string
	LibraryName string
	SectionID   int64
	Breadcrumb  string
	Title       string
	Content     string
	Score       float64
}

// LibraryInput carries the fields for creating or updating a library.
type LibraryInput struct {
	Name        *string
	Version     *string
	Description *string
	Tags        *[]string
}

// SectionInput carries the fields for creating a section.
type SectionInput struct {
	LibraryID    string
	ParentID     *int64
	Title        string
	HeadingLevel int
	Content      string
}

// SectionUpdateInput carries the mutable section fields; nil leaves a field
// untouched.
type SectionUpdateInput struct {
	Title   *string
	Content *string
}
