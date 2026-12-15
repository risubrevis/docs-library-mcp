<script setup lang="ts">
import { computed, nextTick, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { LocationQueryRaw } from 'vue-router'
import { FlaskConical } from 'lucide-vue-next'
import { api, ApiError } from '@/api/client'
import type { Library } from '@/api/types'
import QueryPlayground from '@/components/QueryPlayground.vue'
import { useApi } from '@/composables/useApi'
import {
  DEFAULT_SEARCH_LIMIT as DEFAULT_LIMIT,
  DEFAULT_SEARCH_MAX_CHARS as DEFAULT_MAX_CHARS,
  MAX_SEARCH_MAX_CHARS,
  SEARCH_LIMIT_BOUNDS,
} from '@/composables/useSearch'
import { useQuerySync } from '@/composables/useQuerySync'

// Absent URL params resolve to these, and they ARE useSearch's exported
// built-in budget defaults (aliased on import), so a clean URL equals the
// documented search defaults and cannot drift from the normalization policy.
// The select lists active libraries only; the single page covers realistic
// local collections without paging UI.
const LIBRARY_OPTIONS_PARAMS = { active: 'active' as const, perPage: 100 }

const route = useRoute()
const router = useRouter()

const playground = ref<InstanceType<typeof QueryPlayground> | null>(null)

// Failures surface through the playground's banner with a retry that re-runs
// the same fetch.
const libraries = ref<Library[]>([])
const librariesState = useApi()
// Top-level refs unwrap in templates; reading them off the plain state object
// would hand raw Ref objects to the playground's props.
const loadingLibraries = librariesState.loading
const librariesError = librariesState.error

async function loadLibraries(): Promise<void> {
  const envelope = await librariesState.execute(() =>
    api.listLibrariesPage(LIBRARY_OPTIONS_PARAMS),
  )
  if (envelope !== undefined) {
    libraries.value = envelope.libraries
    await resolveDeepLinkedLibrary()
  }
}

// A deep-linked library outside the fetched options page (inactive or beyond
// the first 100 ids) would otherwise look unselected while the search stays
// scoped to it: fetch it once and append it so the select reflects the scope.
// An id that turns out not to exist converges the URL on the global scope,
// which is what the search will actually run against.
async function resolveDeepLinkedLibrary(): Promise<void> {
  const id = urlLibrary.value
  if (id === '' || libraries.value.some((library) => library.id === id)) {
    return
  }
  try {
    const found = await api.getLibrary(id)
    if (!libraries.value.some((library) => library.id === found.id)) {
      libraries.value = [...libraries.value, found]
    }
  } catch (cause) {
    if (cause instanceof ApiError && cause.status === 404) {
      urlLibrary.value = ''
    }
  }
}

function retryLibraries(): void {
  void loadLibraries()
}

// Number('abc') is NaN and Number('0') is 0, so both fall through the
// `raw || default` chain to the default while the garbage stays in the URL:
// the playground's write-back only fires when its normalized state differs
// from the prop, which never happens on a fresh mount for these cases. One
// guarded replace (value-checked, replace-only) collapses every garbage param
// through the binds' collapse-to-absent contract so a shared link converges on
// the budget the search actually uses. The bind setters snapshot route.query
// per write, so two sequential writes would resurrect one garbage param —
// hence a single consolidated replace instead of per-param writes.
// Number('abc') is NaN and Number('0') is 0, so both fall through the
// `raw || default` chain to the default while the garbage stays in the URL:
// the playground's write-back only fires when its normalized state differs
// from the prop, which never happens on a fresh mount for these cases. One
// guarded replace (value-checked, replace-only) collapses every garbage param
// through the binds' collapse-to-absent contract so a shared link converges on
// the budget the search actually uses. The bind setters snapshot route.query
// per write, so two sequential writes would resurrect one garbage param —
// hence a single consolidated replace instead of per-param writes. Running
// last and complete it also covers out-of-range budgets: clamping here (not
// only client-side in useSearch) is what keeps the URL, the form, and the
// request consistent for shared pathological links.
const BUDGET_CEILINGS = {
  limit: SEARCH_LIMIT_BOUNDS.max,
  max_chars: MAX_SEARCH_MAX_CHARS,
} as const

function convergeHydratedBudgets(): void {
  const next: LocationQueryRaw = { ...route.query }
  let changed = false
  for (const key of ['limit', 'max_chars'] as const) {
    const raw = route.query[key]
    if (typeof raw !== 'string' || raw === '') {
      continue
    }
    const parsed = Number(raw)
    const ceiling = BUDGET_CEILINGS[key]
    if (!Number.isFinite(parsed) || parsed <= 0) {
      delete next[key]
      changed = true
    } else if (parsed !== Math.floor(parsed) || parsed > ceiling) {
      next[key] = String(Math.min(Math.floor(parsed), ceiling))
      changed = true
    }
  }
  if (changed) {
    void router.replace({ query: next }).catch(() => undefined)
  }
}

// URL contract: ?q=&library=&limit=&max_chars= — defaults collapse into absent
// params so shared links replay the exact query while clean URLs stay clean.
const sync = useQuerySync(route, router, ['q', 'library', 'limit', 'max_chars'])
const urlQuery = sync.bind('q')
const urlLibrary = sync.bind('library')
const urlLimitParam = sync.bind('limit')
const urlMaxCharsParam = sync.bind('max_chars')

const limitModel = computed<number>({
  get: () => Number(urlLimitParam.value) || DEFAULT_LIMIT,
  set: (value) => {
    urlLimitParam.value = value === DEFAULT_LIMIT ? '' : String(value)
  },
})

const maxCharsModel = computed<number>({
  get: () => Number(urlMaxCharsParam.value) || DEFAULT_MAX_CHARS,
  set: (value) => {
    urlMaxCharsParam.value = value === DEFAULT_MAX_CHARS ? '' : String(value)
  },
})

// The query input gets focus on mount; a shared result link (?q=…) additionally
// runs the hydrated query exactly once, one tick after the playground mirrored
// its props into its composable state.
onMounted(() => {
  convergeHydratedBudgets()
  void loadLibraries()
  playground.value?.focusQuery()
  if (urlQuery.value.trim() === '') {
    return
  }
  nextTick(() => {
    void playground.value?.run()
  })
})
</script>

<template>
  <div class="mx-auto flex w-full max-w-6xl flex-col gap-5 px-8 py-6">
    <header class="flex items-center gap-3">
      <div class="flex size-9 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-text">
        <FlaskConical
          class="size-4.5"
          aria-hidden="true"
        />
      </div>
      <div class="min-w-0">
        <h1 class="text-lg font-semibold text-fg">
          Search playground
        </h1>
        <p class="text-[13px] text-muted">
          Probe BM25 ranking and preview the exact
          <code class="rounded bg-surface-2 px-1 py-0.5 font-mono text-xs text-accent-text">query_docs</code>
          markdown that MCP clients receive.
        </p>
      </div>
    </header>

    <QueryPlayground
      ref="playground"
      v-model:query="urlQuery"
      v-model:library-id="urlLibrary"
      v-model:limit="limitModel"
      v-model:max-chars="maxCharsModel"
      :libraries="libraries"
      :loading-libraries="loadingLibraries"
      :libraries-error="librariesError"
      @retry-libraries="retryLibraries"
    />
  </div>
</template>
