<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import type { Component } from 'vue'
import {
  FileUp,
  House,
  Library as LibraryIcon,
  Plus,
  Search,
  SunMoon,
  TriangleAlert,
} from 'lucide-vue-next'
import { api } from '@/api/client'
import type { Library } from '@/api/types'
import { useBodyScrollLock, useOverlayStack } from '@/composables/useOverlayUi'
import { useTheme } from '@/composables/useTheme'
import { requestCreateLibrary } from '@/composables/useUiIntent'
import { captureSavedFocus, restoreFocus, trapFocus } from '@/utils/focusTrap'

const visible = defineModel<boolean>()

interface PaletteEntry {
  key: string
  group: 'Commands' | 'Libraries'
  label: string
  // Extra filter text beyond the visible label (library description/version).
  search: string
  icon: Component
  version?: string
  sectionCount?: number
  run: () => void
}

const router = useRouter()
const { cycle } = useTheme()

const inputEl = ref<HTMLInputElement | null>(null)
const cardEl = ref<HTMLElement | null>(null)
const listEl = ref<HTMLElement | null>(null)
const query = ref('')
const selectedIndex = ref(0)
const libraries = ref<Library[]>([])
const librariesFailed = ref(false)
let loadToken = 0

const commandEntries = computed<PaletteEntry[]>(() => [
  {
    key: 'command:go-home',
    group: 'Commands',
    label: 'Go to Home',
    search: 'Go to Home',
    icon: House,
    run: () => void router.push('/'),
  },
  {
    key: 'command:go-search',
    group: 'Commands',
    label: 'Go to Search',
    search: 'Go to Search playground query',
    icon: Search,
    run: () => void router.push('/search'),
  },
  {
    key: 'command:go-import',
    group: 'Commands',
    label: 'Go to Import',
    search: 'Go to Import',
    icon: FileUp,
    run: () => void router.push('/import'),
  },
  {
    key: 'command:new-library',
    group: 'Commands',
    label: 'New library',
    search: 'New library create',
    icon: Plus,
    run: () => {
      void router.push('/')
      requestCreateLibrary()
    },
  },
  {
    key: 'command:toggle-theme',
    group: 'Commands',
    label: 'Toggle theme',
    search: 'Toggle theme dark light',
    icon: SunMoon,
    run: () => cycle(),
  },
])

const libraryEntries = computed<PaletteEntry[]>(() =>
  libraries.value.map((library) => ({
    key: `library:${library.id}`,
    group: 'Libraries' as const,
    label: library.name,
    search: `${library.name} ${library.description} ${library.version}`,
    icon: LibraryIcon,
    version: library.version,
    sectionCount: library.section_count,
    run: () => void router.push(`/libraries/${encodeURIComponent(library.id)}`),
  })),
)

const filtered = computed<PaletteEntry[]>(() => {
  const entries = [...commandEntries.value, ...libraryEntries.value]
  const needle = query.value.trim().toLowerCase()
  if (needle === '') {
    return entries
  }
  return entries.filter((entry) => entry.search.toLowerCase().includes(needle))
})

watch(filtered, () => {
  selectedIndex.value = 0
})

function moveSelection(delta: number): void {
  const total = filtered.value.length
  if (total === 0) {
    return
  }
  selectedIndex.value = (selectedIndex.value + delta + total) % total
}

watch(selectedIndex, () => {
  const row = listEl.value?.querySelector('[data-selected="true"]')
  if (row !== null && typeof row.scrollIntoView === 'function') {
    row.scrollIntoView({ block: 'nearest' })
  }
})

function execute(entry: PaletteEntry | undefined): void {
  if (entry === undefined) {
    return
  }
  visible.value = false
  entry.run()
}

function onKeydown(event: KeyboardEvent): void {
  if (event.key === 'Escape') {
    // Only the frontmost overlay reacts to Escape. stopPropagation keeps the
    // keypress away from a modal underneath; non-topmost overlays must not
    // pull this palette down either.
    if (overlayToken !== null && overlay.isTopmost(overlayToken)) {
      event.preventDefault()
      event.stopPropagation()
      visible.value = false
    }
    return
  }
  if (event.key === 'ArrowDown') {
    event.preventDefault()
    moveSelection(1)
    return
  }
  if (event.key === 'ArrowUp') {
    event.preventDefault()
    moveSelection(-1)
    return
  }
  if (event.key === 'Tab') {
    const container = cardEl.value
    if (container) trapFocus(container, event)
    return
  }
  if (event.key === 'Enter') {
    event.preventDefault()
    execute(filtered.value[selectedIndex.value])
  }
}

// Libraries are shared across palette sessions and refreshed at most once per
// TTL whenever the palette opens; failures keep the previous listing.
const LIBRARY_CACHE_TTL_MS = 60_000
let libraryCache: { at: number; data: Library[] } | null = null

async function ensureLibraries(): Promise<void> {
  const token = ++loadToken
  if (libraryCache !== null && Date.now() - libraryCache.at < LIBRARY_CACHE_TTL_MS) {
    libraries.value = libraryCache.data
    return
  }
  try {
    // active: 'all' keeps inactive libraries reachable from the palette.
    const envelope = await api.listLibrariesPage({ active: 'all' })
    if (token !== loadToken) {
      return
    }
    libraryCache = { at: Date.now(), data: envelope.libraries }
    libraries.value = envelope.libraries
    librariesFailed.value = false
  } catch {
    if (token !== loadToken) {
      return
    }
    // Offline or server error: commands keep working without libraries; a
    // hint row explains why the Libraries group is empty.
    librariesFailed.value = true
  }
}

