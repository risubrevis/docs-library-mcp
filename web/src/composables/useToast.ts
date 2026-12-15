import { readonly, ref } from 'vue'
import type { Ref } from 'vue'

export type ToastTone = 'success' | 'error' | 'info'

export interface ToastItem {
  id: number
  tone: ToastTone
  message: string
}

export interface UseToastReturn {
  toasts: Readonly<Ref<ToastItem[]>>
  success: (message: string) => void
  error: (message: string) => void
  info: (message: string) => void
  dismiss: (id: number) => void
}

const AUTO_DISMISS_MS: Record<ToastTone, number> = {
  success: 4000,
  error: 6500,
  info: 4000,
}

const MAX_TOASTS = 4

// Module-scope singleton: pushes work from anywhere, not just components.
const items = ref<ToastItem[]>([])
let nextId = 1
const timers = new Map<number, ReturnType<typeof setTimeout>>()

function clearTimer(id: number): void {
  const timer = timers.get(id)
  if (timer !== undefined) {
    clearTimeout(timer)
    timers.delete(id)
  }
}

function remove(id: number): void {
  clearTimer(id)
  items.value = items.value.filter((toast) => toast.id !== id)
}

function push(tone: ToastTone, message: string): void {
  const id = nextId++
  items.value = [...items.value, { id, tone, message }]
  while (items.value.length > MAX_TOASTS) {
    const oldest = items.value[0]
    if (!oldest) break
    remove(oldest.id)
  }
  timers.set(id, setTimeout(() => remove(id), AUTO_DISMISS_MS[tone]))
}

export function useToast(): UseToastReturn {
  return {
    toasts: readonly(items) as Readonly<Ref<ToastItem[]>>,
    success: (message: string): void => push('success', message),
    error: (message: string): void => push('error', message),
    info: (message: string): void => push('info', message),
    dismiss: (id: number): void => remove(id),
  }
}
