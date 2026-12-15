# web-ui-and-api Specification

## Purpose

Defines the observable behavior of the embedded web user interface and its REST API for managing documentation libraries and sections, bulk importing markdown with verification, exporting libraries, and testing documentation search.

## Requirements

### Requirement: Library REST API
The REST API MUST expose endpoints under /api/libraries to list, create, read, update, and delete libraries, to toggle a library's active state, and to update a library's sort order. The list endpoint MUST support optional free-text filtering, exact-tag filtering, active-state filtering, ordering, and offset pagination, and MUST report the absolute count of matching libraries. All API responses MUST be JSON.

#### Scenario: List active libraries
- **WHEN** a client requests the library list without extra parameters
- **THEN** the API responds with HTTP 200 and JSON containing the active libraries

#### Scenario: Include inactive libraries
- **WHEN** the list request sets the all query parameter to true
- **THEN** the JSON response additionally contains inactive libraries

#### Scenario: Filter the library list by free text
- **WHEN** the list request sets the q query parameter to a search term
- **THEN** only libraries whose name or description contains the term, case-insensitively, are returned

#### Scenario: Case-insensitive matching is ASCII-based
- **WHEN** the q query parameter or the name ordering ties on names differing only in letter case
- **THEN** only ASCII letters A-Z/a-z compare case-insensitively (SQLite LOWER() semantics); letters outside that range, for example Cyrillic, compare case-sensitively

#### Scenario: Filter the library list by tag
- **WHEN** the list request sets the tag query parameter
- **THEN** only libraries carrying exactly that tag are returned

#### Scenario: Filter the library list by active state
- **WHEN** the list request sets the active query parameter to active, inactive, or all
- **THEN** the response contains only libraries in that state, defaulting to active when the parameter is absent

#### Scenario: Sort the library list
- **WHEN** the list request sets the sort query parameter to manual, name, -name, created, -created, sections, or -sections
- **THEN** the response lists the matching libraries in that ordering, with manual as the default manual display order

#### Scenario: Page through the library list
- **WHEN** the list request sets the page and per_page query parameters
- **THEN** the response returns the requested window of matching libraries together with the absolute matching total and the applied page numbers

#### Scenario: List libraries without pagination
- **WHEN** the list request sets neither the page nor the per_page parameter
- **THEN** every matching library is returned unpaginated, with the response reporting page 1 and per_page 0

#### Scenario: Explicit per_page below one is not unpaginated
- **WHEN** the list request supplies page together with an explicit per_page of 0 or any value below 1
- **THEN** the request is treated as a paged window with the default per_page of 20, because the unpaginated mode applies only when neither page nor per_page is present

#### Scenario: Reject invalid list parameters
- **WHEN** the list request carries an unknown sort or active value, a non-integer page or per_page, or a free-text query above the supported length
- **THEN** the API responds with HTTP 400 and a validation error

#### Scenario: Create a library
- **WHEN** a client submits valid library metadata
- **THEN** the library is created and the response contains the stored record with HTTP 201

#### Scenario: Update library metadata
- **WHEN** a client submits updated metadata for an existing library
- **THEN** the change is persisted and the response contains the updated record with HTTP 200

#### Scenario: Delete a library
- **WHEN** a client deletes an existing library by id
- **THEN** the library is removed and no longer appears in subsequent listings

#### Scenario: Toggle library active state
- **WHEN** the active state of an existing library is toggled
- **THEN** the response reflects the new state and subsequent listings are consistent with it

#### Scenario: Update library sort order
- **WHEN** a new sort-order value is submitted for an existing library
- **THEN** the order is persisted and subsequent listings present libraries in the new order

### Requirement: Section REST API
The REST API MUST provide endpoints under /api/libraries/:id/sections to list, create, read, update, and delete sections of a library, to toggle a section's active state, and to move a section within the section tree. All API responses MUST be JSON.

#### Scenario: List sections of a library
- **WHEN** a client requests the sections of an existing library
- **THEN** the API responds with HTTP 200 and JSON containing the library's sections

#### Scenario: Create a section
- **WHEN** a client submits valid section data for an existing library
- **THEN** the section is created and the response contains the stored record with HTTP 201

#### Scenario: Update a section
- **WHEN** a client submits updated content or metadata for an existing section
- **THEN** the change is persisted and the response contains the updated record with HTTP 200

#### Scenario: Delete a section
- **WHEN** a client deletes an existing section by id
- **THEN** the section is removed from the library's section tree

