<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  Check,
  Eye,
  EyeOff,
  ListTree,
  Loader2,
  MousePointerClick,
  Plus,
  Trash2,
  TriangleAlert,
  X,
} from 'lucide-vue-next'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import MarkdownEditor from '@/components/MarkdownEditor.vue'
import SectionTree from '@/components/SectionTree.vue'
import { api } from '@/api/client'
import type { Section, SectionInput } from '@/api/types'
import { useApi } from '@/composables/useApi'
import { useSections } from '@/composables/useSections'
import { findSubtreeIds } from '@/utils/sectionTree'

const route = useRoute()
const libraryId = computed(() => String(route.params.id))

const sectionsStore = useSections(libraryId)
const { sections, sectionTree, loading, error } = sectionsStore

const libraryState = useApi()
const libraryName = ref('')

onMounted(() => {
  void loadLibrary()
  void sectionsStore.refresh()
})

// Resets the selection and reloads the library name when the route switches
// to a different library; the initial load belongs to onMounted.
watch(libraryId, () => {
  selectedId.value = null
  creating.value = false
  void loadLibrary()
})

async function loadLibrary(): Promise<void> {
  const library = await libraryState.execute(() => api.getLibrary(libraryId.value))
  libraryName.value = library?.name ?? libraryId.value
}

const selectedId = ref<number | null>(null)
const selected = computed(
  () => sections.value.find((section) => section.id === selectedId.value) ?? null,
)

const draftTitle = ref('')
const draftContent = ref('')

watch(selectedId, resetDraft)

function resetDraft(): void {
  draftTitle.value = selected.value?.title ?? ''
  draftContent.value = selected.value?.content ?? ''
}

const editDirty = computed(() => {
  const current = selected.value
  if (current === null) {
    return false
  }
  return draftTitle.value !== current.title || draftContent.value !== current.content
})

// Drop the selection when it disappears from the list (deleted elsewhere).
watch(sections, (list) => {
  if (
    selectedId.value !== null &&
    !list.some((section) => section.id === selectedId.value)
  ) {
    selectedId.value = null
  }
})

function selectSection(section: Section): void {
  creating.value = false
  selectedId.value = section.id
}

function toggleActive(section: Section): void {
  void sectionsStore.toggleActive(section.id, !section.is_active)
}

function moveUp(section: Section): void {
  void sectionsStore.move(section.id, 'up')
}

function moveDown(section: Section): void {
  void sectionsStore.move(section.id, 'down')
}

function reparent(sectionId: number, parentId: number | null): void {
  void sectionsStore.reparent(sectionId, parentId)
}

async function saveEdit(): Promise<void> {
  const current = selected.value
  if (current === null || draftTitle.value.trim() === '') {
    return
  }
  const updated = await sectionsStore.update(current.id, {
    title: draftTitle.value.trim(),
    content: draftContent.value,
  })
  if (updated !== undefined) {
    // Renames rewrite descendant breadcrumbs server-side; refresh to show them.
    await sectionsStore.refresh()
  }
}

const creating = ref(false)
const createTitle = ref('')
const createParentId = ref<number | null>(null)
const createHeadingLevel = ref(1)
const createContent = ref('')

watch(createParentId, syncCreateHeadingLevel)

function openCreate(): void {
  createTitle.value = ''
  createContent.value = ''
  createParentId.value = selected.value?.id ?? null
  syncCreateHeadingLevel()
  creating.value = true
}

function cancelCreate(): void {
  creating.value = false
}

function syncCreateHeadingLevel(): void {
  const parent = sections.value.find(
    (section) => section.id === createParentId.value,
  )
  // The backend derives a child level from the parent; prefill it and the
  // required top-level level otherwise.
  createHeadingLevel.value =
    parent === undefined ? 1 : Math.min(parent.heading_level + 1, 6)
}

