import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useLibraries } from './useLibraries'
import type { Library } from '@/api/types'

const apiMock = vi.hoisted(() => ({
  listLibraries: vi.fn(),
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
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const tsHandbook: Library = {
  id: 'ts-handbook',
  name: 'TypeScript Handbook',
  version: '5.4.0',
  description: 'Type system reference',
  tags: ['typescript', 'frontend'],
  is_active: true,
  sort_order: 2,
  section_count: 7,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('useLibraries listing', () => {
  it('populates the list on refresh', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    const librariesStore = useLibraries()

    await librariesStore.refresh()

    expect(librariesStore.libraries.value).toEqual([vueGuide])
    expect(librariesStore.loading.value).toBe(false)
    expect(librariesStore.error.value).toBeNull()
    expect(apiMock.listLibraries).toHaveBeenCalledWith(false)
  })

  it('keeps the previous list and reports the failure reason', async () => {
    apiMock.listLibraries.mockResolvedValueOnce([vueGuide])
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    apiMock.listLibraries.mockRejectedValueOnce(new Error('Server error: db closed'))
    await librariesStore.refresh()

    expect(librariesStore.error.value).toBe('Server error: db closed')
    expect(librariesStore.libraries.value).toEqual([vueGuide])
    expect(librariesStore.loading.value).toBe(false)
  })

  it('re-fetches with all=true when showAll flips', async () => {
    apiMock.listLibraries.mockResolvedValue([])
    const librariesStore = useLibraries()

    librariesStore.showAll.value = true
    await flushPromises()

    expect(apiMock.listLibraries).toHaveBeenCalledWith(true)
  })
})

describe('useLibraries filtering', () => {
  it('matches name, description, version, and tags case-insensitively', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide, goManual])
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    librariesStore.filter.value = 'GO'

    expect(librariesStore.filteredLibraries.value).toEqual([goManual])
  })

  it('matches library ids case-insensitively', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide, goManual])
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    librariesStore.filter.value = 'o-man'

    expect(librariesStore.filteredLibraries.value).toEqual([goManual])
  })

  it('returns everything for an empty or whitespace filter', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide, goManual])
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    librariesStore.filter.value = '   '

    expect(librariesStore.filteredLibraries.value).toEqual([vueGuide, goManual])
  })
})

