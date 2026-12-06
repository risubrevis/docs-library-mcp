package storage

import "time"

// Library is a documentation library record. ID is the human-readable slug.
type Library struct {
	ID          string
	Name        string
	Version     string
	Description string
	Tags        []string
	IsActive    bool
	SortOrder   int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Section is one parsed documentation chunk. ParentID is nil for top-level
// sections; the remaining fields mirror the sections table.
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

// LibraryUpdate carries the mutable library fields; nil leaves a field
// untouched. updated_at is refreshed on every successful update.
type LibraryUpdate struct {
	Name        *string
	Version     *string
	Description *string
	Tags        *[]string
}

// SectionUpdate carries the mutable section fields; nil leaves a field
// untouched. Supplying Content recalculates token_estimate.
type SectionUpdate struct {
	Title        *string
	Breadcrumb   *string
	HeadingLevel *int
	Content      *string
}
