<script setup lang="ts">
import type { Component } from 'vue'

defineProps<{
  icon?: Component
  title: string
  description?: string
}>()
</script>

<template>
  <div class="flex flex-col items-center justify-center gap-2 py-12 text-center">
    <div
      v-if="icon"
      class="flex size-10 items-center justify-center rounded-lg bg-accent-soft"
    >
      <component
        :is="icon"
        class="size-5 text-accent-text"
      />
    </div>
    <p class="text-sm font-medium text-fg">
      {{ title }}
    </p>
    <p
      v-if="description"
      class="max-w-sm text-[13px] text-muted"
    >
      {{ description }}
    </p>
    <div
      v-if="$slots.action"
      class="mt-2"
    >
      <slot name="action" />
    </div>
  </div>
</template>