#### Scenario: Toggle section active state
- **WHEN** the active state of an existing section is toggled
- **THEN** the response reflects the new state and subsequent listings are consistent with it

#### Scenario: Reorder a section with up or down direction
- **WHEN** a move request specifies direction up or down for an existing section
- **THEN** the section's position changes among its siblings and the change persists

#### Scenario: Move a section under a new parent
- **WHEN** a move request specifies a new parent for an existing section
- **THEN** the section becomes a child of that parent and the tree change persists

### Requirement: Pre-import verification
The REST API MUST provide a verification endpoint (/api/import/verify) that validates markdown before import. It MUST report the section structure the import would produce together with warnings and statistics, without modifying any stored data.

#### Scenario: Verify markdown before import
- **WHEN** markdown content is submitted for verification
- **THEN** the response contains the prospective section tree and import statistics, and no stored data is changed

#### Scenario: Report verification warnings
- **WHEN** the submitted content would produce warnings during import
- **THEN** each warning is included in the verification response

### Requirement: Markdown import execution
The REST API MUST provide an import endpoint (/api/import) that imports markdown content in a caller-selected mode of create, upsert, or replace, and MUST report the result for each imported file.

#### Scenario: Import in create mode
- **WHEN** an import is executed with the create mode
- **THEN** the imported content is stored as new entries

#### Scenario: Import in upsert mode
- **WHEN** an import is executed with the upsert mode
- **THEN** matching existing entries are updated and the remaining content is stored as new entries

#### Scenario: Import in replace mode
- **WHEN** an import is executed with the replace mode
- **THEN** the existing target content is replaced with the imported content

#### Scenario: Per-file results for bulk import
- **WHEN** an import request contains multiple markdown files
- **THEN** the response reports the outcome for each file individually

### Requirement: Library markdown export
The REST API MUST provide an export endpoint (/api/libraries/:id/export) that returns a library's current content as a markdown document.

#### Scenario: Export a library
- **WHEN** export is requested for an existing library
- **THEN** a markdown (.md) document containing the library's current content is returned

### Requirement: Documentation search API
The REST API MUST provide a search endpoint (/api/search) that accepts a library identifier, a query string, a result limit, a maximum character limit, and an optional offset, and returns matching document fragments with relevance scores and markdown responses. The reported total match count MUST stay the absolute number of matches, independent of the offset and the returned page.

#### Scenario: Search returns scored results
- **WHEN** a search is executed against a selected library with a query
- **THEN** the response contains matching results, each with a relevance (BM25) score and markdown response text

#### Scenario: Maximum character limit is honored
- **WHEN** a search is executed with a max_chars limit
- **THEN** every returned response text is at most that many characters long

#### Scenario: Result count limit is honored
- **WHEN** a search is executed with a result limit
- **THEN** no more than that number of results is returned

#### Scenario: Offset skips ranked results
- **WHEN** a search is executed with an offset
- **THEN** the returned page starts at the ranked match at that offset and the response echoes the applied (clamped) offset

#### Scenario: Total found is independent of paging
- **WHEN** a search is executed with an offset, whether the result page comes back full, short, or beyond the matches
- **THEN** total_found still reports the absolute number of matches for the same query, not the page size

#### Scenario: Search with no matches
- **WHEN** a query matches nothing in the selected library
- **THEN** the API responds with HTTP 200 and an empty result list

### Requirement: Single-page application serving
The application MUST serve the web UI as a single-page application at the server root. Any route not matched by the API MUST fall back to the application index document, and all UI assets MUST be served by the application itself.

#### Scenario: Serve the application root
- **WHEN** a browser opens the server root URL
- **THEN** the web UI loads

#### Scenario: SPA route fallback
- **WHEN** a browser requests an application route that has no API or file match
- **THEN** the server serves the application index document so the SPA can handle the route, instead of a 404

#### Scenario: Fully local assets
- **WHEN** the web UI loads with no internet connectivity
- **THEN** it renders completely and functions, because scripts, styles, fonts, and icons are all served by the application itself

### Requirement: Library management UI
The web UI MUST let the user list libraries with search and filter, create and edit library metadata, toggle a library's active state with a single click, reorder libraries by drag-and-drop, delete a library after confirmation, and export a library as a markdown file.

#### Scenario: Filter the library list
- **WHEN** the user types a search term in the library list
- **THEN** only matching libraries remain visible

#### Scenario: One-click active toggle
- **WHEN** the user clicks the active toggle on a library row
- **THEN** the library's active state flips immediately and persists

