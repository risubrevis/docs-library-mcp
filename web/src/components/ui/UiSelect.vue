<script setup lang="ts">
import { computed, useId } from 'vue'
import { ChevronDown } from 'lucide-vue-next'

const props = withDefaults(
  defineProps<{
    id?: string
    label?: string
    options: Array<{ value: string | number; label: string }>
    disabled?: boolean
    hint?: string
  }>(),
  {
    id: undefined,
    label: undefined,
    disabled: false,
    hint: undefined,
  },
)

const model = defineModel<string | number>()

const generatedId = useId()
// A caller-provided id names the native element (and the label's `for`); the
// root element keeps mirroring it so callers can still target the control
// through a descendant selector such as `#library-sort select`.
const selectId = computed(() => props.id ?? generatedId)

const selectClasses = computed(() => [
  'h-9 w-full appearance-none rounded-md border border-border bg-surface',
  'pl-3 pr-8 text-sm text-fg transition-colors',
  'focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent',
  'disabled:cursor-not-allowed disabled:opacity-50',
])
</script>

<template>
  <div :id="id">
    <label
      v-if="label"
      :for="selectId"
      class="mb-1 block text-[13px] font-medium text-muted"
    >
      {{ label }}
    </label>
    <div class="relative">
      <select
        :id="selectId"
        v-model="model"
        :class="selectClasses"
        :disabled="disabled"
      >
        <option
          v-for="option in options"
          :key="option.value"
          :value="option.value"
        >
          {{ option.label }}
        </option>
      </select>
      <ChevronDown
        class="pointer-events-none absolute right-2.5 top-1/2 size-4 -translate-y-1/2 text-faint"
      />
    </div>
    <p
      v-if="hint"
      class="mt-1 text-[11px] text-faint"
    >
      {{ hint }}
    </p>
  </div>
</template>
