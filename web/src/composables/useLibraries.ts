import { computed, onScopeDispose, ref, watch } from 'vue'
import { api } from '@/api/client'
import type {
  Library,
  LibraryActiveFilter,
  LibraryInput,
  LibraryListEnvelope,
  LibraryListParams,
  LibrarySort,
} from '@/api/types'
import { useApi } from './useApi'

// The filter input is debounced: every keystroke restarts one shared timer and
// a settled value collapses into a single request.
const FILTER_DEBOUNCE_MS = 300
const DEFAULT_PER_PAGE = 20

export function useLibraries() {
  const listState = useApi()
  // The tag index fetch keeps its own state so a chip-index failure never
  // poses as a listing failure in the shared error banner.
  const tagState = useApi()

  const libraries = ref<Library[]>([])
  const total = ref(0)
  const q = ref('')
  const active = ref<LibraryActiveFilter>('active')
  const tag = ref('')
  const sort = ref<LibrarySort>('manual')
  const page = ref(1)
  const perPage = ref(DEFAULT_PER_PAGE)
  const tags = ref<string[]>([])

  const totalPages = computed(() => lastPage())

  // Drag reorder only makes sense when the list shows the unfiltered manual
  // ordering from its first page: any filter, other sort, or later page would
  // move a row to a position the server ordering cannot express.
  const canReorder = computed(
    () =>
      sort.value === 'manual' &&
      q.value.trim() === '' &&
      tag.value === '' &&
      page.value === 1,
  )

  function currentParams(): LibraryListParams {
    return {
      q: q.value,
      active: active.value,
      tag: tag.value,
      sort: sort.value,
      page: page.value,
      perPage: perPage.value,
    }
  }

  function applyEnvelope(envelope: LibraryListEnvelope): void {
    libraries.value = envelope.libraries
    total.value = envelope.total
  }

  function lastPage(): number {
    if (perPage.value <= 0) {
      return 1
    }
    return Math.max(1, Math.ceil(total.value / perPage.value))
  }

  async function refresh(): Promise<void> {
    const envelope = await listState.execute(() =>
      api.listLibrariesPage(currentParams()),
    )
    if (envelope !== undefined) {
      applyEnvelope(envelope)
      // A page beyond the last one renders as an empty list: clamp to the
      // last page once and refetch so the user never stares at a blank page.
      if (libraries.value.length === 0 && total.value > 0 && page.value > lastPage()) {
        page.value = lastPage()
        await refresh()
      }
    }
  }

  function goToPage(target: number): void {
    const clamped = Math.min(Math.max(1, Math.floor(target)), totalPages.value)
    if (clamped === page.value) {
      return
    }
    page.value = clamped
    void refresh()
  }

  let debounceTimer: ReturnType<typeof setTimeout> | undefined

  function cancelPendingFilter(): void {
    if (debounceTimer !== undefined) {
      clearTimeout(debounceTimer)
      debounceTimer = undefined
    }
  }

  function scheduleFilterRefresh(): void {
    cancelPendingFilter()
    debounceTimer = setTimeout(() => {
      debounceTimer = undefined
      page.value = 1
      void refresh()
    }, FILTER_DEBOUNCE_MS)
  }

  // The q watcher is sync so an explicit reset (clearFilters) can cancel the
  // schedule it just created. The other filters refresh immediately and are
  // suppressed while clearFilters applies all values at once, so a filter
  // reset collapses into exactly one request.
  let suppressWatchers = false

  watch(q, () => {
    if (!suppressWatchers) {
      scheduleFilterRefresh()
    }
  }, { flush: 'sync' })
  watch([active, tag, sort, perPage], () => {
    if (suppressWatchers) {
      return
    }
    page.value = 1
    void refresh()
  }, { flush: 'sync' })
  onScopeDispose(cancelPendingFilter, true)

  // Omitting both page and per_page is what selects the server's legacy
  // unpaginated mode: an explicit per_page=0 would decode as the default
  // page size of 20 whenever a page is present.
  async function loadTags(): Promise<void> {
    const envelope = await tagState.execute(() =>
      api.listLibrariesPage({}),
    )
    if (envelope !== undefined) {
      tags.value = collectTags(envelope.libraries)
    }
  }

  async function create(input: LibraryInput): Promise<Library | undefined> {
    const created = await listState.execute(() => api.createLibrary(input))
    if (created === undefined) {
      return undefined
    }
    await refresh()
    return created
  }

  async function update(id: string, input: LibraryInput): Promise<Library | undefined> {
    const updated = await listState.execute(() => api.updateLibrary(id, input))
    if (updated === undefined) {
      return undefined
    }
    await refresh()
    return updated
  }

  async function remove(id: string): Promise<boolean> {
    await listState.execute(() => api.deleteLibrary(id))
    if (listState.error.value !== null) {
      return false
    }
    await refresh()
    return true
  }

  async function toggleActive(id: string, isActive: boolean): Promise<boolean> {
    const updated = await listState.execute(() =>
      api.toggleLibraryActive(id, isActive),
    )
    if (updated === undefined) {
      return false
    }
    // Server-driven views mean the toggled row may join or leave the current
    // page depending on the active filter, so always refetch.
    await refresh()
    return true
  }

  // A reorder PUT sets a display position inside the server's full manual
  // ordering, which spans every library and page. The unpaginated listing
  // turns the requested move into an exact position index for the endpoint.
  async function reorder(draggedId: string, anchorId: string | null): Promise<void> {
    const visible = libraries.value
    const dragged = visible.find((library) => library.id === draggedId)
    if (dragged === undefined || visible.length < 2) {
      return
    }
    const full = await listState.execute(() =>
      api.listLibrariesPage({ active: 'all', sort: 'manual' }),
    )
    if (full === undefined) {
      return
    }
    const target = resolveReorderTarget(full.libraries, visible, draggedId, anchorId)
    if (target === null) {
      return
    }
    const before = libraries.value
    libraries.value = moveBefore(before, draggedId, target.anchorId)
    const updated = await listState.execute(() =>
      api.updateLibraryOrder(draggedId, target.sortOrder),
    )
    if (updated === undefined) {
      libraries.value = before
      return
    }
    await refresh()
  }

  async function exportMarkdown(id: string): Promise<string | undefined> {
    return listState.execute(() => api.exportLibrary(id))
  }

  function clearFilters(): void {
    suppressWatchers = true
    try {
      q.value = ''
      active.value = 'active'
      tag.value = ''
      sort.value = 'manual'
      page.value = 1
    } finally {
      suppressWatchers = false
    }
    cancelPendingFilter()
    void refresh()
  }

  // Applies a saved filter set (the deep-linked URL query on mount) in one
  // suppressed pass: watchers stay idle, the pending debounce is dropped —
  // hydration is a one-shot restore, not typing — and exactly one refresh
  // fetches the merged params. Omitted params keep their current values; a
  // non-finite or out-of-range page falls back to the first page.
  function hydrateFilters(params: {
    q?: string
    active?: string
    tag?: string
    sort?: string
    page?: number
  }): void {
    suppressWatchers = true
    try {
      if (params.q !== undefined) {
        q.value = params.q
      }
      if (params.active !== undefined) {
        active.value = params.active as LibraryActiveFilter
      }
      if (params.tag !== undefined) {
        tag.value = params.tag
      }
      if (params.sort !== undefined) {
        sort.value = params.sort as LibrarySort
      }
      if (params.page !== undefined) {
        page.value =
          Number.isFinite(params.page) && params.page >= 1
            ? Math.floor(params.page)
            : 1
      }
    } finally {
      suppressWatchers = false
    }
    cancelPendingFilter()
    void refresh()
  }

  return {
    libraries,
    total,
    q,
    active,
    tag,
    sort,
    page,
    perPage,
    tags,
    totalPages,
    tagError: tagState.error,
    canReorder,
    loading: listState.loading,
    error: listState.error,
    refresh,
    goToPage,
    clearFilters,
    hydrateFilters,
    loadTags,
    create,
    update,
    remove,
    toggleActive,
    reorder,
    exportMarkdown,
  }
}

