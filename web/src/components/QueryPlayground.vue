<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import {
  Check,
  Copy,
  Hash,
  Info,
  ListOrdered,
  RotateCcw,
  Search,
  SearchX,
  SlidersHorizontal,
  SquareTerminal,
  Star,
} from 'lucide-vue-next'
import MarkdownView from '@/components/MarkdownView.vue'
import PagerNav from '@/components/PagerNav.vue'
import QuerySearchState from '@/components/QuerySearchState.vue'
import UiBadge from '@/components/ui/UiBadge.vue'
import UiBanner from '@/components/ui/UiBanner.vue'
import UiButton from '@/components/ui/UiButton.vue'
import UiEmptyState from '@/components/ui/UiEmptyState.vue'
import UiInput from '@/components/ui/UiInput.vue'
import UiSelect from '@/components/ui/UiSelect.vue'
import {
  SEARCH_LIMIT_BOUNDS,
  SEARCH_MAX_CHARS_BOUNDS,
  useSearch,
} from '@/composables/useSearch'
import type { Library } from '@/api/types'

const BREADCRUMB_SEPARATOR = ' > '
const COPIED_RESET_DELAY_MS = 1500

const props = defineProps<{
  // Controlled fields owned by the parent view (the search page mirrors them
  // to the URL). An empty query or libraryId searches across all active
  // libraries.
  query: string
  libraryId: string
  // Budget fields arrive normalized by useSearch; out-of-range or malformed
  // URL values are written back so shared links converge on the used budget.
  limit: number
  maxChars: number
  libraries: Library[]
  loadingLibraries?: boolean
  librariesError?: string | null
}>()

const emit = defineEmits<{
  'update:query': [value: string]
  'update:libraryId': [value: string]
  'update:limit': [value: number]
  'update:maxChars': [value: number]
  retryLibraries: []
}>()

const search = useSearch()
const {
  query: searchQuery,
  limit: searchLimit,
  maxChars: searchMaxChars,
  offset,
  response,
  results,
  canPrev,
  canNext,
  loading: searching,
  error: searchError,
  setLimit,
  setMaxChars,
  nextPage,
  prevPage,
  run,
} = search

// The parent view owns the form state (single source of truth at the URL);
// the composable mirrors the props so its requests and offset paging stay in
// step. Guarded writes keep the prop→URL→prop round trip a no-op when both
// sides already agree.
watch(
  () => props.query,
  (value) => {
    if (searchQuery.value !== value) {
      searchQuery.value = value
    }
  },
  { immediate: true },
)

watch(
  () => props.libraryId,
  (value) => {
    search.libraryId.value = value
  },
  { immediate: true },
)

watch(
  () => props.limit,
  (value) => {
    if (searchLimit.value !== value) {
      setLimit(value)
      // Write back the clamped value so a malformed or out-of-range link
      // converges on the budget the UI actually uses.
      emit('update:limit', searchLimit.value)
    }
  },
  { immediate: true },
)

watch(
  () => props.maxChars,
  (value) => {
    if (searchMaxChars.value !== value) {
      setMaxChars(value)
      emit('update:maxChars', searchMaxChars.value)
    }
  },
  { immediate: true },
)

// The input reads the mirrored composable state and reports typing upward so
// the parent records it in the URL.
const queryModel = computed<string>({
  get: () => searchQuery.value,
  set: (value) => {
    if (searchQuery.value !== value) {
      searchQuery.value = value
      emit('update:query', value)
    }
  },
})

const markdownTab = ref<'rendered' | 'raw'>('rendered')
const copied = ref(false)
let copiedTimer: ReturnType<typeof setTimeout> | undefined

const queryInput = ref<InstanceType<typeof UiInput> | null>(null)

const librarySelectOptions = computed(() => [
  { value: '', label: '(All active libraries)' },
  ...props.libraries.map((library) => ({
    value: library.id,
    // Deep-linked libraries fetched one-off may be inactive; the suffix keeps
    // the scope honest while they are selectable.
    label: `${library.name} · v${library.version}${library.is_active ? '' : ' · inactive'}`,
  })),
])

const selectedLibrary = computed(
  () => props.libraries.find((library) => library.id === props.libraryId) ?? null,
)

const libraryHint = computed(() =>
  selectedLibrary.value
    ? `${selectedLibrary.value.section_count} sections indexed`
    : 'Searches all active libraries',
)

const canSearch = computed(() => searchQuery.value.trim() !== '')

