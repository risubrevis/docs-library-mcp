# storage-and-search Specification

## Purpose

Defines the durable storage model for documentation libraries and their hierarchical, ordered sections, together with activation control and relevance-ranked full-text search, so agents and management tools consistently see the same up-to-date, active-only documentation.

## Requirements

### Requirement: Library records with human-readable identifiers
The system SHALL store documentation libraries, each identified by a unique, human-readable identifier generated from the library name and version. Each library record SHALL carry a name, a version, a description, a set of tags, an activation flag, a display order, and creation and update timestamps. Description and tags SHALL be retained so agents can choose which library to query.

#### Scenario: Identifier derived from name and version
- **WHEN** a library is created with the name "Vue" and version "3"
- **THEN** it is assigned a unique, human-readable identifier derived from the name and version, such as "vue-3"

#### Scenario: Optional fields default safely
- **WHEN** a library is created without an explicit description or tags
- **THEN** the description is stored as empty and the tag set is stored as empty, and the creation succeeds

### Requirement: Library record updates
The system SHALL support updating a library's name, version, description, tags, and display order. Every successful update SHALL refresh the update timestamp while leaving all other stored data intact.

#### Scenario: Update refreshes the update timestamp
- **WHEN** an existing library's description is changed
- **THEN** the stored library shows the new description and an update timestamp later than its creation timestamp

### Requirement: Library deletion cascades to sections
Deleting a library MUST delete every section that belongs to it, including all nested descendant sections, so that no orphaned sections remain.

#### Scenario: Deleting a library removes all its sections
- **WHEN** a library that contains top-level and nested sections is deleted
- **THEN** all of its sections are removed and none of them remain retrievable

### Requirement: Section hierarchy with breadcrumbs
Sections MUST form a tree in which each section either has a parent section or is a top-level section within its library. Each section SHALL record its heading level from 1 to 6 and a breadcrumb containing its full ancestor path joined by a separator, such as "Reactivity > Watchers > watchEffect".

#### Scenario: Child breadcrumb extends the parent breadcrumb
- **WHEN** a section "watchEffect" is created under the parent "Watchers", which itself sits under "Reactivity"
- **THEN** the new section's breadcrumb is "Reactivity > Watchers > watchEffect" and its heading level reflects its nesting depth

#### Scenario: Top-level breadcrumb contains only the section title
- **WHEN** a section without a parent is created
- **THEN** its breadcrumb equals its own title

#### Scenario: Deleting a parent section removes its descendants
- **WHEN** a section that has child sections is deleted
- **THEN** all of its descendant sections are deleted as well

### Requirement: Strict ordering of libraries and sections
Libraries and sections SHALL each carry an explicit integer display order, and the system MUST keep that ordering consistent with unique, strictly ordered positions after every change. Management interfaces MUST be able to reorder records (for example by drag-and-drop) and have the new order persist for subsequent listings. Library listings MUST additionally support filtering by free text and exact tag, ordering by name, creation time, or active-section count in either direction, and a bounded page window that reports the absolute count of matching rows.

#### Scenario: Reordering a section keeps sibling order consistent
- **WHEN** a section is moved to a different position among its siblings
- **THEN** the section occupies the requested position and all sibling order values remain unique and strictly ordered

#### Scenario: Reordering a library persists
- **WHEN** libraries are reordered through a management interface
- **THEN** the new display order is stored and reflected in subsequent library listings

#### Scenario: Filtered, sorted, and paged library views
- **WHEN** a library listing requests matching by free text or exact tag, a supported ordering by manual position, name, creation time, or active-section count (ascending or descending, with a deterministic tie-break), or a page window
- **THEN** storage returns exactly the matching rows in the requested order and reports the absolute count of matching rows, independent of the page window; free-text matching and the name tie-break compare case-insensitively for ASCII letters A-Z/a-z only (SQLite LOWER() semantics)

### Requirement: Token estimates for context budgeting
Every section SHALL store a token estimate approximating the number of tokens its content occupies, and that estimate MUST be recalculated whenever the section's content changes, so consumers can control context window usage before fetching documentation.

#### Scenario: Estimate scales with content size
- **WHEN** two sections are stored, one with short content and one with substantially longer content
- **THEN** both carry positive token estimates and the longer section's estimate is greater than the shorter one's

### Requirement: Soft activation and deactivation
Libraries and sections SHALL each support an activation flag that behaves as a soft switch. Deactivated records MUST be excluded from agent-facing search and documentation queries, while remaining visible and editable through management interfaces such as the CLI and web UI.

#### Scenario: Deactivated library hidden from agents, visible to management
- **WHEN** a library is deactivated
- **THEN** none of its sections appear in agent-facing search or documentation queries, while the library remains listed and editable through the CLI and web UI

#### Scenario: Deactivated section hidden from agents, visible to management
- **WHEN** a section is deactivated within an otherwise active library
- **THEN** the section is excluded from agent-facing results but remains visible through management interfaces

#### Scenario: Reactivating a library restores visibility
- **WHEN** a deactivated library is activated again
- **THEN** it and its sections become eligible for agent-facing search and documentation queries again

#### Scenario: Reactivating a section restores visibility
- **WHEN** a deactivated section is activated again within an active library
- **THEN** the section becomes eligible for agent-facing search and documentation queries again

### Requirement: Search honors active records only
Full-text search over section titles, breadcrumbs, and content MUST consider only sections whose library is active and that are themselves active. Inactive libraries and inactive sections MUST NOT appear in search results, even when their text matches the query.

#### Scenario: Inactive library excluded from results
- **WHEN** a query matches text present in both an active library and a deactivated library
- **THEN** only the match from the active library is returned

#### Scenario: Inactive section excluded from results
- **WHEN** a query matches the content of a deactivated section in an active library
- **THEN** that section is not returned

### Requirement: Relevance-ranked search results
Search results SHALL be ranked by textual relevance using BM25 ranking so that the best-matching sections come first, and each result SHALL identify its library and section so consumers can retrieve the full documentation. Search MUST support skipping ranked results with an offset while the reported total stays the absolute match count for the same filter.

#### Scenario: Results ordered by descending relevance
- **WHEN** a query matches multiple sections with differing match strengths
- **THEN** results are returned in descending relevance (BM25) order

#### Scenario: Results identify their origin
- **WHEN** a search returns a match
- **THEN** the result identifies the library and the section it originated from

#### Scenario: Offset paging leaves the total absolute
- **WHEN** a search is executed with an offset over the ranked results
- **THEN** the returned page starts at the ranked position given by the offset and the reported total remains the absolute match count, independent of the offset and page size

### Requirement: Search index stays synchronized
The search index MUST remain consistent with stored sections: creating, updating, or deleting a section SHALL be reflected in subsequent search results without any manual reindexing step.

#### Scenario: Content update becomes searchable
- **WHEN** a section's content is updated to include a distinctive term
- **THEN** a subsequent search for that term returns this section

#### Scenario: Deletion removes a section from results
- **WHEN** a section that previously matched a query is deleted
- **THEN** it no longer appears in search results for that query
