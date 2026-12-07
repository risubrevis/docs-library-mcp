<script setup lang="ts">
import { computed, onUnmounted, ref } from 'vue'
import {
  ChevronRight,
  Check,
  Copy,
  FlaskConical,
  Hash,
  Info,
  Library,
  ListOrdered,
  LoaderCircle,
  RotateCcw,
  Scissors,
  Search,
  SearchX,
  SlidersHorizontal,
  SquareTerminal,
  Star,
  TextSearch,
  TriangleAlert,
} from 'lucide-vue-next'
import MarkdownView from '@/components/MarkdownView.vue'
import {
  SEARCH_LIMIT_BOUNDS,
  SEARCH_MAX_CHARS_BOUNDS,
  useSearch,
} from '@/composables/useSearch'
import { useLibraries } from '@/composables/useLibraries'

const BREADCRUMB_SEPARATOR = ' > '
const COPIED_RESET_DELAY_MS = 1500

const librariesStore = useLibraries()
const search = useSearch()

const {
  libraries,
  loading: loadingLibraries,
  error: librariesError,
  refresh: refreshLibraries,
} = librariesStore
const {
  libraryId,
  query,
  limit,
  maxChars,
  response,
  results,
  loading: searching,
  error: searchError,
  setLimit,
  setMaxChars,
  run,
} = search

const markdownTab = ref<'rendered' | 'raw'>('rendered')
const copied = ref(false)
let copiedTimer: ReturnType<typeof setTimeout> | undefined

void refreshLibraries()

const canSearch = computed(() => libraryId.value !== '' && query.value.trim() !== '')

const selectedLibrary = computed(
  () => libraries.value.find((library) => library.id === libraryId.value) ?? null,
)

// `total_found` counts rows before budget packing, so fewer shown results with
// the same total means packing dropped sections to honor max_chars.
const resultsMeta = computed(() => {
  if (response.value === null) {
    return ''
  }
  const found = response.value.total_found
  return results.value.length === found
    ? `${found} matched section${found === 1 ? '' : 's'}`
    : `showing ${results.value.length} of ${found} matched sections`
})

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
  syncNumberInput(event, limit.value)
}

function changeMaxChars(event: Event): void {
  setMaxChars(inputNumber(event))
  syncNumberInput(event, maxChars.value)
}

