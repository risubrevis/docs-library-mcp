<script setup lang="ts">
import { computed } from 'vue'
import type { Component } from 'vue'
import {
  CircleCheck,
  CircleX,
  FileText,
  LoaderCircle,
  RotateCw,
  Trash2,
  TriangleAlert,
} from 'lucide-vue-next'
import UiBanner from '@/components/ui/UiBanner.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiIconButton from '@/components/ui/UiIconButton.vue'
import {
  isTransient,
  pluralize,
  type ImportEntry,
  type ImportEntryStatus,
} from '@/composables/useImport'
import VerifyPreview from './VerifyPreview.vue'

const props = defineProps<{
  entry: ImportEntry
  busy?: boolean
}>()

const emit = defineEmits<{
  remove: []
  reverify: [id: number]
}>()

const STATUS_META: Record<
  ImportEntryStatus,
  { icon: Component; caption: string; iconClass: string }
> = {
  pending: { icon: FileText, caption: 'Pending verification', iconClass: 'text-faint' },
  verifying: {
    icon: LoaderCircle,
    caption: 'Checking the document',
    iconClass: 'animate-spin text-muted',
  },
  ready: {
    icon: CircleCheck,
    caption: 'Verified and ready to import',
    iconClass: 'text-accent',
  },
  invalid: { icon: CircleX, caption: 'Verification failed', iconClass: 'text-danger' },
  importing: {
    icon: LoaderCircle,
    caption: 'Importing',
    iconClass: 'animate-spin text-muted',
  },
  imported: { icon: CircleCheck, caption: 'Imported', iconClass: 'text-accent' },
  failed: { icon: CircleX, caption: 'Import failed', iconClass: 'text-danger' },
}

const status = computed(() => STATUS_META[props.entry.status])

const removable = computed(() => !isTransient(props.entry.status))

// Manual retry affordance: the verification request failed, the report has
// errors, or the import itself failed — re-running the dry-run settles the
// entry back into verified readiness. Locked while the session is busy.
const reVerifiable = computed(
  () =>
    props.entry.verifyFailure !== null ||
    props.entry.status === 'invalid' ||
    props.entry.status === 'failed',
)

const showActions = computed(() => reVerifiable.value || removable.value)
</script>

<template>
  <article class="flex flex-col gap-3 rounded-lg border border-border bg-surface p-4">
    <header class="flex items-center gap-3">
      <component
        :is="status.icon"
        class="size-5 shrink-0"
        :class="status.iconClass"
      />
      <div class="min-w-0 flex-1">
        <p class="truncate text-[13px] font-medium text-fg">
          {{ entry.filename }}
        </p>
        <p class="text-[11px] text-muted">
          {{ status.caption }}
        </p>
      </div>
      <div
        v-if="showActions"
        class="flex shrink-0 items-center gap-1"
      >
        <UiButton
          v-if="reVerifiable"
          variant="ghost"
          size="sm"
          :disabled="busy"
          @click="emit('reverify', entry.id)"
        >
          <RotateCw class="size-3.5" />
          Re-verify
        </UiButton>
        <UiIconButton
          v-if="removable"
          label="Remove"
          variant="ghost"
          size="sm"
          @click="emit('remove')"
        >
          <Trash2 class="size-4" />
        </UiIconButton>
      </div>
    </header>

    <VerifyPreview
      v-if="entry.report"
      :report="entry.report"
    />

    <UiBanner
      v-if="entry.verifyFailure"
      tone="warning"
    >
      Verification request failed: {{ entry.verifyFailure }}
    </UiBanner>

    <UiBanner
      v-if="entry.importFailure"
      tone="danger"
    >
      Import failed: {{ entry.importFailure }}
    </UiBanner>

    <div
      v-if="entry.result"
      class="rounded-md bg-accent-soft p-3 text-[12px] text-accent-text"
    >
      <p class="flex items-start gap-2">
        <CircleCheck class="mt-0.5 size-4 shrink-0" />
        <span>
          {{ entry.result.replaced ? 'Replaced' : 'Created' }}
          library
          <code class="font-mono">
            {{ entry.result.library_id }}
          </code>
          with {{ pluralize(entry.result.section_count, 'section') }}.
        </span>
      </p>
      <p
        v-for="warning in entry.result.warnings"
        :key="warning"
        class="mt-1.5 flex items-start gap-2 text-warn-text"
      >
        <TriangleAlert class="mt-0.5 size-4 shrink-0" />
        {{ warning }}
      </p>
    </div>
  </article>
</template>
