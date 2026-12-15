import { effectScope } from 'vue'
import { afterEach, beforeEach, describe, expect, it } from 'vitest'
import { useBodyScrollLock, useOverlayStack } from './useOverlayUi'

beforeEach(() => {
  document.body.style.overflow = ''
})

afterEach(() => {
  document.body.style.overflow = ''
})

describe('useBodyScrollLock', () => {
  it('sets hidden at the first lock and restores empty at zero', () => {
    const { lock, unlock } = useBodyScrollLock()

    lock()
    expect(document.body.style.overflow).toBe('hidden')

    unlock()
    expect(document.body.style.overflow).toBe('')
  })

  it('refcounts nested locks and only restores the body at zero', () => {
    const first = useBodyScrollLock()
    const second = useBodyScrollLock()

    first.lock()
    second.lock()
    first.unlock()
    expect(document.body.style.overflow).toBe('hidden')

    second.unlock()
    expect(document.body.style.overflow).toBe('')
  })

  it('ignores unlocks without a matching lock', () => {
    const { lock, unlock } = useBodyScrollLock()

    unlock()
    expect(document.body.style.overflow).toBe('')

    lock()
    unlock()
    unlock()
    expect(document.body.style.overflow).toBe('')
  })

  it('releases locks taken by a disposed scope', () => {
    const scope = effectScope()
    scope.run(() => {
      const lock = useBodyScrollLock()
      lock.lock()
    })
    expect(document.body.style.overflow).toBe('hidden')

    scope.stop()

    expect(document.body.style.overflow).toBe('')
  })
})

describe('useOverlayStack', () => {
  it('tracks acquire order and isTopmost with release', () => {
    const overlay = useOverlayStack()
    const base = overlay.acquire()
    const top = overlay.acquire()

    expect(overlay.isTopmost(base)).toBe(false)
    expect(overlay.isTopmost(top)).toBe(true)

    overlay.release(top)
    expect(overlay.isTopmost(base)).toBe(true)

    overlay.release(base)
    expect(overlay.isTopmost(base)).toBe(false)
  })

  it('returns fresh tokens for re-acquired overlays', () => {
    const overlay = useOverlayStack()
    const first = overlay.acquire()
    overlay.release(first)
    const second = overlay.acquire()

    expect(second).not.toEqual(first)
    expect(overlay.isTopmost(second)).toBe(true)

    overlay.release(second)
  })

  it('releasing an unknown id is a no-op', () => {
    const overlay = useOverlayStack()
    const token = overlay.acquire()

    overlay.release('overlay-unknown')
    expect(overlay.isTopmost(token)).toBe(true)

    overlay.release(token)
  })
})
