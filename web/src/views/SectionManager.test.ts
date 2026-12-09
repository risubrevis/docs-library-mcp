import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Library, Section } from '@/api/types'
import SectionManager from './SectionManager.vue'

const apiMock = vi.hoisted(() => ({
  getLibrary: vi.fn(),
  listSections: vi.fn(),
  deleteSection: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

// The view reads the target library id from the route params.
vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { id: 'vue-guide' } }),
}))

const library: Library = {
  id: 'vue-guide',
  name: 'Vue Guide',
  version: '1.0.0',
  description: '',
  tags: [],
  is_active: true,
  sort_order: 0,
  section_count: 0,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

function makeSection(
  id: number,
  parentId: number | null,
  title: string,
  headingLevel: number,
): Section {
  return {
    id,
    library_id: 'vue-guide',
    parent_id: parentId,
    title,
    breadcrumb: title,
    heading_level: headingLevel,
    content: '',
    token_estimate: 0,
    sort_order: id,
    is_active: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

const nestedSections = [
  makeSection(1, null, 'Reactivity', 1),
  makeSection(2, 1, 'Watchers', 2),
  makeSection(3, null, 'Directives', 1),
]

// ConfirmDialog teleports to document.body, so its buttons are found there
// by exact visible label.
function findBodyButton(label: string): HTMLButtonElement {
  const buttons = [...document.body.querySelectorAll('button')]
  const found = buttons.find((button) => button.textContent?.trim() === label)
  if (found === undefined) {
    throw new Error(`Button not found: ${label}`)
  }
  return found
}

let view: VueWrapper | null = null

async function mountManager(): Promise<VueWrapper> {
  apiMock.listSections.mockResolvedValue(nestedSections)
  view = mount(SectionManager)
  await flushPromises()
  return view
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMock.getLibrary.mockResolvedValue(library)
  apiMock.deleteSection.mockResolvedValue(undefined)
})

afterEach(() => {
  view?.unmount()
  view = null
  document.body.innerHTML = ''
})

describe('SectionManager destructive flows', () => {
  it('warns about the nested subtree before deleting a section', async () => {
    const manager = await mountManager()

    expect(document.body.textContent).not.toContain('cannot be undone')
    await manager.find('button[aria-label="Delete Reactivity"]').trigger('click')

    expect(document.body.textContent).toContain(
      'This permanently deletes "Reactivity"',
    )
    expect(document.body.textContent).toContain('and its 1 nested section')
    expect(apiMock.deleteSection).not.toHaveBeenCalled()
  })

  it('deletes a top-level section without a subtree warning', async () => {
    const manager = await mountManager()

    await manager.find('button[aria-label="Delete Directives"]').trigger('click')

    expect(document.body.textContent).toContain(
      'This permanently deletes "Directives".',
    )
    expect(document.body.textContent).toContain(
      'The action cannot be undone.',
    )
    expect(document.body.textContent).not.toContain('nested section')
  })

  it('cancels the delete without calling the API', async () => {
    const manager = await mountManager()

    await manager.find('button[aria-label="Delete Directives"]').trigger('click')
    findBodyButton('Cancel').click()
    await flushPromises()

    expect(document.body.textContent).not.toContain('cannot be undone')
    expect(apiMock.deleteSection).not.toHaveBeenCalled()
    expect(manager.text()).toContain('Directives')
  })

  it('deletes the section after confirmation', async () => {
    const manager = await mountManager()

    await manager.find('button[aria-label="Delete Watchers"]').trigger('click')
    findBodyButton('Delete').click()
    await flushPromises()

    expect(apiMock.deleteSection).toHaveBeenCalledWith('vue-guide', 2)
    expect(manager.text()).toContain('Reactivity')
  })
})