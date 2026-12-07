import { describe, expect, it } from 'vitest'
import type { Section } from '@/api/types'
import type { SectionNode } from '@/composables/useSections'
import { collectSectionIds, findAncestorIds, findNode, findSubtreeIds } from './sectionTree'

function makeSection(id: number, parentId: number | null): Section {
  return {
    id,
    library_id: 'guide',
    parent_id: parentId,
    title: `Section ${id}`,
    breadcrumb: `Section ${id}`,
    heading_level: 1,
    content: '',
    token_estimate: 0,
    sort_order: id,
    is_active: true,
    created_at: '',
    updated_at: '',
  }
}

function makeNode(
  section: Section,
  children: SectionNode[] = [],
): SectionNode {
  return { section, children }
}

const tree: SectionNode[] = [
  makeNode(makeSection(1, null), [
    makeNode(makeSection(2, 1), [makeNode(makeSection(3, 2))]),
  ]),
  makeNode(makeSection(4, null)),
]

describe('findNode', () => {
  it('locates nested nodes', () => {
    expect(findNode(tree, 3)?.section.id).toBe(3)
    expect(findNode(tree, 4)?.section.id).toBe(4)
  })

  it('returns undefined for unknown ids', () => {
    expect(findNode(tree, 99)).toBeUndefined()
  })
})

describe('collectSectionIds', () => {
  it('collects every id across the whole forest', () => {
    expect(collectSectionIds(tree)).toEqual(new Set([1, 2, 3, 4]))
    expect(collectSectionIds([])).toEqual(new Set())
  })
})

describe('findSubtreeIds', () => {
  it('collects the subtree including the root of the selection', () => {
    expect(findSubtreeIds(tree, 1)).toEqual(new Set([1, 2, 3]))
    expect(findSubtreeIds(tree, 2)).toEqual(new Set([2, 3]))
    expect(findSubtreeIds(tree, 4)).toEqual(new Set([4]))
  })

  it('returns an empty set for unknown ids', () => {
    expect(findSubtreeIds(tree, 99)).toEqual(new Set())
  })
})

describe('findAncestorIds', () => {
  it('returns the parent chain from the root level', () => {
    expect(findAncestorIds(tree, 3)).toEqual([1, 2])
    expect(findAncestorIds(tree, 2)).toEqual([1])
  })

  it('returns an empty list for root and unknown sections', () => {
    expect(findAncestorIds(tree, 1)).toEqual([])
    expect(findAncestorIds(tree, 99)).toEqual([])
  })
})
