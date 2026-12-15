import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useLibraries } from './useLibraries'
import type { Library, LibraryListParams } from '@/api/types'

const apiMock = vi.hoisted(() => ({
  listLibrariesPage: vi.fn(),
  createLibrary: vi.fn(),
  updateLibrary: vi.fn(),
  deleteLibrary: vi.fn(),
  toggleLibraryActive: vi.fn(),
  updateLibraryOrder: vi.fn(),
  exportLibrary: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

const vueGuide: Library = {
  id: 'vue-guide',
  name: 'Vue Guide',
  version: '1.0.0',
  description: 'Reactivity reference',
  tags: ['vue', 'frontend'],
  is_active: true,
  sort_order: 0,
  section_count: 2,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const goManual: Library = {
  id: 'go-manual',
  name: 'Go Manual',
  version: '2.1.0',
  description: 'Language mechanics',
  tags: ['go', 'backend'],
  is_active: false,
  sort_order: 1,
  section_count: 5,
  created_at: '2026-01-02T00:00:00Z',
  updated_at: '2026-01-02T00:00:00Z',
}

const tsHandbook: Library = {
  id: 'ts-handbook',
  name: 'TypeScript Handbook',
  version: '5.4.0',
  description: 'Type system reference',
  tags: ['TypeScript', 'frontend'],
  is_active: true,
  sort_order: 2,
  section_count: 7,
  created_at: '2026-01-03T00:00:00Z',
  updated_at: '2026-01-03T00:00:00Z',
}

function envelope(libraries: Library[], total: number, perPage: number) {
  return { libraries, total, page: 1, per_page: perPage }
}

beforeEach(() => {
  vi.clearAllMocks()
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useLibraries server-driven listing', () => {
  it('refreshes with the current filter params from the API', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 25))
    const store = useLibraries()

    await store.refresh()

    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({
      q: '',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
    expect(store.libraries.value).toEqual([vueGuide])
    expect(store.total.value).toBe(1)
    expect(store.totalPages.value).toBe(1)
    expect(store.loading.value).toBe(false)
    expect(store.error.value).toBeNull()
  })

  it('keeps the previous rows and reports the failure reason', async () => {
    apiMock.listLibrariesPage.mockResolvedValueOnce(envelope([vueGuide], 1, 25))
    const store = useLibraries()
    await store.refresh()

    apiMock.listLibrariesPage.mockRejectedValueOnce(new Error('Server error: db closed'))
    await store.refresh()

    expect(store.error.value).toBe('Server error: db closed')
    expect(store.libraries.value).toEqual([vueGuide])
    expect(store.loading.value).toBe(false)
  })

  it('computes the page count from the total and the page size', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 45, 20))
    const store = useLibraries()

    await store.refresh()

    expect(store.totalPages.value).toBe(3)
  })

  it('debounces the q filter and restarts from the first page', async () => {
    vi.useFakeTimers()
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))
    const store = useLibraries()

    store.q.value = 'vue'
    expect(apiMock.listLibrariesPage).not.toHaveBeenCalled()

    store.q.value = 'vue g'
    await vi.advanceTimersByTimeAsync(299)
    expect(apiMock.listLibrariesPage).not.toHaveBeenCalled()

    await vi.advanceTimersByTimeAsync(1)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({
      q: 'vue g',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
  })

  it('re-fetches immediately with page 1 when the segmented filter flips', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([goManual], 1, 25))
    const store = useLibraries()
    await store.refresh()
    store.page.value = 2

    apiMock.listLibrariesPage.mockClear()
    store.active.value = 'inactive'
    await flushPromises()

    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(apiMock.listLibrariesPage.mock.calls[0][0]).toMatchObject({
      active: 'inactive',
      page: 1,
    })
  })

  it('re-fetches with page 1 when the tag filter or sort changes', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))
    const store = useLibraries()
    await store.refresh()

    store.tag.value = 'vue'
    await flushPromises()
    store.sort.value = '-name'
    await flushPromises()

    const calls = apiMock.listLibrariesPage.mock.calls as Array<[LibraryListParams]>
    expect(calls[1][0]).toMatchObject({ tag: 'vue', page: 1, sort: 'manual' })
    expect(calls[2][0]).toMatchObject({ tag: 'vue', sort: '-name', page: 1 })
  })

  it('re-fetches with page 1 when the page size changes', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))
    const store = useLibraries()
    await store.refresh()

    store.perPage.value = 10
    await flushPromises()

    expect(apiMock.listLibrariesPage).toHaveBeenLastCalledWith(
      expect.objectContaining({ perPage: 10, page: 1 }),
    )
  })

  it('navigates pages through goToPage with bounds clamping', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 35, 20))
    const store = useLibraries()
    await store.refresh()

    store.goToPage(2)
    await flushPromises()
    expect(apiMock.listLibrariesPage).toHaveBeenLastCalledWith(
      expect.objectContaining({ page: 2 }),
    )
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(2)

    // Clamped to the last page and refused when already there.
    store.goToPage(99)
    await flushPromises()
    store.goToPage(2)
    await flushPromises()
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(2)
    expect(store.page.value).toBe(2)
  })

  it('clamps a page beyond the last one and refetches the last page', async () => {
    apiMock.listLibrariesPage.mockImplementation((params: LibraryListParams) => {
      if ((params.page ?? 1) > 2) {
        return Promise.resolve(envelope([], 30, 25))
      }
      return Promise.resolve(envelope([vueGuide], 30, 25))
    })
    const store = useLibraries()
    store.page.value = 9

    await store.refresh()

    const calls = apiMock.listLibrariesPage.mock.calls as Array<[LibraryListParams]>
    expect(calls[0][0].page).toBe(9)
    expect(calls[1][0].page).toBe(2)
    expect(store.page.value).toBe(2)
    expect(store.libraries.value).toEqual([vueGuide])
  })
})

