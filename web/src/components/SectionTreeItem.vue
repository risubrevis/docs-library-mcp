<script setup lang="ts">
import { computed } from 'vue'
import {
  ArrowDown,
  ArrowUp,
  ChevronDown,
  ChevronRight,
  Eye,
  EyeOff,
  Trash2,
} from 'lucide-vue-next'
import { injectSectionTreeContext } from './section-tree-context'
import type { SectionNode } from '@/composables/useSections'

const props = defineProps<{
  node: SectionNode
  depth: number
}>()

const tree = injectSectionTreeContext()

const section = computed(() => props.node.section)
const hasChildren = computed(() => props.node.children.length > 0)
const indent = computed(() => ({ paddingLeft: `${props.depth * 16 + 8}px` }))

const rowClass = computed(() => {
  const classes: string[] = []
  if (tree.isDropTarget(section.value.id)) {
    classes.push('bg-teal-100', 'ring-1', 'ring-inset', 'ring-teal-400')
  } else if (tree.isSelected(section.value.id)) {
    classes.push('bg-teal-50')
  } else {
    classes.push('hover:bg-zinc-100')
  }
  if (tree.isDropForbidden(section.value.id) || tree.isDragSource(section.value.id)) {
    classes.push('opacity-40')
  }
  return classes
})

function handleDragStart(event: DragEvent): void {
  if (event.dataTransfer !== null) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', String(section.value.id))
  }
  tree.startDrag(section.value)
}
</script>

<template>
  <li
    role="treeitem"
    :aria-selected="tree.isSelected(section.id)"
  >
    <div
      class="group flex min-w-0 cursor-pointer items-center gap-1 rounded-md py-1 text-[13px] font-medium text-zinc-700 transition-colors"
      :class="rowClass"
      :style="indent"
      draggable="true"
      @click="tree.select(section)"
      @dragstart="handleDragStart"
      @dragend="tree.endDrag()"
      @dragover.prevent="tree.dragOver(section)"
      @dragleave="tree.dragLeave(section)"
      @drop.prevent="tree.dropOn(section)"
    >
      <button
        v-if="hasChildren"
        type="button"
        class="flex h-5 w-5 shrink-0 items-center justify-center rounded text-zinc-400 transition-colors hover:bg-zinc-200 hover:text-zinc-700"
        :aria-label="tree.isExpanded(section.id) ? `Collapse ${section.title}` : `Expand ${section.title}`"
        :aria-expanded="tree.isExpanded(section.id)"
        @click.stop="tree.toggleExpand(section.id)"
      >
        <ChevronDown
          v-if="tree.isExpanded(section.id)"
          class="h-3.5 w-3.5"
        />
        <ChevronRight
          v-else
          class="h-3.5 w-3.5"
        />
      </button>
      <span
        v-else
        class="inline-block h-5 w-5 shrink-0"
        aria-hidden="true"
      />
      <span
        class="shrink-0 rounded bg-zinc-100 px-1 text-center text-[10px] font-bold leading-5 text-zinc-400"
        :title="`Heading level ${section.heading_level}`"
      >
        H{{ section.heading_level }}
      </span>
      <span
        class="min-w-0 truncate"
        :class="{ 'text-zinc-400': !section.is_active }"
      >
        {{ section.title }}
      </span>
      <span
        class="hidden min-w-0 flex-1 truncate text-[11px] font-normal text-zinc-400 sm:block"
        :title="section.breadcrumb"
      >
        {{ section.breadcrumb }}
      </span>
      <div
        class="flex shrink-0 items-center opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100"
      >
        <button
          type="button"
          class="flex h-6 w-6 items-center justify-center rounded hover:bg-zinc-200"
          :class="section.is_active ? 'text-zinc-400 hover:text-zinc-700' : 'text-amber-500 hover:text-amber-600'"
          :title="section.is_active ? 'Included in search and MCP results' : 'Excluded from search and MCP results'"
          :aria-label="section.is_active ? `Exclude ${section.title}` : `Include ${section.title}`"
          @click.stop="tree.toggleActive(section)"
        >
          <Eye
            v-if="section.is_active"
            class="h-3.5 w-3.5"
          />
          <EyeOff
            v-else
            class="h-3.5 w-3.5"
          />
        </button>
        <button
          type="button"
          class="flex h-6 w-6 items-center justify-center rounded text-zinc-400 transition-colors hover:bg-zinc-200 hover:text-zinc-700"
          :aria-label="`Move ${section.title} up`"
          title="Move up among siblings"
          @click.stop="tree.moveUp(section)"
        >
          <ArrowUp class="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          class="flex h-6 w-6 items-center justify-center rounded text-zinc-400 transition-colors hover:bg-zinc-200 hover:text-zinc-700"
          :aria-label="`Move ${section.title} down`"
          title="Move down among siblings"
          @click.stop="tree.moveDown(section)"
        >
          <ArrowDown class="h-3.5 w-3.5" />
        </button>
        <button
          type="button"
          class="flex h-6 w-6 items-center justify-center rounded text-red-500 transition-colors hover:bg-red-100 hover:text-red-600"
          :aria-label="`Delete ${section.title}`"
          title="Delete section"
          @click.stop="tree.requestDelete(section)"
        >
          <Trash2 class="h-3.5 w-3.5" />
        </button>
      </div>
    </div>
    <ul
      v-if="tree.isExpanded(section.id)"
      role="group"
      class="min-w-0"
    >
      <SectionTreeItem
        v-for="child in node.children"
        :key="child.section.id"
        :node="child"
        :depth="depth + 1"
      />
    </ul>
  </li>
</template>
