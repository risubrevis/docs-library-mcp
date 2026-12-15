# web-ui-and-api (delta)

## MODIFIED Requirements

### Requirement: Home dashboard UI
The web UI MUST provide a home dashboard that hosts the library catalog browsing — with filtering by free text, tag, and active state, sorting, and pagination over the library list. The dashboard MUST offer a one-action path to the dedicated search page pre-scoped to a chosen library. The search playground itself lives on its own route (see Search playground view).

#### Scenario: Browse and narrow the library catalog
- **WHEN** the user filters, sorts, or pages the library list on the home dashboard
- **THEN** the visible libraries reflect the chosen filters and the UI shows how many libraries match in total

#### Scenario: Jump to the search page for a library
- **WHEN** the user triggers the search action on a library row
- **THEN** the router navigates to the search page with that library preselected in its URL

#### Scenario: Page-sized catalog pagination
- **WHEN** the library catalog holds more entries than the current page size (20 per page by default; options 20/50/100)
- **THEN** numbered pagination controls appear and each page carries the chosen number of entries, while fully fitting lists hide the controls

## ADDED Requirements

### Requirement: Search playground view
The SPA MUST provide a dedicated search playground page at the `/search` route that lets the user select a library (or every active library), enter a query with configurable result and character limits, run the search, move through results with offset pagination, and review results with their BM25 relevance scores, the full section markdown, and the exact `query_docs` output that MCP clients receive (rendered and raw views with copy). The page MUST serialize the query, library, and budget parameters into the URL, hydrate them on load, and automatically run the search once when the URL carries a query.

#### Scenario: Dedicated search route
- **WHEN** the user opens `/search` from the sidebar, the command palette, the `g s` shortcut, or a library row on the dashboard
- **THEN** the search playground page renders with the search form and any preselected library from the URL

#### Scenario: Shared search link re-runs the query
- **WHEN** the user opens a URL of the form `/search?q=<query>\u0026library=<id>\u0026limit=<n>\u0026max_chars=<n>`
- **THEN** the page hydrates those values and automatically executes the search once, showing the ranked results

#### Scenario: Page through playground results
- **WHEN** the user advances to the next page of playground results
- **THEN** the query repeats with an offset so the next ranked slice is displayed, while the shown match total stays the absolute count

#### Scenario: Pager only for multi-page results
- **WHEN** a search response fits on a single page (up to the 20-results-per-page default)
- **THEN** the pager arrows are hidden while the match count stays visible; once results span more than a page, the pager advances through them in pages of up to 20

#### Scenario: Review the MCP output payload
- **WHEN** the user inspects the `query_docs` markdown panel
- **THEN** both the rendered markdown and the raw text of the exact response are available to copy

### Requirement: Design system and theming
The SPA MUST style all views and reusable components from a shared semantic design-token stylesheet (canvas, surface, border, foreground/muted text, accent, danger, warning roles), and MUST support light and dark themes driven by a persisted user preference that defaults to the system setting and is applied without a page reload.

#### Scenario: Theme toggle applies instantly
- **WHEN** the user switches the theme in the sidebar
- **THEN** the entire application recolors for the chosen theme without a page reload

#### Scenario: Theme preference persists
- **WHEN** the user reloads the page after choosing a theme
- **THEN** the previously chosen theme is active again, falling back to the system setting when no choice was made

### Requirement: Keyboard-first controls
The SPA MUST expose core desktop shortcuts that do not fire while the user is typing in a text field, except explicitly scoped combinations: Ctrl/Cmd+K opens the command palette; `/` focuses the library search on the dashboard; `n` starts creating a library on the dashboard or a section in the section manager; Ctrl/Cmd+S saves unsaved section edits; `g h` and `g i` navigate to Home and Import; Escape closes dialogs.

#### Scenario: Global navigation shortcuts
- **WHEN** the user presses `g h` or `g i` outside of a text field
- **THEN** the router navigates to the Home or Import view respectively

#### Scenario: Contextual create shortcut
- **WHEN** the user presses `n` on the dashboard
- **THEN** the new-library dialog opens; in the section manager, the new-section form opens instead

#### Scenario: Save shortcut
- **WHEN** the user presses Ctrl/Cmd+S in the section editor with unsaved edits
- **THEN** the section is saved and the default browser save dialog is suppressed

### Requirement: Command palette
The SPA MUST provide a keyboard-driven command palette listing navigation commands, creation actions, and the theme toggle, plus a searchable list of libraries that navigates to the section manager when selected.

#### Scenario: Execute a palette entry
- **WHEN** the user opens the palette with Ctrl/Cmd+K, types a filter, and presses Enter on a highlighted entry
- **THEN** the corresponding action runs and the palette closes

### Requirement: URL state persistence
The dashboard MUST serialize its active filters (search query, active-state filter, tag, sort, page) into the URL query and restore them on load; the section manager MUST deep-link the currently selected section so a reload or shared URL reopens the same section.

#### Scenario: Refresh restores dashboard filters
- **WHEN** the user filters, sorts, or paginates the library list and then reloads the page
- **THEN** the same filtered view is restored from the URL query

#### Scenario: Deep link to a section
- **WHEN** the user opens a dashboard URL of the form `/libraries/:id?section=:sid`
- **THEN** the section manager selects and opens that section

### Requirement: Dialog behavior
Dialogs MUST be teleported overlays with `role="dialog"` and `aria-modal`, close on Escape and on backdrop clicks, trap keyboard focus while open, and restore focus to the previously focused element when closed. Deletion and other destructive actions still require explicit confirmation.

#### Scenario: Escape closes a dialog
- **WHEN** the user presses Escape while a dialog is open
- **THEN** the dialog closes, focus returns to the element that opened it, and no destructive action is performed

### Requirement: Toast notifications
The SPA MUST provide toast notifications for transient success and failure feedback that auto-dismiss and can be dismissed manually, complementing inline messages that remain contextual to their forms.

#### Scenario: Toast after save
- **WHEN** a save, import, or similar mutation completes
- **THEN** a success toast announces the outcome and disappears automatically

### Requirement: Adjustable desktop layouts
The section manager MUST render the section tree and editor side by side filling the viewport height with a draggable divider whose position persists across reloads, scrolling each pane independently. The markdown editor MUST offer write, preview, and split view modes plus a formatting toolbar and an adjustable height driven by its pane.

#### Scenario: Resize the split panes
- **WHEN** the user drags the divider between the tree and the editor
- **THEN** each pane resizes, only the hovered pane scrolls, and the ratio is restored after a reload

### Requirement: Unsaved change protection
The section editor MUST detect unsaved drafts and prompt the user before discarding them when switching sections, navigating away, or closing the page.

#### Scenario: Warn on navigation with unsaved edits
- **WHEN** the user edits a section and then navigates away without saving
- **THEN** the user is prompted to continue or stay, and the draft survives choosing to stay

### Requirement: Import session resilience
The bulk-import flow MUST allow re-verifying an individual entry whose verification failed without removing and re-adding it, and MUST ask for confirmation before clearing the pending document list.

#### Scenario: Re-verify a failed entry
- **WHEN** verification of an entry fails and the user clicks its re-verify action
- **THEN** only that entry is verified again and its status updates without disturbing the rest of the batch
