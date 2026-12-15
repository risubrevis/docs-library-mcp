import { computed, onScopeDispose, watchEffect, ref } from 'vue'
import type { ComputedRef, Ref } from 'vue'
import { readStorageString, writeStorageString } from '@/utils/safeStorage'

export type ThemePreference = 'light' | 'dark' | 'system'

export interface UseThemeReturn {
  preference: Ref<ThemePreference>
  resolved: ComputedRef<'light' | 'dark'>
  setPreference(value: ThemePreference): void
  cycle: () => void
}

const STORAGE_KEY = 'docs-library-mcp:theme'
const MEDIA_QUERY = '(prefers-color-scheme: dark)'

function readStoredPreference(): ThemePreference | null {
  const raw = readStorageString(STORAGE_KEY)
  return raw === 'light' || raw === 'dark' || raw === 'system' ? raw : null
}

function writeStoredPreference(value: ThemePreference): void {
  writeStorageString(STORAGE_KEY, value)
}

function systemPrefersDark(): boolean {
  try {
    return window.matchMedia(MEDIA_QUERY).matches
  } catch {
    return false
  }
}

// Module-scope singleton so every consumer shares one preference and one
// applied theme, mirroring a single "settings" source of truth.
const systemDark = ref(systemPrefersDark())
const preference = ref<ThemePreference>(readStoredPreference() ?? 'system')

const resolved = computed<'light' | 'dark'>(() => {
  if (preference.value === 'system') return systemDark.value ? 'dark' : 'light'
  return preference.value
})

function applyTheme(): void {
  document.documentElement.classList.toggle('dark', resolved.value === 'dark')
}

// Applies for the whole app lifetime; created outside any component scope.
watchEffect(applyTheme)

export function useTheme(): UseThemeReturn {
  // Follow OS-level changes while this consumer's scope is alive.
  const mediaQuery =
    typeof window !== 'undefined' && typeof window.matchMedia === 'function'
      ? window.matchMedia(MEDIA_QUERY)
      : null

  if (mediaQuery && typeof mediaQuery.addEventListener === 'function') {
    const syncSystem = (): void => {
      systemDark.value = mediaQuery.matches
    }
    mediaQuery.addEventListener('change', syncSystem)
    onScopeDispose(
      () => {
        mediaQuery.removeEventListener('change', syncSystem)
      },
      true,
    )
  }

  function setPreference(value: ThemePreference): void {
    preference.value = value
    writeStoredPreference(value)
  }

  function cycle(): void {
    setPreference(resolved.value === 'dark' ? 'light' : 'dark')
  }

  return { preference, resolved, setPreference, cycle }
}
