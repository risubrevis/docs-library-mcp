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

    await librariesStore.toggleActive('vue-guide', false)

    expect(apiMock.toggleLibraryActive).toHaveBeenCalledWith('vue-guide', false)
    expect(librariesStore.libraries.value).toEqual([disabled])
  })

  it('patches the reordered library in place', async () => {
    const moved = { ...vueGuide, sort_order: 4 }
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    apiMock.updateLibraryOrder.mockResolvedValue(moved)
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.updateOrder('vue-guide', 4)

    expect(apiMock.updateLibraryOrder).toHaveBeenCalledWith('vue-guide', 4)
    expect(librariesStore.libraries.value).toEqual([moved])
  })

  it('surfaces errors without mutating the list', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide])
    apiMock.toggleLibraryActive.mockRejectedValue(new Error('Not found: library "x"'))
    const librariesStore = useLibraries()
    await librariesStore.refresh()

    await librariesStore.toggleActive('x', true)

    expect(librariesStore.error.value).toBe('Not found: library "x"')
    expect(librariesStore.libraries.value).toEqual([vueGuide])
  })
})
