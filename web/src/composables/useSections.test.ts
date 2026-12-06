import { flushPromises } from '@vue/test-utils'
import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { buildSectionTree, useSections } from './useSections'
import type { Section } from '@/api/types'

const apiMock = vi.hoisted(() => ({
  listSections: vi.fn(),
  createSection: vi.fn(),
  updateSection: vi.fn(),
  deleteSection: vi.fn(),
  toggleSectionActive: vi.fn(),
  moveSection: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

const parent: Section = {
  id: 1,
  library_id: 'vue-guide',
  parent_id: null,
  title: 'Reactivity',
  breadcrumb: 'Reactivity',
  heading_level: 1,
  content: 'parent',
  token_estimate: 1,
  sort_order: 0,
  is_active: true,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const child: Section = {
  ...parent,
  id: 2,
  parent_id: 1,
  title: 'Watchers',
  breadcrumb: 'Reactivity > Watchers',
  heading_level: 2,
  sort_order: 1,
}

const sibling: Section = {
  ...parent,
  id: 3,
  title: 'Directives',
  breadcrumb: 'Directives',
  sort_order: 2,
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('useSections listing', () => {
  it('loads sections for the active library', async () => {
    apiMock.listSections.mockResolvedValue([parent, child, sibling])
    const libraryId = ref('vue-guide')
    const sectionsStore = useSections(libraryId)

    await sectionsStore.refresh()

    expect(apiMock.listSections).toHaveBeenCalledWith('vue-guide')
    expect(sectionsStore.sections.value).toHaveLength(3)
    expect(sectionsStore.loading.value).toBe(false)
    expect(sectionsStore.error.value).toBeNull()
  })

  it('reloads when the library id changes', async () => {
    apiMock.listSections.mockResolvedValue([])
    const libraryId = ref('vue-guide')
    useSections(libraryId)

    libraryId.value = 'go-manual'
    await flushPromises()

    expect(apiMock.listSections).toHaveBeenCalledWith('go-manual')
  })
})

describe('section tree building', () => {
  it('nests child sections under their parents', () => {
    const tree = buildSectionTree([parent, child, sibling])

    expect(tree.map((node) => node.section.id)).toEqual([1, 3])
    expect(tree[0]?.children.map((node) => node.section.id)).toEqual([2])
  })

  it('nests computed against the loaded list', async () => {
    apiMock.listSections.mockResolvedValue([parent, child, sibling])
    const sectionsStore = useSections(ref('vue-guide'))
    await sectionsStore.refresh()

    expect(sectionsStore.sectionTree.value.map((node) => node.section.id)).toEqual([1, 3])
  })

  it('treats orphaned parent ids as roots', () => {
    const orphan: Section = { ...child, id: 9, parent_id: 404 }
    expect(buildSectionTree([parent, orphan]).map((node) => node.section.id)).toEqual([1, 9])
  })
})

describe('useSections mutations', () => {
  it('creates a section and refreshes', async () => {
    apiMock.createSection.mockResolvedValue(child)
    apiMock.listSections.mockResolvedValue([parent, child, sibling])
    const sectionsStore = useSections(ref('vue-guide'))

    const created = await sectionsStore.create({ title: 'Watchers', content: 'watch', parent_id: 1 })

    expect(apiMock.createSection).toHaveBeenCalledWith('vue-guide', {
      title: 'Watchers',
      content: 'watch',
      parent_id: 1,
    })
    expect(created).toEqual(child)
    expect(apiMock.listSections).toHaveBeenCalled()
  })

  it('moves a section among siblings and refreshes', async () => {
    apiMock.moveSection.mockResolvedValue(child)
    apiMock.listSections.mockResolvedValue([parent, child, sibling])
    const sectionsStore = useSections(ref('vue-guide'))

    await sectionsStore.move(2, 'down')

    expect(apiMock.moveSection).toHaveBeenCalledWith('vue-guide', 2, { direction: 'down' })
    expect(apiMock.listSections).toHaveBeenCalled()
  })

  it('reparents with an explicit null to promote to root', async () => {
    apiMock.moveSection.mockResolvedValue(child)
    apiMock.listSections.mockResolvedValue([parent, child, sibling])
    const sectionsStore = useSections(ref('vue-guide'))

    await sectionsStore.reparent(2, null)

    expect(apiMock.moveSection).toHaveBeenCalledWith('vue-guide', 2, { parent_id: null })
  })

  it('updates section content in place', async () => {
    const rewritten = { ...child, title: 'New', content: 'new body' }
    apiMock.listSections.mockResolvedValue([parent, child, sibling])
    apiMock.updateSection.mockResolvedValue(rewritten)
    const sectionsStore = useSections(ref('vue-guide'))
    await sectionsStore.refresh()

    await sectionsStore.update(2, { title: 'New', content: 'new body' })

    expect(apiMock.updateSection).toHaveBeenCalledWith('vue-guide', 2, {
      title: 'New',
      content: 'new body',
    })
    expect(sectionsStore.sections.value).toContainEqual(rewritten)
  })

  it('surfaces failures without mutating state', async () => {
    apiMock.listSections.mockResolvedValue([parent])
    apiMock.moveSection.mockRejectedValue(new Error('Conflict: no sibling below'))
    const sectionsStore = useSections(ref('vue-guide'))
    await sectionsStore.refresh()

    await sectionsStore.move(1, 'down')

    expect(sectionsStore.error.value).toBe('Conflict: no sibling below')
    expect(sectionsStore.sections.value).toEqual([parent])
  })
})
