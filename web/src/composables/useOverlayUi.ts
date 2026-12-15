import { onScopeDispose } from 'vue'

// Module-level coordination for overlay surfaces (modals, the command
// palette): one shared scroll-lock refcount for every open overlay, and one
// stack that tracks which overlay sits on top so Escape handling only
// affects the frontmost surface.

let bodyLockCount = 0

export interface BodyScrollLock {
  lock(): void
  unlock(): void
}

export function useBodyScrollLock(): BodyScrollLock {
  // Locks taken while this scope is alive are released when the scope dies
  // without unlocking (e.g. a component unmounting while an overlay is open),
  // so a crashed close path can never leave the body permanently locked.
  let locksTakenByScope = 0

  onScopeDispose(
    () => {
      if (locksTakenByScope === 0) return
      bodyLockCount -= locksTakenByScope
      locksTakenByScope = 0
      if (bodyLockCount === 0) {
        document.body.style.overflow = ''
      }
    },
    true,
  )

  return {
    lock(): void {
      bodyLockCount += 1
      locksTakenByScope += 1
      if (bodyLockCount === 1) {
        document.body.style.overflow = 'hidden'
      }
    },
    unlock(): void {
      if (bodyLockCount === 0) return
      bodyLockCount -= 1
      if (locksTakenByScope > 0) locksTakenByScope -= 1
      if (bodyLockCount === 0) {
        document.body.style.overflow = ''
      }
    },
  }
}

// Token ids of open overlays ordered bottom to top. A plain counter keeps ids
// deterministic across sessions and tests; uniqueness is all that matters.
const overlayStack: string[] = []
let nextOverlayToken = 0

export function useOverlayStack(): {
  acquire(): string
  release(id: string): void
  isTopmost(id: string): boolean
} {
  return {
    acquire(): string {
      nextOverlayToken += 1
      const id = `overlay-${nextOverlayToken}`
      overlayStack.push(id)
      return id
    },
    release(id: string): void {
      const index = overlayStack.indexOf(id)
      if (index === -1) return
      overlayStack.splice(index, 1)
    },
    isTopmost(id: string): boolean {
      return overlayStack.length > 0 && overlayStack[overlayStack.length - 1] === id
    },
  }
}