async function runSearch(): Promise<void> {
  if (!canSearch.value || searching.value) {
    return
  }
  await run()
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
</script>

<template>
  <div class="flex flex-col gap-4">
    <header class="flex items-start gap-3">
      <div
        class="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-teal-50 text-teal-600"
      >
        <FlaskConical class="h-5 w-5" />
      </div>
      <div class="min-w-0">
        <h1 class="text-lg font-semibold text-zinc-900">
          Search playground
        </h1>
        <p class="mt-0.5 text-sm text-zinc-500">
          Probe BM25 ranking and preview the exact
          <code class="rounded bg-zinc-100 px-1 py-0.5 font-mono text-xs text-teal-700">query_docs</code>
          markdown that MCP clients receive.
        </p>
      </div>
    </header>

    <div
      v-if="librariesError"
      class="flex items-center justify-between gap-3 rounded-xl border border-red-200 bg-red-50 px-4 py-2.5"
    >
      <p class="min-w-0 break-words text-sm text-red-700">
        {{ librariesError }}
      </p>
      <button
        type="button"
        class="flex shrink-0 items-center gap-1.5 rounded-md border border-red-300 px-2.5 py-1 text-xs font-medium text-red-700 transition-colors hover:bg-red-100"
        @click="refreshLibraries"
      >
        <RotateCcw class="h-3.5 w-3.5" />
        Retry
      </button>
    </div>

    <form
      class="flex flex-col gap-4 rounded-xl border border-zinc-200 bg-white p-4 shadow-sm"
      @submit.prevent="runSearch"
    >
      <div class="flex flex-col gap-4 md:flex-row">
        <div class="flex min-w-0 flex-col gap-1.5 md:flex-1">
          <label
            class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-zinc-500"
            for="search-library"
          >
            <Library class="h-3.5 w-3.5" />
            Library
          </label>
          <select
            id="search-library"
            v-model="libraryId"
            :disabled="loadingLibraries && libraries.length === 0"
            class="h-9 w-full rounded-md border border-zinc-300 bg-white px-3 text-sm text-zinc-900 transition-colors focus:border-teal-500 focus:outline-none focus:ring-2 focus:ring-teal-100 disabled:bg-zinc-50"
          >
            <option
              value=""
              disabled
            >
              {{ loadingLibraries && libraries.length === 0 ? 'Loading libraries…' : 'Select a library…' }}
            </option>
            <option
              v-for="library in libraries"
              :key="library.id"
              :value="library.id"
            >
              {{ library.name }} · v{{ library.version }}
            </option>
          </select>
          <p class="text-[11px] text-zinc-400">
            {{ selectedLibrary ? `${selectedLibrary.section_count} sections indexed` : 'Active libraries only' }}
          </p>
        </div>

        <div class="flex w-28 shrink-0 flex-col gap-1.5">
          <label
            class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-zinc-500"
            for="search-limit"
          >
            <SlidersHorizontal class="h-3.5 w-3.5" />
            Limit
          </label>
          <input
            id="search-limit"
            :value="limit"
            :min="SEARCH_LIMIT_BOUNDS.min"
            :max="SEARCH_LIMIT_BOUNDS.max"
            step="1"
            type="number"
            class="h-9 rounded-md border border-zinc-300 bg-white px-2 text-center text-sm text-zinc-900 transition-colors focus:border-teal-500 focus:outline-none focus:ring-2 focus:ring-teal-100"
            @change="changeLimit"
          >
          <p class="text-[11px] text-zinc-400">
            Sections returned (1–10)
          </p>
        </div>

        <div class="flex w-32 shrink-0 flex-col gap-1.5">
          <label
            class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-zinc-500"
            for="search-max-chars"
          >
            <SquareTerminal class="h-3.5 w-3.5" />
            Max chars
          </label>
          <input
            id="search-max-chars"
            :value="maxChars"
            :min="SEARCH_MAX_CHARS_BOUNDS.min"
            step="100"
            type="number"
            class="h-9 rounded-md border border-zinc-300 bg-white px-2 text-center text-sm text-zinc-900 transition-colors focus:border-teal-500 focus:outline-none focus:ring-2 focus:ring-teal-100"
            @change="changeMaxChars"
          >
          <p class="text-[11px] text-zinc-400">
            Character budget
          </p>
        </div>
      </div>

      <div class="flex flex-col gap-4 sm:flex-row">
        <div class="flex min-w-0 flex-1 flex-col gap-1.5">
          <label
            class="flex items-center gap-1.5 text-xs font-medium uppercase tracking-wide text-zinc-500"
            for="search-query"
          >
            <TextSearch class="h-3.5 w-3.5" />
            Query
          </label>
          <input
            id="search-query"
            v-model="query"
            type="search"
            placeholder="e.g. &quot;watcher lifecycle&quot;, router guards, watch*"
            class="h-9 w-full rounded-md border border-zinc-300 bg-white px-3 text-sm text-zinc-900 transition-colors placeholder:text-zinc-400 focus:border-teal-500 focus:outline-none focus:ring-2 focus:ring-teal-100"
          >
        </div>
        <button
          type="submit"
          :disabled="!canSearch || searching"
          class="flex h-9 shrink-0 items-center justify-center gap-2 self-end rounded-md px-4 text-sm font-medium text-white transition-colors"
          :class="canSearch && !searching ? 'bg-teal-600 hover:bg-teal-700' : 'cursor-not-allowed bg-teal-600/50'"
        >
          <LoaderCircle
            v-if="searching"
            class="h-4 w-4 animate-spin"
          />
          <Search
            v-else
            class="h-4 w-4"
          />
          {{ searching ? 'Searching…' : 'Run search' }}
        </button>
      </div>
    </form>

    <div
      v-if="searchError"
      class="flex items-start gap-2.5 rounded-xl border border-red-200 bg-red-50 px-4 py-3"
    >
      <TriangleAlert class="mt-0.5 h-4 w-4 shrink-0 text-red-600" />
      <p class="min-w-0 break-words text-sm text-red-700">
        {{ searchError }}
      </p>
    </div>

    <div
      v-if="searching"
      class="flex items-center gap-2 px-1 text-sm text-zinc-500"
    >
      <LoaderCircle class="h-4 w-4 animate-spin text-teal-600" />
      Searching…
    </div>

    <section
      v-if="results.length > 0"
      class="flex flex-col gap-3"
      aria-label="Search results"
    >
      <div class="flex flex-wrap items-center justify-between gap-2 px-1">
        <p class="flex items-center gap-1.5 text-sm font-medium text-zinc-700">
          <ListOrdered class="h-4 w-4 text-teal-600" />
          {{ resultsMeta }}
        </p>
        <p class="flex items-center gap-1.5 text-xs text-zinc-400">
          <Info class="h-3.5 w-3.5" />
          Best first · lower BM25 score is more relevant
        </p>
      </div>

      <div
        v-if="response?.truncated"
        class="flex items-start gap-2.5 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3"
      >
        <Scissors class="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
        <p class="min-w-0 text-sm text-amber-800">
          Results were truncated to fit the character budget — raise
          <span class="font-medium">Max chars</span>
          or narrow the query to keep more sections intact.
        </p>
      </div>

      <article
        v-for="(result, index) in results"
        :key="result.section_id"
        class="rounded-xl border border-zinc-200 bg-white p-4 shadow-sm"
      >
        <div class="flex items-start justify-between gap-3">
          <h3 class="flex min-w-0 flex-wrap items-center gap-x-1 text-sm leading-5">
            <template
              v-for="(part, position) in breadcrumbParts(result.breadcrumb)"
              :key="`${result.section_id}-${position}`"
            >
              <ChevronRight
                v-if="position > 0"
                class="h-3.5 w-3.5 shrink-0 text-zinc-300"
                aria-hidden="true"
              />
              <span
                class="min-w-0 break-words"
                :class="part.last ? 'font-medium text-zinc-900' : 'text-zinc-500'"
              >
                {{ part.text }}
              </span>
            </template>
          </h3>
          <span
            class="shrink-0 rounded-full bg-teal-50 px-2 py-0.5 font-mono text-xs font-medium text-teal-700"
          >
            #{{ index + 1 }}
          </span>
        </div>

        <div class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-zinc-400">
          <span class="flex items-center gap-1">
            <Hash class="h-3.5 w-3.5" />
            section {{ result.section_id }}
          </span>
          <span
            class="flex items-center gap-1"
            title="BM25 score in rank order; lower means more relevant"
          >
            <Star class="h-3.5 w-3.5" />
            score
            <span class="font-mono text-zinc-500">{{ formatScore(result.score) }}</span>
          </span>
        </div>

        <div class="mt-3 border-t border-zinc-100 pt-3">
          <MarkdownView :text="result.content" />
        </div>
      </article>
    </section>

    <section
      v-else-if="response !== null"
      class="flex flex-col items-center gap-3 rounded-xl border border-dashed border-zinc-300 bg-white p-12 text-center"
    >
      <SearchX class="h-10 w-10 text-zinc-300" />
      <div class="space-y-1">
        <h2 class="text-lg font-semibold text-zinc-900">
          No matches found
        </h2>
        <p class="text-sm text-zinc-500">
          No section matched this query. Try fewer words, different terms, or prefix matching
          with an asterisk.
        </p>
      </div>
    </section>

    <section
      v-else-if="!searching"
      class="flex flex-col items-center gap-4 rounded-xl border border-dashed border-zinc-300 bg-white p-12 text-center"
    >
      <Search class="h-10 w-10 text-zinc-300" />
      <div class="space-y-1">
        <h2 class="text-lg font-semibold text-zinc-900">
          Nothing searched yet
        </h2>
        <p class="text-sm text-zinc-500">
          Pick a library, type a query, and inspect how it ranks before handing it to agents.
        </p>
      </div>
      <ol class="flex flex-col items-start gap-2 text-left text-sm text-zinc-600">
        <li class="flex items-center gap-2.5">
          <span
            class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-teal-50 font-mono text-[11px] font-semibold text-teal-700"
          >
            1
          </span>
          Select a library to search within
        </li>
        <li class="flex items-center gap-2.5">
          <span
            class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-teal-50 font-mono text-[11px] font-semibold text-teal-700"
          >
            2
          </span>
          Type a query — FTS5 MATCH syntax such as
          <code class="rounded bg-zinc-100 px-1 font-mono text-xs text-teal-700">watch*</code>
          is honored
        </li>
        <li class="flex items-center gap-2.5">
          <span
            class="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-teal-50 font-mono text-[11px] font-semibold text-teal-700"
          >
            3
          </span>
          Tune Limit and Max chars to probe the output budget
        </li>
      </ol>
    </section>

    <section
      v-if="response !== null && response.markdown !== ''"
      class="overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-sm"
    >
      <header
        class="flex flex-wrap items-center justify-between gap-2 border-b border-zinc-200 bg-zinc-50/60 px-4 py-2.5"
      >
        <div class="flex min-w-0 items-center gap-2">
          <SquareTerminal class="h-4 w-4 shrink-0 text-teal-600" />
          <div class="min-w-0">
            <h2 class="text-sm font-semibold text-zinc-900">
              query_docs markdown
            </h2>
            <p class="text-[11px] text-zinc-400">
              Exactly the output MCP clients receive
            </p>
          </div>
        </div>
        <div class="flex shrink-0 items-center gap-2">
          <div class="flex rounded-lg border border-zinc-200 bg-white p-0.5">
            <button
              type="button"
              class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
              :class="markdownTab === 'rendered' ? 'bg-teal-600 text-white' : 'text-zinc-500 hover:text-zinc-900'"
              @click="markdownTab = 'rendered'"
            >
              Rendered
            </button>
            <button
              type="button"
              class="rounded-md px-2.5 py-1 text-xs font-medium transition-colors"
              :class="markdownTab === 'raw' ? 'bg-teal-600 text-white' : 'text-zinc-500 hover:text-zinc-900'"
              @click="markdownTab = 'raw'"
            >
              Raw
            </button>
          </div>
          <button
            type="button"
            class="flex items-center gap-1.5 rounded-md border border-zinc-300 bg-white px-2.5 py-1 text-xs font-medium text-zinc-700 transition-colors hover:bg-zinc-50"
            @click="copyMarkdown"
          >
            <Check
              v-if="copied"
              class="h-3.5 w-3.5 text-teal-600"
            />
            <Copy
              v-else
              class="h-3.5 w-3.5"
            />
            {{ copied ? 'Copied' : 'Copy' }}
          </button>
        </div>
      </header>
      <div class="p-4">
        <MarkdownView
          v-if="markdownTab === 'rendered'"
          :text="response.markdown"
        />
        <pre
          v-else
          class="overflow-x-auto whitespace-pre-wrap break-words rounded-md bg-zinc-950 p-3 font-mono text-xs leading-relaxed text-zinc-100"
        >{{ response.markdown }}</pre>
      </div>
    </section>
  </div>
</template>
