# Tasks

## 1. Design-system foundation

- [x] 1.1 Rewrite `web/src/assets/main.css` with Tailwind v4 `@theme inline` semantic tokens (canvas, surface, surface-2, hover, border, border-strong, fg, muted, faint, accent, accent-hover, accent-soft, accent-text, danger, danger-hover, danger-soft, danger-text, warn-soft, warn-text, code-bg, code-fg), a `dark` custom variant, token values for light and dark palettes, base styles (scrollbars, selection, focus-visible). Verify: existing pages still render (utilities are additive).
- [x] 1.2 Create `web/src/components/ui/` primitives: UiButton, UiIconButton, UiInput, UiSelect, UiToggle, UiBadge, UiBanner, UiModal (teleport, Escape, focus trap, focus restore, scroll lock), UiPanel, UiEmptyState, UiPagination, UiSplitPane (drag + keyboard resize, persisted), UiToastHost.
- [x] 1.3 Create composables: `useTheme` (light/dark/system, persisted, applies `.dark` on `<html>`), `useToast` (module store, success/error/info, auto-dismiss), `useHotkeys` (combo parsing incl. `mod`, sequences `g h`, input-field guard), `useQuerySync` (URL query two-way binding with defaults). Add focused Vitest tests for these composables.
- [x] 1.4 Align `web/index.html` `theme-color` metas and `vite.config.ts` PWA manifest colors with the teal/zinc design. Verify: `cd web && npm run test` and `npm run lint` pass; `npm run build` succeeds.

## 2. App shell and command palette

- [x] 2.1 Redesign `AppLayout.vue`: collapsible sidebar (persisted) with icon+label nav, tooltips, theme toggle, command-palette button; route-aware main region (scrolling dashboard, fixed-height section manager); mount ToastHost and palette.
- [x] 2.2 Add `CommandPalette.vue` (Ctrl/Cmd+K): static commands (go Home/Import, new library, toggle theme) plus cached library search; keyboard navigation; Enter executes; Escape closes.
- [x] 2.3 Wire navigation hotkeys (`g h`, `g i`, Ctrl/Cmd+K) and per-route document titles (router afterEach). Verify: `npx vitest run src/router/index.test.ts` plus lint.

## 3. Dashboard cluster

- [x] 3.1 Migrate `HomeView.vue`, `LibraryToolbar.vue`, `LibraryRow.vue`, `PagerNav.vue` to the primitives; sticky page header, hover/action affordances, numbered `UiPagination`, token-based restyle; keep all spec behaviors (filter, toggle, drag reorder, delete confirm, export, playground reveal) and update `HomeView.test.ts` assertions to the new DOM.
- [x] 3.2 Sync filters (`q`, `active` filter, tag, sort, page) with the URL through `useQuerySync`; `/` focuses search; `n` opens the create dialog.
- [x] 3.3 Restyle `QueryPlayground.vue` with primitives (keep reveal flow, paging, copy, tests) and update `QueryPlayground.test.ts` where DOM-coupled. Verify: `npx vitest run src/views/HomeView.test.ts src/components/QueryPlayground.test.ts` + lint.
- [x] 3.4 Move the search playground to a dedicated `/search` page (`SearchView.vue`): URL serialization of `q`/`library`/`limit`/`max_chars` with one-shot auto-run for shared links, sticky `query_docs` markdown column on wide screens, sidebar Search item, `g s` hotkey, palette command, dashboard library-row search action deep-links to it. Verify: `npx vitest run src/views/SearchView.test.ts src/views/HomeView.test.ts src/components/QueryPlayground.test.ts src/router/index.test.ts src/components/CommandPalette.test.ts` + lint.

## 4. Section-manager cluster

- [x] 4.1 Rebuild `SectionManager.vue` as a full-height split view: breadcrumb header (Home / library) w/ rename and new-section actions, `UiSplitPane` divider, independently scrolling panes, unsaved-changes guard (section switch / route leave / unload), Ctrl/Cmd+S save, and `?section=` deep-link sync.
- [x] 4.2 Upgrade `MarkdownEditor.vue`: write/preview/split modes with a formatting toolbar (bold, italic, heading, list, code, link insertions), keeping Tab indentation and live preview; update `MarkdownEditor.test.ts`.
- [x] 4.3 Restyle `SectionTree.vue` / `SectionTreeItem.vue` with tokens and keyboard-operable rows; keep the drag state machine, emits, and cycle prevention; update `SectionTree.test.ts` only where DOM-coupled.
- [x] 4.4 Rebuild `ConfirmDialog.vue` and `LibraryForm.vue` on `UiModal` (keep public props/emits APIs); restyle `MarkdownView` typography and code-block tokens for dark mode. Verify: `npx vitest run src/views/SectionManager.test.ts src/components/SectionTree.test.ts src/components/MarkdownEditor.test.ts src/components/MarkdownView.test.ts` + lint.

