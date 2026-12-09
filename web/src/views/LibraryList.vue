<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Library as LibraryIcon, Loader2, Plus, Search, SearchX, TriangleAlert } from 'lucide-vue-next'
import type { Library, LibraryInput } from '@/api/types'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import LibraryForm from '@/components/LibraryForm.vue'
import LibraryRow from '@/components/LibraryRow.vue'
import { useLibraries } from '@/composables/useLibraries'
import { slugify } from '@/utils/slug'

type DropPosition = 'above' | 'below'

const {
  libraries,
  filteredLibraries,
  showAll,
  filter,
  loading,
  error,
  refresh,
  create,
  update,
  remove,
  toggleActive,
  reorder,
  exportMarkdown,
} = useLibraries()

const formOpen = ref(false)
const formTarget = ref<Library | null>(null)
// The dialog visibility and the pending target are separate refs on purpose:
// ConfirmDialog clears its model before emitting `confirm`, so a target
// merged into the model would be gone before confirmDelete reads it.
const pendingDelete = ref<Library | null>(null)
const confirmOpen = ref(false)
const exportedId = ref<string | null>(null)
const draggingId = ref<string | null>(null)
const dropTargetId = ref<string | null>(null)
const dropPosition = ref<DropPosition | null>(null)
const reorderBusy = ref(false)

const filtering = computed(() => filter.value.trim() !== '')

const countLabel = computed(() => {
  const shown = filteredLibraries.value.length
  const total = libraries.value.length
  const noun = total === 1 ? 'library' : 'libraries'
  return filtering.value ? `${shown} of ${total} ${noun}` : `${total} ${noun}`
})

const listError = computed(() => (formOpen.value ? null : error.value))
const formError = computed(() => (formOpen.value ? error.value : null))

const deleteMessage = computed(() => {
  const target = pendingDelete.value
  if (target === null) {
    return ''
  }
  const noun = target.section_count === 1 ? 'section' : 'sections'
  return `Delete "${target.name}" and its ${target.section_count} ${noun}? This cannot be undone.`
})

onMounted(() => {
  void refresh()
})

function openCreate(): void {
  formTarget.value = null
  formOpen.value = true
}

function requestDelete(library: Library): void {
  pendingDelete.value = library
  confirmOpen.value = true
}

function openEdit(library: Library): void {
  formTarget.value = library
  formOpen.value = true
}

function closeForm(): void {
  formOpen.value = false
}

async function onFormSubmit(input: LibraryInput): Promise<void> {
  const target = formTarget.value
  const result = target === null
    ? await create(input)
    : await update(target.id, input)
  if (result !== undefined) {
    closeForm()
  }
}

async function confirmDelete(): Promise<void> {
  const target = pendingDelete.value
  pendingDelete.value = null
  if (target !== null) {
    await remove(target.id)
  }
}

function cancelDelete(): void {
  pendingDelete.value = null
}

async function onToggle(library: Library): Promise<void> {
  const ok = await toggleActive(library.id, !library.is_active)
  if (ok && !showAll.value) {
    // The active view hides freshly deactivated libraries on the server.
    await refresh()
  }
}