// Scroll lock and overlay stacking are shared app-wide resources: the palette
// may open above a modal, so both are refcounted/stacked, not owned locally.
const bodyLock = useBodyScrollLock()
const overlay = useOverlayStack()
let overlayToken: string | null = null
let savedFocus: HTMLElement | null = null

function openOverlay(): void {
  bodyLock.lock()
  overlayToken = overlay.acquire()
  savedFocus = captureSavedFocus()
  query.value = ''
  selectedIndex.value = 0
  void ensureLibraries()
  void focusInput()
}

function closeOverlay(): void {
  if (overlayToken === null) return
  overlay.release(overlayToken)
  overlayToken = null
  bodyLock.unlock()
  restoreFocus(savedFocus)
  savedFocus = null
}

async function focusInput(): Promise<void> {
  await nextTick()
  if (visible.value) {
    inputEl.value?.focus()
  }
}

watch(
  visible,
  (open) => {
    if (open) {
      openOverlay()
    } else {
      closeOverlay()
    }
  },
  { immediate: true },
)

onBeforeUnmount(() => {
  closeOverlay()
})
</script>

<template>
  <Teleport to="body">
    <Transition name="fade">
      <div
        v-if="visible"
        class="fixed inset-0 z-50 bg-backdrop"
        @click.self="visible = false"
      >
        <Transition
          name="scale"
          appear
        >
          <div
            ref="cardEl"
            role="dialog"
            aria-modal="true"
            aria-label="Command palette"
            tabindex="-1"
            class="mx-auto mt-[12vh] w-full max-w-lg overflow-hidden rounded-xl border border-border bg-surface shadow-xl"
            @keydown="onKeydown"
          >
            <div class="flex items-center gap-2 border-b border-border px-4">
              <Search class="size-4 shrink-0 text-muted" />
              <input
                ref="inputEl"
                v-model="query"
                type="text"
                aria-label="Command palette search"
                placeholder="Type a command or library name…"
                class="h-12 w-full bg-transparent text-sm text-fg outline-none placeholder:text-faint"
              >
            </div>
            <div
              ref="listEl"
              class="max-h-[55vh] overflow-y-auto py-1"
            >
              <p
                v-if="filtered.length === 0"
                class="px-4 py-2.5 text-[13px] text-faint"
              >
                No matches for '{{ query }}'
              </p>
              <template v-else>
                <template
                  v-for="(entry, index) in filtered"
                  :key="entry.key"
                >
                  <p
                    v-if="index === 0 || filtered[index - 1]?.group !== entry.group"
                    class="px-4 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-faint"
                  >
                    {{ entry.group }}
                  </p>
                  <button
                    type="button"
                    class="flex w-full cursor-pointer items-center gap-2.5 px-4 py-2.5 text-left text-[13px] transition-colors"
                    :class="
                      index === selectedIndex
                        ? 'bg-accent-soft text-accent-text'
                        : 'text-fg'
                    "
                    :data-selected="index === selectedIndex ? 'true' : undefined"
                    @mouseenter="selectedIndex = index"
                    @click="execute(entry)"
                  >
                    <component
                      :is="entry.icon"
                      class="size-4 shrink-0"
                      :class="index === selectedIndex ? 'text-accent-text' : 'text-muted'"
                    />
                    <span class="min-w-0 flex-1 truncate text-sm">{{ entry.label }}</span>
                    <span
                      v-if="entry.version !== undefined"
                      class="text-[11px] text-muted"
                    >
                      {{ entry.version }}
                    </span>
                    <span
                      v-if="entry.sectionCount !== undefined"
                      class="text-[11px] text-faint"
                    >
                      {{ entry.sectionCount }}
                    </span>
                  </button>
                </template>
                <template v-if="librariesFailed">
                  <p
                    class="px-4 py-1.5 text-[11px] font-semibold uppercase tracking-wide text-faint"
                  >
                    Libraries
                  </p>
                  <p
                    class="flex items-center gap-2 px-4 py-2.5 text-[13px] text-warn-text"
                  >
                    <TriangleAlert class="size-4 shrink-0" />
                    <span class="min-w-0">Libraries could not be loaded — commands still work.</span>
                  </p>
                </template>
              </template>
            </div>
            <div class="flex gap-4 border-t border-border px-4 py-2 text-[11px] text-faint">
              <span class="flex items-center gap-1">
                <kbd class="rounded border border-border bg-surface-2 px-1 text-[10px] font-mono text-muted">Up/Down</kbd>
                navigate
              </span>
              <span class="flex items-center gap-1">
                <kbd class="rounded border border-border bg-surface-2 px-1 text-[10px] font-mono text-muted">Enter</kbd>
                select
              </span>
              <span class="flex items-center gap-1">
                <kbd class="rounded border border-border bg-surface-2 px-1 text-[10px] font-mono text-muted">Esc</kbd>
                close
              </span>
            </div>
          </div>
        </Transition>
      </div>
    </Transition>
  </Teleport>
</template>
