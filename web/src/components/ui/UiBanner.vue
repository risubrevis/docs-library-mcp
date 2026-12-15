<script setup lang="ts">
import { computed, useSlots } from 'vue'
import { CircleAlert, CircleCheck, Info, TriangleAlert, X } from 'lucide-vue-next'
import type { Component } from 'vue'
import UiIconButton from './UiIconButton.vue'

type UiBannerTone = 'info' | 'success' | 'warning' | 'danger'

const props = defineProps<{
  tone: UiBannerTone
  dismissible?: boolean
}>()

const emit = defineEmits<{
  dismiss: []
}>()

const slots = useSlots()

const toneClasses: Record<UiBannerTone, string> = {
  info: 'bg-accent-soft text-accent-text border-accent/25',
  success: 'bg-accent-soft text-accent-text border-accent/25',
  warning: 'bg-warn-soft text-warn-text border-warn-border',
  danger: 'bg-danger-soft text-danger-text border-danger/25',
}

// Keep icon and title in the tone color while long body copy falls back to
// foreground text so it stays readable on tinted banners.
const bodyClasses = computed(() =>
  props.tone === 'warning' || props.tone === 'danger' ? 'text-fg/90' : '',
)

const icons: Record<UiBannerTone, Component> = {
  info: Info,
  success: CircleCheck,
  warning: TriangleAlert,
  danger: CircleAlert,
}
</script>

<template>
  <div
    class="flex items-start gap-2.5 rounded-md border p-3 text-sm"
    :class="toneClasses[tone]"
  >
    <component
      :is="icons[tone]"
      class="mt-0.5 size-4 shrink-0"
    />
    <div class="min-w-0 flex-1">
      <p
        v-if="slots.title"
        class="font-medium leading-5"
      >
        <slot name="title" />
      </p>
      <div
        v-if="slots.default"
        :class="bodyClasses"
      >
        <slot />
      </div>
    </div>
    <UiIconButton
      v-if="dismissible"
      label="Dismiss"
      size="sm"
      @click="emit('dismiss')"
    >
      <X class="size-4" />
    </UiIconButton>
  </div>
</template>
