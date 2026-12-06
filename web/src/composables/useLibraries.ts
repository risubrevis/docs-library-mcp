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
    return updated ?? undefined
  }

  async function remove(id: string): Promise<boolean> {
    await apiState.execute(() => api.deleteLibrary(id))
    if (apiState.error.value !== null) {
      return false
    }
    await refresh()
    return true
  }

  async function toggleActive(id: string, isActive: boolean): Promise<void> {
    const updated = await apiState.execute(() =>
      api.toggleLibraryActive(id, isActive),
    )
    if (updated !== undefined) {
      replaceLibrary(updated)
    }
  }

  async function updateOrder(id: string, sortOrder: number): Promise<void> {
    const updated = await apiState.execute(() =>
      api.updateLibraryOrder(id, sortOrder),
    )
    if (updated !== undefined) {
      replaceLibrary(updated)
    }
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
    updateOrder,
  }
}

function matchesFilter(library: Library, filter: string): boolean {
  const needle = filter.trim().toLowerCase()
  if (needle === '') {
    return true
  }
  return (
    library.name.toLowerCase().includes(needle) ||
    library.description.toLowerCase().includes(needle) ||
    library.version.toLowerCase().includes(needle) ||
    library.tags.some((tag) => tag.toLowerCase().includes(needle))
  )
}
