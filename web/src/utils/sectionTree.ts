import type { SectionNode } from '@/composables/useSections'

// Every id in the forest, used to detect tree replacements such as switching
// libraries.
export function collectSectionIds(nodes: SectionNode[]): Set<number> {
  const ids = new Set<number>()
  const visit = (candidates: SectionNode[]): void => {
    for (const node of candidates) {
      ids.add(node.section.id)
      visit(node.children)
    }
  }
  visit(nodes)
  return ids
}

// Depth-first lookup used by drag & drop guards and expand-to-selection.
export function findNode(
  nodes: SectionNode[],
  sectionId: number,
): SectionNode | undefined {
  for (const node of nodes) {
    if (node.section.id === sectionId) {
      return node
    }
    const nested = findNode(node.children, sectionId)
    if (nested !== undefined) {
      return nested
    }
  }
  return undefined
}

// Every id inside the subtree rooted at sectionId, including itself.
export function findSubtreeIds(
  nodes: SectionNode[],
  sectionId: number,
): Set<number> {
  const ids = new Set<number>()
  const root = findNode(nodes, sectionId)
  if (root === undefined) {
    return ids
  }
  const collect = (node: SectionNode): void => {
    ids.add(node.section.id)
    node.children.forEach(collect)
  }
  collect(root)
  return ids
}

// Ids from the root level down to the direct parent, excluding the section
// itself; empty for root sections and unknown ids.
export function findAncestorIds(
  nodes: SectionNode[],
  sectionId: number,
): number[] {
  const path: SectionNode[] = []
  const visit = (candidates: SectionNode[]): boolean => {
    for (const node of candidates) {
      path.push(node)
      if (node.section.id === sectionId || visit(node.children)) {
        return true
      }
      path.pop()
    }
    return false
  }
  visit(nodes)
  return path.slice(0, -1).map((node) => node.section.id)
}
