<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { isNavigationFailure, NavigationFailureType, useRoute, useRouter } from 'vue-router'
import type { LocationQueryRaw } from 'vue-router'
import { Loader2, PackageOpen, Plus, SearchX, SlidersHorizontal } from 'lucide-vue-next'
import type { Library, LibraryActiveFilter, LibraryInput, LibrarySort } from '@/api/types'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import LibraryForm from '@/components/LibraryForm.vue'
import LibraryRow from '@/components/LibraryRow.vue'
import LibraryToolbar from '@/components/LibraryToolbar.vue'
import UiBanner from '@/components/ui/UiBanner.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmptyState from '@/components/ui/UiEmptyState.vue'
import UiPagination from '@/components/ui/UiPagination.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import { useHotkeys } from '@/composables/useHotkeys'
import { useLibraries } from '@/composables/useLibraries'
import { readQueryValue, useQuerySync } from '@/composables/useQuerySync'
import { useToast } from '@/composables/useToast'
import { consumeCreateLibrary, useUiIntent } from '@/composables/useUiIntent'
import { slugify } from '@/utils/slug'

type DropPosition = 'above' | 'below'

const route = useRoute()
const router = useRouter()

const {
  libraries,
  total,
  q,
  active,
  tag,
  sort,
  page,
  perPage,
  tags,
  totalPages,
  tagError,
  canReorder,
  loading,
  error,
  refresh,
  goToPage,
  clearFilters,
  hydrateFilters,
  loadTags,
  create,
  update,
  remove,
  toggleActive,
  reorder,
  exportMarkdown,
} = useLibraries()

// The listing state mirrors the URL query so filters, sort, and pagination
// survive reloads and back/forward navigation. The URL is the hydration
// source: the whole param set lands inside one suppressed pass, so exactly
// one merged fetch carries it (page included) and the debounced q timer is
// never armed — hydration is a restore, not typing. The per-param watchers
// keep mirroring user-facing URL writes (typing, toolbar controls) exactly
// as before; because hydration already synced equal values, their first run
// is a no-op.
const sync = useQuerySync(route, router, ['q', 'active', 'tag', 'sort', 'page'])
const urlQ = sync.bind('q')
const urlActive = sync.bind('active')
const urlTag = sync.bind('tag')
const urlSort = sync.bind('sort')
const urlPage = sync.bind('page')

hydrateFilters({
  q: readQueryValue(route, 'q'),
  active: readQueryValue(route, 'active') || 'active',
  tag: readQueryValue(route, 'tag'),
  sort: readQueryValue(route, 'sort') || 'manual',
  page: Number(readQueryValue(route, 'page')) || 1,
})

watch(urlQ, (value) => {
  q.value = value
}, { immediate: true })
watch(urlActive, (value) => {
  active.value = (value as LibraryActiveFilter) || 'active'
}, { immediate: true })
watch(urlTag, (value) => {
  tag.value = value
}, { immediate: true })
watch(urlSort, (value) => {
  sort.value = (value as LibrarySort) || 'manual'
}, { immediate: true })

// Controls that have server-side defaults must present those defaults even
// when the URL omits them; saving the default value removes the URL param so
// clear-filtered URLs stay clean.
const activeModel = computed<LibraryActiveFilter>({
  get: () => (urlActive.value as LibraryActiveFilter) || 'active',
  set: (value) => {
    urlActive.value = value === 'active' ? '' : value
  },
})

const sortModel = computed<LibrarySort>({
  get: () => (urlSort.value as LibrarySort) || 'manual',
  set: (value) => {
    urlSort.value = value === 'manual' ? '' : value
  },
})
watch(urlPage, (value) => {
  page.value = Number(value) || 1
}, { immediate: true })

