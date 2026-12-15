<script setup lang="ts">
import { computed } from 'vue'
import { ChevronLeft, ChevronRight, Ellipsis } from 'lucide-vue-next'
import UiIconButton from './UiIconButton.vue'

const props = withDefaults(
  defineProps<{
    totalPages: number
    ariaLabel?: string
  }>(),
  {
    ariaLabel: 'Pagination',
  },
)

const model = defineModel<number>({ default: 1 })

type Page = number | 'gap'

const pages = computed<Page[]>(() => {
  const current = model.value
  const total = props.totalPages
  const unique = new Set<number>([1, total])
  for (const candidate of [current - 1, current, current + 1]) {
    if (candidate >= 1 && candidate <= total) unique.add(candidate)
  }
  const sorted = [...unique].sort((a, b) => a - b)
  const result: Page[] = []
  let previous = 0
  for (const page of sorted) {
    if (page - previous > 1) result.push('gap')
    result.push(page)
    previous = page
  }
  return result
})

const atFirstPage = computed(() => model.value <= 1)
const atLastPage = computed(() => model.value >= props.totalPages)

const buttonClasses =
  'inline-flex h-8 min-w-8 items-center justify-center rounded-md px-2 text-[13px] tabular-nums transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60 focus-visible:ring-offset-1 focus-visible:ring-offset-canvas'

function goTo(page: number): void {
  model.value = page
}
</script>

<template>
  <nav
    v-if="totalPages > 1"
    :aria-label="ariaLabel"
    class="flex items-center gap-1"
  >
    <UiIconButton
      label="Previous page"
      size="md"
      :disabled="atFirstPage"
      @click="goTo(model - 1)"
    >
      <ChevronLeft class="size-4" />
    </UiIconButton>
    <template
      v-for="(page, index) in pages"
      :key="`${page}-${index}`"
    >
      <span
        v-if="page === 'gap'"
        class="text-faint"
      >
        <Ellipsis class="size-4" />
      </span>
      <button
        v-else
        type="button"
        :class="[buttonClasses, page === model ? 'bg-accent text-white' : 'text-muted hover:bg-hover']"
        :aria-label="`Page ${page}`"
        :aria-current="page === model ? 'page' : undefined"
        @click="goTo(page)"
      >
        {{ page }}
      </button>
    </template>
    <UiIconButton
      label="Next page"
      size="md"
      :disabled="atLastPage"
      @click="goTo(model + 1)"
    >
      <ChevronRight class="size-4" />
    </UiIconButton>
  </nav>
</template>
