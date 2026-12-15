# Proposal

## Why

The SPA is functional but styled as a generic web page: hardcoded zinc/teal utility strings (13 duplicated primary-button styles, ~10 focus-ring variants, 2 hand-rolled modal scaffolds), no design tokens, no dark mode, no keyboard shortcuts, no toasts, dialogs without Escape handling or focus trap, zero URL state (filters/editor selection are lost on refresh), fixed-height panes that waste desktop space, and no protection for unsaved editor drafts. Because the product is used primarily on desktops as an app-like tool, the UI needs desktop-grade ergonomics rather than cosmetic tweaks.

## What Changes

- Introduce a semantic design-token stylesheet (Tailwind v4 `@theme`) — surface/border/text/accent/danger/warning roles — as the single styling source, with a dark theme driven by a persisted preference (light/dark/system).
- Extract reusable UI primitives in `web/src/components/ui/`: Button, IconButton, Input, Select, Toggle, Badge, Banner, Modal (Escape + focus trap + focus restore), Panel, EmptyState, Pagination, SplitPane, ToastHost — and migrate all views/components onto them.
- Add an app shell redesign: collapsible sidebar with tooltips, theme toggle, and contextual active state; page-level headers with breadcrumbs instead of global chrome.
- Add a keyboard layer (`useHotkeys`): Ctrl/Cmd+K command palette, `/` focus search, `n` create, Ctrl/Cmd+S save, `g h` / `g i` navigation.
- Add a command palette (navigation commands, create actions, theme toggle, library search).
- Serialize dashboard filters and the selected section into URL query params and restore them on load.
- Make the section manager a full-height, independently-scrolling split view with a draggable, persisted divider; give the markdown editor write/preview/split modes plus a formatting toolbar.
- Protect unsaved section edits on section switch, route leave, and page unload.
- Harden the bulk-import flow: re-verify failed entries in place, confirm before clearing the pending list, toast feedback on import completion.
- Align PWA manifest and `theme-color` values with the actual teal/zinc design.

## Capabilities

### New Capabilities

- (none — new capabilities live as added requirements under the existing `web-ui-and-api` capability)

### Modified Capabilities

- `web-ui-and-api`: UI-only changes (design system, theming, keyboard/palette, URL state, dialogs, toasts, split layout, unsaved-work protection, import resilience). No REST API contract changes.

## Impact

- **Code:** `web/src/assets/main.css`, new `web/src/components/ui/*`, new `web/src/composables/{useTheme,useToast,useHotkeys,useQuerySync}.ts`, and restyled `web/src/components/*` / `web/src/views/*`. `api/client.ts` and composable signatures stay untouched (except adding `useImport.reverify`).
- **Build config:** `web/index.html` and `vite.config.ts` manifest colors.
- **Tests:** existing Vitest suites updated where they assert DOM styling; new tests for composables/modal behavior; `web/TEST_COVERAGE.md` updated.
- **Offline constraint:** no new runtime dependencies, no external fonts/CDNs.
