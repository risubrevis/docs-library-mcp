<script setup lang="ts">
import { computed, nextTick, ref, watch, onBeforeUnmount } from 'vue'
import { X } from 'lucide-vue-next'
import UiIconButton from './UiIconButton.vue'
import { useBodyScrollLock, useOverlayStack } from '@/composables/useOverlayUi'
import {
  captureSavedFocus,
  focusFirstElement,
  restoreFocus,
  trapFocus,
} from '@/utils/focusTrap'

const props = withDefaults(
  defineProps<{
    title?: string
    size?: 'sm' | 'md' | 'lg'
    disableClose?: boolean
  }>(),
  {
    title: undefined,
    size: 'sm',
    disableClose: false,
  },
)

const open = defineModel<boolean>({ required: true })

const cardEl = ref<HTMLElement | null>(null)

const sizeClasses = computed(() => {
  if (props.size === 'md') return 'max-w-lg'
  if (props.size === 'lg') return 'max-w-2xl'
  return 'max-w-md'
})

const closable = computed(() => !props.disableClose)

// Scroll locking and overlay stacking are app-wide resources shared by every
// overlay: a command palette can sit on top of this modal, so the body lock
// is refcounted and Escape only reacts when this modal is frontmost.
const bodyLock = useBodyScrollLock()
const overlay = useOverlayStack()

let overlayToken: string | null = null
let savedFocus: HTMLElement | null = null

async function afterOpen(): Promise<void> {
  bodyLock.lock()
  overlayToken = overlay.acquire()
  savedFocus = captureSavedFocus()
  await nextTick()
  const card = cardEl.value
  if (!open.value || card === null) return
  focusFirstElement(card)
}

function afterClose(): void {
  if (overlayToken !== null) {
    overlay.release(overlayToken)
    overlayToken = null
    bodyLock.unlock()
  }
  restoreFocus(savedFocus)
  savedFocus = null
}

function onWindowKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    if (closable.value && overlayToken !== null && overlay.isTopmost(overlayToken)) {
      open.value = false
    }
    return
  }
  // The Tab trap only owns the keyboard while this modal is frontmost; a
  // palette stacked above must cycle its own focus instead.
  if (event.key === 'Tab' && overlayToken !== null && overlay.isTopmost(overlayToken)) {
    const container = cardEl.value
    if (container) trapFocus(container, event)
  }
}

// Backdrop clicks and the close button share one gated close path.
function requestClose(): void {
  if (closable.value) open.value = false
}

watch(
  open,
  (value) => {
    if (value) {
      window.addEventListener('keydown', onWindowKeydown)
      void afterOpen()
    } else {
      window.removeEventListener('keydown', onWindowKeydown)
      afterClose()
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', onWindowKeydown)
  afterClose()
})
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div
        v-if="open"
        class="fixed inset-0 z-50 flex items-center justify-center bg-backdrop p-6"
        @click.self="requestClose"
      >
        <Transition name="scale">
          <div
            v-if="open"
            ref="cardEl"
            role="dialog"
            aria-modal="true"
            :aria-label="title"
            tabindex="-1"
            class="w-full rounded-xl border border-border bg-surface shadow-xl"
            :class="sizeClasses"
          >
            <div
              v-if="title !== undefined || $slots.title || closable"
              class="flex items-start justify-between gap-3 border-b border-border px-5 py-4"
            >
              <div class="min-w-0">
                <slot name="title">
                  <h2
                    v-if="title !== undefined"
                    class="text-base font-semibold text-fg"
                  >
                    {{ title }}
                  </h2>
                </slot>
              </div>
              <UiIconButton
                v-if="closable"
                label="Close"
                size="sm"
                @click="requestClose"
              >
                <X class="size-4" />
              </UiIconButton>
            </div>
            <slot />
            <div
              v-if="$slots.footer"
              class="flex justify-end gap-2 border-t border-border px-5 py-3"
            >
              <slot name="footer" />
            </div>
          </div>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>
