<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import {
  onBeforeRouteLeave,
  onBeforeRouteUpdate,
  useRoute,
  useRouter,
} from 'vue-router'
import {
  ChevronRight,
  CircleCheck,
  House,
  MousePointerClick,
  Pencil,
  Plus,
  Trash2,
  X,
} from 'lucide-vue-next'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import LibraryForm from '@/components/LibraryForm.vue'
import MarkdownEditor from '@/components/MarkdownEditor.vue'
import SectionTree from '@/components/SectionTree.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiBanner from '@/components/ui/UiBanner.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmptyState from '@/components/ui/UiEmptyState.vue'
import UiIconButton from '@/components/ui/UiIconButton.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiSkeleton from '@/components/ui/UiSkeleton.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import UiSplitPane from '@/components/ui/UiSplitPane.vue'
import UiToggle from '@/components/ui/UiToggle.vue'
import { api } from '@/api/client'
import type { Library, LibraryInput, Section, SectionInput } from '@/api/types'
import { useApi } from '@/composables/useApi'
import { useSections } from '@/composables/useSections'
import { useHotkeys } from '@/composables/useHotkeys'
import { useToast } from '@/composables/useToast'
import { findSubtreeIds } from '@/utils/sectionTree'

const route = useRoute()
const router = useRouter()
const libraryId = computed(() => String(route.params.id))
const toast = useToast()

const sectionsStore = useSections(libraryId)
const { sections, sectionTree, loading, error } = sectionsStore

const libraryState = useApi()
const library = ref<Library | null>(null)
const libraryName = computed(() => library.value?.name ?? libraryId.value)
const libraryLoading = computed(() => libraryState.loading.value)

