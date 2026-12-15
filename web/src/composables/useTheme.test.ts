import { nextTick } from 'vue'
import { beforeEach, describe, expect, it } from 'vitest'
import { useTheme } from './useTheme'

const STORAGE_KEY = 'docs-library-mcp:theme'

beforeEach(async () => {
  window.localStorage.clear()
  // The composable is a module singleton; reset it to a system default before
  // every test so assertions start from a clean state.
  useTheme().setPreference('system')
  await nextTick()
})

describe('useTheme', () => {
  it('defaults to system and forces no theme class', async () => {
    window.localStorage.clear()
    const { preference, resolved } = useTheme()
    await nextTick()

    expect(preference.value).toBe('system')
    expect(resolved.value).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })

  it('setPreference dark adds the .dark class to the html element and persists', async () => {
    const { setPreference, resolved } = useTheme()

    setPreference('dark')
    await nextTick()

    expect(resolved.value).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(window.localStorage.getItem(STORAGE_KEY)).toBe('dark')
  })

  it('setPreference light removes the .dark class and persists', async () => {
    const { setPreference } = useTheme()

    setPreference('light')
    await nextTick()

    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(window.localStorage.getItem(STORAGE_KEY)).toBe('light')
  })

  it('cycle flips the theme and persists an explicit choice', async () => {
    const { cycle, resolved } = useTheme()

    cycle()
    await nextTick()
    expect(resolved.value).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(window.localStorage.getItem(STORAGE_KEY)).toBe('dark')

    cycle()
    await nextTick()
    expect(resolved.value).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(window.localStorage.getItem(STORAGE_KEY)).toBe('light')
  })
})
