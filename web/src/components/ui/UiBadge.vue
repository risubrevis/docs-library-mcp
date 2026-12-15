<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(
  defineProps<{
    tone?: UiBadgeTone
  }>(),
  {
    tone: 'neutral',
  },
)

type UiBadgeTone = 'neutral' | 'accent' | 'danger' | 'warn'

const toneClasses: Record<UiBadgeTone, string> = {
  neutral: 'bg-surface-2 text-muted border-border',
  accent: 'bg-accent-soft text-accent-text border-accent/20',
  danger: 'bg-danger-soft text-danger-text border-danger/20',
  warn: 'bg-warn-soft text-warn-text border-warn-border',
}

const classes = computed(
  () => `inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium border ${toneClasses[props.tone]}`,
)
</script>

<template>
  <span :class="classes">
    <slot />
  </span>
</template>