function downloadMarkdown(library: Library, markdown: string): void {
  const blob = new Blob([markdown], { type: 'text/markdown' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = exportFilename(library)
  anchor.click()
  URL.revokeObjectURL(url)
}

function exportFilename(library: Library): string {
  const stem = slugify(library.name) || slugify(library.id) || 'library'
  return `${stem}.md`
}

async function onExport(library: Library): Promise<void> {
  exportedId.value = library.id
  try {
    const markdown = await exportMarkdown(library.id)
    if (markdown !== undefined) {
      downloadMarkdown(library, markdown)
    }
  } finally {
    exportedId.value = null
  }
}

function onRowDragStart(library: Library): void {
  draggingId.value = library.id
}

function onRowDragEnd(): void {
  draggingId.value = null
  dropTargetId.value = null
  dropPosition.value = null
}

function onRowDragOver(library: Library, position: DropPosition): void {
  if (reorderBusy.value || library.id === draggingId.value) {
    dropTargetId.value = null
    dropPosition.value = null
    return
  }
  dropTargetId.value = library.id
  dropPosition.value = position
}

async function onRowDrop(library: Library, position: DropPosition): Promise<void> {
  const sourceId = draggingId.value
  onRowDragEnd()
  if (sourceId === null || sourceId === library.id || reorderBusy.value) {
    return
  }
  const anchorId = position === 'above'
    ? library.id
    : nextVisibleId(library.id)
  reorderBusy.value = true
  try {
    await reorder(sourceId, anchorId)
  } finally {
    reorderBusy.value = false
  }
}

function nextVisibleId(id: string): string | null {
  const visible = filteredLibraries.value
  const index = visible.findIndex((library) => library.id === id)
  if (index < 0) {
    return null
  }
  const next = visible[index + 1]
  return next === undefined ? null : next.id
}

function indicatorFor(id: string): DropPosition | null {
  return dropTargetId.value === id ? dropPosition.value : null
}
</script>

<template>
  <div class="flex flex-col gap-3">
    <div class="flex items-center gap-3">
      <div class="relative min-w-0 flex-1">
        <Search class="absolute left-2.5 top-1/2 h-4 w-4 -translate-y-1/2 text-zinc-400" />
        <input
          v-model="filter"
          type="search"
          placeholder="Search by id, name, description, or tag"
          class="w-full rounded-md border border-zinc-300 bg-white py-1.5 pl-8 pr-3 text-sm text-zinc-900 transition-colors placeholder:text-zinc-400 focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
        >
      </div>
      <div class="flex shrink-0 rounded-md border border-zinc-300 bg-white p-0.5">
        <button
          type="button"
          class="rounded px-2.5 py-1 text-xs font-medium transition-colors"
          :class="showAll ? 'text-zinc-600 hover:text-zinc-900' : 'bg-teal-600 text-white'"
          @click="showAll = false"
        >
          Active
        </button>
        <button
          type="button"
          class="rounded px-2.5 py-1 text-xs font-medium transition-colors"
          :class="showAll ? 'bg-teal-600 text-white' : 'text-zinc-600 hover:text-zinc-900'"
          @click="showAll = true"
        >
          All
        </button>
      </div>
      <button
        type="button"
        class="flex shrink-0 items-center gap-1.5 rounded-md bg-teal-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-teal-700"
        @click="openCreate"
      >
        <Plus class="h-4 w-4" />
        New Library
      </button>
    </div>
    <div class="flex items-center gap-2 px-1 text-xs text-zinc-400">
      <span>{{ countLabel }}</span>
      <Loader2
        v-if="loading"
        class="h-3 w-3 animate-spin text-teal-600"
      />
    </div>
    <div
      v-if="listError !== null"
      class="flex items-center gap-2.5 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700"
    >
      <TriangleAlert class="h-4 w-4 shrink-0" />
      <span class="min-w-0 flex-1">{{ listError }}</span>
      <button
        type="button"
        class="shrink-0 rounded-md border border-red-200 bg-white px-2.5 py-1 text-xs font-medium text-red-700 transition-colors hover:bg-red-100"
        @click="refresh()"
      >
        Retry
      </button>
    </div>
    <ul
      v-if="filteredLibraries.length > 0"
      class="overflow-hidden rounded-lg border border-zinc-200 bg-white"
    >
      <LibraryRow
        v-for="library in filteredLibraries"
        :key="library.id"
        :library="library"
        :dragging="draggingId === library.id"
        :drop-indicator="indicatorFor(library.id)"
        :can-drag="!reorderBusy"
        :exporting="exportedId === library.id"
        @toggle="onToggle(library)"
        @edit="openEdit(library)"
        @remove="requestDelete(library)"
        @export="onExport(library)"
        @drag-start="onRowDragStart(library)"
        @drag-end="onRowDragEnd"
        @drag-over="(position) => onRowDragOver(library, position)"
        @drop="(position) => onRowDrop(library, position)"
      />
    </ul>
    <div
      v-else-if="loading"
      class="space-y-2"
    >
      <div
        v-for="n in 5"
        :key="n"
        class="h-10 animate-pulse rounded-md bg-zinc-200/70"
      />
    </div>
    <div
      v-else-if="filtering"
      class="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-zinc-300 bg-white p-16 text-center"
    >
      <SearchX class="h-10 w-10 text-zinc-300" />
      <h1 class="text-lg font-semibold">
        No libraries match
      </h1>
      <p class="text-sm text-zinc-500">
        Try a different search term.
      </p>
      <button
        type="button"
        class="rounded-md border border-zinc-300 px-3 py-1.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50"
        @click="filter = ''"
      >
        Clear search
      </button>
    </div>
    <div
      v-else
      class="flex flex-col items-center justify-center gap-3 rounded-xl border border-dashed border-zinc-300 bg-white p-16 text-center"
    >
      <LibraryIcon class="h-10 w-10 text-zinc-300" />
      <h1 class="text-lg font-semibold">
        No libraries yet
      </h1>
      <p class="text-sm text-zinc-500">
        Create your first library to manage its documentation sections.
      </p>
      <button
        type="button"
        class="flex items-center gap-1.5 rounded-md bg-teal-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-teal-700"
        @click="openCreate"
      >
        <Plus class="h-4 w-4" />
        New Library
      </button>
    </div>
    <LibraryForm
      v-if="formOpen"
      :library="formTarget"
      :error="formError"
      :submitting="loading"
      @submit="onFormSubmit"
      @cancel="closeForm"
    />
    <ConfirmDialog
      v-model="confirmOpen"
      danger
      title="Delete library"
      :message="deleteMessage"
      confirm-label="Delete"
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    />
  </div>
</template>
