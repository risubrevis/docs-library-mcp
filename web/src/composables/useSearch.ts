import { computed, ref } from 'vue'
import { api } from '@/api/client'
import type { SearchResponse } from '@/api/types'
import { useApi } from './useApi'

export function useSearch() {
  const apiState = useApi()

  const libraryId = ref('')
  const query = ref('')
  const limit = ref(5)
  const maxChars = ref(6000)
  const response = ref<SearchResponse | null>(null)

  const results = computed(() => response.value?.results ?? [])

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
    run,
  }
}
