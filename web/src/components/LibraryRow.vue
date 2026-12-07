<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import {
  CircleCheck,
  CircleSlash,
  Download,
  GripVertical,
  Loader2,
  Pencil,
  Trash2,
} from 'lucide-vue-next'
import type { Library } from '@/api/types'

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
    class="relative flex items-center gap-3 border-b border-zinc-100 bg-white px-3 py-2 transition-colors last:border-b-0 hover:bg-zinc-50"
    :class="{ 'pointer-events-none opacity-60': dragging }"
    :draggable="draggable"
    @dragstart="onDragStart"
    @dragend="onDragEnd"
    @dragover.prevent="onDragOver"
    @drop.prevent="emit('drop', dropPosition($event))"
  >
    <span
      v-if="dropIndicator === 'above'"
      class="absolute inset-x-2 -top-px h-0.5 rounded bg-teal-500"
    />
    <span
      v-if="dropIndicator === 'below'"
      class="absolute inset-x-2 -bottom-px h-0.5 rounded bg-teal-500"
    />
    <button
      type="button"
      class="shrink-0 text-zinc-300 transition-colors hover:text-zinc-600"
      :class="{ 'cursor-not-allowed text-zinc-200': !canDrag }"
      :aria-label="'Reorder ' + library.name"
      title="Drag to reorder"
      @mousedown="beginHandleDrag"
    >
      <GripVertical class="h-4 w-4" />
    </button>
    <button
      type="button"
      class="shrink-0 transition-colors"
      :class="library.is_active ? 'text-teal-600 hover:text-teal-700' : 'text-zinc-300 hover:text-zinc-500'"
      :aria-label="toggleLabel"
      :title="toggleLabel"
      @click="emit('toggle')"
    >
      <CircleCheck
        v-if="library.is_active"
        class="h-4 w-4"
      />
      <CircleSlash
        v-else
        class="h-4 w-4"
      />
    </button>
    <div class="min-w-0 flex-1">
      <div class="flex items-baseline gap-2">
        <RouterLink
          :to="'/libraries/' + library.id"
          class="truncate text-sm font-semibold text-zinc-900 transition-colors hover:text-teal-700"
          :title="library.id"
        >
          {{ library.name }}
        </RouterLink>
        <span
          v-if="library.version"
          class="shrink-0 rounded bg-zinc-100 px-1.5 py-0.5 font-mono text-[10px] leading-4 text-zinc-500"
        >
          {{ library.version }}
        </span>
      </div>
      <p class="truncate text-xs text-zinc-500">
        {{ library.description }}
      </p>
      <div
        v-if="library.tags.length > 0"
        class="mt-1 flex items-center gap-1.5 overflow-hidden"
      >
        <span
          v-for="tag in library.tags"
          :key="tag"
          class="shrink-0 whitespace-nowrap rounded-full bg-teal-50 px-2 py-0.5 text-[10px] font-medium leading-4 text-teal-700"
        >
          {{ tag }}
        </span>
      </div>
    </div>
    <span class="hidden shrink-0 whitespace-nowrap px-2 text-xs text-zinc-400 lg:block">
      {{ sectionLabel }}
    </span>
    <div class="flex shrink-0 items-center gap-0.5">
      <button
        type="button"
        class="rounded-md p-1.5 text-zinc-400 transition-colors hover:bg-zinc-100 hover:text-teal-600"
        :aria-label="'Export ' + library.name"
        title="Export as Markdown"
        @click="emit('export')"
      >
        <Loader2
          v-if="exporting"
          class="h-4 w-4 animate-spin"
        />
        <Download
          v-else
          class="h-4 w-4"
        />
      </button>
      <button
        type="button"
        class="rounded-md p-1.5 text-zinc-400 transition-colors hover:bg-zinc-100 hover:text-zinc-700"
        :aria-label="'Edit ' + library.name"
        title="Edit library"
        @click="emit('edit')"
      >
        <Pencil class="h-4 w-4" />
      </button>
      <button
        type="button"
        class="rounded-md p-1.5 text-zinc-400 transition-colors hover:bg-red-50 hover:text-red-600"
        :aria-label="'Delete ' + library.name"
        title="Delete library"
        @click="emit('remove')"
      >
        <Trash2 class="h-4 w-4" />
      </button>
    </div>
  </li>
</template>