// X and Y follow the offset contract: X = offset + 1, Y = offset + shown rows.
// The window reads the echoed response offset first (falling back to the local
// offset for older responses without the echo) so while a typed query has not
// run yet — resetting the local offset — the label still describes the results
// actually on screen.
const resultsPageLabel = computed(() => {
  if (response.value === null) {
    return ''
  }
  const shownOffset = response.value.offset ?? offset.value
  const start = shownOffset + 1
  const end = shownOffset + results.value.length
  const noun = response.value.total_found === 1 ? 'match' : 'matches'
  return `Showing ${start}–${end} of ${response.value.total_found} ${noun}`
})

function selectLibrary(value: string | number | undefined): void {
  emit('update:libraryId', value === undefined ? '' : String(value))
}

function breadcrumbParts(breadcrumb: string): { text: string; last: boolean }[] {
  const segments = breadcrumb.split(BREADCRUMB_SEPARATOR)
  return segments.map((text, position) => ({ text, last: position === segments.length - 1 }))
}

function formatScore(score: number): string {
  return score.toFixed(3)
}

function inputNumber(event: Event): number {
  const target = event.target
  return target instanceof HTMLInputElement ? Number(target.value) : Number.NaN
}

// Vue skips re-binding an input when the bound value did not change, so a
// normalized budget ("25" → "10", cleared field → default) would otherwise
// leave the stale text on screen; restore the display imperatively.
function syncNumberInput(event: Event, value: number): void {
  const target = event.target
  if (target instanceof HTMLInputElement && target.value !== String(value)) {
    target.value = String(value)
  }
}

function changeLimit(event: Event): void {
  setLimit(inputNumber(event))
  syncNumberInput(event, searchLimit.value)
  emit('update:limit', searchLimit.value)
}

function changeMaxChars(event: Event): void {
  setMaxChars(inputNumber(event))
  syncNumberInput(event, searchMaxChars.value)
  emit('update:maxChars', searchMaxChars.value)
}

async function runSearch(): Promise<void> {
  if (!canSearch.value || searching.value) {
    return
  }
  await run()
}

function changePage(direction: 'next' | 'prev'): void {
  if (searching.value) {
    return
  }
  if (direction === 'next' ? !canNext.value : !canPrev.value) {
    return
  }
  if (direction === 'next') {
    nextPage()
  } else {
    prevPage()
  }
  void runSearch()
}

async function copyMarkdown(): Promise<void> {
  if (response.value === null) {
    return
  }
  try {
    await navigator.clipboard.writeText(response.value.markdown)
    copied.value = true
    if (copiedTimer !== undefined) {
      clearTimeout(copiedTimer)
    }
    copiedTimer = setTimeout(() => {
      copied.value = false
    }, COPIED_RESET_DELAY_MS)
  } catch {
    // Clipboard access can be denied; keep the button in its idle state.
  }
}

onUnmounted(() => {
  if (copiedTimer !== undefined) {
    clearTimeout(copiedTimer)
  }
})

defineExpose({
  // Programmatic entry point for the search page: shared links auto-run the
  // hydrated query once after the form state has settled.
  run: runSearch,
  focusQuery: (): void => queryInput.value?.focus(),
})
</script>

