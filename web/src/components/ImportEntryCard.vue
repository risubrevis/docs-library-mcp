<script setup lang="ts">
import { computed } from 'vue'
import type { Component } from 'vue'
import {
  CircleCheck,
  CircleX,
  FileText,
  LoaderCircle,
  Trash2,
  TriangleAlert,
} from 'lucide-vue-next'
import {
  isTransient,
  pluralize,
  type ImportEntry,
  type ImportEntryStatus,
} from '@/composables/useImport'
import VerifyPreview from './VerifyPreview.vue'

const props = defineProps<{
  entry: ImportEntry
}>()

const emit = defineEmits<{
  remove: []
}>()

const STATUS_META: Record<
  ImportEntryStatus,
  { icon: Component; caption: string; iconClass: string }
> = {
  pending: { icon: FileText, caption: 'Pending verification', iconClass: 'text-zinc-400' },
  verifying: {
    icon: LoaderCircle,
    caption: 'Checking the document',
    iconClass: 'animate-spin text-teal-600',
  },
  ready: {
    icon: CircleCheck,
    caption: 'Verified and ready to import',
    iconClass: 'text-teal-600',
  },
  invalid: { icon: CircleX, caption: 'Verification failed', iconClass: 'text-red-600' },
  importing: {
    icon: LoaderCircle,
    caption: 'Importing',
    iconClass: 'animate-spin text-teal-600',
  },
  imported: { icon: CircleCheck, caption: 'Imported', iconClass: 'text-teal-600' },
  failed: { icon: CircleX, caption: 'Import failed', iconClass: 'text-red-600' },
}

const status = computed(() => STATUS_META[props.entry.status])

const removable = computed(() => !isTransient(props.entry.status))

const hasDetails = computed(
  () =>
    props.entry.report !== null ||
    props.entry.verifyFailure !== null ||
    props.entry.result !== null ||
    props.entry.importFailure !== null,
)
</script>

<template>
  <article class="overflow-hidden rounded-lg border border-zinc-200 bg-white">
    <header class="flex items-center gap-3 px-4 py-3">
      <component
        :is="status.icon"
        class="h-5 w-5 shrink-0"
        :class="status.iconClass"
      />
      <div class="min-w-0 flex-1">
        <p class="truncate text-sm font-medium text-zinc-900">
          {{ entry.filename }}
        </p>
        <p class="text-xs text-zinc-500">
          {{ status.caption }}
        </p>
      </div>
      <button
        v-if="removable"
        type="button"
        class="rounded-md p-1.5 text-zinc-400 transition-colors hover:bg-zinc-100 hover:text-red-600"
        :aria-label="`Remove ${entry.filename}`"
        @click="emit('remove')"
      >
        <Trash2 class="h-4 w-4" />
      </button>
    </header>

    <div
      v-if="hasDetails"
      class="space-y-3 border-t border-zinc-100 px-4 py-3"
    >
      <VerifyPreview
        v-if="entry.report"
        :report="entry.report"
      />

      <div
        v-if="entry.verifyFailure"
        class="flex items-start gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700"
      >
        <CircleX class="mt-0.5 h-4 w-4 shrink-0" />
        <span>Verification request failed: {{ entry.verifyFailure }}</span>
      </div>

      <div
        v-if="entry.importFailure"
        class="flex items-start gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700"
      >
        <CircleX class="mt-0.5 h-4 w-4 shrink-0" />
        <span>Import failed: {{ entry.importFailure }}</span>
      </div>

      <div
        v-if="entry.result"
        class="rounded-lg border border-teal-200 bg-teal-50 px-3 py-2 text-sm text-teal-900"
      >
        <p class="flex items-start gap-2">
          <CircleCheck class="mt-0.5 h-4 w-4 shrink-0 text-teal-600" />
          <span>
            {{ entry.result.replaced ? 'Replaced' : 'Created' }}
            library
            <code class="rounded bg-teal-100 px-1 py-0.5 font-mono text-xs">
              {{ entry.result.library_id }}
            </code>
            with {{ pluralize(entry.result.section_count, 'section') }}.
          </span>
        </p>
        <p
          v-for="warning in entry.result.warnings"
          :key="warning"
          class="mt-1.5 flex items-start gap-2 text-amber-700"
        >
          <TriangleAlert class="mt-0.5 h-4 w-4 shrink-0" />
          {{ warning }}
        </p>
      </div>
    </div>
  </article>
</template>
