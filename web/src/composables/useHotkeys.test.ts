import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { useHotkeys } from './useHotkeys'
import type { Hotkey } from './useHotkeys'

let wrapper: VueWrapper | null = null

// Mounting inside a component keeps each registration scoped and cleaned up
// via onScopeDispose between tests.
function mountHotkeys(hotkeys: Hotkey[] | (() => Hotkey[])): void {
  wrapper = mount(
    defineComponent({
      setup() {
        useHotkeys(hotkeys)
        return () => null
      },
    }),
  )
}

function press(target: EventTarget, init: KeyboardEventInit): void {
  target.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init }))
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('useHotkeys', () => {
  it('fires a plain key outside inputs', () => {
    const handler = vi.fn()
    mountHotkeys([{ combo: 'n', handler }])

    press(document.body, { key: 'n' })
    press(document.body, { key: 'm' })

    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('skips handlers inside an input unless inInput is set', () => {
    const plain = vi.fn()
    const inside = vi.fn()
    mountHotkeys([
      { combo: 'n', handler: plain },
      { combo: 'n', handler: inside, inInput: true },
    ])

    const input = document.createElement('input')
    document.body.appendChild(input)
    input.focus()

    press(input, { key: 'n' })
    expect(plain).not.toHaveBeenCalled()
    expect(inside).toHaveBeenCalledTimes(1)

    press(document.body, { key: 'n' })
    expect(plain).toHaveBeenCalledTimes(1)
    expect(inside).toHaveBeenCalledTimes(2)
  })

  it('fires mod+k for both ctrlKey and metaKey, not for plain k', () => {
    const handler = vi.fn()
    mountHotkeys([{ combo: 'mod+k', handler }])

    press(document.body, { key: 'k', ctrlKey: true })
    expect(handler).toHaveBeenCalledTimes(1)

    press(document.body, { key: 'k', metaKey: true })
    expect(handler).toHaveBeenCalledTimes(2)

    press(document.body, { key: 'k' })
    expect(handler).toHaveBeenCalledTimes(2)
  })

  it("fires the 'g h' sequence when pressed in order within the window", () => {
    const handler = vi.fn()
    mountHotkeys([{ combo: 'g h', handler }])

    press(document.body, { key: 'g' })
    expect(handler).not.toHaveBeenCalled()

    press(document.body, { key: 'h' })
    expect(handler).toHaveBeenCalledTimes(1)
  })

  it('does not fire the sequence when reversed', () => {
    const handler = vi.fn()
    mountHotkeys([{ combo: 'g h', handler }])

    press(document.body, { key: 'h' })
    press(document.body, { key: 'g' })

    expect(handler).not.toHaveBeenCalled()
  })

  it('clears the buffer when another key arrives mid-sequence', () => {
    const handler = vi.fn()
    mountHotkeys([{ combo: 'g h', handler }])

    press(document.body, { key: 'g' })
    press(document.body, { key: 'x' })
    press(document.body, { key: 'h' })

    expect(handler).not.toHaveBeenCalled()
  })

  it('can be called outside a component scope without crashing', () => {
    const handler = vi.fn()
    expect(() => useHotkeys([{ combo: '/', handler }])).not.toThrow()

    press(document.body, { key: '/' })
    expect(handler).toHaveBeenCalledTimes(1)
  })
})
