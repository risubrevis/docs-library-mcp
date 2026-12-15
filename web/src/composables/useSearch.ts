import { computed, ref, watch } from 'vue'
import { api } from '@/api/client'
import type { SearchLimits, SearchResponse } from '@/api/types'
import { useApi } from './useApi'

// Fallback mirror of the server budget policy (core/budget.go, D7): zero or
// negative budgets fall back to the shared defaults and limits above the
// maximum clamp down, so the playground controls behave exactly like MCP
// clients. When a server response publishes its own `limits` policy, it
// governs every later normalization instead of this mirror.
export const DEFAULT_SEARCH_LIMIT = 20
export const MAX_SEARCH_LIMIT = 20
export const DEFAULT_SEARCH_MAX_CHARS = 6000

function positiveInt(value: number): boolean {
  return Number.isInteger(value) && value > 0
}

// Page-budget ceiling for server-published max_chars: a coherent policy with
// a budget above this is still adopted, but the budget is clamped so a
// pathological value cannot blow out the preview DOM. Exported so URL-based
// consumers clamp deep-linked budgets to the same ceiling.
export const MAX_SEARCH_MAX_CHARS = 100000

// Only a coherent policy is adopted: all three values are finite positive
// integers, the default cannot exceed the max (inverted pairs fall back to
// the built-ins rather than being reordered), and max_chars above the page
// budget is clamped. Anything else returns null so responses from servers
// without the limits field — or with a malformed one — stay safe.
export function sanitizeLimits(value: unknown): SearchLimits | null {
  if (typeof value !== 'object' || value === null) {
    return null
  }
  const candidate = value as SearchLimits
  if (
    !positiveInt(candidate.default_limit) ||
    !positiveInt(candidate.max_limit) ||
    candidate.default_limit > candidate.max_limit ||
    !positiveInt(candidate.max_chars)
  ) {
    return null
  }
  if (candidate.max_chars > MAX_SEARCH_MAX_CHARS) {
    return { ...candidate, max_chars: MAX_SEARCH_MAX_CHARS }
  }
  return candidate
}

export const SEARCH_LIMIT_BOUNDS = { min: 1, max: MAX_SEARCH_LIMIT } as const
export const SEARCH_MAX_CHARS_BOUNDS = { min: 1, max: MAX_SEARCH_MAX_CHARS } as const

export function normalizeLimit(raw: number, limits?: SearchLimits | null): number {
  if (!Number.isFinite(raw) || raw <= 0) {
    return limits && positiveInt(limits.default_limit)
      ? limits.default_limit
      : DEFAULT_SEARCH_LIMIT
  }
  const max =
    limits && positiveInt(limits.max_limit)
      ? limits.max_limit
      : MAX_SEARCH_LIMIT
  return Math.min(Math.floor(raw), max)
}

export function normalizeMaxChars(
  raw: number,
  limits?: SearchLimits | null,
): number {
  if (!Number.isFinite(raw) || raw <= 0) {
    return limits &&
      Number.isFinite(limits.max_chars) &&
      limits.max_chars > 0
      ? limits.max_chars
      : DEFAULT_SEARCH_MAX_CHARS
  }
  // Client-side mirror of the page budget: positive user-supplied values clamp
  // to the same 100 000 ceiling `sanitizeLimits` enforces for server policies,
  // so a pathological deep link cannot blow out the preview DOM.
  return Math.min(Math.floor(raw), MAX_SEARCH_MAX_CHARS)
}

export function useSearch() {
  const apiState = useApi()

  const libraryId = ref('')
  const query = ref('')
  const limit = ref(DEFAULT_SEARCH_LIMIT)
  const maxChars = ref(DEFAULT_SEARCH_MAX_CHARS)
  const response = ref<SearchResponse | null>(null)
  // Budget policy published by the latest server response, or null while the
  // built-in mirror above governs.
  const limits = ref<SearchLimits | null>(null)
  // Window start of the latest result page (absolute match index).
  const offset = ref(0)

  const results = computed(() => response.value?.results ?? [])

  // total_found is the absolute match count, so the paging window ends where
  // the currently shown page ends, never past it.
  const canPrev = computed(() => offset.value > 0)
  const canNext = computed(
    () =>
      response.value !== null &&
      offset.value + results.value.length < response.value.total_found,
  )

  function setLimit(raw: number): void {
    limit.value = normalizeLimit(raw, limits.value)
  }

  function setMaxChars(raw: number): void {
    maxChars.value = normalizeMaxChars(raw, limits.value)
  }

  // Pages advance by the number of results actually shown: packing may drop
  // sections to honor the character budget, so paging by the shown stride
  // never skips matches.
  function pageStride(): number {
    return Math.max(results.value.length, 1)
  }

  function nextPage(): void {
    if (!canNext.value) {
      return
    }
    offset.value = offset.value + pageStride()
  }

  function prevPage(): void {
    if (!canPrev.value) {
      return
    }
    offset.value = Math.max(offset.value - pageStride(), 0)
  }

  function resetOffset(): void {
    offset.value = 0
  }

  // A new query or library makes the previous window meaningless: restart at
  // the first page so the next run reads from the top again. The sync flush
  // keeps clients (like row-driven preselection) observing resets immediately.
  watch([query, libraryId], resetOffset, { flush: 'sync' })

  async function run(): Promise<void> {
    if (query.value.trim() === '') {
      return
    }
    // An empty library id is the documented global mode over all active
    // libraries, so no non-empty check applies here.
    const found = await apiState.execute(() =>
      api.search(libraryId.value, query.value, limit.value, maxChars.value, offset.value),
    )
    if (found !== undefined) {
      response.value = found
      // The server echoes the offset it actually applied (its clamp may
      // differ from our optimistic advance); adopting it keeps the local
      // paging state in step so a failed page never sticks a request at an
      // offset beyond the server's clamp. Responses without the echo keep
      // the local value, and a failed run leaves paging untouched.
      if (found.offset !== undefined) {
        offset.value = found.offset
      }
      const published = sanitizeLimits(found.limits)
      if (published !== null) {
        limits.value = published
      }
    }
  }

  return {
    libraryId,
    query,
    limit,
    maxChars,
    limits,
    offset,
    response,
    results,
    canPrev,
    canNext,
    loading: apiState.loading,
    error: apiState.error,
    setLimit,
    setMaxChars,
    nextPage,
    prevPage,
    resetOffset,
    run,
  }
}
