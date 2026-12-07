import { computed, ref } from 'vue'
import { api } from '@/api/client'
import type { SearchResponse } from '@/api/types'
import { useApi } from './useApi'

// Mirror of the server budget policy (core/budget.go, D7): zero or negative
// budgets fall back to the shared defaults and limits above the maximum clamp
// down, so the playground controls behave exactly like MCP clients.
const DEFAULT_SEARCH_LIMIT = 5
const MAX_SEARCH_LIMIT = 10
const DEFAULT_SEARCH_MAX_CHARS = 6000

export const SEARCH_LIMIT_BOUNDS = { min: 1, max: MAX_SEARCH_LIMIT } as const
export const SEARCH_MAX_CHARS_BOUNDS = { min: 1 } as const

export function normalizeLimit(raw: number): number {
  if (!Number.isFinite(raw) || raw <= 0) {
    return DEFAULT_SEARCH_LIMIT
  }
  return Math.min(Math.floor(raw), MAX_SEARCH_LIMIT)
}

export function normalizeMaxChars(raw: number): number {
  if (!Number.isFinite(raw) || raw <= 0) {
    return DEFAULT_SEARCH_MAX_CHARS
  }
  return Math.floor(raw)
}

export function useSearch() {
  const apiState = useApi()

  const libraryId = ref('')
  const query = ref('')
  const limit = ref(DEFAULT_SEARCH_LIMIT)
  const maxChars = ref(DEFAULT_SEARCH_MAX_CHARS)
  const response = ref<SearchResponse | null>(null)

  const results = computed(() => response.value?.results ?? [])

  function setLimit(raw: number): void {
    limit.value = normalizeLimit(raw)
  }

  function setMaxChars(raw: number): void {
    maxChars.value = normalizeMaxChars(raw)
  }

  async function run(): Promise<void> {
    if (query.value.trim() === '') {
      return
    }
    const found = await apiState.execute(() =>
      api.search(libraryId.value, query.value, limit.value, maxChars.value),
    )
    if (found !== undefined) {
      response.value = found
    }
  }

  return {
    libraryId,
    query,
    limit,
    maxChars,
    response,
    results,
    loading: apiState.loading,
    error: apiState.error,
    setLimit,
    setMaxChars,
    run,
  }
}
