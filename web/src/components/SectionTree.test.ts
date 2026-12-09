import { mount, type DOMWrapper, type VueWrapper } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { Section } from '@/api/types'
import { buildSectionTree } from '@/composables/useSections'
import SectionTree from './SectionTree.vue'

function makeSection(
  id: number,
  parentId: number | null,
  title: string,
  breadcrumb: string,
  headingLevel: number,
): Section {
  return {
    id,
    library_id: 'vue-guide',
    parent_id: parentId,
    title,
    breadcrumb,
    heading_level: headingLevel,
    content: '',
    token_estimate: 0,
    sort_order: id,
    is_active: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

const parent = makeSection(1, null, 'Reactivity', 'Reactivity', 1)
const child = makeSection(2, 1, 'Watchers', 'Reactivity > Watchers', 2)
const grandchild = makeSection(
  3,
  2,
  'Deep child',
  'Reactivity > Watchers > Deep child',
  3,
)
const sibling = makeSection(4, null, 'Directives', 'Directives', 1)

const tree = buildSectionTree([parent, child, grandchild, sibling])

function mountTree(selectedId: number | null = null): VueWrapper {
  return mount(SectionTree, {
    props: { nodes: tree, selectedId },
  })
}

// Row titles are the only spans whose text is exactly the section title;
// breadcrumb spans append ancestor titles.
function findRowTitle(wrapper: VueWrapper, title: string) {
  const span = wrapper.findAll('span').find((span) => span.text() === title)
  if (span === undefined) {
    throw new Error(`Expected a rendered row titled "${title}"`)
  }
  return span
}

describe('SectionTree', () => {
  it('renders nested rows by opening root sections on first appearance', () => {
    const wrapper = mountTree()

    expect(wrapper.find('[role="tree"]').exists()).toBe(true)
    // Root sections and their immediate children render; deeper levels stay
    // collapsed until selected or toggled.
    expect(wrapper.findAll('[role="treeitem"]')).toHaveLength(3)
    expect(wrapper.text()).toContain('Watchers')
    expect(wrapper.text()).toContain('Directives')
    expect(wrapper.text()).not.toContain('Deep child')
    expect(
      wrapper.find('button[aria-label="Collapse Reactivity"]').exists(),
    ).toBe(true)
    expect(wrapper.find('button[aria-label="Expand Watchers"]').exists()).toBe(
      true,
    )
  })

  it('selects a section when its row is clicked', async () => {
    const wrapper = mountTree()

    await findRowTitle(wrapper, 'Watchers').trigger('click')

    expect(wrapper.emitted('select')).toStrictEqual([[child]])
  })

  it('collapses a parent to hide its subtree and re-expands it', async () => {
    const wrapper = mountTree()

    await wrapper.find('button[aria-label="Collapse Reactivity"]').trigger('click')

    expect(wrapper.findAll('[role="treeitem"]')).toHaveLength(2)
    expect(wrapper.text()).not.toContain('Watchers')
    const expand = wrapper.find('button[aria-label="Expand Reactivity"]')
    expect(expand.attributes('aria-expanded')).toBe('false')

    await expand.trigger('click')

    expect(wrapper.findAll('[role="treeitem"]')).toHaveLength(3)
    expect(wrapper.text()).toContain('Watchers')
  })

  it('expands the ancestor chain when a hidden descendant is selected', async () => {
    const wrapper = mountTree()
    expect(wrapper.text()).not.toContain('Deep child')

    await wrapper.setProps({ selectedId: grandchild.id })

    const row = findRowTitle(wrapper, 'Deep child')
    const treeItem = row.element.closest('li')
    expect(treeItem?.getAttribute('aria-selected')).toBe('true')
    expect(wrapper.findAll('[role="treeitem"]')).toHaveLength(4)
    expect(
      wrapper.find('button[aria-label="Collapse Watchers"]').exists(),
    ).toBe(true)
  })
})

// The draggable row div is the direct parent of the title span, and DOM
// events bubble, so drag gestures can be triggered from the span.
function rowDiv(span: DOMWrapper<Element>): HTMLElement {
  const row = span.element.parentElement
  if (row === null || row.tagName !== 'DIV') {
    throw new Error(`Expected a draggable row div above "${span.text()}"`)
  }
  return row
}

// jsdom events carry no DataTransfer; the components only read from it.
function dragTransfer() {
  return { effectAllowed: 'move', setData: () => {} }
}

describe('SectionTree drag lifecycle', () => {
  it('dims the source subtree while dragging and clears it on dragend', async () => {
    const wrapper = mountTree()
    const source = findRowTitle(wrapper, 'Reactivity')

    await source.trigger('dragstart', { dataTransfer: dragTransfer() })

    expect(rowDiv(source).className).toContain('opacity-40')
    const watchers = findRowTitle(wrapper, 'Watchers')
    expect(rowDiv(watchers).className).toContain('opacity-40')
    const directives = findRowTitle(wrapper, 'Directives')
    expect(rowDiv(directives).className).not.toContain('opacity-40')
    expect(wrapper.text()).toContain('Drop here to move to top level')

    await directives.trigger('dragover')
    await source.trigger('dragend')

    expect(rowDiv(source).className).not.toContain('opacity-40')
    expect(rowDiv(watchers).className).not.toContain('opacity-40')
    expect(rowDiv(directives).className).not.toContain('bg-teal-100')
    expect(wrapper.text()).not.toContain('Drop here to move to top level')
    expect(wrapper.emitted('reparent')).toBeUndefined()
  })

  it('emits a reparent on a permitted drop and resets the drag state', async () => {
    const wrapper = mountTree()
    const directives = findRowTitle(wrapper, 'Directives')

    await directives.trigger('dragstart', { dataTransfer: dragTransfer() })
    const reactivity = findRowTitle(wrapper, 'Reactivity')
    await reactivity.trigger('dragover')
    await reactivity.trigger('drop')

    expect(wrapper.emitted('reparent')).toStrictEqual([[4, 1]])
    expect(rowDiv(reactivity).className).not.toContain('bg-teal-100')
    expect(rowDiv(directives).className).not.toContain('opacity-40')
    expect(wrapper.text()).not.toContain('Drop here to move to top level')

    // The browser always fires dragend after a drop; the second cleanup must
    // stay inert.
    await directives.trigger('dragend')
    expect(wrapper.emitted('reparent')).toStrictEqual([[4, 1]])
  })

  it('rejects a drop onto the dragged section itself and clears the marks', async () => {
    const wrapper = mountTree()
    const watchers = findRowTitle(wrapper, 'Watchers')

    await watchers.trigger('dragstart', { dataTransfer: dragTransfer() })
    await watchers.trigger('dragover')
    await watchers.trigger('drop')

    expect(wrapper.emitted('reparent')).toBeUndefined()
    await watchers.trigger('dragend')

    expect(rowDiv(watchers).className).not.toContain('opacity-40')
    expect(rowDiv(findRowTitle(wrapper, 'Reactivity')).className).not.toContain(
      'opacity-40',
    )
    expect(wrapper.text()).not.toContain('Drop here to move to top level')
  })
})
