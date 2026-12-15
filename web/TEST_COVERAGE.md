# Frontend Test Coverage

Run everything with a single target:

```bash
cd web && npm run test        # vitest run
cd web && npm run test:watch  # watch mode
```

Configuration lives in `web/vite.config.ts` (jsdom environment); the suite lives
in colocated `*.test.ts` files under `web/src/`.

Every area below is required to have at least one named test.

## Area coverage map

| Area                         | Test file                                    | Named tests (describe › it) |
| ---------------------------- | -------------------------------------------- | --------------------------- |
| Server-driven library listing | `src/composables/useLibraries.test.ts`      | `useLibraries server-driven listing` › `refreshes with the current filter params from the API`, `computes the page count from the total and the page size`, `debounces the q filter and restarts from the first page`, `re-fetches immediately with page 1 when the segmented filter flips`, `re-fetches with page 1 when the tag filter or sort changes`, `re-fetches with page 1 when the page size changes`, `navigates pages through goToPage with bounds clamping`, `clamps a page beyond the last one and refetches the last page`, `keeps the previous rows and reports the failure reason` |
| Library tag index            | `src/composables/useLibraries.test.ts`       | `useLibraries tags` › `collects a case-insensitive tag index from an unpaginated fetch`, `keeps the previous tag index when the tags fetch fails` |
| Active-toggle persistence    | `src/composables/useLibraries.test.ts`       | `useLibraries mutations` › `toggles active state and refreshes so filtered rows settle` (mutation via `api.toggleLibraryActive`, then a full page refresh); `src/api/client.test.ts` › `ApiClient request building` › `toggles library state with an explicit is_active body` |
| Library mutations            | `src/composables/useLibraries.test.ts`       | `useLibraries mutations` › `creates a library and refreshes the current page`, `updates a library and refreshes the current page`, `deletes a library and refreshes the current page`, `reports a failed delete without claiming success` |
| Drag-drop reorder            | `src/composables/useLibraries.test.ts`       | `useLibraries reorder` › `moves a library above the anchor and refreshes from the server`, `moves a library down before the anchor while skipping hidden rows`, `places an end drop right after the last row visible in the active view`, `falls back gracefully when the full listing fails`, `rolls back the optimistic move when the reorder fails`, `ignores a drop when fewer than two rows are visible`; gating in `useLibraries reorder gating` › `allows reorder only on an unfiltered manual first page` |
| Filter reset                 | `src/composables/useLibraries.test.ts`       | `useLibraries clearFilters` › `resets every filter and triggers exactly one refresh without the debounce` |
| Unified home dashboard       | `src/views/HomeView.test.ts`                 | `HomeView toolbar-driven listing` › `fetches the first page with defaults and the tag index on mount`, `debounces the server q filter through the toolbar input`, `sends the segmented state filter and restarts from page 1`, `filters by a tag chip and clears it on a second click`, `sends the chosen sort and page size`, `paginates above and below the list with page math`, `hides pagination when everything fits on one page`; drag gating in `HomeView drag reorder gating`; row-search navigation in `HomeView row search navigation`; destructive flows in `HomeView destructive flows`; empty/notice states in `HomeView empty states` and `HomeView loading and error states`; URL deep-link/garbage-page/form-bleed/export-gating in `HomeView url state` and `HomeView create dialog state` |
| Query playground             | `src/components/QueryPlayground.test.ts`     | `QueryPlayground offset pagination` › `pages forward and backward with showing totals`, `hides the pagination bar when nothing matched`, `resets the pagination to the first window on a new query or library`, `stays on the echoed window while a newly typed query has not run yet`; global mode in `QueryPlayground global mode`; result rendering, budget normalization, and truncation warning in `QueryPlayground results rendering`; markdown copying in `QueryPlayground markdown panel`; controlled form fields and run/focus exposure in `QueryPlayground view contract` |
| Search budget + offset state | `src/composables/useSearch.test.ts`          | budget normalization (incl. client-side clamp of large `max_chars` values) and `limits` policy in `useSearch`; offset paging in `useSearch › offset paging` (`pages forward and clamps at the total via total_found`, `pages backward without going below zero`, `passes the offset into the client request`, `syncs the paging offset from the echoed response`, `keeps the prior offset and paging state when a run fails`, `resets the offset when the query or library changes`, and friends) |
| Section tree navigation      | `src/components/SectionTree.test.ts`         | `SectionTree` › `renders nested rows by opening root sections on first appearance`, `selects a section when its row is clicked`, `collapses a parent to hide its subtree and re-expands it`, `expands the ancestor chain when a hidden descendant is selected`; plus primitives in `src/utils/sectionTree.test.ts` (`findNode`, `findSubtreeIds`, `findAncestorIds`) |
| Section tree drag lifecycle  | `src/components/SectionTree.test.ts`         | `SectionTree drag lifecycle` › `dims the source subtree while dragging and clears it on dragend`, `emits a reparent on a permitted drop and resets the drag state`, `rejects a drop onto the dragged section itself and clears the marks` |
| Section delete confirmation  | `src/views/SectionManager.test.ts`           | `SectionManager destructive flows` › `warns about the nested subtree before deleting a section`, `deletes a top-level section without a subtree warning`, `cancels the delete without calling the API`, `deletes the section after confirmation` |
| Unsaved-work protection      | `src/views/SectionManager.test.ts`           | discard dialog on section switch (cancel keeps the draft, confirm applies), route-leave guard via `window.confirm` (block/allow), unsaved-edit detection in edit and create modes |
| Section deep link            | `src/views/SectionManager.test.ts`           | `?section=<id>` selects and opens the section, unknown ids are stripped from the URL, selection writes the param, deleting the selected section clears it |
| Section manager shortcuts    | `src/views/SectionManager.test.ts`           | `n` opens the create form (dirty-guarded), Ctrl/Cmd+S saves exactly once while in flight |
| Markdown editor live preview | `src/components/MarkdownEditor.test.ts`      | `MarkdownEditor` › `renders a live preview from the bound content`, `re-renders the preview and counts characters when content changes`, `keeps raw html inert in the preview`; toolbar `Bold` insertion; write/preview/split mode switching with `aria-pressed` |
| Import verify → apply flow   | `src/views/BulkImport.test.ts`               | `BulkImport view` › `verifies pasted content and shows the prospective preview`, `marks invalid documents and keeps the import disabled`, `imports verified documents one by one and renders per-file results`, `reads selected markdown files into the batch`, `skips files without a markdown extension`, `selects the import mode and warns when replace is chosen`; clear-list confirm flow; entry card re-verify wiring; `src/composables/useImport.test.ts` › `useImport bulk session` |
| Route map                    | `src/router/index.test.ts`                   | `router routes` › `resolves the home route to the merged dashboard`, `resolves /search to the dedicated search view` with its title, plus per-route document-title assertions in `document titles` |

