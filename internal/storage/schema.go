package storage

// Schema SQL for migration 1 (tables) and migration 2 (FTS5 index and
// triggers), matching the storage spec exactly. Each constant is a single
// executable statement.

const createLibrariesTable = `CREATE TABLE libraries (
	id          TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	version     TEXT NOT NULL DEFAULT '',
	description TEXT NOT NULL DEFAULT '',
	tags        TEXT NOT NULL DEFAULT '[]',
	is_active   INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
	sort_order  INTEGER NOT NULL DEFAULT 0,
	created_at  TEXT NOT NULL,
	updated_at  TEXT NOT NULL
)`

const createSectionsTable = `CREATE TABLE sections (
	id             INTEGER PRIMARY KEY AUTOINCREMENT,
	library_id     TEXT NOT NULL REFERENCES libraries (id) ON DELETE CASCADE,
	parent_id      INTEGER REFERENCES sections (id) ON DELETE CASCADE,
	title          TEXT NOT NULL,
	breadcrumb     TEXT NOT NULL,
	heading_level  INTEGER NOT NULL CHECK (heading_level BETWEEN 1 AND 6),
	content        TEXT NOT NULL,
	token_estimate INTEGER NOT NULL,
	sort_order     INTEGER NOT NULL,
	is_active      INTEGER NOT NULL DEFAULT 1 CHECK (is_active IN (0, 1)),
	created_at     TEXT NOT NULL,
	updated_at     TEXT NOT NULL
)`

const createSectionsLibraryIndex = `CREATE INDEX idx_sections_library_id ON sections (library_id)`

const createSectionsParentIndex = `CREATE INDEX idx_sections_parent_id ON sections (parent_id)`

const createLibrariesSortOrderIndex = `CREATE INDEX idx_libraries_sort_order ON libraries (sort_order)`

// The FTS5 table mirrors the spec: full-text over title, breadcrumb, and
// content, with section_id and library_id stored but not indexed.
const createSectionsFTS = `CREATE VIRTUAL TABLE sections_fts USING fts5 (
	title, breadcrumb, content,
	section_id UNINDEXED, library_id UNINDEXED,
	tokenize = 'unicode61 remove_diacritics 2'
)`

const createSectionsFTSInsertTrigger = `CREATE TRIGGER sections_fts_after_insert
AFTER INSERT ON sections
BEGIN
	INSERT INTO sections_fts (title, breadcrumb, content, section_id, library_id)
	VALUES (new.title, new.breadcrumb, new.content, new.id, new.library_id);
END`

const createSectionsFTSUpdateTrigger = `CREATE TRIGGER sections_fts_after_update
AFTER UPDATE OF title, breadcrumb, content ON sections
BEGIN
	DELETE FROM sections_fts WHERE section_id = old.id;
	INSERT INTO sections_fts (title, breadcrumb, content, section_id, library_id)
	VALUES (new.title, new.breadcrumb, new.content, new.id, new.library_id);
END`

const createSectionsFTSDeleteTrigger = `CREATE TRIGGER sections_fts_after_delete
AFTER DELETE ON sections
BEGIN
	DELETE FROM sections_fts WHERE section_id = old.id;
END`
