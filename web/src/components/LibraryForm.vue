<script setup lang="ts">
import { computed, ref } from 'vue'
import { Loader2, X } from 'lucide-vue-next'
import type { Library, LibraryInput } from '@/api/types'

const props = defineProps<{
  library?: Library | null
  error?: string | null
  submitting?: boolean
}>()

const emit = defineEmits<{
  submit: [input: LibraryInput]
  cancel: []
}>()

const isCreate = computed(() => props.library === null || props.library === undefined)

const name = ref(props.library?.name ?? '')
const version = ref(props.library?.version ?? '')
const description = ref(props.library?.description ?? '')
const tags = ref(props.library?.tags.join(', ') ?? '')
const validationError = ref<string | null>(null)

const activeError = computed(() => validationError.value ?? props.error ?? null)
const submitLabel = computed(() => (isCreate.value ? 'Create' : 'Save changes'))

function parseTags(raw: string): string[] {
  const seen = new Set<string>()
  const parsed: string[] = []
  for (const token of raw.split(',')) {
    const tag = token.trim()
    const key = tag.toLowerCase()
    if (tag === '' || seen.has(key)) {
      continue
    }
    seen.add(key)
    parsed.push(tag)
  }
  return parsed
}

function submit(): void {
  validationError.value = null
  const trimmedName = name.value.trim()
  if (trimmedName === '') {
    validationError.value = 'Name is required.'
    return
  }
  emit('submit', {
    name: trimmedName,
    version: version.value.trim(),
    description: description.value.trim(),
    tags: parseTags(tags.value),
  })
}

function cancel(): void {
  emit('cancel')
}
</script>

<template>
  <Teleport to="body">
    <div
      class="fixed inset-0 z-50 flex items-center justify-center bg-zinc-900/50 p-4"
      @click.self="cancel"
    >
      <div class="w-full max-w-md rounded-lg bg-white shadow-xl">
        <div class="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
          <h2 class="text-sm font-semibold text-zinc-900">
            {{ isCreate ? 'New library' : 'Edit library' }}
          </h2>
          <button
            type="button"
            class="rounded-md p-1 text-zinc-400 transition-colors hover:bg-zinc-100 hover:text-zinc-600"
            aria-label="Close"
            @click="cancel"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
        <form
          class="space-y-3 px-4 py-3"
          @submit.prevent="submit"
        >
          <label class="block">
            <span class="text-xs font-medium text-zinc-500">Name</span>
            <input
              v-model="name"
              type="text"
              autofocus
              class="mt-1 w-full rounded-md border border-zinc-300 px-2.5 py-1.5 text-sm transition-colors focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
              :class="{ 'border-red-300': validationError !== null }"
            >
          </label>
          <label class="block">
            <span class="text-xs font-medium text-zinc-500">Version</span>
            <input
              v-model="version"
              type="text"
              placeholder="e.g. 2.1.0"
              class="mt-1 w-full rounded-md border border-zinc-300 px-2.5 py-1.5 text-sm transition-colors focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
            >
          </label>
          <label class="block">
            <span class="text-xs font-medium text-zinc-500">Description</span>
            <textarea
              v-model="description"
              rows="2"
              class="mt-1 w-full resize-none rounded-md border border-zinc-300 px-2.5 py-1.5 text-sm transition-colors focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
            />
          </label>
          <label class="block">
            <span class="text-xs font-medium text-zinc-500">Tags</span>
            <input
              v-model="tags"
              type="text"
              placeholder="frontend, framework"
              class="mt-1 w-full rounded-md border border-zinc-300 px-2.5 py-1.5 text-sm transition-colors focus:border-teal-500 focus:outline-none focus:ring-1 focus:ring-teal-500"
            >
            <span class="mt-1 block text-[11px] text-zinc-400">
              Comma-separated, duplicates are ignored.
            </span>
          </label>
          <div
            v-if="activeError !== null"
            class="rounded-md border border-red-200 bg-red-50 px-2.5 py-1.5 text-xs text-red-700"
          >
            {{ activeError }}
          </div>
          <div class="flex items-center justify-end gap-2 border-t border-zinc-200 pt-3">
            <button
              type="button"
              class="rounded-md border border-zinc-300 px-3 py-1.5 text-sm font-medium text-zinc-700 transition-colors hover:bg-zinc-50"
              @click="cancel"
            >
              Cancel
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="flex items-center gap-1.5 rounded-md bg-teal-600 px-3 py-1.5 text-sm font-medium text-white transition-colors hover:bg-teal-700 disabled:cursor-not-allowed disabled:opacity-60"
            >
              <Loader2
                v-if="submitting"
                class="h-4 w-4 animate-spin"
              />
              {{ submitLabel }}
            </button>
          </div>
        </form>
      </div>
    </div>
  </Teleport>
</template>
