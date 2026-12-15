<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    label: string
    variant?: 'ghost' | 'outline' | 'danger'
    size?: 'md' | 'sm'
    disabled?: boolean
  }>(),
  {
    variant: 'ghost',
    size: 'md',
    disabled: false,
  },
)

const variantClasses: Record<string, string> = {
  ghost: 'text-faint hover:text-fg hover:bg-hover',
  outline: 'border border-border text-muted hover:bg-hover',
  danger: 'text-danger hover:bg-danger-soft',
}

const classes = computed(() => [
  'inline-flex items-center justify-center rounded-md transition-colors',
  'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60',
  'focus-visible:ring-offset-1 focus-visible:ring-offset-canvas',
  'disabled:pointer-events-none disabled:opacity-50',
  props.size === 'sm' ? 'h-7 w-7' : 'h-8 w-8',
  variantClasses[props.variant],
])
</script>

<template>
  <button
    type="button"
    :class="classes"
    :aria-label="label"
    :title="label"
    :disabled="disabled"
  >
    <slot />
  </button>
</template>