describe('useLibraries tags', () => {
  it('collects a case-insensitive tag index from an unpaginated fetch', async () => {
    apiMock.listLibrariesPage.mockImplementation((params: LibraryListParams) => {
      if (params.page !== undefined || params.perPage !== undefined) {
        return Promise.resolve(envelope([], 0, 25))
      }
      return Promise.resolve(
        envelope([vueGuide, goManual, tsHandbook], 3, 0),
      )
    })
    const store = useLibraries()

    await store.loadTags()

    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({})
    expect(store.tags.value).toEqual(['backend', 'frontend', 'go', 'TypeScript', 'vue'])
    expect(store.tagError.value).toBeNull()
  })

  it('keeps the previous tag index when the tags fetch fails', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 0))
    const store = useLibraries()
    await store.loadTags()
    expect(store.tags.value).toEqual(['frontend', 'vue'])
    expect(store.tagError.value).toBeNull()

    apiMock.listLibrariesPage.mockRejectedValueOnce(new Error('Server error: db closed'))
    await store.loadTags()

    expect(store.tags.value).toEqual(['frontend', 'vue'])
    expect(store.tagError.value).toBe('Server error: db closed')

    // A retry that succeeds also clears the failure state.
    await store.loadTags()
    expect(store.tagError.value).toBeNull()
  })
})

describe('useLibraries mutations', () => {
  it('creates a library and refreshes the current page', async () => {
    apiMock.createLibrary.mockResolvedValue(vueGuide)
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 25))
    const store = useLibraries()

    const created = await store.create({ name: 'Vue Guide' })

    expect(apiMock.createLibrary).toHaveBeenCalledWith({ name: 'Vue Guide' })
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({
      q: '',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
    expect(created).toEqual(vueGuide)
  })

  it('updates a library and refreshes the current page', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 25))
    apiMock.updateLibrary.mockResolvedValue({ ...vueGuide, name: 'Vue Guidebook' })
    const store = useLibraries()
    await store.refresh()

    const updated = await store.update('vue-guide', { name: 'Vue Guidebook' })

    expect(apiMock.updateLibrary).toHaveBeenCalledWith('vue-guide', {
      name: 'Vue Guidebook',
    })
    expect(updated).toEqual({ ...vueGuide, name: 'Vue Guidebook' })
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(2)
  })

  it('deletes a library and refreshes the current page', async () => {
    apiMock.deleteLibrary.mockResolvedValue(undefined)
    apiMock.listLibrariesPage
      .mockResolvedValueOnce(envelope([vueGuide], 1, 25))
      .mockResolvedValueOnce(envelope([], 0, 25))
    const store = useLibraries()
    await store.refresh()

    const removed = await store.remove('vue-guide')

    expect(apiMock.deleteLibrary).toHaveBeenCalledWith('vue-guide')
    expect(removed).toBe(true)
    expect(store.libraries.value).toEqual([])
    expect(store.total.value).toBe(0)
  })

  it('reports a failed delete without claiming success', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 25))
    apiMock.deleteLibrary.mockRejectedValue(new Error('Server error: db closed'))
    const store = useLibraries()
    await store.refresh()

    const removed = await store.remove('vue-guide')

    expect(removed).toBe(false)
    expect(store.error.value).toBe('Server error: db closed')
  })

  it('toggles active state and refreshes so filtered rows settle', async () => {
    const disabled = { ...vueGuide, is_active: false }
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 25))
    apiMock.toggleLibraryActive.mockResolvedValue(disabled)
    const store = useLibraries()
    await store.refresh()
    apiMock.listLibrariesPage.mockClear()
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))

    const ok = await store.toggleActive('vue-guide', false)

    expect(apiMock.toggleLibraryActive).toHaveBeenCalledWith('vue-guide', false)
    expect(ok).toBe(true)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
  })
})

