<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import type { Component } from 'vue'

const props = withDefaults(
  defineProps<{
    id?: string
    label?: string
    type?: string
    placeholder?: string
    icon?: Component
    error?: string
    hint?: string
    autofocus?: boolean
    mono?: boolean
    disabled?: boolean
    autocomplete?: string
  }>(),
  {
    id: undefined,
    label: undefined,
    type: 'text',
    placeholder: undefined,
    icon: undefined,
    error: undefined,
    hint: undefined,
    autofocus: false,
    mono: false,
    disabled: false,
    autocomplete: undefined,
  },
)

const model = defineModel<string | number>()

const generatedId = useId()
// A caller-provided id names the native element (and the label's `for`); the
// root element keeps mirroring it so callers can still target the control
// through a descendant selector such as `#some-id input`.
const inputId = computed(() => props.id ?? generatedId)

const innerInput = ref<HTMLInputElement | null>(null)

const inputClasses = computed(() => [
  'h-9 w-full rounded-md border bg-surface px-3 text-sm text-fg',
  'placeholder:text-faint transition-colors',
  'focus:outline-none focus:ring-1',
  props.error
    ? 'border-danger focus:border-danger focus:ring-danger'
    : 'border-border focus:border-accent focus:ring-accent',
  props.icon ? 'pl-9' : '',
  props.mono ? 'font-mono' : '',
  'disabled:cursor-not-allowed disabled:opacity-50',
])

// Programmatic focus for parent hotkeys (e.g. the Home view's `/` shortcut).
defineExpose({
  focus: (): void => innerInput.value?.focus(),
})
</script>

<template>
  <div :id="id">
    <label
      v-if="label"
      :for="inputId"
      class="mb-1 block text-[13px] font-medium text-muted"
    >
      {{ label }}
    </label>
    <div class="relative">
      <component
        :is="icon"
        v-if="icon"
        class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-faint"
      />
      <input
        :id="inputId"
        ref="innerInput"
        v-model="model"
        :type="type"
        :class="inputClasses"
        :placeholder="placeholder"
        :autofocus="autofocus"
        :disabled="disabled"
        :autocomplete="autocomplete"
      >
    </div>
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
