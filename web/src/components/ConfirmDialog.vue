<script setup lang="ts">
import { TriangleAlert } from 'lucide-vue-next'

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

function resolveConfirm(): void {
  open.value = false
  emit('confirm')
}

function resolveCancel(): void {
  open.value = false
  emit('cancel')
}
</script>

<template>
  <Teleport to="body">
    <div
      v-if="open"
      class="fixed inset-0 z-50 flex items-center justify-center bg-zinc-900/50 p-4"
      @click.self="resolveCancel"
    >
      <div class="w-full max-w-sm rounded-lg bg-white p-5 shadow-xl">
        <div class="flex items-start gap-3">
          <div
            class="flex h-9 w-9 shrink-0 items-center justify-center rounded-full"
            :class="danger ? 'bg-red-100 text-red-600' : 'bg-teal-100 text-teal-600'"
          >
            <TriangleAlert class="h-5 w-5" />
          </div>
          <div class="min-w-0">
            <h2 class="text-sm font-semibold text-zinc-900">
              {{ title }}
            </h2>
            <p class="mt-1 break-words text-sm text-zinc-600">
              {{ message }}
            </p>
          </div>
        </div>
        <div class="mt-4 flex justify-end gap-2">
          <button
            type="button"
            class="rounded-md border border-zinc-300 px-3 py-1.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50"
            @click="resolveCancel"
          >
            {{ cancelLabel ?? 'Cancel' }}
          </button>
          <button
            type="button"
            class="rounded-md px-3 py-1.5 text-sm font-medium text-white transition-colors"
            :class="danger ? 'bg-red-600 hover:bg-red-700' : 'bg-teal-600 hover:bg-teal-700'"
            @click="resolveConfirm"
          >
            {{ confirmLabel ?? 'Confirm' }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>
