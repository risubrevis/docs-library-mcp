import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/api/client'
import type { Library, SearchResponse } from '@/api/types'
import QueryPlayground from './QueryPlayground.vue'

const apiMock = vi.hoisted(() => ({
  search: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

const activeLibraries: Library[] = [
  {
    id: 'vue-guide',
    name: 'Vue Guide',
    version: '3.5.0',
    description: 'Core reactivity docs',
    tags: [],
    is_active: true,
    sort_order: 1,
    section_count: 24,
    created_at: '',
    updated_at: '',
  },
  {
    id: 'ts-handbook',
    name: 'TypeScript Handbook',
    version: '5.9',
    description: 'Everyday types',
    tags: [],
    is_active: true,
    sort_order: 2,
    section_count: 12,
    created_at: '',
    updated_at: '',
  },
]

function makeResult(sectionId: number, breadcrumb: string) {
  return {
    library_id: 'vue-guide',
    library_name: 'Vue Guide',
    section_id: sectionId,
    breadcrumb,
    title: breadcrumb.split(' > ').pop() ?? '',
    content: `Section ${sectionId} content with **markup**.`,
    score: -(sectionId * 0.05),
  }
}

const searchResponse: SearchResponse = {
  results: [
    makeResult(42, 'Reactivity > Watchers > watchEffect'),
    makeResult(7, 'Components > Props'),
  ],
  total_found: 2,
  truncated: false,
  markdown: '## Reactivity > Watchers > watchEffect\n*section_id: 42*\n\nRuns a function immediately…',
}

const pagedResponse: SearchResponse = {
  results: [makeResult(42, 'Reactivity > Watchers'), makeResult(7, 'Components')],
  total_found: 4,
  truncated: false,
  markdown: '## watchEffect\n',
}

const laterPage: SearchResponse = {
  results: [makeResult(99, 'Renders'), makeResult(100, 'Slots')],
  total_found: 4,
  truncated: false,
  markdown: '## Renders\n',
}

// Servers echo the offset they actually applied; the showing label derives its
// window from that echo rather than the local optimistic offset.
const echoedFirstPage: SearchResponse = { ...pagedResponse, offset: 0 }
const echoedLaterPage: SearchResponse = { ...laterPage, offset: 2 }

const defaultProps = {
  query: '',
  libraryId: '',
  limit: 20,
  maxChars: 6000,
  libraries: activeLibraries,
  loadingLibraries: false,
  librariesError: null,
}

function mountPlayground(propsOverride: Partial<typeof defaultProps> = {}) {
  return mount(QueryPlayground, {
    props: { ...defaultProps, ...propsOverride },
  })
}

// The query input carries a data-testid set in QueryPlayground; UiInput passes
// the attribute onto its wrapper, so the native input is one level below it.
const queryInput = '[data-testid="search-query"] input'

async function runQuery(view: ReturnType<typeof mountPlayground>, query = 'watch effect'): Promise<void> {
  await view.find(queryInput).setValue(query)
  await view.find('form').trigger('submit')
  await flushPromises()
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('QueryPlayground global mode', () => {
  it('offers all active libraries through the leading placeholder option', () => {
    const view = mountPlayground()

    const options = view.findAll('#search-library option')
    expect(options).toHaveLength(3)
    expect(options[0].text()).toBe('(All active libraries)')
    expect(options[1].text()).toBe('Vue Guide · v3.5.0')
    expect(options[2].text()).toBe('TypeScript Handbook · v5.9')

    const select = view.get('#search-library select').element as HTMLSelectElement
    expect(select.value).toBe('')
  })

  it('runs a query without a library selection and surfaces it as the global mode', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = mountPlayground()
    await runQuery(view)

    expect(apiMock.search).toHaveBeenCalledWith('', 'watch effect', 20, 6000, 0)
    expect(view.text()).toContain('Showing 1\u20132 of 2 matches')
    expect(view.text()).not.toContain('Nothing searched yet')
  })

  it('emits the controlled selection when the select changes', async () => {
    const view = mountPlayground()

    await view.find('#search-library select').setValue('vue-guide')

    expect(view.emitted('update:libraryId')).toEqual([['vue-guide']])
  })

  it('gates the run button on a non-empty query only', () => {
    const view = mountPlayground()

    const submit = view.find('button[type="submit"]')
    expect(submit.attributes('disabled')).toBeDefined()

    const enabled = mountPlayground({ libraryId: 'vue-guide' })
    expect(enabled.find('button[type="submit"]').attributes('disabled')).toBeDefined()
  })
})

describe('QueryPlayground offset pagination', () => {
  it('pages forward and backward with showing totals', async () => {
    apiMock.search
      .mockResolvedValueOnce(pagedResponse)
      .mockResolvedValueOnce(laterPage)
      .mockResolvedValueOnce(pagedResponse)
    const view = mountPlayground()
    await runQuery(view)

    expect(apiMock.search).toHaveBeenNthCalledWith(1, '', 'watch effect', 20, 6000, 0)
    expect(view.text()).toContain('Showing 1\u20132 of 4 matches')

    await view.find('button[aria-label="Next page"]').trigger('click')
    await flushPromises()

    expect(apiMock.search).toHaveBeenNthCalledWith(2, '', 'watch effect', 20, 6000, 2)
    expect(view.text()).toContain('Showing 3\u20134 of 4 matches')
    // The rank badge follows the absolute window position, not the page row.
    expect(view.findAll('article')[0].text()).toContain('#3')
    expect(view.find('button[aria-label="Next page"]').attributes('disabled')).toBeDefined()

    await view.find('button[aria-label="Previous page"]').trigger('click')
    await flushPromises()

    expect(apiMock.search).toHaveBeenNthCalledWith(3, '', 'watch effect', 20, 6000, 0)
    expect(view.text()).toContain('Showing 1\u20132 of 4 matches')
    expect(view.find('button[aria-label="Previous page"]').attributes('disabled')).toBeDefined()
  })

  it('hides the pagination bar when nothing matched', async () => {
    apiMock.search.mockResolvedValue({
      results: [],
      total_found: 0,
      truncated: false,
      markdown: '',
    })
    const view = mountPlayground()
    await runQuery(view)

    expect(view.text()).toContain('No matches found')
    expect(view.find('button[aria-label="Next page"]').exists()).toBe(false)
  })

  it('suppresses the pager but keeps the showing label on single-page results', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = mountPlayground()
    await runQuery(view)

    expect(view.find('nav[aria-label="Pagination"]').exists()).toBe(false)
    expect(view.find('button[aria-label="Next page"]').exists()).toBe(false)
    expect(view.text()).toContain('Showing 1\u20132 of 2 matches')
  })

  it('resets the pagination to the first window on a new query or library', async () => {
    apiMock.search.mockResolvedValue(pagedResponse)
    const view = mountPlayground()
    await runQuery(view)

    await view.find('button[aria-label="Next page"]').trigger('click')
    await flushPromises()
    expect(apiMock.search).toHaveBeenNthCalledWith(2, '', 'watch effect', 20, 6000, 2)

    // A different query restarts at the first window.
    await view.find(queryInput).setValue('other')
    await view.find('form').trigger('submit')
    await flushPromises()
    expect(apiMock.search).toHaveBeenNthCalledWith(3, '', 'other', 20, 6000, 0)
    expect(view.text()).toContain('Showing 1\u20132 of 4 matches')

    await view.find('button[aria-label="Next page"]').trigger('click')
    await flushPromises()
    // Picking a library through the controlled selection restarts at the top.
    await view.setProps({ libraryId: 'ts-handbook' })
    await view.find('form').trigger('submit')
    await flushPromises()
    expect(apiMock.search).toHaveBeenLastCalledWith('ts-handbook', 'other', 20, 6000, 0)
    expect(view.text()).toContain('Showing 1\u20132 of 4 matches')
  })

  it('stays on the echoed window while a newly typed query has not run yet', async () => {
    apiMock.search
      .mockResolvedValueOnce(echoedFirstPage)
      .mockResolvedValueOnce(echoedLaterPage)
    const view = mountPlayground()
    await runQuery(view)

    await view.find('button[aria-label="Next page"]').trigger('click')
    await flushPromises()
    expect(view.text()).toContain('Showing 3\u20134 of 4 matches')

    // The second-page results are still on screen while the new query is
    // being typed: the label follows their echoed window (the typing reset
    // the local offset) instead of claiming the first window.
    await view.find(queryInput).setValue('other queries')
    expect(view.text()).toContain('Showing 3\u20134 of 4 matches')
  })
})

describe('QueryPlayground results rendering', () => {
  it('runs the query with the configured budget and renders ranked results', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = mountPlayground({ libraryId: 'vue-guide' })

    await view.find('#search-limit').setValue('3')
    await view.find('#search-max-chars').setValue('1200')
    await view.find(queryInput).setValue('watch effect')
    await view.find('form').trigger('submit')
    await flushPromises()

    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'watch effect', 3, 1200, 0)

    const articles = view.findAll('article')
    expect(articles).toHaveLength(2)
    expect(articles[0].text()).toContain('Reactivity')
    expect(articles[0].text()).toContain('watchEffect')
    expect(articles[0].text()).toContain('section 42')
    expect(articles[0].text()).toContain('score')
    expect(articles[0].text()).toContain('-2.100')
    expect(articles[0].text()).toContain('#1')
    expect(articles[0].text()).toContain('Vue Guide')

    // Content markdown is rendered, not shown raw: bold syntax becomes markup.
    expect(articles[1].find('strong').text()).toBe('markup')

    // One rendered markdown per result plus the full query_docs response panel.
    expect(view.findAllComponents({ name: 'MarkdownView' })).toHaveLength(3)
  })

  it('shows the no-matches state for queries without hits', async () => {
    apiMock.search.mockResolvedValue({
      results: [],
      total_found: 0,
      truncated: false,
      markdown: '',
    })
    const view = mountPlayground()
    await runQuery(view)

    expect(view.text()).toContain('No matches found')
    expect(view.text()).not.toContain('Nothing searched yet')
  })

  it('warns and reports the shown-to-found window when results are truncated', async () => {
    apiMock.search.mockResolvedValue({
      results: [searchResponse.results[0]],
      total_found: 2,
      truncated: true,
      markdown: searchResponse.markdown,
    })
    const view = mountPlayground()
    await runQuery(view)

    expect(view.text()).toContain('Results were truncated to fit the character budget')
    expect(view.text()).toContain('Showing 1\u20131 of 2 matches')
    expect(view.find('button[aria-label="Next page"]').attributes('disabled')).toBeUndefined()
  })

  it('surfaces server failures while keeping the prior state', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = mountPlayground()
    await runQuery(view)

    apiMock.search.mockRejectedValue(new ApiError(404, 'Not found: library "x"'))
    await view.find(queryInput).setValue('different')
    await view.find('form').trigger('submit')
    await flushPromises()

    expect(view.text()).toContain('Not found: library "x"')
    expect(view.findAll('article')).toHaveLength(2)
  })

  it('normalizes budget inputs like the server budget policy', async () => {
    const view = mountPlayground({ libraryId: 'vue-guide' })

    await view.find('#search-limit').setValue('25')
    await view.find('#search-max-chars').setValue('')

    expect((view.get('#search-limit').element as HTMLInputElement).value).toBe('20')
    expect((view.get('#search-max-chars').element as HTMLInputElement).value).toBe('6000')

    await view.find(queryInput).setValue('watch effect')
    await view.find('form').trigger('submit')
    await flushPromises()

    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'watch effect', 20, 6000, 0)
  })
})