async function submitCreate(): Promise<void> {
  const title = createTitle.value.trim()
  if (title === '') {
    return
  }
  const input: SectionInput = {
    title,
    content: createContent.value,
    parent_id: createParentId.value,
    heading_level: createHeadingLevel.value,
  }
  const created = await sectionsStore.create(input)
  if (created !== undefined) {
    creating.value = false
    selectedId.value = created.id
  }
}

const pendingDelete = ref<Section | null>(null)
const deleteDialogOpen = ref(false)

const deleteMessage = computed(() => {
  const target = pendingDelete.value
  if (target === null) {
    return ''
  }
  const nested = Math.max(findSubtreeIds(sectionTree.value, target.id).size - 1, 0)
  const scope =
    nested > 0 ? ` and its ${nested} nested section${nested === 1 ? '' : 's'}` : ''
  return `This permanently deletes "${target.title}"${scope}. The action cannot be undone.`
})

function requestDelete(section: Section): void {
  pendingDelete.value = section
  deleteDialogOpen.value = true
}

async function confirmDelete(): Promise<void> {
  const target = pendingDelete.value
  if (target === null) {
    return
  }
  const wasSelected = target.id === selectedId.value
  const succeeded = await sectionsStore.remove(target.id)
  pendingDelete.value = null
  if (succeeded && wasSelected) {
    selectedId.value = null
  }
}

function cancelDelete(): void {
  pendingDelete.value = null
}

const bannerError = computed(() => error.value ?? libraryState.error.value)

const paneMode = computed(() => {
  if (creating.value) {
    return 'create'
  }
  if (selected.value !== null) {
    return 'edit'
  }
  return 'empty'
})

const skeletonWidths = ['72%', '48%', '86%', '62%', '40%']

function formatDateTime(iso: string): string {
  const parsed = new Date(iso)
  return Number.isNaN(parsed.getTime()) ? iso : parsed.toLocaleString()
}
</script>

