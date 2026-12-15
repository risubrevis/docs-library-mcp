<script setup lang="ts">
import { computed, useId } from 'vue'

const props = withDefaults(
  defineProps<{
    id?: string
    label?: string
    placeholder?: string
    error?: string
    hint?: string
    mono?: boolean
    disabled?: boolean
    rows?: number
    resize?: 'none' | 'vertical'
    spellcheck?: boolean
  }>(),
  {
    id: undefined,
    label: undefined,
    placeholder: undefined,
    error: undefined,
    hint: undefined,
    mono: false,
    disabled: false,
    rows: 3,
    resize: 'none',
    spellcheck: true,
  },
)

const model = defineModel<string>({ required: true })

const generatedId = useId()
// A caller-provided id names the native element (and the label's `for`);
// otherwise a generated id keeps the label association correct.
const resolvedId = computed(() => props.id ?? generatedId)

const textareaClasses = computed(() => [
  'block h-auto w-full rounded-md border bg-surface px-3 py-2 text-sm text-fg',
  'placeholder:text-faint transition-colors',
  'focus:outline-none focus:ring-1',
  props.error
    ? 'border-danger focus:border-danger focus:ring-danger'
    : 'border-border focus:border-accent focus:ring-accent',
  props.mono ? 'font-mono' : '',
  props.resize === 'vertical' ? 'resize-y' : 'resize-none',
  'disabled:cursor-not-allowed disabled:opacity-50',
])
</script>

<template>
  <div :id="props.id">
    <label
      v-if="label"
      :for="resolvedId"
      class="mb-1 block text-[13px] font-medium text-muted"
    >
      {{ label }}
    </label>
    <textarea
      :id="resolvedId"
      v-model="model"
      :rows="rows"
      :placeholder="placeholder"
      :disabled="disabled"
      :spellcheck="spellcheck"
      :class="textareaClasses"
    />
    <p
      v-if="error"
      class="mt-1 text-[11px] text-danger-text"
    >
      {{ error }}
    </p>
    <p
      v-else-if="hint"
      class="mt-1 text-[11px] text-faint"
    >
      {{ hint }}
    </p>
  </div>
</template>
