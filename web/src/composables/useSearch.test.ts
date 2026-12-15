import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  normalizeLimit,
  normalizeMaxChars,
  sanitizeLimits,
  useSearch,
} from './useSearch'
import type { SearchLimits, SearchResponse } from '@/api/types'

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

// Two results per page against a total of 4: the paging stride (the number of
// shown rows) and the clamping are exercised on page boundaries.
const twoPerPage: SearchResponse = {
  results: [
    searchResponse.results[0],
    {
      library_id: 'vue-guide',
      library_name: 'Vue Guide',
      section_id: 3,
      breadcrumb: 'Reactivity > Refs',
      title: 'Refs',
      content: 'ref and reactive',
      score: -0.9,
    },
  ],
  total_found: 4,
  truncated: false,
  markdown: '### Watchers\n',
}

beforeEach(() => {
  vi.clearAllMocks()
})

const serverLimits: SearchLimits = {
  default_limit: 7,
  max_limit: 12,
  max_chars: 5000,
}
const limitedResponse: SearchResponse = {
  ...searchResponse,
  limits: serverLimits,
}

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

    expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'watcher', 3, 2000, 0)
    expect(searchStore.results.value).toEqual(searchResponse.results)
    expect(searchStore.response.value?.markdown).toBe('### Watchers\n')
    expect(searchStore.loading.value).toBe(false)
    expect(searchStore.error.value).toBeNull()
  })

  it('runs the global mode with an empty library selection', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const searchStore = useSearch()
    searchStore.query.value = 'watcher'

    await searchStore.run()

    expect(apiMock.search).toHaveBeenCalledWith('', 'watcher', 20, 6000, 0)
    expect(searchStore.results.value).toEqual(searchResponse.results)
  })

  it('normalizes the limit like the server budget policy', () => {
    expect(normalizeLimit(0)).toBe(20)
    expect(normalizeLimit(-2)).toBe(20)
    expect(normalizeLimit(Number.NaN)).toBe(20)
    expect(normalizeLimit(3.9)).toBe(3)
    expect(normalizeLimit(7)).toBe(7)
    expect(normalizeLimit(20)).toBe(20)
    expect(normalizeLimit(25)).toBe(20)
  })

  it('normalizes max chars like the server budget policy', () => {
    expect(normalizeMaxChars(0)).toBe(6000)
    expect(normalizeMaxChars(-100)).toBe(6000)
    expect(normalizeMaxChars(Number.NaN)).toBe(6000)
    expect(normalizeMaxChars(1234.9)).toBe(1234)
    expect(normalizeMaxChars(1200)).toBe(1200)
    // Positive values clamp to the same page budget `sanitizeLimits` enforces.
    expect(normalizeMaxChars(100000)).toBe(100000)
    expect(normalizeMaxChars(100001)).toBe(100000)
    expect(normalizeMaxChars(999999999)).toBe(100000)
  })

  it('keeps budget inputs normalized through the setters', () => {
    const searchStore = useSearch()

    searchStore.setLimit(25)
    expect(searchStore.limit.value).toBe(20)

    searchStore.setMaxChars(0)
    expect(searchStore.maxChars.value).toBe(6000)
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

  describe('offset paging', () => {
    it('starts with no offset and cannot page before the first response', () => {
      const searchStore = useSearch()

      expect(searchStore.offset.value).toBe(0)
      expect(searchStore.canPrev.value).toBe(false)
      expect(searchStore.canNext.value).toBe(false)

      searchStore.nextPage()
      searchStore.prevPage()
      expect(searchStore.offset.value).toBe(0)
    })

    it('pages forward and clamps at the total via total_found', async () => {
      apiMock.search.mockResolvedValue(twoPerPage)
      const searchStore = useSearch()
      searchStore.query.value = 'watcher'
      searchStore.limit.value = 2
      await searchStore.run()

      expect(searchStore.canNext.value).toBe(true)
      searchStore.nextPage()
      expect(searchStore.offset.value).toBe(2)
      expect(searchStore.canPrev.value).toBe(true)
      // offset + shown rows reaches total_found: this already is the last page.
      expect(searchStore.canNext.value).toBe(false)
      searchStore.nextPage()
      expect(searchStore.offset.value).toBe(2)
    })

    it('pages backward without going below zero', async () => {
      apiMock.search.mockResolvedValue(twoPerPage)
      const searchStore = useSearch()
      searchStore.query.value = 'watcher'
      await searchStore.run()

      searchStore.offset.value = 2
      expect(searchStore.canNext.value).toBe(false)

      searchStore.prevPage()
      expect(searchStore.offset.value).toBe(0)
      searchStore.prevPage()
      expect(searchStore.offset.value).toBe(0)
    })

    it('passes the offset into the client request', async () => {
      apiMock.search.mockResolvedValue(twoPerPage)
      const searchStore = useSearch()
      searchStore.libraryId.value = 'vue-guide'
      searchStore.query.value = 'watcher'
      searchStore.offset.value = 2

      await searchStore.run()

      expect(apiMock.search).toHaveBeenCalledWith('vue-guide', 'watcher', 20, 6000, 2)
    })

    it('syncs the paging offset from the echoed response', async () => {
      // A response echoed at offset 1 (after a server clamp, for example)
      // replaces the optimistic advance so paging cannot stick beyond policy.
      apiMock.search.mockResolvedValue({ ...twoPerPage, offset: 1 })
      const searchStore = useSearch()
      searchStore.query.value = 'watcher'
      searchStore.offset.value = 2

      await searchStore.run()

      expect(searchStore.offset.value).toBe(1)
      expect(searchStore.canPrev.value).toBe(true)
      expect(searchStore.canNext.value).toBe(true)
    })

    it('keeps the current offset when a response omits the echo', async () => {
      apiMock.search.mockResolvedValue(twoPerPage)
      const searchStore = useSearch()
      searchStore.query.value = 'watcher'
      searchStore.offset.value = 2

      await searchStore.run()

      expect(searchStore.offset.value).toBe(2)
    })

    it('keeps the prior offset and paging state when a run fails', async () => {
      apiMock.search.mockResolvedValueOnce(twoPerPage)
      const searchStore = useSearch()
      searchStore.query.value = 'watcher'
      await searchStore.run()
      searchStore.nextPage()
      expect(searchStore.offset.value).toBe(2)

      apiMock.search.mockRejectedValueOnce(new Error('Server error: db closed'))
      await searchStore.run()

      expect(searchStore.error.value).toBe('Server error: db closed')
      // The optimistic offset of the failed page stays, and paging from it
      // still works (prev returns to the shown window).
      expect(searchStore.offset.value).toBe(2)
      searchStore.prevPage()
      await searchStore.run()
      expect(apiMock.search).toHaveBeenLastCalledWith('', 'watcher', 20, 6000, 0)
    })

    it('resets the offset when the query or library changes', async () => {
      apiMock.search.mockResolvedValue(twoPerPage)
      const searchStore = useSearch()
      searchStore.query.value = 'watcher'
      await searchStore.run()

      searchStore.nextPage()
      expect(searchStore.offset.value).toBe(2)

      searchStore.query.value = 'different'
      expect(searchStore.offset.value).toBe(0)

      await searchStore.run()
      searchStore.nextPage()
      expect(searchStore.offset.value).toBe(2)

      searchStore.libraryId.value = 'vue-guide'
      expect(searchStore.offset.value).toBe(0)
    })

    it('moves by one on an empty result page so paging stays possible', async () => {
      apiMock.search.mockResolvedValue({
        results: [],
        total_found: 0,
        truncated: false,
        markdown: '',
      })
      const searchStore = useSearch()
      searchStore.query.value = 'nothing'
      await searchStore.run()

      expect(searchStore.canNext.value).toBe(false)
      searchStore.prevPage()
      expect(searchStore.offset.value).toBe(0)
    })
  })

  it('adopts the server budget policy published in the response', async () => {
    apiMock.search.mockResolvedValue(limitedResponse)
    const searchStore = useSearch()
    searchStore.libraryId.value = 'vue-guide'
    searchStore.query.value = 'watcher'
    await searchStore.run()

    expect(searchStore.limits.value).toEqual(serverLimits)

    searchStore.setLimit(0)
    expect(searchStore.limit.value).toBe(7)
    searchStore.setLimit(25)
    expect(searchStore.limit.value).toBe(12)
    searchStore.setMaxChars(0)
    expect(searchStore.maxChars.value).toBe(5000)
  })

  it('falls back to the built-in policy when the response omits limits', async () => {
    apiMock.search.mockResolvedValue(searchResponse)
    const searchStore = useSearch()
    searchStore.query.value = 'watcher'
    await searchStore.run()

    expect(searchStore.limits.value).toBeNull()
    searchStore.setLimit(25)
    expect(searchStore.limit.value).toBe(20)
    searchStore.setMaxChars(0)
    expect(searchStore.maxChars.value).toBe(6000)
  })

  it('falls back to the built-in policy when the published limits are inverted', async () => {
    apiMock.search.mockResolvedValue({
      ...searchResponse,
      limits: { default_limit: 12, max_limit: 7, max_chars: 6000 },
    })
    const searchStore = useSearch()
    searchStore.query.value = 'watcher'
    await searchStore.run()

    expect(searchStore.limits.value).toBeNull()
    searchStore.setLimit(25)
    expect(searchStore.limit.value).toBe(20)
    searchStore.setMaxChars(0)
    expect(searchStore.maxChars.value).toBe(6000)
  })

  it('adopts a published max_chars budget clamped to the page budget', async () => {
    apiMock.search.mockResolvedValue({
      ...searchResponse,
      limits: { default_limit: 5, max_limit: 10, max_chars: 200000 },
    })
    const searchStore = useSearch()
    searchStore.query.value = 'watcher'
    await searchStore.run()

    expect(searchStore.limits.value).toEqual({
      default_limit: 5,
      max_limit: 10,
      max_chars: 100000,
    })
    searchStore.setMaxChars(0)
    expect(searchStore.maxChars.value).toBe(100000)
  })

  it('accepts only well-formed server limits', () => {
    expect(sanitizeLimits(undefined)).toBeNull()
    expect(sanitizeLimits(null)).toBeNull()
    expect(
      sanitizeLimits({ default_limit: 0, max_limit: 10, max_chars: 6000 }),
    ).toBeNull()
    expect(
      sanitizeLimits({ default_limit: 5, max_limit: 0, max_chars: 6000 }),
    ).toBeNull()
    expect(
      sanitizeLimits({ default_limit: 5, max_limit: 10, max_chars: 0 }),
    ).toBeNull()
    // An inverted pair falls back instead of being reordered.
    expect(
      sanitizeLimits({ default_limit: 12, max_limit: 7, max_chars: 6000 }),
    ).toBeNull()
    // Budgets must be integral; fractional max_chars falls back.
    expect(
      sanitizeLimits({ default_limit: 5, max_limit: 10, max_chars: 6000.5 }),
    ).toBeNull()
    expect(sanitizeLimits(serverLimits)).toEqual(serverLimits)
  })

  it('clamps an oversized server max_chars budget to the page budget', () => {
    expect(
      sanitizeLimits({ default_limit: 5, max_limit: 10, max_chars: 200000 }),
    ).toEqual({ default_limit: 5, max_limit: 10, max_chars: 100000 })
  })
})
