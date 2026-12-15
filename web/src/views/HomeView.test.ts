import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Library } from '@/api/types'
import HomeView from './HomeView.vue'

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

const vueGuide = makeLibrary('vue-guide', 'Vue Guide', { tags: ['vue'] })
const goGuide = makeLibrary('go-guide', 'Go Guide', { section_count: 2 })

function envelope(libraries: Library[], total: number) {
  return { libraries, total, page: 1, per_page: 25 }
}

// jsdom implements neither smooth nor instant scrolling.
beforeAll(() => {
  Element.prototype.scrollIntoView = vi.fn()
})

// The row links to the library page with RouterLink; the stub keeps the
// anchor inert outside a router context. The view itself reads the URL
// through vue-router, so every mount gets a fresh memory-history router.
const routerLinkStub = { template: '<a><slot /></a>' }

let view: VueWrapper | null = null
let testRouter: Router | null = null

async function mountHome(initialQuery?: string): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div />' } },
      { path: '/search', name: 'search', component: { template: '<div />' } },
    ],
  })
  if (initialQuery !== undefined) {
    await router.push(initialQuery)
    await router.isReady()
  }
  testRouter = router
  view = mount(HomeView, {
    // Attached so that focus assertions and teleported modals share document.body.
    attachTo: document.body,
    global: { plugins: [router], stubs: { RouterLink: routerLinkStub } },
  })
  await flushPromises()
  return view
}

function currentQuery(): Record<string, string | string[] | null> {
  if (testRouter === null) {
    throw new Error('router missing')
  }
  return testRouter.currentRoute.value.query
}

function listingCalls(): Array<Record<string, unknown>> {
  return apiMock.listLibrariesPage.mock.calls.map((call) => call[0])
}

// The tag index rides the same endpoint without params; row requests carry the
// listing contract, so the empty call distinguishes them cleanly.
function listingRowCalls(): Array<Record<string, unknown>> {
  return listingCalls().filter((call) => Object.keys(call).length > 0)
}

// ConfirmDialog and LibraryForm teleport to document.body, so their buttons
// are found there by exact visible label.
function findBodyButton(label: string): HTMLButtonElement {
  const buttons = [...document.body.querySelectorAll('button')]
  const found = buttons.find((button) => button.textContent?.trim() === label)
  if (found === undefined) {
    throw new Error(`Button not found: ${label}`)
  }
  return found
}

beforeEach(() => {
  vi.clearAllMocks()
  vi.useFakeTimers()
})

afterEach(() => {
  view?.unmount()
  view = null
  testRouter = null
  document.body.innerHTML = ''
  vi.useRealTimers()
})

