import { ref } from 'vue'
import type { Ref } from 'vue'

// One-shot cross-view intents: a view parks a request here (for example the
// command palette wants the home view to open its create-library form) and the
// target view polls or consumes it on activation. The store is module-scoped so
// every surface shares a single instance, mirroring the theme/toast singletons.
export type UiIntent = 'create-library'

const pending = ref<UiIntent | null>(null)

export function requestCreateLibrary(): void {
  pending.value = 'create-library'
}

export function consumeCreateLibrary(): boolean {
  const value = pending.value
  pending.value = null
  return value !== null
}

export function useUiIntent(): Readonly<Ref<UiIntent | null>> {
  return pending
}
