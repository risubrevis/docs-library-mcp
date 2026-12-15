<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import UiBanner from './ui/UiBanner.vue'
import UiButton from './ui/UiButton.vue'
import UiInput from './ui/UiInput.vue'
import UiModal from './ui/UiModal.vue'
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
const isSubmitting = computed(() => props.submitting === true)

const name = ref(props.library?.name ?? '')
const version = ref(props.library?.version ?? '')
const description = ref(props.library?.description ?? '')
const tags = ref(props.library?.tags.join(', ') ?? '')
const validationError = ref<string | null>(null)

const activeError = computed(() => validationError.value ?? props.error ?? null)
const submitLabel = computed(() => (isCreate.value ? 'Create' : 'Save changes'))

// The form lives inside a UiModal it does not own: every close path (Escape,
// backdrop, Cancel button) collapses the model, and that transition surfaces
// as `cancel` so parents close cleanly.
const open = ref(true)
watch(open, (value) => {
  if (!value) {
    emit('cancel')
  }
})

const descriptionId = useId()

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
  open.value = false
}
</script>

<template>
  <UiModal
    v-model="open"
    size="sm"
    :title="isCreate ? 'New library' : 'Edit library'"
    :disable-close="isSubmitting"
  >
    <form
      class="space-y-3 px-5 py-4"
      @submit.prevent="submit"
    >
      <UiInput
        v-model="name"
        label="Name"
        autofocus
      />
      <UiInput
        v-model="version"
        label="Version"
        placeholder="e.g. 2.1.0"
      />
      <div>
        <label
          :for="descriptionId"
          class="mb-1 block text-[13px] font-medium text-muted"
        >
          Description
        </label>
        <textarea
          :id="descriptionId"
          v-model="description"
          rows="2"
          class="w-full resize-none rounded-md border border-border bg-surface px-3 py-2 text-sm text-fg transition-colors placeholder:text-faint focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
        />
      </div>
      <UiInput
        v-model="tags"
        label="Tags"
        placeholder="frontend, framework"
        hint="Comma-separated, duplicates are ignored."
      />
      <UiBanner
        v-if="activeError !== null"
        tone="danger"
      >
        {{ activeError }}
      </UiBanner>
      <div class="flex items-center justify-end gap-2 border-t border-border pt-3">
        <UiButton
          variant="ghost"
          @click="cancel"
        >
          Cancel
        </UiButton>
        <UiButton
          variant="primary"
          type="submit"
          :loading="isSubmitting"
        >
          {{ submitLabel }}
        </UiButton>
      </div>
    </form>
  </UiModal>
</template>
