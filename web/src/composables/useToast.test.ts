import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useToast } from './useToast'

beforeEach(() => {
  vi.useFakeTimers()
  // The store is a module singleton; clear leftovers from previous tests.
  const { toasts, dismiss } = useToast()
  for (const toast of [...toasts.value]) dismiss(toast.id)
})

afterEach(() => {
  vi.useRealTimers()
})

describe('useToast', () => {
  it('push shows a toast with its tone and message', () => {
    const { success, toasts } = useToast()

    success('Saved')

    expect(toasts.value).toHaveLength(1)
    expect(toasts.value[0]).toMatchObject({ tone: 'success', message: 'Saved' })
    expect(typeof toasts.value[0].id).toBe('number')
  })

  it('assigns sequential ids', () => {
    const { info, toasts } = useToast()

    info('first')
    info('second')

    const [a, b] = toasts.value
    expect(b.id).toBeGreaterThan(a.id)
  })

  it('auto-dismisses success and info toasts after 4 seconds', () => {
    const { success, info, toasts } = useToast()
    success('Saved')
    info('Loaded')

    vi.advanceTimersByTime(3999)
    expect(toasts.value).toHaveLength(2)

    vi.advanceTimersByTime(1)
    expect(toasts.value).toHaveLength(0)
  })

  it('keeps error toasts for 6.5 seconds', () => {
    const { success, error, toasts } = useToast()
    success('Saved')
    error('Failed')

    vi.advanceTimersByTime(4000)
    expect(toasts.value.map((toast) => toast.tone)).toEqual(['error'])

    vi.advanceTimersByTime(2500)
    expect(toasts.value).toHaveLength(0)
  })

  it('dismiss removes a toast immediately and cancels its auto-dismiss', () => {
    const { success, error, dismiss, toasts } = useToast()
    success('Saved')
    error('Failed')
    const saved = toasts.value[0]

    dismiss(saved.id)

    expect(toasts.value.map((toast) => toast.message)).toEqual(['Failed'])
    vi.advanceTimersByTime(6500)
    expect(toasts.value).toHaveLength(0)
  })

  it('caps the list at 4 and drops the oldest', () => {
    const { info, toasts } = useToast()

    info('one')
    info('two')
    info('three')
    info('four')
    info('five')

    expect(toasts.value.map((toast) => toast.message)).toEqual(['two', 'three', 'four', 'five'])
    vi.advanceTimersByTime(4000)
    expect(toasts.value).toHaveLength(0)
  })
})
