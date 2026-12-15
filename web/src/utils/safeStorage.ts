// localStorage can be unavailable or throw at runtime (private browsing,
// disabled storage, quota limits). These helpers centralize the try/catch
// pattern so callers degrade to in-memory behavior instead of crashing.
export function readStorageString(key: string): string | null {
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

export function writeStorageString(key: string, value: string): void {
  try {
    window.localStorage.setItem(key, value)
  } catch {
    // Write failures stay silent; callers keep their in-memory state.
  }
}