describe('useLibraries reorder', () => {
  // Freshly created libraries share sort_order 0 until the first server
  // normalization, so the mocks keep tie values on purpose: the client must
  // compute positions from the full ordering, not from stored sort_order.
  const ties: Library[] = [
    { ...vueGuide, sort_order: 0 },
    { ...goManual, sort_order: 0 },
    { ...tsHandbook, sort_order: 0 },
  ]

  // In-memory stand-in for the server: the unpaginated listing serves the
  // current full manual ordering, and updateLibraryOrder performs the same
  // remove/insert and 0..n-1 renumbering as the real endpoint, so post-move
  // refreshes reflect persisted state. Unpaginated is detected by the absence
  // of both page and per_page, matching the real query contract.
  function mockServer(initialFull: Library[] = ties): void {
    let full = initialFull.map((library) => ({ ...library }))
    apiMock.listLibrariesPage.mockImplementation((params: LibraryListParams) => {
      if (params.page === undefined && params.perPage === undefined) {
        return Promise.resolve({ libraries: full.map((l) => ({ ...l })), total: full.length, page: 1, per_page: 0 })
      }
      const rows = full.filter((library) => library.is_active).map((l) => ({ ...l }))
      return Promise.resolve(envelope(rows, full.length, params.perPage ?? 25))
    })
    apiMock.updateLibraryOrder.mockImplementation((id: string, position: number) => {
      const without = full.filter((library) => library.id !== id)
      const dragged = full.find((library) => library.id === id)
      if (dragged === undefined) {
        return Promise.reject(new Error('Not found: library "' + id + '"'))
      }
      const clamped = Math.max(0, Math.min(position, without.length))
      full = [...without.slice(0, clamped), dragged, ...without.slice(clamped)]
        .map((library, index) => ({ ...library, sort_order: index }))
      return Promise.resolve({ ...full[clamped] })
    })
  }

  it('moves a library above the anchor and refreshes from the server', async () => {
    mockServer()
    const store = useLibraries()
    await store.refresh()

    await store.reorder('ts-handbook', 'vue-guide')

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('ts-handbook', 0)
    expect(
      store.libraries.value.map((library) => library.id),
    ).toEqual(['ts-handbook', 'vue-guide'])
    expect(store.error.value).toBeNull()
  })

  it('moves a library down before the anchor while skipping hidden rows', async () => {
    mockServer()
    const store = useLibraries()
    await store.refresh()

    await store.reorder('vue-guide', 'ts-handbook')

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('vue-guide', 1)
    expect(store.error.value).toBeNull()
  })

  it('places an end drop right after the last row visible in the active view', async () => {
    // The inactive goManual sits between the two actives in the full ordering;
    // the drop still lands immediately after the last visible row.
    mockServer()
    const store = useLibraries()
    await store.refresh()

    await store.reorder('vue-guide', null)

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('vue-guide', 2)
    expect(
      store.libraries.value.map((library) => library.id),
    ).toEqual(['ts-handbook', 'vue-guide'])
  })

  it('falls back gracefully when the full listing fails', async () => {
    apiMock.listLibrariesPage.mockImplementation((params: LibraryListParams) => {
      if (params.page === undefined && params.perPage === undefined) {
        return Promise.reject(new Error('Server error: db closed'))
      }
      return Promise.resolve(envelope([ties[0], ties[2]], 2, 25))
    })
    const store = useLibraries()
    await store.refresh()

    await store.reorder('ts-handbook', 'vue-guide')

    expect(store.error.value).toBe('Server error: db closed')
    expect(apiMock.updateLibraryOrder).not.toHaveBeenCalled()
    expect(
      store.libraries.value.map((library) => library.id),
    ).toEqual(['vue-guide', 'ts-handbook'])
  })

  it('rolls back the optimistic move when the reorder fails', async () => {
    mockServer()
    apiMock.updateLibraryOrder.mockRejectedValueOnce(
      new Error('Server error: db closed'),
    )
    const store = useLibraries()
    await store.refresh()

    await store.reorder('ts-handbook', 'vue-guide')

    expect(store.error.value).toBe('Server error: db closed')
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(
      store.libraries.value.map((library) => library.id),
    ).toEqual(['vue-guide', 'ts-handbook'])
  })

  it('ignores a drop when fewer than two rows are visible', async () => {
    mockServer([ties[0]])
    const store = useLibraries()
    await store.refresh()

    await store.reorder('vue-guide', null)

    expect(apiMock.updateLibraryOrder).not.toHaveBeenCalled()
  })
})

