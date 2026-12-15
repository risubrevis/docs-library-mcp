<script setup lang="ts">
import { computed, ref } from 'vue'
import { UploadCloud } from 'lucide-vue-next'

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

// State classes are swapped as one group so competing border/background
// utilities never depend on stylesheet order.
const zoneClasses = computed(() => {
  if (isDragActive.value) {
    return 'border-accent bg-accent-soft'
  }
  if (props.disabled) {
    return 'border-border-strong bg-surface-2 opacity-50 cursor-not-allowed'
  }
  return 'border-border-strong bg-surface-2 hover:border-accent'
})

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
      class="flex w-full flex-col items-center justify-center gap-2 rounded-lg border-2 border-dashed p-6 text-center transition-colors"
      :class="zoneClasses"
      :disabled="disabled"
      @click="openFilePicker"
      @dragenter.prevent="handleDragEnter"
      @dragover.prevent
      @dragleave="handleDragLeave"
      @drop="handleDrop"
    >
      <UploadCloud
        class="size-5 transition-colors"
        :class="isDragActive ? 'text-accent' : 'text-muted'"
      />
      <span class="text-[13px] text-muted">
        {{ isDragActive ? 'Drop the files to add them to the batch' : 'Drop markdown files here' }}
      </span>
      <span class="text-[11px] text-faint">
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
