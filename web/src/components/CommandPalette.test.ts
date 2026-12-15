import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import CommandPalette from './CommandPalette.vue'
import type { Library, LibraryListEnvelope } from '@/api/types'

const apiMock = vi.hoisted(() => ({
  listLibrariesPage: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

function makeLibrary(id: string, name: string, options: Partial<Library> = {}): Library {
  return {
    id,
    name,
    version: '1.0.0',
    description: '',
    tags: [],
    is_active: true,
    sort_order: 0,
    section_count: 3,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...options,
  }
}

const libraries = [
  makeLibrary('vue-guide', 'Vue Guide', { description: 'Vue 3 in practice' }),
  makeLibrary('go-guide', 'Go Guide', { version: '2.0.0', section_count: 7 }),
]

function envelope(): LibraryListEnvelope {
  return { libraries, total: libraries.length, page: 1, per_page: 25 }
}

// The palette talks to the router for every navigation command, so tests run
// against a real router in memory mode instead of a RouterLink stub.
const router = createRouter({
  history: createMemoryHistory(),
  routes: [
    { path: '/', component: { template: '<div />' } },
    { path: '/search', component: { template: '<div />' } },
    { path: '/import', component: { template: '<div />' } },
    { path: '/libraries/:id', component: { template: '<div />' } },
  ],
})

let wrapper: VueWrapper | null = null

async function mountPalette(): Promise<VueWrapper> {
  wrapper = mount(CommandPalette, {
    // Attached so the teleported palette shares document.body and can be focused.
    attachTo: document.body,
    props: { modelValue: true },
    global: { plugins: [router] },
  })
  await flushPromises()
  return wrapper
}

// Teleported markup is not reachable through wrapper.find; query document.body.
function paletteInput(): HTMLInputElement {
  const input = document.body.querySelector<HTMLInputElement>(
    'input[aria-label="Command palette search"]',
  )
  if (input === null) {
    throw new Error('Command palette search input not found')
  }
  return input
}

function paletteRows(): HTMLButtonElement[] {
  return [...document.body.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')]
}

function typeQuery(value: string): void {
  const input = paletteInput()
  input.value = value
  input.dispatchEvent(new Event('input'))
}

function pressKey(key: string): void {
  // Real keyboard events bubble; the handler sits on the dialog container.
  paletteInput().dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
}

beforeEach(async () => {
  vi.clearAllMocks()
  apiMock.listLibrariesPage.mockResolvedValue(envelope())
  await router.push('/')
  await router.isReady()
})

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('CommandPalette', () => {
  it('opens with a focused search input and lists commands and libraries', async () => {
    await mountPalette()

    const input = paletteInput()
    expect(input.placeholder).toBe('Type a command or library name…')
    expect(document.activeElement).toBe(input)

    const labels = paletteRows().map((row) => row.textContent ?? '')
    expect(labels.some((text) => text.includes('Go to Home'))).toBe(true)
    expect(labels.some((text) => text.includes('Go to Search'))).toBe(true)
    expect(labels.some((text) => text.includes('Vue Guide'))).toBe(true)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({ active: 'all' })
  })

  it('filters library entries while typing', async () => {
    await mountPalette()

    typeQuery('vue')
    await flushPromises()

    const rows = paletteRows()
    expect(rows).toHaveLength(1)
    expect(rows[0]?.textContent).toContain('Vue Guide')
  })

  it('shows a no-match row for unmatched queries', async () => {
    await mountPalette()

    typeQuery('zzz')
    await flushPromises()

    expect(paletteRows()).toHaveLength(0)
    expect(document.body.textContent).toContain("No matches for 'zzz'")
  })

  it('navigates to a library route with ArrowDown and Enter', async () => {
    const palette = await mountPalette()

    // Commands: Go to Home, Go to Search, Go to Import, New library,
    // Toggle theme — five presses reach the first library row.
    pressKey('ArrowDown')
    pressKey('ArrowDown')
    pressKey('ArrowDown')
    pressKey('ArrowDown')
    pressKey('ArrowDown')
    pressKey('Enter')
    await flushPromises()

    expect(router.currentRoute.value.path).toBe('/libraries/vue-guide')
    expect(palette.emitted('update:modelValue')).toEqual([[false]])
  })

  it('closes on Escape and releases the body scroll lock', async () => {
    const palette = await mountPalette()
    expect(document.body.style.overflow).toBe('hidden')

    pressKey('Escape')
    await flushPromises()

    expect(palette.emitted('update:modelValue')).toEqual([[false]])
    expect(document.body.style.overflow).toBe('')
  })

  it('keeps commands working and shows a failure hint when libraries fail to load', async () => {
    apiMock.listLibrariesPage.mockRejectedValueOnce(new Error('offline'))

    await mountPalette()

    const labels = paletteRows().map((row) => row.textContent ?? '')
    expect(labels.some((text) => text.includes('Go to Home'))).toBe(true)
    expect(labels.some((text) => text.includes('Go to Import'))).toBe(true)
    // The Libraries group degrades to a single hint row instead of entries.
    expect(document.body.textContent).toContain('Libraries')
    expect(document.body.textContent).toContain('Libraries could not be loaded')
  })
})
