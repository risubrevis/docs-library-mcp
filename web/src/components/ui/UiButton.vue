<script setup lang="ts">
import { computed } from 'vue'
import { Loader2 } from 'lucide-vue-next'

type UiButtonVariant = 'primary' | 'secondary' | 'outline' | 'ghost' | 'danger' | 'danger-outline'

const props = withDefaults(
  defineProps<{
    variant?: UiButtonVariant
    size?: 'md' | 'sm'
    type?: 'button' | 'submit'
    loading?: boolean
    disabled?: boolean
  }>(),
  {
    variant: 'secondary',
    size: 'md',
    type: 'button',
    loading: false,
    disabled: false,
  },
)

const emit = defineEmits<{
  click: [event: MouseEvent]
}>()

const variantClasses: Record<UiButtonVariant, string> = {
  primary: 'bg-accent text-white hover:bg-accent-hover',
  secondary: 'bg-surface border border-border text-fg hover:bg-hover',
  outline: 'bg-transparent border border-border text-muted hover:text-fg hover:bg-hover',
  ghost: 'text-muted hover:text-fg hover:bg-hover',
  danger: 'bg-danger text-white hover:bg-danger-hover',
  'danger-outline':
    'border border-danger/40 text-danger hover:bg-danger-soft focus-visible:ring-danger/60',
}

const classes = computed(() => [
  'inline-flex items-center justify-center gap-1.5 rounded-md font-medium whitespace-nowrap select-none',
  'transition-colors disabled:pointer-events-none disabled:opacity-50',
  'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60',
  'focus-visible:ring-offset-1 focus-visible:ring-offset-canvas',
  props.size === 'sm' ? 'h-7 px-2.5 text-[13px]' : 'h-9 px-3 text-sm',
  variantClasses[props.variant],
])

const isDisabled = computed(() => props.disabled || props.loading)

function onClick(event: MouseEvent): void {
  if (isDisabled.value) return
  emit('click', event)
}
</script>

<template>
  <button
    :type="type"
    :class="classes"
    :disabled="isDisabled"
    @click="onClick"
  >
    <Loader2
      v-if="loading"
      class="size-4 animate-spin"
    />
    <slot />
  </button>
</template>
