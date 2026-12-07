<script setup lang="ts">
import { computed } from 'vue'
import { CircleX, FolderTree, Library, TriangleAlert } from 'lucide-vue-next'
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
  <div class="space-y-3">
    <div class="flex flex-wrap items-center gap-2">
      <Library class="h-4 w-4 shrink-0 text-teal-600" />
      <span class="text-sm font-semibold text-zinc-900">{{ report.library.name }}</span>
      <span
        v-if="report.library.version"
        class="rounded bg-zinc-100 px-1.5 py-0.5 font-mono text-[11px] text-zinc-600"
      >
        v{{ report.library.version }}
      </span>
      <span class="rounded bg-zinc-100 px-1.5 py-0.5 font-mono text-[11px] text-zinc-500">
        {{ report.library.id }}
      </span>
      <span
        v-for="tag in report.library.tags"
        :key="tag"
        class="rounded-full bg-teal-50 px-2 py-0.5 text-[11px] font-medium text-teal-700"
      >
        {{ tag }}
      </span>
    </div>

    <p
      v-if="report.library.description"
      class="text-sm text-zinc-500"
    >
      {{ report.library.description }}
    </p>

    <div
      v-if="report.errors.length > 0"
      class="space-y-1 rounded-lg border border-red-200 bg-red-50 px-3 py-2"
    >
      <p class="text-[11px] font-semibold uppercase tracking-wide text-red-700">
        Errors
      </p>
      <p
        v-for="message in report.errors"
        :key="message"
        class="flex items-start gap-1.5 text-sm text-red-700"
      >
        <CircleX class="mt-0.5 h-3.5 w-3.5 shrink-0" />
        {{ message }}
      </p>
    </div>

    <div
      v-if="report.warnings.length > 0"
      class="space-y-1 rounded-lg border border-amber-200 bg-amber-50 px-3 py-2"
    >
      <p class="text-[11px] font-semibold uppercase tracking-wide text-amber-700">
        Warnings
      </p>
      <p
        v-for="warning in report.warnings"
        :key="warning"
        class="flex items-start gap-1.5 text-sm text-amber-800"
      >
        <TriangleAlert class="mt-0.5 h-3.5 w-3.5 shrink-0" />
        {{ warning }}
      </p>
    </div>

    <div class="overflow-hidden rounded-lg border border-zinc-200">
      <div class="flex items-center gap-1.5 border-b border-zinc-100 bg-zinc-50 px-3 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-zinc-500">
        <FolderTree class="h-3.5 w-3.5" />
        Prospective sections ({{ report.stats.section_count }})
      </div>
      <p
        v-if="outline.length === 0"
        class="px-3 py-3 text-sm text-zinc-400"
      >
        The document has no sections.
      </p>
      <ul
        v-else
        class="divide-y divide-zinc-100"
      >
        <li
          v-for="node in outline"
          :key="node.section.sort_order"
          class="flex items-baseline gap-2 py-1.5 pr-3 text-sm"
          :style="{ paddingLeft: `${8 + node.depth * 18}px` }"
        >
          <span class="truncate font-medium text-zinc-800">{{ node.section.title }}</span>
          <span class="hidden min-w-0 truncate text-[11px] text-zinc-400 md:inline">
            {{ node.section.breadcrumb }}
          </span>
          <span class="ml-auto shrink-0 font-mono text-[11px] tabular-nums text-zinc-400">
            ~{{ node.section.token_estimate }} tok
          </span>
        </li>
      </ul>
    </div>

    <dl class="grid grid-cols-2 gap-2 sm:grid-cols-4">
      <div
        v-for="stat in stats"
        :key="stat.label"
        class="rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-2"
      >
        <dt class="text-[11px] font-medium uppercase tracking-wide text-zinc-500">
          {{ stat.label }}
        </dt>
        <dd class="mt-0.5 font-mono text-sm font-semibold tabular-nums text-zinc-800">
          {{ stat.value }}
        </dd>
      </div>
    </dl>
  </div>
</template>