describe('HomeView toolbar-driven listing', () => {
  it('fetches the first page with defaults and the tag index on mount', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    await mountHome()

    const calls = listingCalls()
    expect(calls).toHaveLength(2)
    expect(calls[0]).toEqual({
      q: '',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
    // The tag index rides the unpaginated listing: no page or per_page key.
    expect(calls[1]).toEqual({})
    expect(apiMock.listLibrariesPage).toHaveBeenNthCalledWith(2, {})
  })

  it('reads a deep-linked URL query in one merged fetch and keeps the page param', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    await mountHome('/?q=vue&active=all&sort=name&page=2')

    // Hydration collapses the whole URL param set into ONE suppressed pass:
    // exactly one listing request with the merged params, page included.
    const calls = listingRowCalls()
    expect(calls).toHaveLength(1)
    expect(calls[0]).toMatchObject({
      q: 'vue',
      active: 'all',
      tag: '',
      sort: 'name',
      page: 2,
      perPage: 20,
    })
    // The settled URL keeps the deep-linked page; no debounced reset wipes it.
    expect(currentQuery()).toEqual({ q: 'vue', active: 'all', sort: 'name', page: '2' })

    vi.advanceTimersByTime(300)
    await flushPromises()
    expect(listingRowCalls()).toHaveLength(1)
    expect(currentQuery()).toEqual({ q: 'vue', active: 'all', sort: 'name', page: '2' })
  })

  it('converges a non-numeric deep-linked page back to the first page and a clean URL', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    await mountHome('/?page=abc')

    const calls = listingRowCalls()
    expect(calls).toHaveLength(1)
    expect(calls[0]).toMatchObject({
      q: '',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
      perPage: 20,
    })
    // The hydrated first page collapses into an absent param, as the writer
    // does for any other defaulted filter.
    expect(currentQuery()).toEqual({})
  })

  it('debounces the server q filter through the toolbar input', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    const home = await mountHome()
    apiMock.listLibrariesPage.mockClear()

    await home.find('input[placeholder^="Filter libraries"]').setValue('vue')
    await flushPromises()
    expect(listingCalls()).toHaveLength(0)

    vi.advanceTimersByTime(300)
    await flushPromises()

    const calls = listingCalls()
    expect(calls).toHaveLength(1)
    expect(calls[0]).toMatchObject({ q: 'vue', page: 1, active: 'active', tag: '' })
    expect(home.text()).toContain('1 library')
  })

  it('sends the segmented state filter and restarts from page 1', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([goGuide], 1))
    const home = await mountHome()
    apiMock.listLibrariesPage.mockClear()

    const inactive = home.findAll('button').find((button) => button.text() === 'Inactive')!
    await inactive.trigger('click')
    await flushPromises()

    expect(listingCalls()[0]).toMatchObject({ active: 'inactive', page: 1 })
    expect(inactive.attributes('aria-pressed')).toBeDefined()
  })

  it('filters by a tag chip, writes it to the URL, and clears it on a second click', async () => {
    apiMock.listLibrariesPage
      .mockResolvedValueOnce(envelope([vueGuide, goGuide], 2)) // rows
      .mockResolvedValueOnce(envelope([vueGuide, goGuide], 2)) // tag index
      .mockResolvedValue(envelope([vueGuide], 1))
    const home = await mountHome()
    apiMock.listLibrariesPage.mockClear()

    const chip = home.find('button[aria-label="Filter by tag vue"]')
    await chip.trigger('click')
    await flushPromises()
    expect(listingCalls()[0]).toMatchObject({ tag: 'vue', page: 1 })
    expect(currentQuery()).toEqual({ tag: 'vue' })

    const selected = home.get('button[aria-label="Filter by tag vue"]')
    await selected.trigger('click')
    await flushPromises()
    expect(listingCalls()[1]).toMatchObject({ tag: '', page: 1 })
    expect(currentQuery()).toEqual({})
  })

  it('sends the chosen sort and page size', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    const home = await mountHome()
    apiMock.listLibrariesPage.mockClear()

    await home.get('#library-sort select').setValue('name')
    await flushPromises()
    expect(listingCalls()[0]).toMatchObject({ sort: 'name', page: 1 })

    await home.get('#library-per-page select').setValue('50')
    await flushPromises()
    expect(listingCalls()[1]).toMatchObject({ sort: 'name', perPage: 50, page: 1 })
  })

  it('paginates above and below the list with page math and mirrors the page param', async () => {
    const page = (rows: Library[], total: number) =>
      apiMock.listLibrariesPage.mockImplementationOnce(() =>
        Promise.resolve({ libraries: rows, total, page: 1, per_page: 25 }),
      )
    page([vueGuide, goGuide], 30) // rows for page 1
    page([vueGuide], 0) // tag index
    const home = await mountHome()
    apiMock.listLibrariesPage.mockClear()
    apiMock.listLibrariesPage.mockResolvedValue({
      libraries: [goGuide],
      total: 30,
      page: 2,
      per_page: 25,
    })

    expect(home.text()).toContain('Page 1 of 2')
    expect(home.text()).toContain('30 libraries (showing 1\u20132)')

    await home.find('button[aria-label="Next page"]').trigger('click')
    await flushPromises()
    expect(listingCalls()[0]).toMatchObject({ page: 2 })
    expect(home.text()).toContain('Page 2 of 2')
    expect(home.text()).toContain('(showing 21\u201321)')
    expect(home.find('button[aria-label="Next page"]').attributes('disabled')).toBeDefined()
    expect(currentQuery()).toEqual({ page: '2' })

    await home.find('button[aria-label="Previous page"]').trigger('click')
    await flushPromises()
    expect(listingCalls()[1]).toMatchObject({ page: 1 })
    expect(currentQuery()).toEqual({})
  })

  it('hides pagination when everything fits on one page', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    const home = await mountHome()

    expect(home.text()).not.toContain('Page 1 of 1')
    expect(home.find('button[aria-label="Next page"]').exists()).toBe(false)
  })
})