## 5. Import cluster

- [x] 5.1 Add `useImport.reverify(id)` (re-run verification for a single failed entry) and cover it in `useImport.test.ts`.
- [x] 5.2 Rebuild `BulkImport.vue` with primitives: paged flow (add / verify / import), sticky action bar, confirm-on-clear; keep paste-and-verify and mode selection.
- [x] 5.3 Restyle `ImportEntryCard.vue` (incl. inline re-verify and retry) and `VerifyPreview.vue`, `DropZone.vue` with tokens. Verify: `npx vitest run src/views/BulkImport.test.ts src/composables/useImport.test.ts` + lint.

## 6. Integration, docs, archive

- [x] 6.1 Full validation: `cd web && npm run lint && npm run test && npm run build`, then `go build -o docs-library-mcp ./cmd/docs-library-mcp`.
- [x] 6.2 Manual desktop smoke test of all three views (light + dark), including palette, split resize, deep links, and toasts.
- [x] 6.3 Update `web/TEST_COVERAGE.md` and mark tasks complete.

## 7. Review fix pass (code/quality/test/security reviews)

- [x] 7.1 Overlay plumbing: shared refcounted body scroll-lock + topmost-only overlay stack (`useOverlayUi`), shared focus-trap utils; palette gained focus trap/restore; fixed the leak where closing the palette unlocked the scroll of an open dialog. Covered by new tests.
- [x] 7.2 Dashboard hydration: `useLibraries.hydrateFilters` applies deep-linked filters in a single coalesced fetch (no debounce arm), preserving `?page=N` instead of cascading per-param fetches; garbage URLs (`?page=abc`) converge and write back clean URLs.
- [x] 7.3 Section manager correctness: `n` hotkey with dirty-guard, library-switch guard via `onBeforeRouteUpdate` plus reset of rename/delete dialog state on switch, `saving` gate so Ctrl/Cmd+S cannot double-submit; `SectionManager.test` rewritten on a real memory router — unsaved-guard, deep-link `?section=`, switch-leak and shortcut tests added.
- [x] 7.4 Search correctness: budget clamps in `useSearch` (100 000 ceiling) and URL write-back for malformed `?limit`/`?max_chars`; unknown deep-linked library fetched via `getLibrary` (404 strips the param); `QuerySearchState` extracted to deduplicate banner/searching markup; `data-testid="search-query"`.
- [x] 7.5 Design-system hygiene: `danger-outline` button variant, `UiTextarea` (with `id`/`spellcheck` props), `UiSkeleton` primitive adopted by dashboard/manager loading states, token-only `--color-backdrop`/`--color-warn-border`, typed variant maps, `safeStorage` util replacing three localStorage try/catch copies, dead `UiButton.icon` prop and dead `id`-attr drift removed (`UiSelect`/`UiInput` accept real ids).
- [x] 7.6 Import UX: entry-card re-verify affordance extended to import-`failed` entries; clear-list confirmation covered by view tests; `pointercancel`/`lostpointercapture` end-drag in `UiSplitPane`; honest navigation-failure catches (`isNavigationFailure`) in URL syncing.
- [x] 7.7 Security hardening (Low findings): client-side `max_chars` clamp in `useSearch`, hardened offline origin gate (exact host matching, scheme-relative targets, wider extension coverage). Deferred (documented): CSP header (needs live-browser verification), split of SectionManager internals, unifying the three library-list fetch sites behind one composable.

## 8. Twenty-per-page pagination

- [x] 8.1 Raise the server search policy limit ceiling: `internal/core/budget.go` `MaxSearchLimit` 10 → 20 (MCP tool schema and the published `limits` policy follow the const automatically); fixtures extended so clamp and default-limit tests hold at 20. Verify: `go test ./...`.
- [x] 8.2 Playground page size: `useSearch` `DEFAULT_SEARCH_LIMIT`/`MAX_SEARCH_LIMIT` → 20, `SearchView` imports these constants, limit hint renders the dynamic bound, and the results pager (arrows) appears only when results span more than one page while the count line stays. Verify: `npx vitest run src/composables/useSearch.test.ts src/components/QueryPlayground.test.ts src/views/SearchView.test.ts`.
- [x] 8.3 Dashboard page size: `useLibraries` default per-page 20, toolbar options 20/50/100 (server `MaxLibraryPerPage` 100 already accommodates); pagination gate `totalPages > 1` unchanged. Verify: `npx vitest run src/views/HomeView.test.ts src/composables/useLibraries.test.ts`.
- [x] 8.4 Browser-verified with seeded data: 28 libraries → pages of 20 (page 2 shows 21–28); 31 search matches → pager visible at 20/page, Next shows 21–31; a single-page query hides the arrows keeping the count.

## Workflow follow-up

- Archive the change after implementation and verification are complete.
