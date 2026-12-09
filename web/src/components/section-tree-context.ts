import { inject } from 'vue'
import type { InjectionKey } from 'vue'
import type { Section } from '@/api/types'

// Shared controller for a recursive section tree: rows call these instead of
// bubbling every action through one level of recursion per depth.
export interface SectionTreeContext {
  isExpanded(sectionId: number): boolean
  toggleExpand(sectionId: number): void
  isSelected(sectionId: number): boolean
  select(section: Section): void
  toggleActive(section: Section): void
  moveUp(section: Section): void
  moveDown(section: Section): void
  requestDelete(section: Section): void
  startDrag(section: Section): void
  dragOver(section: Section): void
  dragLeave(section: Section): void
  dropOn(target: Section | null): void
  endDrag(): void
  isDragSource(sectionId: number): boolean
  isDropTarget(sectionId: number): boolean
  isDropForbidden(sectionId: number): boolean
}

export const SECTION_TREE_CONTEXT: InjectionKey<SectionTreeContext> = Symbol(
  'section-tree-context',
)

export function injectSectionTreeContext(): SectionTreeContext {
  const context = inject(SECTION_TREE_CONTEXT)
  if (context === undefined) {
    throw new Error('Section tree rows must be rendered inside a SectionTree')
  }
  return context
}