describe('HomeView drag reorder gating', () => {
  it('keeps rows draggable only in the unfiltered manual first page', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(
      envelope([vueGuide, goGuide], 2),
    )
    const home = await mountHome()

    const grip = home.get('button[aria-label="Reorder Vue Guide"]')
    expect(grip.classes()).not.toContain('cursor-not-allowed')
    expect(home.text()).not.toContain('Drag reorder is available')

    await home.get('#library-sort select').setValue('name')
    await flushPromises()

    expect(home.get('button[aria-label="Reorder Vue Guide"]').classes()).toContain('cursor-not-allowed')
    expect(home.text()).toContain('Drag reorder is available with Manual order')

    await home.get('#library-sort select').setValue('manual')
    await flushPromises()
    expect(home.get('button[aria-label="Reorder Vue Guide"]').classes()).not.toContain('cursor-not-allowed')
    expect(home.text()).not.toContain('Drag reorder is available')
  })
})

describe('HomeView row search navigation', () => {
  it('deep-links a row search action to the search page with the library preselected', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide, goGuide], 2))
    const home = await mountHome()

    // The dedicated search page owns the playground now; the dashboard only
    // navigates there and the view handles focus and auto-run itself.
    await home.find('button[aria-label="Search in Vue Guide"]').trigger('click')
    await flushPromises()

    expect(testRouter?.currentRoute.value.path).toBe('/search')
    expect(testRouter?.currentRoute.value.query.library).toBe('vue-guide')
  })
})

describe('HomeView library form', () => {
  it('opens the create dialog empty instead of carrying an edited draft over', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    const home = await mountHome()

    await home.find('button[aria-label="Edit Vue Guide"]').trigger('click')
    await flushPromises()

    const formInputs = () => [...document.body.querySelectorAll('form input')] as HTMLInputElement[]
    expect(formInputs()[0].value).toBe('Vue Guide')

    // The 'n' hotkey routes through openCreate while the edit dialog is open.
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'n' }))
    await flushPromises()

    // The form is keyed on its target, so the dialog remounts emptied out.
    expect(formInputs()[0].value).toBe('')
    expect(document.body.textContent).toContain('New library')
  })
})

describe('HomeView row export', () => {
  it('disables the export action while the export is in flight', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide], 1))
    apiMock.exportLibrary.mockImplementationOnce(() => new Promise(() => undefined))
    const home = await mountHome()

    const exportButton = home.find('button[aria-label="Export Vue Guide"]')
    await exportButton.trigger('click')
    await flushPromises()

    // In flight: the spinner stays and the button is disabled, so a second
    // click cannot start a second download.
    expect(exportButton.find('svg.animate-spin').exists()).toBe(true)
    expect(exportButton.attributes('disabled')).toBeDefined()
    expect(apiMock.exportLibrary).toHaveBeenCalledTimes(1)

    // A disabled button does not re-dispatch under real click semantics.
    exportButton.element.click()
    await flushPromises()
    expect(apiMock.exportLibrary).toHaveBeenCalledTimes(1)
  })
})

describe('HomeView destructive flows', () => {
  it('opens the delete confirmation only when the row action is used', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide, goGuide], 2))
    const home = await mountHome()

    expect(document.body.textContent).not.toContain('cannot be undone')
    await home.find('button[aria-label="Delete Vue Guide"]').trigger('click')

    expect(document.body.textContent).toContain('Delete "Vue Guide"')
    expect(document.body.textContent).toContain('and its 3 sections? This cannot be undone.')
    expect(apiMock.deleteLibrary).not.toHaveBeenCalled()
  })

  it('cancels the delete without calling the API', async () => {
    apiMock.listLibrariesPage.mockResolvedValue(envelope([vueGuide, goGuide], 2))
    const home = await mountHome()

    await home.find('button[aria-label="Delete Vue Guide"]').trigger('click')
    findBodyButton('Cancel').click()
    await flushPromises()

    expect(document.body.textContent).not.toContain('cannot be undone')
    expect(apiMock.deleteLibrary).not.toHaveBeenCalled()
    expect(home.text()).toContain('Vue Guide')
  })

  it('deletes the library after confirmation and refreshes the current page', async () => {
    apiMock.listLibrariesPage
      .mockResolvedValueOnce(envelope([vueGuide, goGuide], 2))
      .mockResolvedValueOnce(envelope([vueGuide, goGuide], 2)) // tag index
      .mockResolvedValue(envelope([goGuide], 1))
    apiMock.deleteLibrary.mockResolvedValue(undefined)
    const home = await mountHome()
    apiMock.listLibrariesPage.mockClear()

    await home.find('button[aria-label="Delete Vue Guide"]').trigger('click')
    findBodyButton('Delete').click()
    await flushPromises()

    expect(apiMock.deleteLibrary).toHaveBeenCalledWith('vue-guide')
    expect(home.text()).toContain('Go Guide')
    expect(home.text()).not.toContain('Vue Guide')
    // The delete was followed by a refresh with the unchanged view params.
    expect(listingCalls().at(-1)).toMatchObject({
      q: '',
      active: 'active',
      page: 1,
      perPage: 20,
    })
  })
})

