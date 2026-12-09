<script setup lang="ts">
import { computed, provide, ref, watch } from 'vue'
import { ListTree } from 'lucide-vue-next'
import SectionTreeItem from './SectionTreeItem.vue'
import { SECTION_TREE_CONTEXT } from './section-tree-context'
import type { SectionTreeContext } from './section-tree-context'
import type { Section } from '@/api/types'
import type { SectionNode } from '@/composables/useSections'
import { collectSectionIds, findAncestorIds, findSubtreeIds } from '@/utils/sectionTree'

const props = defineProps<{
  nodes: SectionNode[]
  selectedId: number | null
}>()

const emit = defineEmits<{
  select: [section: Section]
  toggleActive: [section: Section]
  moveUp: [section: Section]
  moveDown: [section: Section]
  requestDelete: [section: Section]
  reparent: [sectionId: number, parentId: number | null]
}>()

const expandedIds = ref(new Set<number>())
const draggingId = ref<number | null>(null)
const forbiddenIds = ref<Set<number>>(new Set())
const dropTargetId = ref<number | null>(null)

const isDragging = computed(() => draggingId.value !== null)

// Open root sections the first time a tree appears, and reseed when an
// entirely different section list is loaded (for example after switching
// libraries); ordinary refreshes keep the current expansion.
watch(
  () => props.nodes,
  (nodes) => {
    if (nodes.length === 0) {
      return
    }
    const sectionIds = collectSectionIds(nodes)
    if (
      [...expandedIds.value]
        .filter((sectionId) => sectionIds.has(sectionId))
        .length > 0
    ) {
      return
    }
    expandedIds.value = new Set(nodes.map((node) => node.section.id))
  },
  { immediate: true },
)

// Keep programmatic selections (created, reparented) visible by expanding
// their ancestor chain.
watch(
  () => props.selectedId,
  (sectionId) => {
    if (sectionId === null) {
      return
    }
    const ancestors = findAncestorIds(props.nodes, sectionId)
    if (ancestors.length > 0) {
      expandedIds.value = new Set([...expandedIds.value, ...ancestors])
    }
  },
  { immediate: true },
)

function endDrag(): void {
  draggingId.value = null
  forbiddenIds.value = new Set()
  dropTargetId.value = null
}

const treeContext: SectionTreeContext = {
  isExpanded: (sectionId) => expandedIds.value.has(sectionId),
  toggleExpand: (sectionId) => {
    const next = new Set(expandedIds.value)
    if (next.has(sectionId)) {
      next.delete(sectionId)
    } else {
      next.add(sectionId)
    }
    expandedIds.value = next
  },
  isSelected: (sectionId) => props.selectedId === sectionId,
  select: (section) => emit('select', section),
  toggleActive: (section) => emit('toggleActive', section),
  moveUp: (section) => emit('moveUp', section),
  moveDown: (section) => emit('moveDown', section),
  requestDelete: (section) => emit('requestDelete', section),
  startDrag: (section) => {
    draggingId.value = section.id
    // Dropping onto the dragged section or its descendants would create a
    // cycle, so both are forbidden targets.
    forbiddenIds.value = findSubtreeIds(props.nodes, section.id)
    dropTargetId.value = null
  },
  dragOver: (section) => {
    if (draggingId.value === null) {
      return
    }
    dropTargetId.value = forbiddenIds.value.has(section.id) ? null : section.id
  },
  dragLeave: (section) => {
    if (dropTargetId.value === section.id) {
      dropTargetId.value = null
    }
  },
  dropOn: (target) => {
    const draggedId = draggingId.value
    const parentId = target?.id ?? null
    const isForbiddenDrop =
      draggingId.value === null ||
      (parentId !== null && forbiddenIds.value.has(parentId))
    endDrag()
    if (draggedId === null || isForbiddenDrop) {
      return
    }
    emit('reparent', draggedId, parentId)
    if (parentId !== null) {
      expandedIds.value = new Set([...expandedIds.value, parentId])
    }
  },
  // Clearing on dragend covers cancelled drags and drags ending outside any
  // drop target; dropOn calls the same cleanup first.
  endDrag,
  isDragSource: (sectionId) => draggingId.value === sectionId,
  isDropTarget: (sectionId) => dropTargetId.value === sectionId,
  isDropForbidden: (sectionId) =>
    draggingId.value !== null && forbiddenIds.value.has(sectionId),
}

provide(SECTION_TREE_CONTEXT, treeContext)
</script>

<template>
  <div class="flex flex-col">
    <p
      v-if="nodes.length === 0"
      class="flex flex-col items-center gap-2 px-4 py-10 text-center"
    >
      <ListTree class="h-8 w-8 text-zinc-300" />
      <span class="text-sm font-medium text-zinc-600">No sections yet</span>
      <span class="text-xs text-zinc-400">
        Create the first section with the button above.
      </span>
    </p>
    <template v-else>
      <ul
        role="tree"
        class="space-y-0.5"
      >
        <SectionTreeItem
          v-for="node in nodes"
          :key="node.section.id"
          :node="node"
          :depth="0"
        />
      </ul>
      <div
        v-if="isDragging"
        class="m-2 rounded-md border border-dashed border-teal-500 bg-teal-50 px-3 py-2 text-center text-xs font-medium text-teal-700"
        @dragover.prevent="dropTargetId = null"
        @drop.prevent="treeContext.dropOn(null)"
      >
        Drop here to move to top level
      </div>
    </template>
  </div>
</template>
