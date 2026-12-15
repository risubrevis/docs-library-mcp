<script setup lang="ts">
import { ref } from 'vue'
import { Plus, Search, Tag as TagIcon } from 'lucide-vue-next'
import type { LibraryActiveFilter, LibrarySort } from '@/api/types'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiSelect from '@/components/ui/UiSelect.vue'

defineProps<{
  tags: string[]
}>()

const q = defineModel<string>('q', { required: true })
const active = defineModel<LibraryActiveFilter>('active', { required: true })
const tag = defineModel<string>('tag', { required: true })
const sort = defineModel<LibrarySort>('sort', { required: true })
const perPage = defineModel<number>('perPage', { required: true })

const emit = defineEmits<{
  create: []
}>()

const activeOptions: Array<{ value: LibraryActiveFilter; label: string }> = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
]

const sortOptions: Array<{ value: LibrarySort; label: string }> = [
  { value: 'manual', label: 'Manual order' },
  { value: 'name', label: 'Name A–Z' },
  { value: '-name', label: 'Name Z–A' },
  { value: 'created', label: 'Oldest' },
  { value: '-created', label: 'Newest' },
  { value: 'sections', label: 'Fewest sections' },
  { value: '-sections', label: 'Most sections' },
]

const perPageOptions = [20, 50, 100].map((size) => ({ value: size, label: String(size) }))

// Chips are single-select: clicking the selected chip clears the tag filter.
function toggleTag(chip: string): void {
  tag.value = tag.value === chip ? '' : chip
}

const searchInput = ref<InstanceType<typeof UiInput> | null>(null)

defineExpose({
  focusSearch: (): void => searchInput.value?.focus(),
})
</script>

<template>
  <section
    aria-label="Library filters"
    class="flex flex-col gap-2"
  >
    <div class="flex flex-wrap items-center gap-2">
      <UiInput
        ref="searchInput"
        v-model="q"
        class="min-w-64 max-w-md flex-1"
        type="search"
        :icon="Search"
        placeholder="Filter libraries by name or description…"
      />

      <div
        class="inline-flex rounded-lg border border-border bg-surface-2 p-0.5"
        role="group"
        aria-label="Filter libraries by state"
      >
        <button
          v-for="option in activeOptions"
          :key="option.value"
          type="button"
          class="rounded-md px-3 py-1.5 text-[13px] font-medium transition-colors"
          :class="active === option.value ? 'bg-surface text-fg shadow-sm' : 'text-muted hover:text-fg'"
          :aria-pressed="active === option.value"
          @click="active = option.value"
        >
          {{ option.label }}
        </button>
      </div>

      <label class="flex items-center gap-1.5 text-[13px] text-muted">
        Sort
        <UiSelect
          id="library-sort"
          v-model="sort"
          class="w-40"
          :options="sortOptions"
        />
      </label>

      <label class="flex items-center gap-1.5 text-[13px] text-muted">
        Per page
        <UiSelect
          id="library-per-page"
          v-model="perPage"
          class="w-20"
          :options="perPageOptions"
        />
      </label>

      <UiButton
        variant="primary"
        class="ms-auto"
        @click="emit('create')"
      >
        <Plus
          class="size-4"
          aria-hidden="true"
        />
        New Library
      </UiButton>
    </div>

    <div
      v-if="tags.length > 0"
      class="flex items-center gap-1.5 overflow-x-auto pb-0.5"
      role="group"
      aria-label="Filter libraries by tag"
    >
      <span class="flex shrink-0 items-center gap-1 pr-0.5 text-[11px] uppercase tracking-wide text-faint">
        <TagIcon
          class="size-3"
          aria-hidden="true"
        />
        Tag
      </span>
      <button
        v-for="chip in tags"
        :key="chip"
        type="button"
        class="cursor-pointer"
        :aria-pressed="tag === chip"
        :aria-label="`Filter by tag ${chip}`"
        @click="toggleTag(chip)"
      >
        <UiBadge :tone="tag === chip ? 'accent' : 'neutral'">
          {{ chip }}
        </UiBadge>
      </button>
    </div>
  </section>
</template>
