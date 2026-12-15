import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, describe, expect, it } from 'vitest'
import UiSplitPane from './UiSplitPane.vue'

const DEFAULT_KEY = 'docs-library-mcp:splitpane'

let wrapper: VueWrapper | null = null

function mountPane(props: Record<string, unknown> = {}): VueWrapper {
  wrapper = mount(UiSplitPane, {
    props,
    slots: {
      first: '<div>Left</div>',
      second: '<div>Right</div>',
    },
  })
  return wrapper
}

function firstPane(instance: VueWrapper): HTMLElement {
  return instance.element.children[0] as HTMLElement
}

function divider(instance: VueWrapper) {
  return instance.find('[role="separator"]')
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  window.localStorage.clear()
})

describe('UiSplitPane', () => {
  it('applies the initial percent to the first pane', () => {
    const instance = mountPane({ initialPercent: 40 })

    expect(firstPane(instance).style.width).toBe('40%')
    expect(divider(instance).attributes('aria-valuenow')).toBe('40')
  })

  it('keyboard arrows change the width by 2', async () => {
    const instance = mountPane({ initialPercent: 40 })

    await divider(instance).trigger('keydown', { key: 'ArrowRight' })
    expect(firstPane(instance).style.width).toBe('42%')

    await divider(instance).trigger('keydown', { key: 'ArrowLeft' })
    expect(firstPane(instance).style.width).toBe('40%')

    await divider(instance).trigger('keydown', { key: 'ArrowUp' })
    expect(firstPane(instance).style.width).toBe('42%')

    await divider(instance).trigger('keydown', { key: 'ArrowDown' })
    expect(firstPane(instance).style.width).toBe('40%')
  })

  it('clamps to min and max percent', async () => {
    // Isolated storage keys: the default key could restore a percent left by
    // another mount within this test file.
    const maxed = mountPane({ initialPercent: 79, maxPercent: 80, storageKey: 'test:clamp-max' })

    await divider(maxed).trigger('keydown', { key: 'ArrowRight' })
    expect(firstPane(maxed).style.width).toBe('80%')

    await divider(maxed).trigger('keydown', { key: 'ArrowRight' })
    expect(firstPane(maxed).style.width).toBe('80%')

    maxed.unmount()
    wrapper = null

    const mined = mountPane({ initialPercent: 21, minPercent: 20, storageKey: 'test:clamp-min' })

    await divider(mined).trigger('keydown', { key: 'ArrowLeft' })
    expect(firstPane(mined).style.width).toBe('20%')

    await divider(mined).trigger('keydown', { key: 'ArrowLeft' })
    expect(firstPane(mined).style.width).toBe('20%')
  })

  it('persists to localStorage when the keyboard ends a move', async () => {
    const instance = mountPane({ initialPercent: 40, storageKey: 'test:split' })

    await divider(instance).trigger('keydown', { key: 'ArrowRight' })

    expect(window.localStorage.getItem('test:split')).toBe('42')

    instance.unmount()
    wrapper = null

    const withDefaultKey = mountPane({ initialPercent: 40 })
    await divider(withDefaultKey).trigger('keydown', { key: 'ArrowRight' })

    expect(window.localStorage.getItem(DEFAULT_KEY)).toBe('42')
  })

  it('restores the stored percent on mount and ignores invalid values', async () => {
    window.localStorage.setItem('test:split', '55')
    const restored = mountPane({ storageKey: 'test:split' })
    await nextTick()
    expect(firstPane(restored).style.width).toBe('55%')

    restored.unmount()
    wrapper = null

    window.localStorage.setItem('test:split', 'not-a-number')
    const fallback = mountPane({ storageKey: 'test:split', initialPercent: 40 })
    await nextTick()
    expect(firstPane(fallback).style.width).toBe('40%')
  })

  it('ends the drag on pointercancel and lostpointercapture without sticking', async () => {
    const instance = mountPane({ initialPercent: 40, storageKey: 'test:pointer' })
    const root = instance.element as HTMLElement

    await divider(instance).trigger('pointerdown')
    expect(root.classList.contains('select-none')).toBe(true)

    // A cancelled pointer must end resizing and persist the current value.
    await divider(instance).trigger('pointercancel')
    expect(root.classList.contains('select-none')).toBe(false)
    expect(window.localStorage.getItem('test:pointer')).toBe('40')

    // Repeat for a dropped pointer capture: no stuck isResizing state.
    await divider(instance).trigger('pointerdown')
    expect(root.classList.contains('select-none')).toBe(true)

    await divider(instance).trigger('lostpointercapture')
    expect(root.classList.contains('select-none')).toBe(false)
  })
})
