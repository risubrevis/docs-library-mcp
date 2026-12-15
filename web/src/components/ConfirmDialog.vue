<script setup lang="ts">
import { watch } from 'vue'
import { CircleAlert, TriangleAlert } from 'lucide-vue-next'
import UiButton from './ui/UiButton.vue'
import UiModal from './ui/UiModal.vue'

const open = defineModel<boolean>({ required: true })

defineProps<{
  title: string
  message: string
  confirmLabel?: string
  cancelLabel?: string
  danger?: boolean
}>()

const emit = defineEmits<{
  confirm: []
  cancel: []
}>()

// Escape, the backdrop, and the Cancel button all close the model, so every
// non-confirm close surfaces as `cancel`; the confirm path must never double
// emit.
let confirmed = false

watch(open, (value) => {
  if (value) {
    confirmed = false
  } else if (!confirmed) {
    emit('cancel')
  }
})

function resolveCancel(): void {
  open.value = false
}

function resolveConfirm(): void {
  confirmed = true
  open.value = false
  emit('confirm')
}
</script>

<template>
  <UiModal
    v-model="open"
    size="sm"
    :title="title"
  >
    <template #title>
      <div class="flex items-center gap-2.5">
        <div
          class="flex size-9 shrink-0 items-center justify-center rounded-full"
          :class="danger ? 'bg-danger-soft text-danger-text' : 'bg-accent-soft text-accent-text'"
        >
          <TriangleAlert
            v-if="danger"
            class="size-5"
          />
          <CircleAlert
            v-else
            class="size-5"
          />
        </div>
        <h2 class="text-sm font-semibold text-fg">
          {{ title }}
        </h2>
      </div>
    </template>
    <p class="break-words px-5 py-4 text-[13px] text-muted">
      {{ message }}
    </p>
    <template #footer>
      <UiButton
        variant="ghost"
        @click="resolveCancel"
      >
        {{ cancelLabel ?? 'Cancel' }}
      </UiButton>
      <UiButton
        :variant="danger ? 'danger' : 'primary'"
        @click="resolveConfirm"
      >
        {{ confirmLabel ?? 'Confirm' }}
      </UiButton>
    </template>
  </UiModal>
</template>