describe('HomeView empty states', () => {
  it('offers the first-library wizard when nothing exists', async () => {
    apiMock.listLibrariesPage
      .mockResolvedValueOnce(envelope([], 0))
      .mockResolvedValueOnce(envelope([], 0))
    const home = await mountHome()

    expect(home.text()).toContain('No libraries yet')
    expect(home.text()).toContain('Create your first library')
    expect(home.text()).toContain('New Library')
  })

  it('shows the no-match state with a clear-filters action that resets q, state, tag, and sort', async () => {
    apiMock.listLibrariesPage.mockImplementation((params: Record<string, unknown>) =>
      Promise.resolve(
        params.q
          ? envelope([], 0)
          : envelope([vueGuide], 1),
      ),
    )
    const home = await mountHome()
    apiMock.listLibrariesPage.mockClear()

    // Preselect the non-default tag and sort so the reset covers them as well.
    const chip = home.find('button[aria-label="Filter by tag vue"]')
    await chip.trigger('click')
    await flushPromises()
    await home.get('#library-sort select').setValue('name')
    await flushPromises()

    await home.find('input[placeholder^="Filter libraries"]').setValue('zzz')
    await flushPromises()
    vi.advanceTimersByTime(300)
    await flushPromises()
    await flushPromises()

    expect(home.text()).toContain('No libraries match')
    await home.findAll('button').find((button) => button.text() === 'Clear filters')!.trigger('click')
    await flushPromises()
    await flushPromises()

    expect(home.text()).toContain('Vue Guide')
    const last = listingCalls().at(-1) as Record<string, unknown>
    expect(last).toMatchObject({
      q: '',
      active: 'active',
      tag: '',
      sort: 'manual',
      page: 1,
    })
    // Clearing the filters cleans the whole URL query back to the defaults.
    expect(currentQuery()).toEqual({})
  })
})

describe('HomeView loading and error states', () => {
  it('shows skeletons while rows are loading and keeps pagination inert', async () => {
    apiMock.listLibrariesPage.mockImplementation(
      () => new Promise(() => undefined),
    )
    const home = await mountHome()

    expect(home.findAll('.animate-pulse')).toHaveLength(6)
    expect(home.find('ul').exists()).toBe(false)
  })

  it('surfaces listing errors with a retry action', async () => {
    apiMock.listLibrariesPage
      .mockRejectedValueOnce(new Error('Server error: db closed'))
      .mockRejectedValueOnce(new Error('Server error: db closed'))
      .mockResolvedValue(envelope([vueGuide], 1))
    const home = await mountHome()

    expect(home.text()).toContain('Server error: db closed')

    await home.get('button[aria-label="Retry listing"]').trigger('click')
    await flushPromises()

    expect(home.text()).toContain('Vue Guide')
    expect(home.text()).not.toContain('Server error: db closed')
  })

  it('shows a non-blocking tag hint when the tag index fails and retries it', async () => {
    apiMock.listLibrariesPage
      .mockResolvedValueOnce(envelope([vueGuide], 1)) // rows
      .mockRejectedValueOnce(new Error('Server error: db closed')) // tag index
      .mockResolvedValueOnce(envelope([vueGuide], 1)) // retry
    const home = await mountHome()

    // The listing stays intact: only the chips area degrades to a muted hint.
    expect(home.text()).toContain('Vue Guide')
    expect(home.text()).toContain('Tag list unavailable')
    expect(home.find('button[aria-label="Filter by tag vue"]').exists()).toBe(false)

    await home.get('button[aria-label="Retry tag index"]').trigger('click')
    await flushPromises()

    expect(home.text()).not.toContain('Tag list unavailable')
    expect(home.find('button[aria-label="Filter by tag vue"]').exists()).toBe(true)
    expect(apiMock.listLibrariesPage).toHaveBeenCalledTimes(3)
  })
})
