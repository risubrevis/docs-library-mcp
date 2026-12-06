import { computed, ref, watch, type Ref } from 'vue'
import { api } from '@/api/client'
import type {
  Section,
  SectionInput,
  SectionMoveDirection,
  SectionUpdateInput,
} from '@/api/types'
import { useApi } from './useApi'

export interface SectionNode {
  section: Section
  children: SectionNode[]
}

export function useSections(libraryId: Ref<string>) {
  const apiState = useApi()

  const sections = ref<Section[]>([])
  const sectionTree = computed<SectionNode[]>(() =>
    buildSectionTree(sections.value),
  )

  async function refresh(): Promise<void> {
    const loaded = await apiState.execute(() => api.listSections(libraryId.value))
    if (loaded !== undefined) {
      sections.value = loaded
    }
  }

  watch(libraryId, () => {
    void refresh()
  })

  async function create(input: SectionInput): Promise<Section | undefined> {
    const created = await apiState.execute(() =>
      api.createSection(libraryId.value, input),
    )
    if (created === undefined) {
      return undefined
    }
    await refresh()
    return created
  }

  async function update(
    sectionId: number,
    input: SectionUpdateInput,
  ): Promise<Section | undefined> {
    const updated = await apiState.execute(() =>
      api.updateSection(libraryId.value, sectionId, input),
    )
    if (updated !== undefined) {
      replaceSection(updated)
    }
    return updated ?? undefined
  }

  async function remove(sectionId: number): Promise<boolean> {
    await apiState.execute(() =>
      api.deleteSection(libraryId.value, sectionId),
    )
    if (apiState.error.value !== null) {
      return false
    }
    await refresh()
    return true
  }

  async function toggleActive(sectionId: number, isActive: boolean): Promise<void> {
    const updated = await apiState.execute(() =>
      api.toggleSectionActive(libraryId.value, sectionId, isActive),
    )
    if (updated !== undefined) {
      replaceSection(updated)
    }
  }

  async function move(
    sectionId: number,
    direction: SectionMoveDirection,
  ): Promise<void> {
    const updated = await apiState.execute(() =>
      api.moveSection(libraryId.value, sectionId, { direction }),
    )
    if (updated !== undefined) {
      await refresh()
    }
  }

  async function reparent(
    sectionId: number,
    parentId: number | null,
  ): Promise<void> {
    const updated = await apiState.execute(() =>
      api.moveSection(libraryId.value, sectionId, { parent_id: parentId }),
    )
    if (updated !== undefined) {
      await refresh()
    }
  }

  function replaceSection(section: Section): void {
    sections.value = sections.value.map((candidate) =>
      candidate.id === section.id ? section : candidate,
    )
  }

  return {
    sections,
    sectionTree,
    loading: apiState.loading,
    error: apiState.error,
    refresh,
    create,
    update,
    remove,
    toggleActive,
    move,
    reparent,
  }
}

// The API returns sections in document order; rebuild the parent-child
// hierarchy for tree rendering, treating orphans as roots.
export function buildSectionTree(sections: Section[]): SectionNode[] {
  const nodesById = new Map<number, SectionNode>()
  for (const section of sections) {
    nodesById.set(section.id, { section, children: [] })
  }

  const roots: SectionNode[] = []
  for (const section of sections) {
    const node = nodesById.get(section.id)
    if (node === undefined) {
      continue
    }
    const parent =
      section.parent_id === null ? undefined : nodesById.get(section.parent_id)
    if (parent === undefined) {
      roots.push(node)
    } else {
      parent.children.push(node)
    }
  }
  return roots
}
