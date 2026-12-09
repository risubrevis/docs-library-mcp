import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Library } from '@/api/types'
import LibraryList from './LibraryList.vue'

const apiMock = vi.hoisted(() => ({
  listLibraries: vi.fn(),
  deleteLibrary: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

function makeLibrary(id: string, name: string, sectionCount: number): Library {
  return {
    id,
    name,
    version: '1.0.0',
    description: '',
    tags: [],
    is_active: true,
    sort_order: 0,
    section_count: sectionCount,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

const vueGuide = makeLibrary('vue-guide', 'Vue Guide', 3)
const goGuide = makeLibrary('go-guide', 'Go Guide', 2)

// The row links to the library page with RouterLink; the stub keeps the
// anchor inert outside a router context.
const routerLinkStub = { template: '<a><slot /></a>' }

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

async function mountList(): Promise<VueWrapper> {
  view = mount(LibraryList, {
    global: { stubs: { RouterLink: routerLinkStub } },
  })
  await flushPromises()
  return view
}

beforeEach(() => {
  vi.clearAllMocks()
})

afterEach(() => {
  view?.unmount()
  view = null
  document.body.innerHTML = ''
})

describe('LibraryList destructive flows', () => {
  it('opens the delete confirmation only when the row action is used', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide, goGuide])
    const list = await mountList()

    expect(document.body.textContent).not.toContain('cannot be undone')
    await list.find('button[aria-label="Delete Vue Guide"]').trigger('click')

    expect(document.body.textContent).toContain('Delete "Vue Guide"')
    expect(document.body.textContent).toContain(
      'and its 3 sections? This cannot be undone.',
    )
    expect(apiMock.deleteLibrary).not.toHaveBeenCalled()
  })

  it('cancels the delete without calling the API', async () => {
    apiMock.listLibraries.mockResolvedValue([vueGuide, goGuide])
    const list = await mountList()

    await list.find('button[aria-label="Delete Vue Guide"]').trigger('click')
    findBodyButton('Cancel').click()
    await flushPromises()

    expect(document.body.textContent).not.toContain('cannot be undone')
    expect(apiMock.deleteLibrary).not.toHaveBeenCalled()
    expect(list.text()).toContain('Vue Guide')
  })

  it('deletes the library after confirmation', async () => {
    apiMock.listLibraries
      .mockResolvedValueOnce([vueGuide, goGuide])
      .mockResolvedValueOnce([goGuide])
    apiMock.deleteLibrary.mockResolvedValue(undefined)
    const list = await mountList()

    await list.find('button[aria-label="Delete Vue Guide"]').trigger('click')
    findBodyButton('Delete').click()
    await flushPromises()

    expect(apiMock.deleteLibrary).toHaveBeenCalledWith('vue-guide')
    expect(list.text()).not.toContain('Vue Guide')
  })
})