describe('QueryPlayground markdown panel', () => {
  it('shows the raw query_docs markdown and copies it to the clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    apiMock.search.mockResolvedValue(searchResponse)
    const view = mountPlayground()
    await runQuery(view)

    // Switch to the raw tab and confirm the preformatted block echoes the field.
    const rawButton = view.findAll('button').find((button) => button.text() === 'Raw')!
    await rawButton.trigger('click')

    const rawBlock = view.find('pre')
    expect(rawBlock.text()).toContain('*section_id: 42*')

    const copyButton = view.findAll('button').find((button) => button.text() === 'Copy')!
    await copyButton.trigger('click')
    await flushPromises()

    expect(writeText).toHaveBeenCalledWith(searchResponse.markdown)
    expect(view.text()).toContain('Copied')
  })
})

describe('QueryPlayground view contract', () => {
  it('reports controlled form updates so the parent can mirror them to the URL', async () => {
    const view = mountPlayground()

    await view.find(queryInput).setValue('watch*')
    await view.find('#search-library select').setValue('ts-handbook')
    await view.find('#search-limit').setValue('3')
    await view.find('#search-max-chars').setValue('1200')

    expect(view.emitted('update:query')).toEqual([['watch*']])
    expect(view.emitted('update:libraryId')).toEqual([['ts-handbook']])
    expect(view.emitted('update:limit')).toEqual([[3]])
    expect(view.emitted('update:maxChars')).toEqual([[1200]])
  })

  it('exposes run and focusQuery for the dedicated search page', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = mount(QueryPlayground, {
      props: { ...defaultProps },
      // Attached so the focus assertion observes the real activeElement.
      attachTo: document.body,
    })
    const exposed = view.vm as unknown as { run: () => Promise<void>; focusQuery: () => void }

    // focusQuery puts the caret in the query input (UiInput is found through
    // its stable placeholder attribute).
    exposed.focusQuery()
    const focused = document.activeElement
    expect(focused instanceof HTMLInputElement).toBe(true)
    expect((focused as HTMLInputElement).placeholder).toContain('watcher lifecycle')

    await view.find(queryInput).setValue('watch effect')
    await exposed.run()
    await flushPromises()

    expect(apiMock.search).toHaveBeenCalledWith('', 'watch effect', 20, 6000, 0)
    view.unmount()
  })

  it('hydrates the composable from controlled props before running', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = mountPlayground({
      query: 'deep linked',
      libraryId: 'vue-guide',
      limit: 3,
      maxChars: 1200,
    })

    await view.find('form').trigger('submit')
    await flushPromises()

    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'deep linked', 3, 1200, 0)
  })

  it('shows the libraries error with a retry event', async () => {
    const view = mountPlayground({ librariesError: 'Server error: db closed' })

    expect(view.text()).toContain('Server error: db closed')
    await view.findAll('button').find((button) => button.text() === 'Retry')!.trigger('click')
    expect(view.emitted('retryLibraries')).toEqual([[]])
  })
})