#### Scenario: Drag-and-drop reordering persists
- **WHEN** the user drags a library onto a new position in the list
- **THEN** the new order is saved and still applies after a page reload

#### Scenario: Delete requires confirmation
- **WHEN** the user issues a library delete
- **THEN** the UI requires an explicit confirmation before removing it, and declining cancels the deletion

#### Scenario: Export from the UI
- **WHEN** the user triggers export on a library
- **THEN** the browser receives the library's markdown (.md) document

### Requirement: Section management UI
The web UI MUST present the sections of a library as a navigable tree, support create, edit, delete with confirmation, and active toggle, support reordering via up/down controls, drag-and-drop, and parent changes, and show a live markdown preview of the selected section.

#### Scenario: Tree navigation
- **WHEN** the user selects a section in the tree
- **THEN** its markdown content is opened for editing and preview

#### Scenario: Live preview while editing
- **WHEN** the user edits a section's markdown content
- **THEN** the rendered preview updates live, with code blocks rendered with syntax highlighting

#### Scenario: Reorder with up and down controls
- **WHEN** the user moves a section with the up or down control
- **THEN** the new position is saved and reflected in the tree

#### Scenario: Change a section's parent by drag-and-drop
- **WHEN** the user drags a section onto another section
- **THEN** the dragged section becomes a child of the target and the change persists

#### Scenario: Section deletion requires confirmation
- **WHEN** the user issues a section delete
- **THEN** the UI requires an explicit confirmation before removing it

### Requirement: Bulk import UI
The web UI MUST let the user start an import by dropping multiple .md files or by pasting markdown, MUST run verification and display the prospective section tree, warnings, statistics, and per-file results before applying, and MUST let the user choose the import mode.

#### Scenario: Drop multiple markdown files
- **WHEN** the user drops several .md files onto the import area
- **THEN** verification runs first and the UI shows the prospective section tree, warnings, and statistics

#### Scenario: Import by pasting markdown
- **WHEN** the user pastes markdown content into the import form
- **THEN** the same verification flow runs before anything is applied

#### Scenario: Choose import mode
- **WHEN** the user prepares an import
- **THEN** the UI lets them choose create, upsert, or replace before applying

#### Scenario: Show per-file results
- **WHEN** an import of multiple files is applied
- **THEN** the UI reports the outcome for each file individually

### Requirement: Home dashboard UI
The web UI MUST provide a home dashboard that hosts the library catalog browsing — with filtering by free text, tag, and active state, sorting, and pagination over the library list — and the search playground, which lets the user select a library (or every active library), enter a query with configurable result and character limits, move through results with offset pagination, and view them with their BM25 relevance scores and markdown responses.

#### Scenario: Browse and narrow the library catalog
- **WHEN** the user filters, sorts, or pages the library list on the home dashboard
- **THEN** the visible libraries reflect the chosen filters and the UI shows how many libraries match in total

#### Scenario: Run a query from the dashboard playground
- **WHEN** the user selects a library (or all active libraries), enters a query, and runs the search
- **THEN** the matching results are shown with BM25 scores and markdown response text

#### Scenario: Page through playground results
- **WHEN** the user advances to the next page of playground results
- **THEN** the query repeats with an offset so the next ranked slice is displayed, while the shown match total stays the absolute count

#### Scenario: Dashboard respects limits
- **WHEN** the user sets a result limit or a maximum character value for the playground query
- **THEN** the displayed results honor those limits

### Requirement: Icon rendering
The web UI MUST render all icons from a bundled icon set and MUST NOT display emoji characters as icons in any view.

#### Scenario: Icons come from the bundled set
- **WHEN** any view of the web UI is rendered
- **THEN** all graphical icons come from the bundled vector icon set and no emoji is used as an icon

### Requirement: API error status codes
The REST API MUST return standard HTTP status codes: 200 for success, 201 for creation, 400 for invalid requests, 404 for unknown resources, 409 for state conflicts, and 500 for server-side failures.

#### Scenario: Invalid request payload
- **WHEN** a request is submitted with missing or invalid fields
- **THEN** the API responds with HTTP 400 and an error indication

#### Scenario: Unknown resource
- **WHEN** any endpoint is addressed with an id that does not exist
- **THEN** the API responds with HTTP 404

#### Scenario: State conflict
- **WHEN** a request conflicts with the current stored state
- **THEN** the API responds with HTTP 409

#### Scenario: Server-side failure
- **WHEN** an unexpected server-side failure prevents a request from completing
- **THEN** the API responds with HTTP 500
