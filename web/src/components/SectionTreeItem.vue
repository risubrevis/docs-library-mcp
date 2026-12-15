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
import UiBadge from './ui/UiBadge.vue'
import UiIconButton from './ui/UiIconButton.vue'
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
    classes.push('bg-accent-soft', 'ring-1', 'ring-inset', 'ring-accent')
  } else if (tree.isSelected(section.value.id)) {
    classes.push('bg-accent-soft')
  } else {
    classes.push('hover:bg-hover')
  }
  if (tree.isDropForbidden(section.value.id) || tree.isDragSource(section.value.id)) {
    classes.push('opacity-40')
  }
  return classes
})

const titleClass = computed(() => {
  if (!section.value.is_active) {
    return 'text-muted'
  }
  return tree.isSelected(section.value.id) ? 'text-accent-text' : 'text-fg'
})

function handleDragStart(event: DragEvent): void {
  if (event.dataTransfer !== null) {
    event.dataTransfer.effectAllowed = 'move'
    event.dataTransfer.setData('text/plain', String(section.value.id))
  }
  tree.startDrag(section.value)
}

// Keyboard operability: the row is focusable; Enter/Space select, and the
// horizontal arrows expand or collapse when a chevron exists. The `.self`
// modifier keeps key events bubbling up from the inner action buttons from
// selecting the row.
function selectFromKeyboard(): void {
  tree.select(section.value)
}

function handleHorizontalToggle(expand: boolean): void {
  if (!hasChildren.value) {
    return
  }
  if (expand === tree.isExpanded(section.value.id)) {
    return
  }
  tree.toggleExpand(section.value.id)
}
</script>

<template>
  <li
    role="treeitem"
    :aria-selected="tree.isSelected(section.id)"
  >
    <div
      class="group flex min-w-0 cursor-pointer items-center gap-1 rounded-md py-1 text-[13px] font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60"
      :class="rowClass"
      :style="indent"
      tabindex="0"
      draggable="true"
      @click="tree.select(section)"
      @dragstart="handleDragStart"
      @dragend="tree.endDrag()"
      @dragover.prevent="tree.dragOver(section)"
      @dragleave="tree.dragLeave(section)"
      @drop.prevent="tree.dropOn(section)"
      @keydown.enter.self.prevent="selectFromKeyboard"
      @keydown.space.self.prevent="selectFromKeyboard"
      @keydown.left.self.prevent="handleHorizontalToggle(false)"
      @keydown.right.self.prevent="handleHorizontalToggle(true)"
    >
      <button
        v-if="hasChildren"
        type="button"
        class="flex h-5 w-5 shrink-0 items-center justify-center rounded text-faint transition-colors hover:bg-hover hover:text-fg"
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
      <UiBadge
        tone="neutral"
        class="shrink-0 px-1 text-[10px]"
        :title="`Heading level ${section.heading_level}`"
      >
        H{{ section.heading_level }}
      </UiBadge>
      <span
        class="min-w-0 truncate"
        :class="titleClass"
      >
        {{ section.title }}
      </span>
      <span
        class="hidden min-w-0 flex-1 truncate text-[11px] font-normal text-faint sm:block"
        :title="section.breadcrumb"
      >
        {{ section.breadcrumb }}
      </span>
      <div
        class="flex shrink-0 items-center opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100"
      >
        <UiIconButton
          size="sm"
          :label="section.is_active ? `Exclude ${section.title}` : `Include ${section.title}`"
          :title="section.is_active ? 'Included in search and MCP results' : 'Excluded from search and MCP results'"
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
        </UiIconButton>
        <UiIconButton
          size="sm"
          :label="`Move ${section.title} up`"
          :title="'Move up among siblings'"
          @click.stop="tree.moveUp(section)"
        >
          <ArrowUp class="h-3.5 w-3.5" />
        </UiIconButton>
        <UiIconButton
          size="sm"
          :label="`Move ${section.title} down`"
          :title="'Move down among siblings'"
          @click.stop="tree.moveDown(section)"
        >
          <ArrowDown class="h-3.5 w-3.5" />
        </UiIconButton>
        <UiIconButton
          size="sm"
          variant="danger"
          :label="`Delete ${section.title}`"
          :title="'Delete section'"
          @click.stop="tree.requestDelete(section)"
        >
          <Trash2 class="h-3.5 w-3.5" />
        </UiIconButton>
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
