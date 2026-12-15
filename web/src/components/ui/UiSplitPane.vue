<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { readStorageString, writeStorageString } from '@/utils/safeStorage'

const props = withDefaults(
  defineProps<{
    storageKey?: string
    initialPercent?: number
    minPercent?: number
    maxPercent?: number
  }>(),
  {
    storageKey: undefined,
    initialPercent: 40,
    minPercent: 20,
    maxPercent: 80,
  },
)

const DEFAULT_STORAGE_KEY = 'docs-library-mcp:splitpane'

const rootEl = ref<HTMLElement | null>(null)
const isResizing = ref(false)

const storageKey = computed(() => props.storageKey ?? DEFAULT_STORAGE_KEY)

function clamp(value: number): number {
  const min = props.minPercent
  const max = props.maxPercent
  if (max < min) return min
  return Math.min(Math.max(value, min), max)
}

const percent = ref(clamp(props.initialPercent))

function readStoredPercent(): number | null {
  const raw = readStorageString(storageKey.value)
  if (raw === null) return null
  const parsed = Number(raw)
  if (!Number.isFinite(parsed) || parsed < 0 || parsed > 100) return null
  return parsed
}

function persist(): void {
  writeStorageString(storageKey.value, String(Math.round(percent.value * 100) / 100))
}

onMounted(() => {
  const stored = readStoredPercent()
  if (stored !== null) percent.value = clamp(stored)
})

function setPercent(value: number): void {
  percent.value = clamp(value)
}

function onPointerDown(event: PointerEvent): void {
  isResizing.value = true
  const target = event.currentTarget
  if (target instanceof Element && typeof target.setPointerCapture === 'function') {
    try {
      target.setPointerCapture(event.pointerId)
    } catch {
      // Pointer capture is best-effort; moves fall back to hovering the divider.
    }
  }
}

function onPointerMove(event: PointerEvent): void {
  if (!isResizing.value) return
  const root = rootEl.value
  if (!root) return
  const rect = root.getBoundingClientRect()
  if (rect.width === 0) return
  setPercent(((event.clientX - rect.left) / rect.width) * 100)
}

// pointerup, pointercancel, and lostpointercapture all end the drag; ending
// twice is harmless because the guard keeps persist() idempotent.
function endDrag(): void {
  if (!isResizing.value) return
  isResizing.value = false
  persist()
}

function onPointerUp(): void {
  endDrag()
}

const KEYBOARD_DELTAS: Record<string, number> = {
  ArrowLeft: -2,
  ArrowDown: -2,
  ArrowRight: 2,
  ArrowUp: 2,
}

function onKeydown(event: KeyboardEvent): void {
  const delta = KEYBOARD_DELTAS[event.key]
  if (delta === undefined) return
  event.preventDefault()
  setPercent(percent.value + delta)
  persist()
}
</script>

<template>
  <div
    ref="rootEl"
    class="flex h-full min-h-0 w-full"
    :class="isResizing ? 'select-none' : undefined"
  >
    <div
      class="min-h-0 min-w-0 overflow-hidden"
      :style="{ width: `${percent}%` }"
    >
      <slot name="first" />
    </div>
    <div
      role="separator"
      aria-orientation="vertical"
      :aria-valuenow="Math.round(percent)"
      :aria-valuemin="minPercent"
      :aria-valuemax="maxPercent"
      tabindex="0"
      class="group relative w-1.5 shrink-0 cursor-col-resize rounded-full focus-visible:outline-none after:absolute after:inset-y-0 after:left-1/2 after:w-px after:-translate-x-1/2 after:bg-border hover:after:bg-accent focus-visible:after:bg-accent"
      @pointerdown="onPointerDown"
      @pointermove="onPointerMove"
      @pointerup="onPointerUp"
      @pointercancel="endDrag"
      @lostpointercapture="endDrag"
      @keydown="onKeydown"
    />
    <div class="min-h-0 min-w-0 flex-1 overflow-hidden">
      <slot name="second" />
    </div>
  </div>
</template>