describe('useLibraries mutations', () => {
  it('creates a library and refreshes the list', async () => {
    apiMock.createLibrary.mockResolvedValue(vueGuide)
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    const librariesStore = useLibraries()

    const created = await librariesStore.create({ name: 'Vue Guide' })

    expect(apiMock.createLibrary).toHaveBeenCalledWith({ name: 'Vue Guide' })
    expect(apiMock.listLibraries).toHaveBeenCalled()
    expect(created).toEqual(vueGuide)
  })

  it('deletes a library and refreshes the list', async () => {
    apiMock.deleteLibrary.mockResolvedValue(undefined)
    apiMock.listLibraries.mockResolvedValue([])
    const librariesStore = useLibraries()

    const removed = await librariesStore.remove('vue-guide')

    expect(apiMock.deleteLibrary).toHaveBeenCalledWith('vue-guide')
    expect(removed).toBe(true)
    expect(librariesStore.libraries.value).toEqual([])
  })

  it('patches the toggled library in place', async () => {
    const disabled = { ...vueGuide, is_active: false }
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    apiMock.toggleLibraryActive.mockResolvedValue(disabled)
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    const ok = await librariesStore.toggleActive('vue-guide', false)

    expect(apiMock.toggleLibraryActive).toHaveBeenCalledWith('vue-guide', false)
    expect(librariesStore.libraries.value).toEqual([disabled])
    expect(ok).toBe(true)
  })

  it('patches the updated library in place without a refetch', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    const renamed = { ...vueGuide, name: 'Vue Guidebook' }
    apiMock.updateLibrary.mockResolvedValue(renamed)
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    const updated = await librariesStore.update('vue-guide', { name: 'Vue Guidebook' })

    expect(apiMock.updateLibrary).toHaveBeenCalledWith('vue-guide', {
      name: 'Vue Guidebook',
    })
    expect(updated).toEqual(renamed)
    expect(apiMock.listLibraries).toHaveBeenCalledTimes(1)
    expect(librariesStore.libraries.value).toEqual([renamed])
  })

  it('surfaces errors without mutating the list', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    apiMock.toggleLibraryActive.mockRejectedValue(new Error('Not found: library "x"'))
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.toggleActive('x', true)

    expect(librariesStore.error.value).toBe('Not found: library "x"')
    expect(librariesStore.libraries.value).toEqual([vueGuide])
    expect(await librariesStore.toggleActive('x', true)).toBe(false)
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

  // In-memory stand-in for the server: listLibraries serves the current full
  // ordering, and updateLibraryOrder performs the same remove/insert and
  // 0..n-1 renumbering as the real endpoint, so post-move refreshes reflect
  // persisted state.
  function mockServer(initialFull: Library[] = ties): void {
    let full = initialFull.map((library) => ({ ...library }))
    apiMock.listLibraries.mockImplementation((all?: boolean) => {
      const rows = all ? full : full.filter((library) => library.is_active)
      return Promise.resolve(rows.map((library) => ({ ...library })))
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
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.reorder('ts-handbook', 'vue-guide')

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('ts-handbook', 0)
    expect(
      librariesStore.libraries.value.map((library) => library.id),
    ).toEqual(['ts-handbook', 'vue-guide'])
    expect(librariesStore.error.value).toBeNull()
  })

  it('moves a library down before the anchor while skipping hidden rows', async () => {
    mockServer()
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.reorder('vue-guide', 'ts-handbook')

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('vue-guide', 1)
    expect(librariesStore.error.value).toBeNull()
  })

  it('places an end drop right after the last visible row', async () => {
    // Trailing inactive rows stay behind the moved one: the drop targets the
    // exact position instead of clamping to the end of the full ordering.
    mockServer([
      { ...vueGuide, sort_order: 0 },
      { ...tsHandbook, sort_order: 0 },
      { ...goManual, sort_order: 0 },
    ])
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.reorder('vue-guide', null)

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('vue-guide', 1)
  })

  it('ends the reorder after the last row visible in the active view', async () => {
    // The inactive goManual sits between the two actives in the full ordering;
    // the drop still lands immediately after the last visible row.
    mockServer()
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.reorder('vue-guide', null)

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('vue-guide', 2)
    expect(
      librariesStore.libraries.value.map((library) => library.id),
    ).toEqual(['ts-handbook', 'vue-guide'])
  })

  it('rolls back the optimistic move when the reorder fails', async () => {
    mockServer()
    apiMock.updateLibraryOrder.mockRejectedValueOnce(
      new Error('Server error: db closed'),
    )
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.reorder('ts-handbook', 'vue-guide')

    expect(librariesStore.error.value).toBe('Server error: db closed')
    expect(apiMock.updateLibraryOrder).toHaveBeenCalledTimes(1)
    expect(
      librariesStore.libraries.value.map((library) => library.id),
    ).toEqual(['vue-guide', 'ts-handbook'])
  })

  it('does not reorder when the full listing fails', async () => {
    apiMock.listLibraries.mockImplementation((all?: boolean) =>
      all
        ? Promise.reject(new Error('Server error: db closed'))
        : Promise.resolve([ties[0], ties[2]]),
    )
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.reorder('ts-handbook', 'vue-guide')

    expect(librariesStore.error.value).toBe('Server error: db closed')
    expect(apiMock.updateLibraryOrder).not.toHaveBeenCalled()
    expect(
      librariesStore.libraries.value.map((library) => library.id),
    ).toEqual(['vue-guide', 'ts-handbook'])
  })

  it('ignores a drop onto the dragged row itself', async () => {
    mockServer()
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.reorder('ts-handbook', 'ts-handbook')

    expect(apiMock.updateLibraryOrder).not.toHaveBeenCalled()
    expect(
      librariesStore.libraries.value.map((library) => library.id),
    ).toEqual(['vue-guide', 'ts-handbook'])
  })
})

describe('useLibraries export', () => {
  it('returns the exported markdown and leaves the list untouched', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    apiMock.exportLibrary.mockResolvedValue('# Vue Guide')
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    const markdown = await librariesStore.exportMarkdown('vue-guide')

    expect(apiMock.exportLibrary).toHaveBeenCalledWith('vue-guide')
    expect(markdown).toBe('# Vue Guide')
    expect(apiMock.listLibraries).toHaveBeenCalledTimes(1)
    expect(librariesStore.libraries.value).toEqual([vueGuide])
  })

  it('reports a failed export without a list change', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    apiMock.exportLibrary.mockRejectedValue(new Error('Server error: export failed'))
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    const markdown = await librariesStore.exportMarkdown('vue-guide')

    expect(markdown).toBeUndefined()
    expect(librariesStore.error.value).toBe('Server error: export failed')
    expect(librariesStore.libraries.value).toEqual([vueGuide])
  })
})