// Default values collapse into an absent param so a clean URL equals defaults.
// Writing all managed keys in ONE replace matters: clearFilters resets every
// filter in a single tick, and per-key writers would each replace from the
// stale route query, letting the last write resurrect the earlier ones. The
// immediate run happens after hydration, so URL values that hydrate into
// different state (a non-numeric page, say) converge back to state on mount.
watch([q, active, tag, sort, page], () => {
  const managed: Array<[string, string]> = [
    ['q', q.value],
    ['active', active.value === 'active' ? '' : active.value],
    ['tag', tag.value],
    ['sort', sort.value === 'manual' ? '' : sort.value],
    ['page', page.value > 1 ? String(page.value) : ''],
  ]
  const unchanged = managed.every(([key, value]) => readQueryValue(route, key) === value)
  if (unchanged) {
    return
  }
  const next: LocationQueryRaw = { ...route.query }
  for (const [key, value] of managed) {
    if (value === '') {
      delete next[key]
    } else {
      next[key] = value
    }
  }
  router.replace({ query: next }).catch((cause: unknown) => {
    // Replacing an identical query is a rejected duplicate navigation; any
    // other failure means the URL drifted and must not vanish silently.
    if (isNavigationFailure(cause, NavigationFailureType.duplicated)) {
      return
    }
    console.warn('Failed to sync listing filters into the URL query', cause)
  })
}, { immediate: true })

// UiPagination writes the model directly; routing through goToPage keeps the
// clamp-and-refetch semantics instead of only mutating the page number.
const pageModel = computed<number>({
  get: () => page.value,
  set: (target) => goToPage(target),
})

const toolbarSection = ref<InstanceType<typeof LibraryToolbar> | null>(null)

function focusSearch(event: KeyboardEvent): void {
  event.preventDefault()
  toolbarSection.value?.focusSearch()
}

useHotkeys([
  { combo: '/', handler: focusSearch },
  { combo: 'n', handler: () => openCreate() },
])

// The search page owns the playground; the row action deep-links there with
// the library preselected (the input autofocuses on arrival).
function searchInLibrary(library: Library): void {
  void router.push({ path: '/search', query: { library: library.id } })
}

const toast = useToast()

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

const reorderActive = computed(() => canReorder.value && !reorderBusy.value)

const reorderHint = computed(() =>
  canReorder.value
    ? null
    : 'Drag reorder is available with Manual order, no filters, and the first page.',
)

