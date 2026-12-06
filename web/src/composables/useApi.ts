import { ref } from 'vue'
import { ApiError } from '@/api/client'

export function describeError(cause: unknown): string {
  if (cause instanceof ApiError || cause instanceof Error) {
    return cause.message
  }
  return 'Unexpected error'
}

// Shared async wrapper: every composable funnels its API calls through
// `execute` so loading and error state stay consistent across the SPA.
export function useApi() {
  const loading = ref(false)
  const error = ref<string | null>(null)

  async function execute<T>(operation: () => Promise<T>): Promise<T | undefined> {
    loading.value = true
    error.value = null
    try {
      return await operation()
    } catch (cause) {
      error.value = describeError(cause)
      return undefined
    } finally {
      loading.value = false
    }
  }

  return {
    loading,
    error,
    execute,
  }
}