describe('useLibraries reorder gating', () => {
  it('allows reorder only on an unfiltered manual first page', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide, goManual], 2, 25))
    const store = useLibraries()
    await store.refresh()
    expect(store.canReorder.value).toBe(true)

    store.sort.value = 'name'
    expect(store.canReorder.value).toBe(false)

    store.sort.value = 'manual'
    store.q.value = 'go'
    expect(store.canReorder.value).toBe(false)

    store.q.value = ''
    store.tag.value = 'vue'
    expect(store.canReorder.value).toBe(false)

    store.tag.value = ''
    store.page.value = 2
    expect(store.canReorder.value).toBe(false)

    store.page.value = 1
    expect(store.canReorder.value).toBe(true)
  })
})

describe('useLibraries clearFilters', () => {
  it('resets every filter and triggers exactly one refresh without the debounce', async () => {
    vi.useFakeTimers()
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))
    const store = useLibraries()
    await vi.advanceTimersByTimeAsync(0)

    store.q.value = 'vue'
    store.active.value = 'all'
    store.tag.value = 'vue'
    store.sort.value = 'name'
    store.page.value = 2
    await flushPromises()
    apiMock.listLibrariesPage.mockClear()

    store.clearFilters()
    await vi.advanceTimersByTimeAsync(0)

    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({
      q: '',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
    // The debounced timer was cancelled along the way.
    await vi.advanceTimersByTimeAsync(1000)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(store.page.value).toBe(1)
  })
})

describe('useLibraries hydrateFilters', () => {
  it('applies every param in one suppressed pass with exactly one fetch and no debounce', async () => {
    vi.useFakeTimers()
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))
    const store = useLibraries()
    await vi.advanceTimersByTimeAsync(0)
    apiMock.listLibrariesPage.mockClear()

    store.hydrateFilters({ q: 'vue', active: 'all', tag: 'vue', sort: 'name', page: 2 })
    await flushPromises()

    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({
      q: 'vue',
      active: 'all',
      tag: 'vue',
      sort: 'name',
      page: 2,
      perPage: 20,
    })
    // Hydration is one-shot: the debounced q timer is never armed.
    await vi.advanceTimersByTimeAsync(1000)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(store.page.value).toBe(2)
  })

  it('coerces a non-finite or out-of-range page back to the first page', async () => {
    vi.useFakeTimers()
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))
    const store = useLibraries()
    await vi.advanceTimersByTimeAsync(0)
    apiMock.listLibrariesPage.mockClear()

    store.hydrateFilters({ q: 'vue', page: Number('abc') })
    await flushPromises()

    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({
      q: 'vue',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
    expect(store.page.value).toBe(1)
  })

  it('keeps user-side filtering debounced after a hydration', async () => {
    vi.useFakeTimers()
    apiMock.listLibrariesPage.mockResolvedValue(envelope([], 0, 25))
    const store = useLibraries()
    await vi.advanceTimersByTimeAsync(0)

    // The hydration fetches once; omitted params keep their current values.
    store.hydrateFilters({ q: 'vue', page: 2 })
    await flushPromises()
    apiMock.listLibrariesPage.mockClear()
    expect(store.q.value).toBe('vue')
    expect(store.active.value).toBe('active')
    expect(store.page.value).toBe(2)

    // A later user edit is typing, not hydration: the debounce arms again.
    store.q.value = 'react'
    await flushPromises()
    expect(apiMock.listLibrariesPage).not.toHaveBeenCalled()

    vi.advanceTimersByTime(300)
    await flushPromises()

    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({
      q: 'react',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
  })
})

describe('useLibraries export', () => {
  it('returns the exported markdown and leaves the list untouched', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 25))
    apiMock.exportLibrary.mockResolvedValue('# Vue Guide')
    const store = useLibraries()
    await store.refresh()

    const markdown = await store.exportMarkdown('vue-guide')

    expect(apiMock.exportLibrary).toHaveBeenCalledWith('vue-guide')
    expect(markdown).toBe('# Vue Guide')
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(1)
    expect(store.libraries.value).toEqual([vueGuide])
  })

  it('reports a failed export without a list change', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1, 25))
    apiMock.exportLibrary.mockRejectedValue(new Error('Server error: export failed'))
    const store = useLibraries()
    await store.refresh()

    const markdown = await store.exportMarkdown('vue-guide')

    expect(markdown).toBeUndefined()
    expect(store.error.value).toBe('Server error: export failed')
    expect(store.libraries.value).toEqual([vueGuide])
  })
})
