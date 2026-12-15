<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    label?: string
    disabled?: boolean
  }>(),
  {
    label: undefined,
    disabled: false,
  },
)

const model = defineModel<boolean>({ required: true })

const trackClasses = computed(() => [
  'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors',
  model.value ? 'bg-accent' : 'bg-border-strong',
])

const knobClasses = computed(() => [
  'size-3.5 rounded-full bg-white shadow-sm transition-transform',
  model.value ? 'translate-x-[18px]' : 'translate-x-0',
])

function onClick(): void {
  if (props.disabled) return
  model.value = !model.value
}
</script>

<template>
  <button
    type="button"
    role="switch"
    :aria-checked="model"
    :aria-label="label"
    :disabled="disabled"
    class="inline-flex items-center gap-2 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60 focus-visible:ring-offset-1 focus-visible:ring-offset-canvas rounded-md disabled:cursor-not-allowed disabled:opacity-50"
    @click="onClick"
  >
    <span
      v-if="label"
      class="text-sm text-fg"
    >{{ label }}</span>
    <span :class="trackClasses">
      <span :class="knobClasses" />
    </span>
  </button>
</template>
