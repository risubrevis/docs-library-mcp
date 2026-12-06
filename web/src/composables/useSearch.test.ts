import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useSearch } from './useSearch'
import type { SearchResponse } from '@/api/types'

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

const searchResponse: SearchResponse = {
  results: [
    {
      library_id: 'vue-guide',
      library_name: 'Vue Guide',
      section_id: 2,
      breadcrumb: 'Reactivity > Watchers',
      title: 'Watchers',
      content: 'watch effect',
      score: -1.42,
    },
  ],
  total_found: 1,
  truncated: false,
  markdown: '### Watchers\n',
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('useSearch', () => {
  it('skips the request for an empty query', async () => {
    const searchStore = useSearch()

    await searchStore.run()

    expect(apiMock.search).not.toHaveBeenCalled()
  })

  it('runs the query with the configured library and budget', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const searchStore = useSearch()
    searchStore.libraryId.value = 'vue-guide'
    searchStore.query.value = 'watcher'
    searchStore.limit.value = 3
    searchStore.maxChars.value = 2000

    await searchStore.run()

    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'watcher', 3, 2000)
    expect(searchStore.results.value).toEqual(searchResponse.results)
    expect(searchStore.response.value?.markdown).toBe('### Watchers\n')
    expect(searchStore.loading.value).toBe(false)
    expect(searchStore.error.value).toBeNull()
  })

  it('keeps prior results and reports failures', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const searchStore = useSearch()
    searchStore.query.value = 'watcher'
    await searchStore.run()

    apiMock.search.mockRejectedValue(new Error('Not found: library "x"'))
    searchStore.query.value = 'different'
    await searchStore.run()

    expect(searchStore.error.value).toBe('Not found: library "x"')
    expect(searchStore.results.value).toEqual(searchResponse.results)
  })
})
