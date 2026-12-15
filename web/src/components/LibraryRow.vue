<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  Download,
  FolderOpen,
  GripVertical,
  Loader2,
  Pencil,
  Search,
  Trash2,
} from 'lucide-vue-next'
import type { Library } from '@/api/types'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiIconButton from '@/components/ui/UiIconButton.vue'
import UiToggle from '@/components/ui/UiToggle.vue'

const props = defineProps<{
  library: Library
  dragging: boolean
  dropIndicator: 'above' | 'below' | null
  canDrag: boolean
  exporting: boolean
}>()

const emit = defineEmits<{
  toggle: []
  edit: []
  remove: []
  export: []
  search: []
  dragStart: []
  dragEnd: []
  dragOver: [position: 'above' | 'below']
  drop: [position: 'above' | 'below']
}>()

const handlePressed = ref(false)

const draggable = computed(() => props.canDrag && handlePressed.value)

const sectionLabel = computed(() => {
  const count = props.library.section_count
  return `${count} ${count === 1 ? 'section' : 'sections'}`
})

const toggleLabel = computed(() =>
  props.library.is_active ? 'Deactivate library' : 'Activate library',
)

const gripClasses = computed(() =>
  props.canDrag
    ? 'cursor-grab text-faint hover:text-muted active:cursor-grabbing'
    : 'cursor-not-allowed opacity-0 focus-visible:opacity-100 group-hover:opacity-100',
)

// Dropping in the row's top half inserts before it, the bottom half after it.
function dropPosition(event: DragEvent): 'above' | 'below' {
  if (!(event.currentTarget instanceof HTMLElement)) {
    return 'above'
  }
  const bounds = event.currentTarget.getBoundingClientRect()
  return event.clientY < bounds.top + bounds.height / 2 ? 'above' : 'below'
}

function onDragStart(event: DragEvent): void {
  if (event.dataTransfer !== null) {
    event.dataTransfer.setData('text/plain', props.library.id)
    event.dataTransfer.effectAllowed = 'move'
  }
  emit('dragStart')
}

function onDragOver(event: DragEvent): void {
  if (event.dataTransfer !== null) {
    event.dataTransfer.dropEffect = 'move'
  }
  emit('dragOver', dropPosition(event))
}

function onDragEnd(): void {
  handlePressed.value = false
  emit('dragEnd')
}

function beginHandleDrag(): void {
  if (props.canDrag) {
    handlePressed.value = true
  }
}

// The handle only arms dragging while pressed, so a plain click must disarm.
function releaseHandle(): void {
  handlePressed.value = false
}

onMounted(() => window.addEventListener('mouseup', releaseHandle))
onBeforeUnmount(() => window.removeEventListener('mouseup', releaseHandle))
</script>

<template>
  <li
    class="group relative flex items-center gap-3 px-4 py-2.5 transition-colors hover:bg-hover"
    :class="{ 'pointer-events-none opacity-60': dragging }"
    :draggable="draggable"
    @dragstart="onDragStart"
    @dragend="onDragEnd"
    @dragover.prevent="onDragOver"
    @drop.prevent="emit('drop', dropPosition($event))"
  >
    <span
      v-if="dropIndicator === 'above'"
      class="absolute inset-x-2 -top-px h-0.5 rounded bg-accent"
    />
    <span
      v-if="dropIndicator === 'below'"
      class="absolute inset-x-2 -bottom-px h-0.5 rounded bg-accent"
    />

    <button
      type="button"
      class="shrink-0 rounded-md px-0.5 transition-colors"
      :class="gripClasses"
      :aria-label="'Reorder ' + library.name"
      title="Drag to reorder"
      @mousedown="beginHandleDrag"
    >
      <GripVertical
        class="size-4"
        aria-hidden="true"
      />
    </button>

    <UiToggle
      :model-value="library.is_active"
      class="shrink-0"
      :title="toggleLabel"
      @update:model-value="emit('toggle')"
    />

    <div class="min-w-0 flex-1">
      <div class="flex items-baseline gap-2">
        <RouterLink
          :to="'/libraries/' + library.id"
          class="truncate text-sm font-medium text-fg transition-colors hover:text-accent"
          :title="library.id"
        >
          {{ library.name }}
        </RouterLink>
        <UiBadge
          v-if="library.version"
          tone="neutral"
          class="shrink-0 font-mono text-[10px]"
        >
          {{ library.version }}
        </UiBadge>
      </div>
      <p class="truncate text-[13px] text-muted">
        {{ library.description }}
      </p>
      <div
        v-if="library.tags.length > 0"
        class="mt-1 flex items-center gap-1.5 overflow-hidden"
      >
        <UiBadge
          v-for="rowTag in library.tags"
          :key="rowTag"
          tone="accent"
          class="shrink-0 whitespace-nowrap"
        >
          {{ rowTag }}
        </UiBadge>
      </div>
    </div>

    <span class="hidden shrink-0 items-center gap-1 whitespace-nowrap px-1 text-[12px] text-faint md:flex">
      <FolderOpen
        class="size-3.5 shrink-0"
        aria-hidden="true"
      />
      {{ sectionLabel }}
    </span>

    <div class="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity group-focus-within:opacity-100 group-hover:opacity-100">
      <UiIconButton
        size="sm"
        :label="'Search in ' + library.name"
        @click="emit('search')"
      >
        <Search
          class="size-4"
          aria-hidden="true"
        />
      </UiIconButton>
      <UiIconButton
        size="sm"
        :label="'Export ' + library.name"
        :disabled="exporting"
        @click="emit('export')"
      >
        <Loader2
          v-if="exporting"
          class="size-4 animate-spin"
          aria-hidden="true"
        />
        <Download
          v-else
          class="size-4"
          aria-hidden="true"
        />
      </UiIconButton>
      <UiIconButton
        size="sm"
        :label="'Edit ' + library.name"
        @click="emit('edit')"
      >
        <Pencil
          class="size-4"
          aria-hidden="true"
        />
      </UiIconButton>
      <UiIconButton
        size="sm"
        variant="danger"
        :label="'Delete ' + library.name"
        @click="emit('remove')"
      >
        <Trash2
          class="size-4"
          aria-hidden="true"
        />
      </UiIconButton>
    </div>
  </li>
</template>