const countLabel = computed(() => {
  const noun = total.value === 1 ? 'library' : 'libraries'
  return `${total.value} ${noun}`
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

const paginationLabel = computed(() => {
  const start = (page.value - 1) * perPage.value + 1
  const end = start + libraries.value.length - 1
  const noun = total.value === 1 ? 'library' : 'libraries'
  return `Page ${page.value} of ${totalPages.value} — ${total.value} ${noun} (showing ${start}\u2013${end})`
})

// Only filters can erase every row server-side; a different sort or page size
// still lists all libraries, so it does not count as a filter for empty state.
const hasFilters = computed(
  () => q.value.trim() !== '' || tag.value !== '' || active.value !== 'active',
)

onMounted(() => {
  // The listing itself was hydrated (and fetched) from the URL in setup; the
  // tag index is fetched once per mount.
  void loadTags()
})

// The command palette's "New library" intent may arrive before mount (after a
// navigation) or later while this view is already open; either way it opens the
// create dialog once.
const pendingIntent = useUiIntent()

watch(pendingIntent, (intent) => {
  if (intent === 'create-library') {
    openCreate()
    consumeCreateLibrary()
  }
}, { immediate: true })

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
  const isCreate = target === null
  const result = isCreate
    ? await create(input)
    : await update(target.id, input)
  if (result !== undefined) {
    toast.success(isCreate ? 'Library created' : 'Library updated')
    closeForm()
  } else {
    toast.error(error.value ?? 'The library could not be saved')
  }
}

async function confirmDelete(): Promise<void> {
  const target = pendingDelete.value
  pendingDelete.value = null
  if (target === null) {
    return
  }
  const removed = await remove(target.id)
  if (removed) {
    toast.success('Library deleted')
  } else {
    toast.error(error.value ?? 'The library could not be deleted')
  }
}

function cancelDelete(): void {
  pendingDelete.value = null
}

async function onToggle(library: Library): Promise<void> {
  await toggleActive(library.id, !library.is_active)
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
  const visible = libraries.value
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
  <div class="mx-auto flex w-full max-w-6xl flex-col gap-4 px-8 py-6">
    <header class="flex items-center justify-between gap-3">
      <div class="flex min-w-0 items-baseline gap-3">
        <h1 class="text-lg font-semibold text-fg">
          Libraries
        </h1>
        <span class="flex items-center gap-1.5 text-[13px] text-muted">
          <Loader2
            v-if="loading"
            class="size-3.5 animate-spin text-accent-text"
            aria-hidden="true"
          />
          {{ countLabel }}
        </span>
      </div>
    </header>

    <LibraryToolbar
      ref="toolbarSection"
      v-model:q="urlQ"
      v-model:active="activeModel"
      v-model:tag="urlTag"
      v-model:sort="sortModel"
      v-model:per-page="perPage"
      :tags="tags"
      @create="openCreate"
    />

    <UiBanner
      v-if="tagError !== null"
      tone="info"
      :dismissible="false"
    >
      <div class="flex items-center gap-2">
        <span class="min-w-0 flex-1">Tag list unavailable</span>
        <UiButton
          variant="outline"
          size="sm"
          aria-label="Retry tag index"
          @click="loadTags()"
        >
          Retry
        </UiButton>
      </div>
    </UiBanner>

    <UiBanner
      v-if="listError !== null"
      tone="danger"
      :dismissible="false"
    >
      <div class="flex items-center gap-2">
        <span class="min-w-0 flex-1 break-words">{{ listError }}</span>
        <UiButton
          variant="outline"
          size="sm"
          aria-label="Retry listing"
          @click="refresh()"
        >
          Retry
        </UiButton>
      </div>
    </UiBanner>

    <ul
      v-if="libraries.length > 0"
      class="divide-y divide-border overflow-hidden rounded-lg border border-border bg-surface"
    >
      <LibraryRow
        v-for="library in libraries"
        :key="library.id"
        :library="library"
        :dragging="draggingId === library.id"
        :drop-indicator="indicatorFor(library.id)"
        :can-drag="reorderActive"
        :exporting="exportedId === library.id"
        @toggle="onToggle(library)"
        @edit="openEdit(library)"
        @remove="requestDelete(library)"
        @export="onExport(library)"
        @search="searchInLibrary(library)"
        @drag-start="onRowDragStart(library)"
        @drag-end="onRowDragEnd"
        @drag-over="(position) => onRowDragOver(library, position)"
        @drop="(position) => onRowDrop(library, position)"
      />
    </ul>

    <div
      v-else-if="loading"
      class="overflow-hidden rounded-lg border border-border bg-surface p-3"
      aria-hidden="true"
    >
      <div class="flex flex-col gap-3">
        <UiSkeleton
          v-for="n in 6"
          :key="n"
          class="h-12"
          :class="n % 2 === 0 ? 'w-5/6' : 'w-full'"
        />
      </div>
    </div>

    <div
      v-else-if="hasFilters"
      class="rounded-lg border border-border bg-surface"
    >
      <UiEmptyState
        :icon="SearchX"
        title="No libraries match"
        description="Try different filters, or clear them all."
      >
        <template #action>
          <UiButton
            variant="outline"
            size="sm"
            @click="clearFilters"
          >
            Clear filters
          </UiButton>
        </template>
      </UiEmptyState>
    </div>

    <div
      v-else
      class="rounded-lg border border-border bg-surface"
    >
      <UiEmptyState
        :icon="PackageOpen"
        title="No libraries yet"
        description="Create your first library to manage its documentation sections, then query it from here or hand it to MCP agents."
      >
        <template #action>
          <UiButton
            variant="primary"
            @click="openCreate"
          >
            <Plus
              class="size-4"
              aria-hidden="true"
            />
            New Library
          </UiButton>
        </template>
      </UiEmptyState>
    </div>

    <div
      v-if="totalPages > 1 && libraries.length > 0"
      class="flex flex-wrap items-center justify-between gap-2"
    >
      <p class="text-[12px] text-muted tabular-nums">
        {{ paginationLabel }}
      </p>
      <UiPagination
        v-model="pageModel"
        :total-pages="totalPages"
        aria-label="Pagination"
      />
    </div>

    <div
      v-if="reorderHint !== null && libraries.length > 0 && !loading"
      class="flex items-center gap-1.5 px-1 text-[12px] text-faint"
    >
      <SlidersHorizontal
        class="size-3.5 shrink-0"
        aria-hidden="true"
      />
      {{ reorderHint }}
    </div>

    <LibraryForm
      v-if="formOpen"
      :key="formTarget?.id ?? 'create'"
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
