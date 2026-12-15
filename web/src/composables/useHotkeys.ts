import { onScopeDispose } from 'vue'

export interface Hotkey {
  combo: string
  handler: (event: KeyboardEvent) => void
  inInput?: boolean
}

const SEQUENCE_WINDOW_MS = 800

function isEditableTarget(target: EventTarget | null): boolean {
  if (target === null || !(target instanceof HTMLElement)) return false
  const tag = target.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || target.isContentEditable
}

function parseCombo(combo: string): { parts: string[]; mod: boolean } {
  let rest = combo.trim()
  let mod = false
  if (rest.startsWith('mod+')) {
    mod = true
    rest = rest.slice(4)
  }
  const parts = rest
    .toLowerCase()
    .split(' ')
    .map((part) => part.trim())
    .filter((part) => part.length > 0)
  return { parts, mod }
}

export function useHotkeys(hotkeys: Hotkey[] | (() => Hotkey[])): void {
  const buffer: string[] = []
  let sequenceTimer: ReturnType<typeof setTimeout> | undefined

  function resetSequence(): void {
    buffer.length = 0
    if (sequenceTimer !== undefined) {
      clearTimeout(sequenceTimer)
      sequenceTimer = undefined
    }
  }

  function armSequenceTimer(): void {
    if (sequenceTimer !== undefined) clearTimeout(sequenceTimer)
    sequenceTimer = setTimeout(resetSequence, SEQUENCE_WINDOW_MS)
  }

  function onKeyDown(event: KeyboardEvent): void {
    const key = event.key.toLowerCase()
    const mod = event.metaKey || event.ctrlKey
    const inEditable = isEditableTarget(event.target)

    // Resolved per event so callers can return a dynamic (reactive) list.
    const source = typeof hotkeys === 'function' ? hotkeys() : hotkeys
    const applicable = source.filter((hotkey) => (inEditable ? hotkey.inInput === true : true))

    // Single-key bindings win over sequence participation; all matches fire.
    const matches: Hotkey[] = []
    for (const hotkey of applicable) {
      const { parts, mod: comboMod } = parseCombo(hotkey.combo)
      if (parts.length === 1 && parts[0] === key && comboMod === mod) matches.push(hotkey)
    }
    if (matches.length > 0) {
      resetSequence()
      for (const hotkey of matches) hotkey.handler(event)
      return
    }

    // Sequences: only unmodified single-character keys participate.
    if (mod || event.altKey || key.length !== 1) {
      resetSequence()
      return
    }

    const sequences = applicable.filter((hotkey) => parseCombo(hotkey.combo).parts.length >= 2)
    if (sequences.length === 0) return

    const expectedIndex = buffer.length
    let advanced = false
    for (const hotkey of sequences) {
      const { parts } = parseCombo(hotkey.combo)
      if (parts[expectedIndex] !== key) continue
      advanced = true
      if (expectedIndex + 1 === parts.length) {
        resetSequence()
        hotkey.handler(event)
        return
      }
    }
    if (advanced) {
      buffer.push(key)
      armSequenceTimer()
    } else {
      resetSequence()
    }
  }

  window.addEventListener('keydown', onKeyDown, true)
  // Works outside a component scope too (failSilently, no active scope, no crash).
  onScopeDispose(
    () => {
      window.removeEventListener('keydown', onKeyDown, true)
    },
    true,
  )
}
