<script setup lang="ts">
import { computed } from 'vue'
import { CircleX, FolderTree, Library, TriangleAlert } from 'lucide-vue-next'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiBanner from '@/components/ui/UiBanner.vue'
import type { VerifyResponse } from '@/api/types'
import { buildOutlineTree } from '@/composables/useImport'

const props = defineProps<{
  report: VerifyResponse
}>()

const outline = computed(() => buildOutlineTree(props.report.sections))

const stats = computed(() => [
  { label: 'Sections', value: String(props.report.stats.section_count) },
  { label: 'Avg chunk size', value: `${props.report.stats.avg_chunk_size} tok` },
  { label: 'Max chunk size', value: `${props.report.stats.max_chunk_size} tok` },
  { label: 'Max nesting depth', value: String(props.report.stats.max_nesting_depth) },
])
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex flex-wrap items-center gap-2">
      <Library class="size-4 shrink-0 text-accent" />
      <span class="text-sm font-semibold text-fg">{{ report.library.name }}</span>
      <span
        v-if="report.library.version"
        class="rounded bg-surface-2 px-1.5 py-0.5 font-mono text-[11px] text-muted"
      >
        v{{ report.library.version }}
      </span>
      <span class="rounded bg-surface-2 px-1.5 py-0.5 font-mono text-[11px] text-muted">
        {{ report.library.id }}
      </span>
      <UiBadge
        v-for="tag in report.library.tags"
        :key="tag"
        tone="accent"
      >
        {{ tag }}
      </UiBadge>
    </div>

    <p
      v-if="report.library.description"
      class="text-sm text-muted"
    >
      {{ report.library.description }}
    </p>

    <UiBanner
      v-if="report.errors.length > 0"
      tone="danger"
    >
      <template #title>
        Errors
      </template>
      <ul class="flex flex-col gap-1">
        <li
          v-for="message in report.errors"
          :key="message"
          class="flex items-start gap-1.5"
        >
          <CircleX class="mt-0.5 size-3.5 shrink-0" />
          {{ message }}
        </li>
      </ul>
    </UiBanner>

    <UiBanner
      v-if="report.warnings.length > 0"
      tone="warning"
    >
      <template #title>
        Warnings
      </template>
      <ul class="flex flex-col gap-1">
        <li
          v-for="warning in report.warnings"
          :key="warning"
          class="flex items-start gap-1.5"
        >
          <TriangleAlert class="mt-0.5 size-3.5 shrink-0" />
          {{ warning }}
        </li>
      </ul>
    </UiBanner>

    <div class="overflow-hidden rounded-lg border border-border">
      <div class="flex items-center gap-1.5 border-b border-border bg-surface-2 px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-muted">
        <FolderTree class="size-3.5" />
        Prospective sections ({{ report.stats.section_count }})
      </div>
      <p
        v-if="outline.length === 0"
        class="px-3 py-3 text-sm text-faint"
      >
        The document has no sections.
      </p>
      <ul
        v-else
        class="divide-y divide-border"
      >
        <li
          v-for="node in outline"
          :key="node.section.sort_order"
          class="flex items-baseline gap-2 py-1.5 pr-3 text-sm"
          :style="{ paddingLeft: `${8 + node.depth * 18}px` }"
        >
          <span class="truncate font-medium text-fg">{{ node.section.title }}</span>
          <span class="hidden min-w-0 truncate text-[11px] text-faint md:inline">
            {{ node.section.breadcrumb }}
          </span>
          <span class="ml-auto shrink-0 font-mono text-[11px] tabular-nums text-faint">
            ~{{ node.section.token_estimate }} tok
          </span>
        </li>
      </ul>
    </div>

    <dl class="grid grid-cols-2 gap-2 sm:grid-cols-4">
      <div
        v-for="stat in stats"
        :key="stat.label"
        class="rounded-lg border border-border bg-surface-2 px-3 py-2"
      >
        <dt class="text-[11px] font-medium uppercase tracking-wide text-muted">
          {{ stat.label }}
        </dt>
        <dd class="mt-0.5 font-mono text-[12px] font-semibold tabular-nums text-fg">
          {{ stat.value }}
        </dd>
      </div>
    </dl>
  </div>
</template>