interface ReorderTarget {
  anchorId: string | null
  sortOrder: number
}

function resolveReorderTarget(
  full: Library[],
  visible: Library[],
  draggedId: string,
  anchorId: string | null,
): ReorderTarget | null {
  const withoutDragged = full.filter((library) => library.id !== draggedId)
  if (withoutDragged.length === full.length) {
    return null
  }
  if (anchorId === null) {
    const lastVisible = visible[visible.length - 1]
    if (lastVisible === undefined) {
      return null
    }
    const lastVisibleIndex = withoutDragged.findIndex(
      (library) => library.id === lastVisible.id,
    )
    if (lastVisibleIndex < 0) {
      return null
    }
    return { anchorId: null, sortOrder: lastVisibleIndex + 1 }
  }
  const anchorIndex = withoutDragged.findIndex((library) => library.id === anchorId)
  if (anchorIndex < 0) {
    return null
  }
  return { anchorId, sortOrder: anchorIndex }
}

function moveBefore(
  libraries: Library[],
  draggedId: string,
  anchorId: string | null,
): Library[] {
  const dragged = libraries.find((library) => library.id === draggedId)
  if (dragged === undefined) {
    return libraries
  }
  const remaining = libraries.filter((library) => library.id !== draggedId)
  const anchorIndex = anchorId === null
    ? remaining.length
    : remaining.findIndex((library) => library.id === anchorId)
  if (anchorIndex < 0) {
    return [...remaining, dragged]
  }
  return [...remaining.slice(0, anchorIndex), dragged, ...remaining.slice(anchorIndex)]
}

function collectTags(libraries: Library[]): string[] {
  const seen = new Set<string>()
  const collected: string[] = []
  for (const library of libraries) {
    for (const tag of library.tags) {
      const key = tag.toLowerCase()
      if (seen.has(key)) {
        continue
      }
      seen.add(key)
      collected.push(tag)
    }
  }
  return collected.sort((first, second) => first.localeCompare(second))
}
