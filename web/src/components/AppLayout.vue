<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import type { Component } from 'vue'
import {
  BookOpenText,
  Command,
  FileUp,
  House,
  Moon,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  Sun,
} from 'lucide-vue-next'
import CommandPalette from '@/components/CommandPalette.vue'
import UiIconButton from '@/components/ui/UiIconButton.vue'
import UiToastHost from '@/components/ui/UiToastHost.vue'
import { useHotkeys } from '@/composables/useHotkeys'
import { useTheme } from '@/composables/useTheme'
import { readStorageString, writeStorageString } from '@/utils/safeStorage'

const navItems: Array<{ to: string; label: string; icon: Component }> = [
  { to: '/', label: 'Home', icon: House },
  { to: '/search', label: 'Search', icon: Search },
  { to: '/import', label: 'Import', icon: FileUp },
]

const route = useRoute()
const router = useRouter()
const { resolved, cycle } = useTheme()

// Home is an exact match; deeper paths like /import belong to their item.
function isNavActive(to: string): boolean {
  if (to === '/') {
    return route.path === '/'
  }
  return route.path.startsWith(to)
}

const isSectionManager = computed(() => route.name === 'section-manager')

// The collapsed state survives reloads; localStorage failures stay silent so
// the in-memory state still applies.
const SIDEBAR_COLLAPSED_KEY = 'docs-library-mcp:sidebar-collapsed'

function readCollapsed(): boolean {
  return readStorageString(SIDEBAR_COLLAPSED_KEY) === '1'
}

const collapsed = ref(readCollapsed())

function toggleSidebar(): void {
  collapsed.value = !collapsed.value
  writeStorageString(SIDEBAR_COLLAPSED_KEY, collapsed.value ? '1' : '0')
}

const paletteOpen = ref(false)

// navigator.platform is deprecated but still the cheapest Mac probe for a
// keyboard-hint label; every other platform gets the Ctrl variant.
const paletteHint = computed(() =>
  /Mac/i.test(navigator.platform) ? '⌘ K' : 'Ctrl K',
)

const themeIcon = computed(() => (resolved.value === 'dark' ? Sun : Moon))

// The footer renders every sidebar action from this list so the expanded
// label-row style and the collapsed icon-only style stay identical across
// all three buttons.
const footerItems = computed(() => [
  {
    id: 'palette',
    label: 'Command palette',
    hint: paletteHint.value,
    icon: Command,
    action: () => {
      paletteOpen.value = true
    },
  },
  {
    id: 'theme',
    label: 'Toggle theme',
    hint: null,
    icon: themeIcon.value,
    action: cycle,
  },
  {
    id: 'sidebar',
    label: 'Toggle sidebar',
    hint: null,
    icon: collapsed.value ? PanelLeftOpen : PanelLeftClose,
    action: toggleSidebar,
  },
])

useHotkeys([
  { combo: 'g h', handler: () => void router.push('/') },
  { combo: 'g s', handler: () => void router.push('/search') },
  { combo: 'g i', handler: () => void router.push('/import') },
  {
    combo: 'mod+k',
    handler: (event) => {
      event.preventDefault()
      paletteOpen.value = true
    },
    inInput: true,
  },
])
</script>

<template>
  <div class="flex h-dvh overflow-hidden bg-canvas text-fg">
    <aside
      class="flex shrink-0 flex-col border-r border-border bg-surface"
      :class="collapsed ? 'w-14' : 'w-60'"
    >
      <div
        class="flex items-center gap-2.5 border-b border-border py-3"
        :class="collapsed ? 'justify-center px-2' : 'px-4'"
      >
        <div
          class="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent-soft text-accent-text"
          :title="collapsed ? 'Docs Library' : undefined"
        >
          <BookOpenText class="size-4" />
        </div>
        <div
          v-if="!collapsed"
          class="flex min-w-0 flex-col leading-tight"
        >
          <span class="truncate text-sm font-semibold text-fg">Docs Library</span>
          <span class="truncate text-[11px] text-muted">local documentation server</span>
        </div>
      </div>

      <nav class="flex-1 space-y-0.5 overflow-y-auto p-2">
        <RouterLink
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          class="flex items-center gap-2 rounded-md px-3 py-2 text-[13px] font-medium transition-colors"
          :class="
            isNavActive(item.to)
              ? 'bg-accent-soft text-accent-text'
              : 'text-muted hover:bg-hover hover:text-fg'
          "
          :aria-label="collapsed ? item.label : undefined"
          :title="collapsed ? item.label : undefined"
        >
          <component
            :is="item.icon"
            class="size-4 shrink-0"
          />
          <span
            v-if="!collapsed"
            class="truncate"
          >{{ item.label }}</span>
        </RouterLink>
      </nav>

      <div
        class="flex flex-col gap-0.5 border-t border-border p-2"
        :class="collapsed ? 'items-center' : 'items-stretch'"
      >
        <!-- All footer actions share one layout: a labeled row when the sidebar
             is expanded, an icon-only button when collapsed. The inline kbd
             hint belongs to the palette row only. -->
        <template
          v-for="item in footerItems"
          :key="item.id"
        >
          <button
            v-if="!collapsed"
            type="button"
            class="flex items-center gap-2 rounded-md px-3 py-2 text-[13px] font-medium text-muted transition-colors hover:bg-hover hover:text-fg"
            @click="item.action"
          >
            <component
              :is="item.icon"
              class="size-4 shrink-0"
              aria-hidden="true"
            />
            <span class="min-w-0 flex-1 truncate text-left">{{ item.label }}</span>
            <kbd
              v-if="item.hint"
              class="rounded border border-border bg-surface-2 px-1 text-[10px] font-mono text-muted"
            >{{ item.hint }}</kbd>
          </button>
          <UiIconButton
            v-else
            :label="item.label"
            @click="item.action"
          >
            <component
              :is="item.icon"
              class="size-4"
            />
          </UiIconButton>
        </template>
      </div>
    </aside>

    <main
      class="h-full min-h-0 min-w-0 flex-1"
      :class="isSectionManager ? 'overflow-hidden' : 'overflow-y-auto'"
    >
      <!-- Every view owns its own content container (max-width, padding);
           the section manager additionally owns a full-height pane layout. -->
      <slot />
    </main>

    <UiToastHost />
    <CommandPalette v-model="paletteOpen" />
  </div>
</template>
