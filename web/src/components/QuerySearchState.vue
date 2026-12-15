<script setup lang="ts">
import { LoaderCircle } from 'lucide-vue-next'
import UiBanner from '@/components/ui/UiBanner.vue'

// Shared state line for the playground's result branches: an error banner and
// the in-flight "Searching…" indicator render above whichever branch shows the
// results, keeping the pre-search and results layouts in lockstep.
defineProps<{
  error?: string | null
  searching: boolean
}>()
</script>

<template>
  <UiBanner
    v-if="error"
    tone="danger"
    :dismissible="false"
  >
    <span class="min-w-0 break-words">{{ error }}</span>
  </UiBanner>

  <div
    v-if="searching"
    class="flex items-center gap-2 px-1 text-sm text-muted"
  >
    <LoaderCircle
      class="size-4 animate-spin text-accent-text"
      aria-hidden="true"
    />
    Searching…
  </div>
</template>
