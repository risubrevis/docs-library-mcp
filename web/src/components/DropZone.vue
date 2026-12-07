<script setup lang="ts">
import { computed, ref } from 'vue'
import { Upload } from 'lucide-vue-next'

const props = defineProps<{
  disabled?: boolean
}>()

const emit = defineEmits<{
  select: [files: File[]]
}>()

const inputRef = ref<HTMLInputElement | null>(null)
const dragDepth = ref(0)

// Enter/leave events fire on every child boundary, so a depth counter keeps
// the highlight stable while the pointer moves across the zone.
const isDragActive = computed(() => dragDepth.value > 0)

function openFilePicker(): void {
  if (props.disabled) {
    return
  }
  inputRef.value?.click()
}

function announceFiles(files: FileList | null): void {
  if (files === null || files.length === 0 || props.disabled) {
    return
  }
  emit('select', Array.from(files))
}

function handleDrop(event: DragEvent): void {
  event.preventDefault()
  dragDepth.value = 0
  announceFiles(event.dataTransfer?.files ?? null)
}

function handleDragEnter(): void {
  if (props.disabled) {
    return
  }
  dragDepth.value += 1
}

function handleDragLeave(): void {
  dragDepth.value = Math.max(0, dragDepth.value - 1)
}

// Resetting the value lets the user re-select the same file after editing it.
function handleInput(): void {
  announceFiles(inputRef.value?.files ?? null)
  if (inputRef.value !== null) {
    inputRef.value.value = ''
  }
}
</script>

<template>
  <div>
    <button
      type="button"
      class="flex w-full flex-col items-center justify-center gap-2 rounded-xl border-2 border-dashed p-10 text-center transition-colors"
      :class="isDragActive
        ? 'border-teal-500 bg-teal-50'
        : 'border-zinc-300 bg-white hover:border-teal-400 hover:bg-teal-50/50'"
      :disabled="disabled"
      @click="openFilePicker"
      @dragenter.prevent="handleDragEnter"
      @dragover.prevent
      @dragleave="handleDragLeave"
      @drop="handleDrop"
    >
      <Upload
        class="h-8 w-8 transition-colors"
        :class="isDragActive ? 'text-teal-600' : 'text-zinc-400'"
      />
      <span class="text-sm font-medium text-zinc-700">
        {{ isDragActive ? 'Drop the files to add them to the batch' : 'Drop markdown files here' }}
      </span>
      <span class="text-xs text-zinc-500">
        or click to browse — multiple .md files are supported
      </span>
    </button>
    <input
      ref="inputRef"
      type="file"
      class="hidden"
      accept=".md,.markdown"
      multiple
      @change="handleInput"
    >
  </div>
</template>