<template>
  <section
    aria-label="Query playground"
    class="flex flex-col gap-5"
  >
    <UiBanner
      v-if="librariesError"
      tone="danger"
      :dismissible="false"
    >
      <div class="flex items-center gap-2">
        <span class="min-w-0 flex-1 break-words">{{ librariesError }}</span>
        <UiButton
          variant="outline"
          size="sm"
          @click="emit('retryLibraries')"
        >
          <RotateCcw
            class="size-3.5"
            aria-hidden="true"
          />
          Retry
        </UiButton>
      </div>
    </UiBanner>

    <form
      class="flex flex-col gap-4 rounded-lg border border-border bg-surface p-5"
      novalidate
      @submit.prevent="runSearch"
    >
      <div class="flex flex-col gap-4 md:flex-row">
        <UiSelect
          id="search-library"
          class="min-w-0 flex-1"
          label="Library"
          :options="librarySelectOptions"
          :model-value="libraryId"
          :disabled="Boolean(loadingLibraries) && libraries.length === 0"
          :hint="libraryHint"
          @update:model-value="selectLibrary"
        />

        <div class="flex w-full flex-col gap-1 md:w-28">
          <label
            class="flex items-center gap-1.5 text-[13px] font-medium text-muted"
            for="search-limit"
          >
            <SlidersHorizontal
              class="size-3.5"
              aria-hidden="true"
            />
            Limit
          </label>
          <input
            id="search-limit"
            :value="limit"
            :min="SEARCH_LIMIT_BOUNDS.min"
            :max="SEARCH_LIMIT_BOUNDS.max"
            step="1"
            type="number"
            class="h-9 w-full rounded-md border border-border bg-surface px-2 text-center text-sm text-fg transition-colors focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
            @change="changeLimit"
          >
          <p class="text-[11px] text-faint">
            Sections returned (1–{{ SEARCH_LIMIT_BOUNDS.max }})
          </p>
        </div>

        <div class="flex w-full flex-col gap-1 md:w-32">
          <label
            class="flex items-center gap-1.5 text-[13px] font-medium text-muted"
            for="search-max-chars"
          >
            <SquareTerminal
              class="size-3.5"
              aria-hidden="true"
            />
            Max chars
          </label>
          <input
            id="search-max-chars"
            :value="maxChars"
            :min="SEARCH_MAX_CHARS_BOUNDS.min"
            type="number"
            class="h-9 w-full rounded-md border border-border bg-surface px-2 text-center text-sm text-fg transition-colors focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
            @change="changeMaxChars"
          >
          <p class="text-[11px] text-faint">
            Character budget
          </p>
        </div>
      </div>

      <div class="flex flex-col gap-4 sm:flex-row">
        <UiInput
          ref="queryInput"
          v-model="queryModel"
          class="min-w-0 flex-1"
          type="search"
          label="Query"
          :icon="Search"
          placeholder="e.g. &quot;watcher lifecycle&quot;, router guards, watch*"
          data-testid="search-query"
        />
        <UiButton
          type="submit"
          variant="primary"
          class="shrink-0 self-end"
          :loading="searching"
          :disabled="!canSearch"
        >
          <Search
            v-if="!searching"
            class="size-4"
            aria-hidden="true"
          />
          {{ searching ? 'Searching…' : 'Run search' }}
        </UiButton>
      </div>
    </form>

    <!-- Pre-search states span the full page width; the results + markdown
         side-panel grid only kicks in once a response exists. -->
    <div
      v-if="response === null"
      class="flex min-w-0 flex-col gap-5"
    >
      <QuerySearchState
        :error="searchError"
        :searching="searching"
      />

      <div
        v-if="!searching"
        class="flex flex-col items-center gap-4 py-8 text-center"
      >
        <UiEmptyState
          :icon="Search"
          title="Nothing searched yet"
          description="Type a query — optionally narrow it to one library first — and inspect how it ranks before handing it to agents."
        />
        <ol class="flex flex-col items-start gap-2 text-left text-sm text-muted">
          <li class="flex items-center gap-2.5">
            <span class="flex size-5 shrink-0 items-center justify-center rounded-full bg-accent-soft font-mono text-[11px] font-semibold text-accent-text">1</span>
            Pick a library, or leave it empty to search all active libraries
          </li>
          <li class="flex items-center gap-2.5">
            <span class="flex size-5 shrink-0 items-center justify-center rounded-full bg-accent-soft font-mono text-[11px] font-semibold text-accent-text">2</span>
            Type a query — FTS5 MATCH syntax such as
            <code class="rounded bg-surface-2 px-1 font-mono text-xs text-accent-text">watch*</code>
            is honored
          </li>
          <li class="flex items-center gap-2.5">
            <span class="flex size-5 shrink-0 items-center justify-center rounded-full bg-accent-soft font-mono text-[11px] font-semibold text-accent-text">3</span>
            Tune Limit and Max chars to probe the output budget
          </li>
        </ol>
      </div>
    </div>

    <div
      v-else
      class="grid min-w-0 gap-5 xl:grid-cols-[minmax(0,1fr)_minmax(320px,360px)] xl:items-start"
    >
      <div class="flex min-w-0 flex-col gap-5">
        <QuerySearchState
          :error="searchError"
          :searching="searching"
        />

        <section
          v-if="results.length > 0"
          class="flex flex-col gap-3"
          aria-label="Search results"
        >
          <div class="flex flex-wrap items-center justify-between gap-2 px-1">
            <PagerNav
              v-if="response !== null && response.total_found > 0 && (canPrev || canNext)"
              :can-prev="canPrev"
              :can-next="canNext"
              :label="resultsPageLabel"
              @prev="changePage('prev')"
              @next="changePage('next')"
            />
            <p
              v-else-if="response !== null && response.total_found > 0"
              class="min-w-0 px-1 text-[12px] text-muted tabular-nums"
            >
              {{ resultsPageLabel }}
            </p>
            <p class="flex items-center gap-1.5 text-xs text-faint">
              <Info
                class="size-3.5"
                aria-hidden="true"
              />
              Best first · lower BM25 score is more relevant
            </p>
          </div>

          <UiBanner
            v-if="response?.truncated"
            tone="warning"
            :dismissible="false"
          >
            Results were truncated to fit the character budget — raise
            <span class="font-medium">Max chars</span>
            or narrow the query to keep more sections intact.
          </UiBanner>

          <article
            v-for="(result, index) in results"
            :key="`${result.section_id}-${offset}`"
            class="rounded-lg border border-border bg-surface p-4 transition-colors hover:border-border-strong"
          >
            <div class="flex items-start justify-between gap-3">
              <h3 class="flex min-w-0 flex-wrap items-center gap-1 text-sm leading-5">
                <UiBadge
                  v-for="part in breadcrumbParts(result.breadcrumb)"
                  :key="`${result.section_id}-${part.text}`"
                  tone="neutral"
                  class="min-w-0 break-words"
                >
                  {{ part.text }}
                </UiBadge>
              </h3>
              <UiBadge
                tone="accent"
                class="shrink-0 font-mono"
              >
                #{{ offset + index + 1 }}
              </UiBadge>
            </div>

            <div class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-[11px] text-faint">
              <span class="flex items-center gap-1">
                <ListOrdered
                  class="size-3.5"
                  aria-hidden="true"
                />
                {{ result.library_name }}
              </span>
              <span class="flex items-center gap-1">
                <Hash
                  class="size-3.5"
                  aria-hidden="true"
                />
                section {{ result.section_id }}
              </span>
              <span
                class="flex items-center gap-1"
                title="BM25 score in rank order; lower means more relevant"
              >
                <Star
                  class="size-3.5"
                  aria-hidden="true"
                />
                score
                <span class="font-mono text-muted">{{ formatScore(result.score) }}</span>
              </span>
            </div>

            <div class="mt-3 border-t border-border pt-3">
              <MarkdownView :text="result.content" />
            </div>
          </article>
        </section>

        <UiEmptyState
          v-else-if="!searching"
          :icon="SearchX"
          title="No matches found"
          description="No section matched this query. Try fewer words, different terms, or prefix matching with an asterisk."
        />
      </div>

      <div class="min-w-0 xl:sticky xl:top-6">
        <section
          v-if="response !== null && response.markdown !== ''"
          class="overflow-hidden rounded-lg border border-border bg-surface"
        >
          <header class="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-surface-2 px-4 py-2.5">
            <div class="flex min-w-0 items-center gap-2">
              <SquareTerminal
                class="size-4 shrink-0 text-accent-text"
                aria-hidden="true"
              />
              <div class="min-w-0">
                <h3 class="text-sm font-semibold text-fg">
                  query_docs markdown
                </h3>
                <p class="text-[11px] text-faint">
                  Exactly the output MCP clients receive
                </p>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <div class="flex rounded-lg border border-border bg-surface p-0.5">
                <button
                  type="button"
                  class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
                  :class="markdownTab === 'rendered' ? 'bg-accent text-white' : 'text-muted hover:text-fg'"
                  @click="markdownTab = 'rendered'"
                >
                  Rendered
                </button>
                <button
                  type="button"
                  class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
                  :class="markdownTab === 'raw' ? 'bg-accent text-white' : 'text-muted hover:text-fg'"
                  @click="markdownTab = 'raw'"
                >
                  Raw
                </button>
              </div>
              <UiButton
                variant="outline"
                size="sm"
                @click="copyMarkdown"
              >
                <Check
                  v-if="copied"
                  class="size-3.5 text-accent-text"
                  aria-hidden="true"
                />
                <Copy
                  v-else
                  class="size-3.5"
                  aria-hidden="true"
                />
                {{ copied ? 'Copied' : 'Copy' }}
              </UiButton>
            </div>
          </header>
          <div class="p-4">
            <MarkdownView
              v-if="markdownTab === 'rendered'"
              :text="response.markdown"
            />
            <pre
              v-else
              class="overflow-x-auto whitespace-pre-wrap break-words rounded-md border border-border bg-code-bg p-3 font-mono text-xs leading-relaxed text-code-fg"
            >{{ response.markdown }}</pre>
          </div>
        </section>
      </div>
    </div>
  </section>
</template>
