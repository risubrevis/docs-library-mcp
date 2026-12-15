import { computed } from 'vue'
import type { WritableComputedRef } from 'vue'
import { isNavigationFailure, NavigationFailureType } from 'vue-router'
import type {
  LocationQueryRaw,
  RouteLocationNormalizedLoaded,
  Router,
} from 'vue-router'

export interface UseQuerySyncReturn {
  bind: (key: string) => WritableComputedRef<string>
}

// Collapse a query value into the plain string views compare against: array
// params read as their first item and absent keys as empty. Exported because
// views keep their own state in step with the URL and need the same coercion.
export function readQueryValue(
  route: RouteLocationNormalizedLoaded,
  key: string,
): string {
  const value = route.query[key]
  if (typeof value === 'string') return value
  if (Array.isArray(value)) {
    const first = value[0]
    return typeof first === 'string' ? first : ''
  }
  return ''
}

// Replacing an identical query is a rejected duplicate navigation and is
// expected; any other failure means the URL write was lost and must be
// visible instead of vanishing into a bare catch.
function logReplaceFailure(error: unknown): void {
  if (isNavigationFailure(error, NavigationFailureType.duplicated)) {
    return
  }
  console.warn('useQuerySync: failed to write the URL query', error)
}

export function useQuerySync(
  route: RouteLocationNormalizedLoaded,
  router: Router,
  keys: readonly string[],
): UseQuerySyncReturn {
  function bind(key: string): WritableComputedRef<string> {
    if (keys.length > 0 && !keys.includes(key)) {
      // Declared keys act as the view's contract; an unlisted bind still works
      // but almost always signals that the key should be added to the list.
      console.warn(`useQuerySync: key "${key}" is not declared in keys`)
    }
    return computed<string>({
      get() {
        return readQueryValue(route, key)
      },
      set(value) {
        const next: LocationQueryRaw = { ...route.query, [key]: String(value) }
        for (const entry of Object.keys(next)) {
          if (next[entry] === '') delete next[entry]
        }
        router.replace({ query: next }).catch((error: unknown) => {
          logReplaceFailure(error)
        })
      },
    })
  }

  return { bind }
}