<template>
  <div>
    <header class="mb-4 flex items-center gap-3">
      <div
        class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-teal-50 text-teal-600"
      >
        <ListTree class="h-5 w-5" />
      </div>
      <div class="min-w-0">
        <h1 class="truncate text-lg font-semibold">
          {{ libraryName }}
        </h1>
        <p class="text-xs text-zinc-500">
          Manage the sections served over MCP.
        </p>
      </div>
      <span
        class="ml-2 shrink-0 rounded-full bg-zinc-200 px-2 py-0.5 text-[11px] font-medium text-zinc-600"
      >
        {{ sections.length }} sections
      </span>
      <button
        type="button"
        class="ml-auto flex shrink-0 items-center gap-1.5 rounded-md bg-teal-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-teal-700 disabled:cursor-not-allowed disabled:opacity-60"
        :disabled="loading"
        @click="openCreate"
      >
        <Plus class="h-4 w-4" />
        New Section
      </button>
    </header>

    <div
      v-if="bannerError !== null"
      class="mb-3 flex items-center gap-2 rounded-lg border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700"
    >
      <TriangleAlert class="h-4 w-4 shrink-0" />
      <span class="min-w-0">{{ bannerError }}</span>
    </div>

    <div class="flex flex-col gap-4 lg:flex-row lg:items-start lg:gap-3">
      <aside class="w-full shrink-0 lg:w-80">
        <div class="rounded-xl border border-zinc-200 bg-white">
          <div class="max-h-[26rem] overflow-y-auto p-2">
            <div
              v-if="loading && sections.length === 0"
              class="space-y-2"
            >
              <div
                v-for="(width, index) in skeletonWidths"
                :key="index"
                class="h-7 animate-pulse rounded-md bg-zinc-100"
                :style="{ width }"
              />
            </div>
            <SectionTree
              v-else
              :nodes="sectionTree"
              :selected-id="selectedId"
              @select="selectSection"
              @toggle-active="toggleActive"
              @move-up="moveUp"
              @move-down="moveDown"
              @request-delete="requestDelete"
              @reparent="reparent"
            />
          </div>
        </div>
      </aside>

      <section class="min-w-0 flex-1 rounded-xl border border-zinc-200 bg-white">
        <div
          v-if="paneMode === 'edit' && selected !== null"
          class="flex flex-col"
        >
          <div class="flex items-center gap-2 border-b border-zinc-200 px-4 py-2.5">
            <span
              class="shrink-0 rounded bg-zinc-100 px-1 text-[10px] font-bold leading-5 text-zinc-500"
              :title="`Heading level ${selected.heading_level}`"
            >
              H{{ selected.heading_level }}
            </span>
            <p
              class="min-w-0 flex-1 truncate text-xs text-zinc-500"
              :title="selected.breadcrumb"
            >
              {{ selected.breadcrumb }}
            </p>
            <span class="shrink-0 text-[11px] text-zinc-400">
              ~{{ selected.token_estimate }} tokens
            </span>
            <span class="shrink-0 text-[11px] text-zinc-400">
              Updated {{ formatDateTime(selected.updated_at) }}
            </span>
          </div>
          <div class="flex items-center gap-2 border-b border-zinc-200 px-4 py-2">
            <button
              type="button"
              class="flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-60"
              :class="selected.is_active ? 'text-teal-700 hover:bg-teal-50' : 'text-amber-600 hover:bg-amber-50'"
              :disabled="loading"
              @click="toggleActive(selected)"
            >
              <Eye
                v-if="selected.is_active"
                class="h-3.5 w-3.5"
              />
              <EyeOff
                v-else
                class="h-3.5 w-3.5"
              />
              {{ selected.is_active ? 'Active' : 'Inactive' }}
            </button>
            <button
              type="button"
              class="ml-auto flex items-center gap-1.5 rounded-md px-2 py-1 text-xs font-medium text-red-600 transition-colors hover:bg-red-50 disabled:cursor-not-allowed disabled:opacity-60"
              :disabled="loading"
              @click="requestDelete(selected)"
            >
              <Trash2 class="h-3.5 w-3.5" />
              Delete
            </button>
          </div>
          <div class="space-y-3 p-4">
            <label
              class="block text-[11px] font-semibold uppercase tracking-wide text-zinc-400"
              for="section-title"
            >
              Title
            </label>
            <input
              id="section-title"
              v-model="draftTitle"
              type="text"
              class="w-full rounded-md border border-zinc-200 px-2.5 py-1.5 text-sm text-zinc-900 transition-colors focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
            >
            <label
              class="block text-[11px] font-semibold uppercase tracking-wide text-zinc-400"
              for="section-content"
            >
              Markdown content
            </label>
            <MarkdownEditor
              v-model="draftContent"
              label="Markdown content"
            />
            <div class="flex items-center gap-2">
              <span class="text-[11px] text-zinc-400">
                {{ editDirty ? 'Unsaved changes' : 'All changes saved' }}
              </span>
              <div class="ml-auto flex items-center gap-2">
                <button
                  type="button"
                  class="flex items-center gap-1.5 rounded-md border border-zinc-300 px-3 py-1.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50"
                  @click="resetDraft"
                >
                  <X class="h-4 w-4" />
                  Discard
                </button>
                <button
                  type="button"
                  class="flex items-center gap-1.5 rounded-md bg-teal-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-teal-700 disabled:cursor-not-allowed disabled:opacity-60"
                  :disabled="loading || !editDirty || draftTitle.trim() === ''"
                  @click="saveEdit"
                >
                  <Loader2
                    v-if="loading"
                    class="h-4 w-4 animate-spin"
                  />
                  <Check
                    v-else
                    class="h-4 w-4"
                  />
                  Save
                </button>
              </div>
            </div>
          </div>
        </div>

        <div
          v-else-if="paneMode === 'create'"
          class="flex flex-col"
        >
          <div class="flex items-center gap-2 border-b border-zinc-200 px-4 py-2.5">
            <h2 class="text-sm font-semibold">
              New section
            </h2>
            <button
              type="button"
              class="ml-auto flex h-7 w-7 items-center justify-center rounded text-zinc-400 transition-colors hover:bg-zinc-100 hover:text-zinc-700"
              aria-label="Close"
              @click="cancelCreate"
            >
              <X class="h-4 w-4" />
            </button>
          </div>
          <div class="space-y-3 p-4">
            <div>
              <label
                class="block pb-1 text-[11px] font-semibold uppercase tracking-wide text-zinc-400"
                for="create-title"
              >
                Title
              </label>
              <input
                id="create-title"
                v-model="createTitle"
                type="text"
                placeholder="Getting started"
                class="w-full rounded-md border border-zinc-200 px-2.5 py-1.5 text-sm text-zinc-900 transition-colors placeholder:text-zinc-300 focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
              >
            </div>
            <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
              <div>
                <label
                  class="block pb-1 text-[11px] font-semibold uppercase tracking-wide text-zinc-400"
                  for="create-parent"
                >
                  Parent
                </label>
                <select
                  id="create-parent"
                  v-model="createParentId"
                  class="w-full rounded-md border border-zinc-200 bg-white px-2.5 py-1.5 text-sm text-zinc-900 transition-colors focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
                >
                  <option :value="null">
                    None (top level)
                  </option>
                  <option
                    v-for="option in sections"
                    :key="option.id"
                    :value="option.id"
                  >
                    {{ option.breadcrumb }}
                  </option>
                </select>
              </div>
              <div>
                <label
                  class="block pb-1 text-[11px] font-semibold uppercase tracking-wide text-zinc-400"
                  for="create-heading"
                >
                  Heading level
                </label>
                <select
                  id="create-heading"
                  v-model="createHeadingLevel"
                  class="w-full rounded-md border border-zinc-200 bg-white px-2.5 py-1.5 text-sm text-zinc-900 transition-colors focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
                >
                  <option
                    v-for="level in 6"
                    :key="level"
                    :value="level"
                  >
                    H{{ level }}
                  </option>
                </select>
              </div>
            </div>
            <MarkdownEditor
              v-model="createContent"
              label="Markdown content"
            />
            <div class="flex items-center gap-2">
              <p class="text-[11px] text-zinc-400">
                The new section is appended after its siblings.
              </p>
              <div class="ml-auto flex items-center gap-2">
                <button
                  type="button"
                  class="flex items-center gap-1.5 rounded-md border border-zinc-300 px-3 py-1.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50"
                  @click="cancelCreate"
                >
                  <X class="h-4 w-4" />
                  Cancel
                </button>
                <button
                  type="button"
                  class="flex items-center gap-1.5 rounded-md bg-teal-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-teal-700 disabled:cursor-not-allowed disabled:opacity-60"
                  :disabled="loading || createTitle.trim() === ''"
                  @click="submitCreate"
                >
                  <Loader2
                    v-if="loading"
                    class="h-4 w-4 animate-spin"
                  />
                  <Check
                    v-else
                    class="h-4 w-4"
                  />
                  Create
                </button>
              </div>
            </div>
          </div>
        </div>

        <div
          v-else
          class="flex min-h-72 flex-col items-center justify-center gap-2 p-10 text-center"
        >
          <MousePointerClick class="h-9 w-9 text-zinc-300" />
          <p class="text-sm font-medium text-zinc-600">
            Select a section to edit
          </p>
          <p class="text-xs text-zinc-400">
            Pick a row in the tree, or create a new section.
          </p>
        </div>
      </section>
    </div>

    <ConfirmDialog
      v-model="deleteDialogOpen"
      title="Delete section"
      :message="deleteMessage"
      confirm-label="Delete"
      danger
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    />
  </div>
</template>
