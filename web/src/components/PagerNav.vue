<script setup lang="ts">
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import UiIconButton from '@/components/ui/UiIconButton.vue'

defineProps<{
  label: string
  canPrev: boolean
  canNext: boolean
}>()

const emit = defineEmits<{
  prev: []
  next: []
}>()
</script>

<template>
  <nav
    class="flex flex-wrap items-center gap-1.5"
    aria-label="Pagination"
  >
    <UiIconButton
      label="Previous page"
      size="md"
      :disabled="!canPrev"
      @click="emit('prev')"
    >
      <ChevronLeft
        class="size-4"
        aria-hidden="true"
      />
    </UiIconButton>
    <span class="min-w-0 px-1 text-[12px] text-muted tabular-nums">{{ label }}</span>
    <UiIconButton
      label="Next page"
      size="md"
      :disabled="!canNext"
      @click="emit('next')"
    >
      <ChevronRight
        class="size-4"
        aria-hidden="true"
      />
    </UiIconButton>
  </nav>
</template>
