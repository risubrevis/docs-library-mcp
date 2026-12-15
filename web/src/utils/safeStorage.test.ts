import { afterEach, describe, expect, it, vi } from 'vitest'
import { readStorageString, writeStorageString } from './safeStorage'

afterEach(() => {
  vi.unstubAllGlobals()
  window.localStorage.clear()
})

describe('safeStorage', () => {
  it('readStorageString returns null for missing keys', () => {
    expect(readStorageString('docs-library-mcp:test-missing')).toBeNull()
  })

  it('round-trips a value through localStorage', () => {
    writeStorageString('docs-library-mcp:test-roundtrip', 'value-42')

    expect(readStorageString('docs-library-mcp:test-roundtrip')).toBe('value-42')
  })

  it('swallows storage exceptions on read and write', () => {
    // Stubbed storage throws like disabled/private-mode storage does.
    vi.stubGlobal('localStorage', {
      getItem: () => {
        throw new Error('storage is blocked')
      },
      setItem: () => {
        throw new Error('storage is blocked')
      },
    })

    expect(readStorageString('docs-library-mcp:test-blocked')).toBeNull()
    expect(() => writeStorageString('docs-library-mcp:test-blocked', 'value')).not.toThrow()
  })
})
