import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/api/client'
import type { Library, SearchResponse } from '@/api/types'
import SearchView from './SearchView.vue'

const apiMock = vi.hoisted(() => ({
  listLibrariesPage: vi.fn(),
  getLibrary: vi.fn(),
  search: vi.fn(),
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

const vueGuide = makeLibrary('vue-guide', 'Vue Guide')

function libraryEnvelope(libraries: Library[]) {
  return { libraries, total: libraries.length, page: 1, per_page: 25 }
}

const emptySearchResponse: SearchResponse = {
  results: [],
  total_found: 0,
  truncated: false,
  markdown: '',
}

let view: VueWrapper | null = null
let testRouter: Router | null = null

// The view reads the URL through vue-router, so every mount gets a fresh
// memory-history router seeded with the deep link under test.
async function mountSearch(initialUrl = '/search'): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/search', name: 'search', component: { template: '<div />' } },
    ],
  })
  await router.push(initialUrl)
  await router.isReady()
  testRouter = router
  view = mount(SearchView, {
    // Attached so the autofocus assertion observes the real activeElement.
    attachTo: document.body,
    global: { plugins: [router] },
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

beforeEach(() => {
  vi.clearAllMocks()
  apiMock.listLibrariesPage.mockResolvedValue(libraryEnvelope([vueGuide]))
})

afterEach(() => {
  view?.unmount()
  view = null
  testRouter = null
  document.body.innerHTML = ''
})

describe('SearchView page', () => {
  it('renders the page header, form, and fetches the active libraries', async () => {
    const search = await mountSearch()

    expect(search.get('h1').text()).toBe('Search playground')
    expect(search.text()).toContain('Probe BM25 ranking')
    expect(search.find('form').exists()).toBe(true)
    expect(search.text()).toContain('Nothing searched yet')

    expect(apiMock.listLibrariesPage).toHaveBeenCalledWith({ active: 'active', perPage: 100 })
  })

  it('autofocuses the query input on mount', async () => {
    await mountSearch()

    // The query input is rendered by UiInput, which owns its id; verify focus
    // through the stable placeholder attribute instead.
    const focused = document.activeElement
    expect(focused instanceof HTMLInputElement).toBe(true)
    expect((focused as HTMLInputElement).placeholder).toContain('watcher lifecycle')
  })

  it('auto-runs a deep-linked query once with the hydrated form state', async () => {
    apiMock.search.mockResolvedValue(emptySearchResponse)
    await mountSearch('/search?q=reactive&library=vue-guide')

    expect(apiMock.search).toHaveBeenCalledTimes(1)
    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'reactive', 20, 6000, 0)
  })

  it('auto-runs deep-linked budgets without rewriting them', async () => {
    apiMock.search.mockResolvedValue(emptySearchResponse)
    await mountSearch('/search?q=reactive&limit=3&max_chars=1200')

    expect(apiMock.search).toHaveBeenCalledWith('', 'reactive', 3, 1200, 0)
  })

  it('does not auto-run when the URL carries no query', async () => {
    await mountSearch('/search')

    expect(apiMock.search).not.toHaveBeenCalled()
  })

  it('drops default form values from the URL while keeping other params', async () => {
    await mountSearch('/search?q=watch&limit=3')

    await view!.find('#search-limit').setValue('20')
    await flushPromises()

    const query = currentQuery()
    expect(Object.prototype.hasOwnProperty.call(query, 'limit')).toBe(false)
    expect(query.q).toBe('watch')
  })

  it('converges malformed deep-linked budgets on the used defaults', async () => {
    apiMock.search.mockResolvedValue(emptySearchResponse)
    await mountSearch('/search?limit=abc&max_chars=0&q=watch')

    // The request carries the normalized 20/6000 the form actually uses.
    expect(apiMock.search).toHaveBeenCalledWith('', 'watch', 20, 6000, 0)
    // Both garbage params collapse; only the meaningful query survives.
    expect(currentQuery()).toEqual({ q: 'watch' })
  })

  it('clamps out-of-range deep-linked budgets in the URL to the used values', async () => {
    apiMock.search.mockResolvedValue(emptySearchResponse)
    await mountSearch('/search?limit=25&max_chars=999999999&q=watch')

    // The request carries the clamped 20/100000 the form actually uses.
    expect(apiMock.search).toHaveBeenCalledWith('', 'watch', 20, 100000, 0)
    // The URL converges on the same values, and the form reflects them.
    expect(currentQuery()).toEqual({ q: 'watch', limit: '20', max_chars: '100000' })
    expect((view!.get('#search-max-chars').element as HTMLInputElement).value).toBe('100000')
  })

  it('appends a deep-linked unknown library through the getLibrary fallback', async () => {
    apiMock.getLibrary.mockResolvedValue(
      makeLibrary('legacy-api', 'Legacy Api', { is_active: false }),
    )
    await mountSearch('/search?library=legacy-api')

    expect(apiMock.getLibrary).toHaveBeenCalledWith('legacy-api')
    const options = view!.findAll('#search-library option')
    expect(
      options.some((option) => option.text() === 'Legacy Api · v1.0.0 · inactive'),
    ).toBe(true)
    const select = view!.get('#search-library select').element as HTMLSelectElement
    expect(select.value).toBe('legacy-api')
    expect(currentQuery().library).toBe('legacy-api')
  })

  it('strips an unknown deep-linked library from the URL on 404', async () => {
    apiMock.getLibrary.mockRejectedValue(new ApiError(404, 'Not found'))
    await mountSearch('/search?library=missing-lib')

    expect(apiMock.getLibrary).toHaveBeenCalledWith('missing-lib')
    expect(Object.prototype.hasOwnProperty.call(currentQuery(), 'library')).toBe(
      false,
    )
    expect(view!.text()).not.toContain('missing-lib')
  })
})
