<script setup lang="ts">
import { BookOpenText, FileUp, Library, Search } from 'lucide-vue-next'

const navItems = [
  { to: '/', label: 'Libraries', icon: Library },
  { to: '/import', label: 'Import', icon: FileUp },
  { to: '/search', label: 'Search', icon: Search },
]
</script>

<template>
  <div class="flex h-screen bg-zinc-100 text-zinc-900">
    <aside class="flex w-56 shrink-0 flex-col border-r border-zinc-200 bg-white">
      <div class="flex items-center gap-2.5 border-b border-zinc-200 px-4 py-3">
        <BookOpenText class="h-5 w-5 shrink-0 text-teal-600" />
        <div class="flex min-w-0 flex-col leading-tight">
          <span class="truncate text-sm font-semibold">docs-library-mcp</span>
          <span class="text-[11px] text-zinc-500">local documentation server</span>
        </div>
      </div>
      <nav class="flex-1 space-y-0.5 overflow-y-auto p-2">
        <RouterLink
          v-for="item in navItems"
          :key="item.to"
          :to="item.to"
          class="flex items-center gap-2.5 rounded-md px-3 py-1.5 text-sm font-medium text-zinc-600 transition-colors hover:bg-zinc-100 hover:text-zinc-900"
          exact-active-class="bg-teal-50 text-teal-700"
        >
          <component
            :is="item.icon"
            class="h-4 w-4 shrink-0"
          />
          {{ item.label }}
        </RouterLink>
      </nav>
      <div class="border-t border-zinc-200 px-4 py-2.5 text-[11px] text-zinc-400">
        Runs fully offline
      </div>
    </aside>
    <main class="min-w-0 flex-1 overflow-y-auto">
      <div class="mx-auto max-w-5xl p-6">
        <slot />
      </div>
    </main>
  </div>
</template>