### Redesign additions (design system, desktop shell, URL state)

| Area                     | Test file                                    | Named tests (describe › it) |
| ------------------------ | -------------------------------------------- | --------------------------- |
| UI primitives            | `src/components/ui/UiButton.test.ts`, `UiModal.test.ts`, `UiToggle.test.ts`, `UiSplitPane.test.ts`, `UiTextarea.test.ts` | `UiButton` variant/size/loading/click/danger-outline; `UiModal` open/Escape/focus-trap-and-restore/`disableClose`/backdrop-vs-disableClose/Tab-trap-with-zero-focusables/scroll-lock refcount/Escape-on-non-topmost; `UiToggle` click/aria/disabled; `UiSplitPane` initial percent, arrow-key resize with clamping, localStorage persist/restore, pointercancel/lostpointercapture end-drag; `UiTextarea` value/label/error/mono |
| Overlay plumbing         | `src/composables/useOverlayUi.test.ts`       | body scroll-lock refcount (lock/unlock transitions, stray unlock, scope dispose) and topmost-only overlay stack (`acquire`/`release`/`isTopmost`) |
| Safe storage             | `src/utils/safeStorage.test.ts`              | miss → null, roundtrip, storage exceptions swallowed |
| Theme persistence        | `src/composables/useTheme.test.ts`           | default `system`, `setPreference('dark')` applies and stores, `cycle` flips and persists |
| Toast store              | `src/composables/useToast.test.ts`           | push/auto-dismiss/manual dismiss/4-item cap |
| Keyboard layer           | `src/composables/useHotkeys.test.ts`         | plain-key firing outside inputs, input guard unless `inInput`, `mod+k` via ctrl and meta, ordered `g h` sequences |
| Dashboard URL state      | `src/composables/useQuerySync.test.ts`, `src/views/HomeView.test.ts` | read/write/remove binds with defaults + `readQueryValue` coercion helper; deep-link hydration, tag/page URL writes, clearFilters URL cleanup, garbage-page convergence, and one-merged-fetch hydration in `HomeView url state` |
| Command palette          | `src/components/CommandPalette.test.ts`      | open/autofocus, library filter, keyboard select-and-navigate, Escape close, failed library fetch fallback hint in `CommandPalette` |
| Dedicated search page    | `src/views/SearchView.test.ts`               | header/form/library fetch, autofocus, one-shot auto-run with `q`+`library`+budget hydration, no auto-run without `q`, malformed budget convergence and unknown-library fallback (resolve → option appended, 404 → param stripped), default URL-param cleanup in `SearchView`; playground form-contract emits and `run`/`focusQuery` exposure in `QueryPlayground.test.ts` |
| Import entry re-verify   | `src/components/ImportEntryCard.test.ts`     | card re-verify button gating (invalid/verify-failure/import-failed states, disabled while busy) and emit wiring |
| Cross-view intent        | `src/composables/useUiIntent.test.ts`        | `requestCreateLibrary` → `consumeCreateLibrary` one-shot delivery |

## Supporting tests (not required areas)

- `src/api/client.test.ts` — request building (including the paginated library
  listing query string, the unpaginated default — no `page`/`per_page` at all,
  and the search offset omission on the first window) and error mapping for the
  API client.
- `src/api/origin.test.ts` — offline origin gate (no external URLs in source): exact host matching (rejects `127.0.0.1`-prefixed lookalike hosts), scheme-relative `//host` targets, scans `.ts/.vue/.js/.html/.json/.css` under `src`.
- `src/composables/useSections.test.ts` — section listing/loading and CRUD mutations.
- `src/utils/markdown.test.ts` — markdown rendering, sanitization, and highlighting.
- `src/utils/slug.test.ts` — export filename slug (`slugify`), pinned to the parser library-id convention parity.
- `src/utils/sectionTree.test.ts` — tree lookup/navigation primitives.
- `src/components/MarkdownView.test.ts` — markdown read-only rendering.
