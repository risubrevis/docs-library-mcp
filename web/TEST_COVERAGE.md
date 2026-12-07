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
| Library list filtering       | `src/composables/useLibraries.test.ts`       | `useLibraries filtering` › `matches name, description, version, and tags case-insensitively`, `matches library ids case-insensitively`, `returns everything for an empty or whitespace filter` |
| Active-toggle persistence    | `src/composables/useLibraries.test.ts`       | `useLibraries mutations` › `patches the toggled library in place`, `surfaces errors without mutating the list` (persistence via `api.toggleLibraryActive` + in-place patch); `src/api/client.test.ts` › `ApiClient request building` › `toggles library state with an explicit is_active body` |
| Drag-drop reorder            | `src/composables/useLibraries.test.ts`       | `useLibraries reorder` › `moves a library above the anchor and refreshes from the server`, `moves a library down before the anchor while skipping hidden rows`, `places an end drop right after the last visible row`, `ends the reorder after the last row visible in the active view`, `rolls back the optimistic move when the reorder fails`, `does not reorder when the full listing fails`, `ignores a drop onto the dragged row itself` |
| Section tree navigation      | `src/components/SectionTree.test.ts`         | `SectionTree` › `renders nested rows by opening root sections on first appearance`, `selects a section when its row is clicked`, `collapses a parent to hide its subtree and re-expands it`, `expands the ancestor chain when a hidden descendant is selected`; plus primitives in `src/utils/sectionTree.test.ts` (`findNode`, `findSubtreeIds`, `findAncestorIds`) |
| Markdown editor live preview | `src/components/MarkdownEditor.test.ts`      | `MarkdownEditor` › `renders a live preview from the bound content`, `re-renders the preview and counts characters when content changes`, `keeps raw html inert in the preview` |
| Import verify → apply flow   | `src/views/BulkImport.test.ts`               | `BulkImport view` › `verifies pasted content and shows the prospective preview`, `marks invalid documents and keeps the import disabled`, `imports verified documents one by one and renders per-file results`; `src/composables/useImport.test.ts` › `useImport verification`, `useImport apply` |
| Search playground results    | `src/views/SearchPlayground.test.ts`         | `SearchPlayground` › `runs the query with the configured budget and renders ranked results`, `shows the no-matches state for queries without hits`, `warns and reports the shown-to-found ratio when results are truncated` |

## Supporting tests (not required areas)

- `src/api/client.test.ts` — request building and error mapping for the API client.
- `src/api/origin.test.ts` — offline origin gate (no external URLs in source).
- `src/composables/useSections.test.ts` — section listing/loading and CRUD mutations.
- `src/composables/useSearch.test.ts` — search budget normalization and failure handling.
- `src/utils/markdown.test.ts` — markdown rendering, sanitization, and highlighting.
- `src/utils/sectionTree.test.ts` — tree lookup/navigation primitives.
- `src/components/MarkdownView.test.ts` — markdown read-only rendering.
