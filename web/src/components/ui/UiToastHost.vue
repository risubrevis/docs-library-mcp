<script setup lang="ts">
import { CircleAlert, CircleCheck, Info, X } from 'lucide-vue-next'
import type { Component } from 'vue'
import UiIconButton from './UiIconButton.vue'
import { useToast } from '@/composables/useToast'
import type { ToastTone } from '@/composables/useToast'

const { toasts, dismiss } = useToast()

const toneIcons: Record<ToastTone, Component> = {
  success: CircleCheck,
  error: CircleAlert,
  info: Info,
}

const toneIconClasses: Record<ToastTone, string> = {
  success: 'text-accent',
  error: 'text-danger',
  info: 'text-muted',
}
</script>

<template>
  <Teleport to="body">
    <TransitionGroup
      v-if="toasts.length > 0"
      name="toast"
      tag="div"
      class="fixed bottom-4 right-4 z-[60] flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-2"
    >
      <div
        v-for="toast in toasts"
        :key="toast.id"
        class="flex items-start gap-2.5 rounded-lg border border-border bg-surface p-3 shadow-lg"
      >
        <component
          :is="toneIcons[toast.tone]"
          class="mt-0.5 size-4 shrink-0"
          :class="toneIconClasses[toast.tone]"
        />
        <p class="min-w-0 flex-1 break-words text-sm text-fg">
          {{ toast.message }}
        </p>
        <UiIconButton
          label="Dismiss notification"
          size="sm"
          @click="dismiss(toast.id)"
        >
          <X class="size-4" />
        </UiIconButton>
      </div>
    </TransitionGroup>
  </Teleport>
</template>
