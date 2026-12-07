import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/api/client'
import type { Library, SearchResponse } from '@/api/types'
import SearchPlayground from './SearchPlayground.vue'

const apiMock = vi.hoisted(() => ({
  listLibraries: vi.fn(),
  search: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

const libraries: Library[] = [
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

const searchResponse: SearchResponse = {
  results: [
    {
      library_id: 'vue-guide',
      library_name: 'Vue Guide',
      section_id: 42,
      breadcrumb: 'Reactivity > Watchers > watchEffect',
      title: 'watchEffect',
      content: 'Runs a function immediately while reactively tracking dependencies.',
      score: -2.418,
    },
    {
      library_id: 'vue-guide',
      library_name: 'Vue Guide',
      section_id: 7,
      breadcrumb: 'Components > Props',
      title: 'Props',
      content: 'Declares one-way **props** with runtime checks.',
      score: -0.741,
    },
  ],
  total_found: 2,
  truncated: false,
  markdown: '## Reactivity > Watchers > watchEffect\n*section_id: 42*\n\nRuns a function immediately…',
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMock.listLibraries.mockResolvedValue(libraries)
})

function mountView() {
  return mount(SearchPlayground)
}

async function mountReadyView() {
  const view = mountView()
  await flushPromises()
  return view
}

async function runSearch(view: ReturnType<typeof mountView>): Promise<void> {
  await view.find('#search-library').setValue('vue-guide')
  await view.find('#search-query').setValue('watch effect')
  await view.find('form').trigger('submit')
}

describe('SearchPlayground', () => {
  it('lists active libraries with name and version in the selector', async () => {
    const view = await mountReadyView()

    expect(apiMock.listLibraries).toHaveBeenCalledTimes(1)

    const options = view.findAll('#search-library option')
    expect(options).toHaveLength(3)
    expect(options[0].text()).toBe('Select a library…')
    expect(options[1].text()).toBe('Vue Guide · v3.5.0')
    expect(options[2].text()).toBe('TypeScript Handbook · v5.9')
  })

  it('gates the search until a library and query are provided', async () => {
    const view = await mountReadyView()

    const submit = view.find('button[type="submit"]')
    expect(submit.attributes('disabled')).toBeDefined()

    await view.find('#search-library').setValue('vue-guide')
    expect(submit.attributes('disabled')).toBeDefined()

    await view.find('#search-query').setValue('watch effect')
    expect(submit.attributes('disabled')).toBeUndefined()
  })

  it('normalizes budget inputs like the server budget policy', async () => {
    const view = await mountReadyView()

    await view.find('#search-library').setValue('vue-guide')
    await view.find('#search-limit').setValue('25')
    await view.find('#search-max-chars').setValue('')

    expect((view.get('#search-limit').element as HTMLInputElement).value).toBe('10')
    expect((view.get('#search-max-chars').element as HTMLInputElement).value).toBe('6000')

    await view.find('#search-query').setValue('watch effect')
    await view.find('form').trigger('submit')
    await flushPromises()

    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'watch effect', 10, 6000)
  })

  it('runs the query with the configured budget and renders ranked results', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = await mountReadyView()

    await view.find('#search-limit').setValue('3')
    await view.find('#search-max-chars').setValue('1200')
    await runSearch(view)
    await flushPromises()

    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'watch effect', 3, 1200)

    const articles = view.findAll('article')
    expect(articles).toHaveLength(2)
    expect(articles[0].text()).toContain('Reactivity')
    expect(articles[0].text()).toContain('watchEffect')
    expect(articles[0].text()).toContain('section 42')
    expect(articles[0].text()).toContain('score')
    expect(articles[0].text()).toContain('-2.418')
    expect(articles[0].text()).toContain('#1')
    expect(articles[0].text()).toContain('reactively tracking dependencies')

    expect(view.text()).toContain('2 matched sections')
    expect(view.text()).not.toContain('truncated')

    // One rendered markdown per result plus the full query_docs response panel.
    expect(view.findAllComponents({ name: 'MarkdownView' })).toHaveLength(3)
    // Content markdown is rendered, not shown raw: bold syntax becomes markup.
    expect(articles[1].find('strong').text()).toBe('props')
  })

  it('shows the no-matches state for queries without hits', async () => {
    apiMock.search.mockResolvedValue({
      results: [],
      total_found: 0,
      truncated: false,
      markdown: '',
    })
    const view = await mountReadyView()

    await runSearch(view)
    await flushPromises()

    expect(view.text()).toContain('No matches found')
    expect(view.text()).not.toContain('Nothing searched yet')
  })

  it('warns and reports the shown-to-found ratio when results are truncated', async () => {
    apiMock.search.mockResolvedValue({
      results: [searchResponse.results[0]],
      total_found: 2,
      truncated: true,
      markdown: searchResponse.markdown,
    })
    const view = await mountReadyView()

    await runSearch(view)
    await flushPromises()

    expect(view.text()).toContain('Results were truncated to fit the character budget')
    expect(view.text()).toContain('showing 1 of 2 matched sections')
  })

  it('surfaces server failures while keeping the prior state', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const view = await mountReadyView()
    await runSearch(view)
    await flushPromises()

    apiMock.search.mockRejectedValue(new ApiError(404, 'Not found: library "x"'))
    await view.find('#search-query').setValue('different')
    await view.find('form').trigger('submit')
    await flushPromises()

    expect(view.text()).toContain('Not found: library "x"')
    expect(view.findAll('article')).toHaveLength(2)
  })

  it('shows the raw query_docs markdown and copies it to the clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    })

    apiMock.search.mockResolvedValue(searchResponse)
    const view = await mountReadyView()
    await runSearch(view)
    await flushPromises()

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
