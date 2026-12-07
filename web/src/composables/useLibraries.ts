import { computed, ref, watch } from 'vue'
import { api } from '@/api/client'
import type { Library, LibraryInput } from '@/api/types'
import { useApi } from './useApi'

export function useLibraries() {
  const apiState = useApi()

  const libraries = ref<Library[]>([])
  const showAll = ref(false)
  const filter = ref('')

  const filteredLibraries = computed(() =>
    libraries.value.filter((library) => matchesFilter(library, filter.value)),
  )

  async function refresh(): Promise<void> {
    const loaded = await apiState.execute(() => api.listLibraries(showAll.value))
    if (loaded !== undefined) {
      libraries.value = loaded
    }
  }

  watch(showAll, () => {
    void refresh()
  })

  async function create(input: LibraryInput): Promise<Library | undefined> {
    const created = await apiState.execute(() => api.createLibrary(input))
    if (created === undefined) {
      return undefined
    }
    await refresh()
    return created
  }

  async function update(id: string, input: LibraryInput): Promise<Library | undefined> {
    const updated = await apiState.execute(() => api.updateLibrary(id, input))
    if (updated === undefined) {
      return undefined
    }
    replaceLibrary(updated)
    return updated
  }

  async function remove(id: string): Promise<boolean> {
    await apiState.execute(() => api.deleteLibrary(id))
    if (apiState.error.value !== null) {
      return false
    }
    await refresh()
    return true
  }

  async function toggleActive(id: string, isActive: boolean): Promise<boolean> {
    const updated = await apiState.execute(() =>
      api.toggleLibraryActive(id, isActive),
    )
    if (updated === undefined) {
      return false
    }
    replaceLibrary(updated)
    return true
  }

  // A reorder PUT sets a display position inside the server's full ordering,
  // which also spans libraries hidden by the active view and may still carry
  // unnormalized ties. Fetching the full ordering first turns the requested
  // move into an exact position index for both views.
  async function reorder(draggedId: string, anchorId: string | null): Promise<void> {
    const visible = filteredLibraries.value
    const dragged = visible.find((library) => library.id === draggedId)
    if (dragged === undefined || visible.length < 2) {
      return
    }
    const full = await apiState.execute(() => api.listLibraries(true))
    if (full === undefined) {
      return
    }
    const target = resolveReorderTarget(full, visible, draggedId, anchorId)
    if (target === null) {
      return
    }
    const before = libraries.value
    libraries.value = moveBefore(before, draggedId, target.anchorId)
    const updated = await apiState.execute(() =>
      api.updateLibraryOrder(draggedId, target.sortOrder),
    )
    if (updated === undefined) {
      libraries.value = before
      return
    }
    await refresh()
  }

  async function exportMarkdown(id: string): Promise<string | undefined> {
    return apiState.execute(() => api.exportLibrary(id))
  }

  function replaceLibrary(library: Library): void {
    libraries.value = libraries.value.map((candidate) =>
      candidate.id === library.id ? library : candidate,
    )
  }

  return {
    libraries,
    filteredLibraries,
    showAll,
    filter,
    loading: apiState.loading,
    error: apiState.error,
    refresh,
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

function matchesFilter(library: Library, filter: string): boolean {
  const needle = filter.trim().toLowerCase()
  if (needle === '') {
    return true
  }
  return (
    library.id.toLowerCase().includes(needle) ||
    library.name.toLowerCase().includes(needle) ||
    library.description.toLowerCase().includes(needle) ||
    library.version.toLowerCase().includes(needle) ||
    library.tags.some((tag) => tag.toLowerCase().includes(needle))
  )
}