function handleBeforeUnload(event: BeforeUnloadEvent): void {
  if (isDirty.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}

onMounted(() => {
  window.addEventListener('beforeunload', handleBeforeUnload)
  readDeepLink()
  void loadLibrary()
  void sectionsStore.refresh()
})

onBeforeUnmount(() => {
  window.removeEventListener('beforeunload', handleBeforeUnload)
})

// Resets the selection when the route switches to a different library; the
// initial load belongs to onMounted. Every dialog that targets state of the
// previous library is closed too, so a rename or delete can never write into
// the library the user navigated to.
watch(libraryId, () => {
  selectedId.value = null
  creating.value = false
  pendingSelection.value = null
  pendingIntent.value = null
  discardDialogOpen.value = false
  pendingDelete.value = null
  deleteDialogOpen.value = false
  renameOpen.value = false
  renameError.value = null
  library.value = null
  readDeepLink()
  void loadLibrary()
})

async function loadLibrary(): Promise<void> {
  const loaded = await libraryState.execute(() => api.getLibrary(libraryId.value))
  library.value = loaded ?? null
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

// Drop the selection when it disappears from the list (deleted elsewhere);
// consume the ?section= deep link once the list is available.
const pendingDeepLink = ref<number | null>(null)

function readDeepLink(): void {
  const raw = route.query.section
  const value = typeof raw === 'string' ? Number(raw) : Number.NaN
  pendingDeepLink.value = Number.isInteger(value) && value > 0 ? value : null
}

watch(sections, (list) => {
  if (pendingDeepLink.value !== null) {
    const target = list.find((section) => section.id === pendingDeepLink.value)
    pendingDeepLink.value = null
    if (target) {
      applySelection(target.id)
    } else {
      updateSectionParam(null)
    }
    return
  }
  if (
    selectedId.value !== null &&
    !list.some((section) => section.id === selectedId.value)
  ) {
    selectedId.value = null
  }
})

// Keep the selected section addressable: ?section=<id> deep links back to the
// exact row after a reload or when the URL is shared.
function updateSectionParam(id: number | null): void {
  const next = id === null ? undefined : String(id)
  const current = typeof route.query.section === 'string' ? route.query.section : undefined
  if (current === next) {
    return
  }
  void router.replace({ query: { ...route.query, section: next } }).catch(() => undefined)
}

watch(selectedId, (id) => {
  // Skip until the deep link has been consumed, otherwise the mount-time null
  // selection would strip the param before the section list arrives.
  if (pendingDeepLink.value !== null) {
    return
  }
  updateSectionParam(id)
})

const creating = ref(false)
const createTitle = ref('')
const createParentId = ref<number | null>(null)
const createHeadingLevel = ref(1)
const createContent = ref('')

watch(createParentId, syncCreateHeadingLevel)

const createParentModel = computed<string | number>({
  // UiSelect cannot carry `null`, so the top level travels as an empty-string
  // sentinel while the storage/ref keeps the real number-or-null value.
  get: () => (createParentId.value === null ? '' : String(createParentId.value)),
  set: (value) => {
    createParentId.value = value === '' ? null : Number(value)
  },
})

const parentOptions = computed(() => [
  { value: '', label: 'None (top level)' },
  ...sections.value.map((option) => ({
    value: String(option.id),
    label: option.breadcrumb,
  })),
])

const headingLevelOptions = Array.from({ length: 6 }, (_unused, index) => ({
  value: index + 1,
  label: `H${index + 1}`,
}))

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

const editDirty = computed(() => {
  const current = selected.value
  if (current === null) {
    return false
  }
  return draftTitle.value !== current.title || draftContent.value !== current.content
})

const isDirty = computed(() => {
  if (creating.value) {
    return createTitle.value.trim() !== '' || createContent.value !== ''
  }
  return editDirty.value
})

// Tree selections and create-intent hotkeys while dirty must not silently
// discard work: the pending target is stashed and only applied once the user
// confirms.
const pendingSelection = ref<Section | null>(null)
const pendingIntent = ref<'create' | null>(null)
const discardDialogOpen = ref(false)

const discardMessage = computed(() =>
  pendingIntent.value === 'create'
    ? 'Creating a new section discards your unsaved changes to the current one.'
    : 'Selecting a different section discards your edits to the current one.',
)

function selectSection(section: Section): void {
  if (isDirty.value && (creating.value || section.id !== selectedId.value)) {
    pendingSelection.value = section
    discardDialogOpen.value = true
    return
  }
  applySelection(section.id)
}

function applySelection(sectionId: number): void {
  creating.value = false
  selectedId.value = sectionId
}

function applyPendingSelection(): void {
  const target = pendingSelection.value
  const intent = pendingIntent.value
  pendingSelection.value = null
  pendingIntent.value = null
  if (target !== null) {
    applySelection(target.id)
    return
  }
  if (intent === 'create') {
    openCreate()
  }
}

function cancelPendingSelection(): void {
  pendingSelection.value = null
  pendingIntent.value = null
}

async function toggleSectionActive(section: Section, isActive: boolean): Promise<void> {
  await sectionsStore.toggleActive(section.id, isActive)
  if (error.value === null) {
    toast.success('Section saved')
  }
}

function onTreeToggleActive(section: Section): void {
  void toggleSectionActive(section, !section.is_active)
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

const canSaveEdit = computed(
  () =>
    selected.value !== null &&
    editDirty.value &&
    draftTitle.value.trim() !== '',
)

// One save at a time: the shared `loading` covers the buttons, but the hotkey
// fires between dispatches, so a dedicated flag keeps a second Mod+S (or a
// double-clicked button) from re-running saveEdit or re-POSTing a create.
const saving = ref(false)

async function saveEdit(): Promise<void> {
  const current = selected.value
  if (current === null || draftTitle.value.trim() === '' || saving.value) {
    return
  }
  saving.value = true
  try {
    const updated = await sectionsStore.update(current.id, {
      title: draftTitle.value.trim(),
      content: draftContent.value,
    })
    if (updated !== undefined) {
      toast.success('Section saved')
      // Renames rewrite descendant breadcrumbs server-side; refresh to show them.
      await sectionsStore.refresh()
    }
  } finally {
    saving.value = false
  }
}

async function submitCreate(): Promise<void> {
  const title = createTitle.value.trim()
  if (title === '' || saving.value) {
    return
  }
  saving.value = true
  try {
    const input: SectionInput = {
      title,
      content: createContent.value,
      parent_id: createParentId.value,
      heading_level: createHeadingLevel.value,
    }
    const created = await sectionsStore.create(input)
    if (created !== undefined) {
      toast.success('Section created')
      creating.value = false
      selectedId.value = created.id
    }
  } finally {
    saving.value = false
  }
}

const canCreate = computed(() => createTitle.value.trim() !== '')

const canSave = computed(() => {
  if (saving.value) {
    return false
  }
  return creating.value ? canCreate.value : canSaveEdit.value
})

// Ctrl/Cmd+S works inside inputs and follows the same guards as the buttons;
// N opens the create form and goes through the discard dialog when dirty.
useHotkeys([
  {
    combo: 'mod+s',
    inInput: true,
    handler: (event) => {
      event.preventDefault()
      if (canSave.value) {
        void (creating.value ? submitCreate() : saveEdit())
      }
    },
  },
  {
    combo: 'n',
    handler: requestCreateFromHotkey,
  },
])

function requestCreateFromHotkey(): void {
  if (isDirty.value) {
    pendingIntent.value = 'create'
    pendingSelection.value = null
    discardDialogOpen.value = true
    return
  }
  openCreate()
}

// Reusing this route record for another library id skips the leave guard, so
// the dirty confirmation has to run here: cancelling aborts the navigation
// entirely, while confirming lands the switch and the watcher above resets the
// stale dialogs and drafts.
onBeforeRouteUpdate((to, from) => {
  if (
    String(to.params.id) !== String(from.params.id) &&
    isDirty.value &&
    !window.confirm('Leave with unsaved changes?')
  ) {
    return false
  }
})

// Leaving the page with unsaved work needs an explicit confirmation.
onBeforeRouteLeave(() => {
  if (isDirty.value && !window.confirm('Leave with unsaved changes?')) {
    return false
  }
})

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
  if (succeeded) {
    toast.success('Section deleted')
    if (wasSelected) {
      selectedId.value = null
    }
  }
}

function cancelDelete(): void {
  pendingDelete.value = null
}

const renameOpen = ref(false)
const renameState = useApi()
const renaming = renameState.loading
const renameError = renameState.error

function openRename(): void {
  if (library.value === null) {
    return
  }
  renameOpen.value = true
}

async function onRenameSubmit(input: LibraryInput): Promise<void> {
  const target = library.value
  if (target === null) {
    return
  }
  const updated = await renameState.execute(() => api.updateLibrary(target.id, input))
  if (updated !== undefined) {
    library.value = updated
    renameOpen.value = false
    toast.success('Library renamed')
  }
}

const bannerError = computed(() => error.value ?? libraryState.error.value)

function retryAll(): void {
  void loadLibrary()
  void sectionsStore.refresh()
}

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
  <div class="flex h-full min-h-0 flex-col gap-4 px-8 py-5">
    <header class="flex flex-col gap-2.5">
      <div class="flex items-center gap-2 text-[13px]">
        <RouterLink
          to="/"
          class="inline-flex items-center gap-1.5 rounded-md px-2 py-1 text-muted transition-colors hover:bg-hover hover:text-fg"
        >
          <House class="size-3.5" />
          Home
        </RouterLink>
        <ChevronRight class="size-3.5 shrink-0 text-faint" />
        <UiSkeleton
          v-if="libraryLoading"
          class="h-4 w-40 shrink-0"
        />
        <span
          v-else
          class="min-w-0 truncate font-medium text-fg"
        >
          {{ libraryName }}
        </span>
        <div class="ml-auto flex shrink-0 items-center gap-2">
          <UiButton
            variant="outline"
            size="sm"
            :disabled="library === null"
            @click="openRename"
          >
            <Pencil class="size-3.5" />
            Rename
          </UiButton>
          <UiButton
            variant="primary"
            size="sm"
            :disabled="loading"
            @click="openCreate"
          >
            <Plus class="size-3.5" />
            New Section
          </UiButton>
        </div>
      </div>
      <div class="flex min-w-0 items-center gap-2.5">
        <UiSkeleton
          v-if="libraryLoading"
          class="h-6 w-64 shrink-0"
        />
        <h1
          v-else
          class="min-w-0 truncate text-lg font-semibold text-fg"
        >
          {{ libraryName }}
        </h1>
        <template v-if="library !== null">
          <UiBadge tone="neutral">
            {{ sections.length }} sections
          </UiBadge>
          <UiBadge :tone="library.is_active ? 'accent' : 'neutral'">
            {{ library.is_active ? 'Active' : 'Inactive' }}
          </UiBadge>
        </template>
      </div>
    </header>

    <div
      v-if="bannerError !== null"
      class="flex items-center gap-2"
    >
      <UiBanner
        tone="danger"
        class="min-w-0 flex-1"
      >
        {{ bannerError }}
      </UiBanner>
      <UiButton
        variant="outline"
        size="sm"
        @click="retryAll"
      >
        Retry
      </UiButton>
    </div>

    <UiSplitPane
      storage-key="docs-library-mcp:manager-split"
      :initial-percent="30"
      :min-percent="20"
      :max-percent="60"
      class="min-h-0 flex-1"
    >
      <template #first>
        <div class="flex h-full min-h-0 flex-col overflow-hidden rounded-lg border border-border bg-surface">
          <div class="min-h-0 flex-1 overflow-y-auto p-2">
            <div
              v-if="loading && sections.length === 0"
              class="space-y-2"
            >
              <UiSkeleton
                v-for="(width, index) in skeletonWidths"
                :key="index"
                class="h-7"
                :style="{ width }"
              />
            </div>
            <SectionTree
              v-else
              :nodes="sectionTree"
              :selected-id="selectedId"
              @select="selectSection"
              @toggle-active="onTreeToggleActive"
              @move-up="moveUp"
              @move-down="moveDown"
              @request-delete="requestDelete"
              @reparent="reparent"
            />
          </div>
        </div>
      </template>

      <template #second>
        <div class="flex h-full min-h-0 flex-col overflow-hidden rounded-lg border border-border bg-surface">
          <div
            v-if="paneMode === 'edit' && selected !== null"
            class="flex h-full min-h-0 flex-col"
          >
            <div class="flex items-center gap-2 border-b border-border px-4 py-2.5">
              <UiBadge
                tone="accent"
                class="shrink-0"
                :title="`Heading level ${selected.heading_level}`"
              >
                H{{ selected.heading_level }}
              </UiBadge>
              <p
                class="min-w-0 flex-1 truncate text-[12px] text-muted"
                :title="selected.breadcrumb"
              >
                {{ selected.breadcrumb }}
              </p>
              <UiBadge
                tone="neutral"
                class="shrink-0"
              >
                ~{{ selected.token_estimate }} tokens
              </UiBadge>
              <span class="shrink-0 text-[11px] text-faint">
                Updated {{ formatDateTime(selected.updated_at) }}
              </span>
            </div>
            <div class="flex items-center gap-2 border-b border-border px-4 py-2">
              <UiToggle
                label="Active"
                :model-value="selected.is_active"
                :disabled="loading"
                @update:model-value="toggleSectionActive(selected, $event)"
              />
              <button
                type="button"
                class="ml-auto inline-flex h-7 items-center gap-1.5 rounded-md border border-danger/30 px-2.5 text-[13px] font-medium text-danger transition-colors hover:bg-danger-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60 disabled:pointer-events-none disabled:opacity-50"
                :disabled="loading"
                @click="requestDelete(selected)"
              >
                <Trash2 class="size-3.5" />
                Delete
              </button>
            </div>
            <div class="min-h-0 flex-1 overflow-y-auto">
              <div class="space-y-3 p-4">
                <UiInput
                  v-model="draftTitle"
                  label="Title"
                />
                <MarkdownEditor
                  v-model="draftContent"
                  label="Markdown content"
                />
              </div>
              <div class="sticky bottom-0 flex items-center justify-between gap-3 border-t border-border bg-surface px-4 py-2.5">
                <span
                  class="flex items-center gap-1.5 text-[12px]"
                  :class="editDirty ? 'text-warn-text' : 'text-faint'"
                >
                  <CircleCheck
                    v-if="!editDirty"
                    class="size-3.5"
                  />
                  {{ editDirty ? 'Unsaved changes' : 'All changes saved' }}
                </span>
                <div class="flex items-center gap-2">
                  <UiButton
                    v-if="editDirty"
                    variant="ghost"
                    size="sm"
                    @click="resetDraft"
                  >
                    Discard
                  </UiButton>
                  <UiButton
                    variant="primary"
                    size="sm"
                    :loading="loading"
                    :disabled="!canSaveEdit || saving"
                    @click="saveEdit"
                  >
                    Save
                  </UiButton>
                </div>
              </div>
            </div>
          </div>

          <div
            v-else-if="paneMode === 'create'"
            class="flex h-full min-h-0 flex-col"
          >
            <div class="flex items-center gap-2 border-b border-border px-4 py-2.5">
              <h2 class="text-sm font-semibold text-fg">
                New section
              </h2>
              <UiIconButton
                label="Close"
                size="sm"
                class="ml-auto"
                @click="cancelCreate"
              >
                <X class="size-4" />
              </UiIconButton>
            </div>
            <div class="min-h-0 flex-1 overflow-y-auto">
              <div class="space-y-3 p-4">
                <UiInput
                  v-model="createTitle"
                  label="Title"
                  placeholder="Getting started"
                />
                <UiSelect
                  v-model="createParentModel"
                  label="Parent"
                  :options="parentOptions"
                />
                <UiSelect
                  v-model="createHeadingLevel"
                  label="Heading level"
                  :options="headingLevelOptions"
                />
                <MarkdownEditor
                  v-model="createContent"
                  label="Markdown content"
                />
              </div>
              <div class="sticky bottom-0 flex items-center justify-between gap-3 border-t border-border bg-surface px-4 py-2.5">
                <p class="text-[11px] text-faint">
                  Appended after its siblings
                </p>
                <div class="flex items-center gap-2">
                  <UiButton
                    variant="ghost"
                    size="sm"
                    @click="cancelCreate"
                  >
                    Cancel
                  </UiButton>
                  <UiButton
                    variant="primary"
                    size="sm"
                    :loading="loading"
                    :disabled="!canCreate || saving"
                    @click="submitCreate"
                  >
                    Create
                  </UiButton>
                </div>
              </div>
            </div>
          </div>

          <div
            v-else
            class="flex h-full min-h-0 flex-col items-center justify-center overflow-y-auto"
          >
            <UiEmptyState
              title="Select a section to edit"
              description="Pick a row in the tree, or create a new section."
              :icon="MousePointerClick"
            />
          </div>
        </div>
      </template>
    </UiSplitPane>

    <LibraryForm
      v-if="renameOpen"
      :library="library"
      :error="renameError"
      :submitting="renaming"
      @submit="onRenameSubmit"
      @cancel="renameOpen = false"
    />

    <ConfirmDialog
      v-model="deleteDialogOpen"
      danger
      title="Delete section"
      :message="deleteMessage"
      confirm-label="Delete"
      @confirm="confirmDelete"
      @cancel="cancelDelete"
    />

    <ConfirmDialog
      v-model="discardDialogOpen"
      danger
      title="Discard unsaved changes?"
      :message="discardMessage"
      confirm-label="Discard"
      @confirm="applyPendingSelection"
      @cancel="cancelPendingSelection"
    />
  </div>
</template>
