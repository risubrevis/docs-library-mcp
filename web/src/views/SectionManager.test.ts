import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { Library, Section } from '@/api/types'
import SectionManager from './SectionManager.vue'

const apiMock = vi.hoisted(() => ({
  getLibrary: vi.fn(),
  listSections: vi.fn(),
  deleteSection: vi.fn(),
  updateSection: vi.fn(),
  createSection: vi.fn(),
  updateLibrary: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

function makeLibrary(id: string, name: string): Library {
  return {
    id,
    name,
    version: '1.0.0',
    description: '',
    tags: [],
    is_active: true,
    sort_order: 0,
    section_count: 3,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

const vueGuide = makeLibrary('vue-guide', 'Vue Guide')
const goPatterns = makeLibrary('go-patterns', 'Go Patterns')

const librariesById: Record<string, Library> = {
  'vue-guide': vueGuide,
  'go-patterns': goPatterns,
}

function makeSection(
  id: number,
  parentId: number | null,
  title: string,
  headingLevel: number,
  libraryId = 'vue-guide',
): Section {
  return {
    id,
    library_id: libraryId,
    parent_id: parentId,
    title,
    breadcrumb: title,
    heading_level: headingLevel,
    content: '',
    token_estimate: 0,
    sort_order: id,
    is_active: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
}

const nestedSections = [
  makeSection(1, null, 'Reactivity', 1),
  makeSection(2, 1, 'Watchers', 2),
  makeSection(3, null, 'Directives', 1),
]

const goPatternSections = [
  makeSection(1, null, 'Goroutines', 1, 'go-patterns'),
  makeSection(2, 1, 'Channels', 2, 'go-patterns'),
]

function makeLibrarySections(libraryId: string): Section[] {
  return libraryId === 'go-patterns' ? goPatternSections : nestedSections
}

// The view reads the route params and query and registers update/leave guards,
// so it mounts through a real RouterView with memory history: reusing the
// /libraries/:id record for another library exercises the live update guard.
const App = { template: '<RouterView />' }

let view: VueWrapper | null = null
let testRouter: Router | null = null

async function mountManager(initialUrl = '/libraries/vue-guide'): Promise<VueWrapper> {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: { template: '<div />' } },
      { path: '/libraries/:id', name: 'section-manager', component: SectionManager },
      { path: '/search', name: 'search', component: { template: '<div />' } },
    ],
  })
  await router.push(initialUrl)
  await router.isReady()
  testRouter = router
  view = mount(App, {
    // Attached so teleported dialogs land in document.body where the dialog
    // helpers can reach them.
    attachTo: document.body,
    global: { plugins: [router] },
  })
  await flushPromises()
  return view
}

function currentQuery(): Record<string, string | string[] | null> {
  if (testRouter === null) {
    throw new Error('router missing')
  }
  return testRouter.currentRoute.value.query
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

// ConfirmDialog teleports to document.body; scoping to the open dialog card
// keeps labels like "Discard" from hitting the edit pane's own button.
function findDialogButton(label: string): HTMLButtonElement {
  const dialog = document.body.querySelector('[role="dialog"]')
  if (dialog === null) {
    throw new Error('No dialog is open')
  }
  const buttons = [...dialog.querySelectorAll('button')]
  const found = buttons.find((button) => button.textContent?.trim() === label)
  if (found === undefined) {
    throw new Error(`Dialog button not found: ${label}`)
  }
  return found
}

function dispatchHotkey(target: EventTarget, init: KeyboardEventInit): void {
  target.dispatchEvent(
    new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init }),
  )
}

// Selects a row and types into the title input so the edit pane counts as dirty.
async function dirtySelectedDraft(
  manager: VueWrapper,
  sectionTitle: string,
): Promise<void> {
  await findRowTitle(manager, sectionTitle).trigger('click')
  await flushPromises()
  await manager.find('input').setValue('Typed Draft')
  await flushPromises()
}

beforeEach(() => {
  vi.clearAllMocks()
  apiMock.getLibrary.mockImplementation(async (id: string) => {
    const found = librariesById[id]
    if (found === undefined) {
      throw new Error(`Unexpected library id: ${id}`)
    }
    return found
  })
  apiMock.listSections.mockImplementation(async (libraryId: string) =>
    makeLibrarySections(libraryId),
  )
  apiMock.deleteSection.mockResolvedValue(undefined)
})

afterEach(() => {
  view?.unmount()
  view = null
  testRouter = null
  document.body.innerHTML = ''
})

describe('SectionManager destructive flows', () => {
  it('warns about the nested subtree before deleting a section', async () => {
    const manager = await mountManager()

    expect(document.body.textContent).not.toContain('cannot be undone')
    await manager.find('button[aria-label="Delete Reactivity"]').trigger('click')

    expect(document.body.textContent).toContain(
      'This permanently deletes "Reactivity"',
    )
    expect(document.body.textContent).toContain('and its 1 nested section')
    expect(apiMock.deleteSection).not.toHaveBeenCalled()
  })

  it('deletes a top-level section without a subtree warning', async () => {
    const manager = await mountManager()

    await manager.find('button[aria-label="Delete Directives"]').trigger('click')

    expect(document.body.textContent).toContain(
      'This permanently deletes "Directives".',
    )
    expect(document.body.textContent).toContain(
      'The action cannot be undone.',
    )
    expect(document.body.textContent).not.toContain('nested section')
  })

  it('cancels the delete without calling the API', async () => {
    const manager = await mountManager()

    await manager.find('button[aria-label="Delete Directives"]').trigger('click')
    findDialogButton('Cancel').click()
    await flushPromises()

    expect(document.body.textContent).not.toContain('cannot be undone')
    expect(apiMock.deleteSection).not.toHaveBeenCalled()
    expect(manager.text()).toContain('Directives')
  })

  it('deletes the section after confirmation', async () => {
    const manager = await mountManager()

    await manager.find('button[aria-label="Delete Watchers"]').trigger('click')
    findDialogButton('Delete').click()
    await flushPromises()

    expect(apiMock.deleteSection).toHaveBeenCalledWith('vue-guide', 2)
    expect(manager.text()).toContain('Reactivity')
  })
})

describe('SectionManager unsaved-change guard', () => {
  it('keeps the draft and selection when a tree switch is cancelled', async () => {
    const manager = await mountManager()
    await dirtySelectedDraft(manager, 'Reactivity')

    await findRowTitle(manager, 'Directives').trigger('click')
    await flushPromises()

    expect(document.body.textContent).toContain('Discard unsaved changes?')
    expect(apiMock.updateSection).not.toHaveBeenCalled()

    findDialogButton('Cancel').click()
    await flushPromises()

    expect(document.body.textContent).not.toContain('Discard unsaved changes?')
    expect(manager.find('input').element.value).toBe('Typed Draft')
  })

  it('switches sections and resets the draft after confirmation', async () => {
    const manager = await mountManager()
    await dirtySelectedDraft(manager, 'Reactivity')

    await findRowTitle(manager, 'Directives').trigger('click')
    await flushPromises()
    findDialogButton('Discard').click()
    await flushPromises()

    expect(manager.find('input').element.value).toBe('Directives')
    expect(manager.text()).not.toContain('Typed Draft')
    expect(currentQuery().section).toBe('3')
  })

  it('blocks route leaves with unsaved changes until confirmed', async () => {
    const manager = await mountManager()
    await dirtySelectedDraft(manager, 'Reactivity')

    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false)
    await testRouter!.push('/')
    await flushPromises()

    expect(confirmSpy).toHaveBeenCalledWith('Leave with unsaved changes?')
    expect(testRouter!.currentRoute.value.path).toBe('/libraries/vue-guide')
    expect(manager.find('input').element.value).toBe('Typed Draft')

    confirmSpy.mockReturnValue(true)
    await testRouter!.push('/')
    await flushPromises()

    expect(testRouter!.currentRoute.value.path).toBe('/')
    confirmSpy.mockRestore()
  })
})

describe('SectionManager deep links', () => {
  it('selects the section named by ?section= once the list arrives', async () => {
    const manager = await mountManager('/libraries/vue-guide?section=2')

    expect(manager.find('input').element.value).toBe('Watchers')
    expect(currentQuery().section).toBe('2')
  })

  it('strips an unusable ?section= from the URL after the list arrives', async () => {
    const manager = await mountManager('/libraries/vue-guide?section=999999')

    expect(currentQuery().section).toBeUndefined()
    expect(manager.text()).toContain('Select a section to edit')
  })

  it('writes the selected section id back into ?section=', async () => {
    const manager = await mountManager()

    await findRowTitle(manager, 'Watchers').trigger('click')
    await flushPromises()

    expect(currentQuery().section).toBe('2')
  })

  it('clears ?section= when the selected section is deleted', async () => {
    const manager = await mountManager()

    await findRowTitle(manager, 'Watchers').trigger('click')
    await flushPromises()
    expect(currentQuery().section).toBe('2')

    await manager.find('button[aria-label="Delete Watchers"]').trigger('click')
    findDialogButton('Delete').click()
    await flushPromises()

    expect(apiMock.deleteSection).toHaveBeenCalledWith('vue-guide', 2)
    expect(currentQuery().section).toBeUndefined()
  })
})

describe('SectionManager library switch', () => {
  // A dirty draft plus an open rename modal is the worst-case leak setup: the
  // modal belongs to the old library and must not survive the switch.
  async function mountDirtyWithRenameOpen(): Promise<VueWrapper> {
    const manager = await mountManager()
    await dirtySelectedDraft(manager, 'Reactivity')
    const renameButton = manager
      .findAll('button')
      .find((button) => button.text() === 'Rename')
    await renameButton!.trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('Edit library')
    return manager
  }

  it('resets stale dialogs and the draft when the switch is confirmed', async () => {
    const manager = await mountDirtyWithRenameOpen()
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true)

    await testRouter!.push('/libraries/go-patterns')
    await flushPromises()

    expect(confirmSpy).toHaveBeenCalledWith('Leave with unsaved changes?')
    confirmSpy.mockRestore()

    // The rename modal must not survive into the new library: submitting it
    // would write the old library's fields through updateLibrary.
    expect(document.body.textContent).not.toContain('Edit library')
    expect(apiMock.updateLibrary).not.toHaveBeenCalled()

    expect(manager.text()).toContain('Go Patterns')
    expect(manager.text()).toContain('Select a section to edit')
  })

  it('keeps the draft and dialogs when the switch is cancelled', async () => {
    const manager = await mountDirtyWithRenameOpen()
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false)

    await testRouter!.push('/libraries/go-patterns')
    await flushPromises()

    expect(confirmSpy).toHaveBeenCalledWith('Leave with unsaved changes?')
    confirmSpy.mockRestore()

    expect(testRouter!.currentRoute.value.path).toBe('/libraries/vue-guide')
    expect(manager.text()).toContain('Vue Guide')
    expect(manager.find('input').element.value).toBe('Typed Draft')
    expect(document.body.textContent).toContain('Edit library')
  })
})

describe('SectionManager hotkeys', () => {
  it('opens the create form directly on n when the selection is clean', async () => {
    const manager = await mountManager()

    dispatchHotkey(manager.element, { key: 'n' })
    await flushPromises()

    expect(manager.text()).toContain('New section')
  })

  it('routes the n hotkey through the discard dialog while dirty', async () => {
    const manager = await mountManager()
    await dirtySelectedDraft(manager, 'Reactivity')

    dispatchHotkey(manager.element, { key: 'n' })
    await flushPromises()

    expect(document.body.textContent).toContain('Discard unsaved changes?')
    expect(document.body.textContent).toContain(
      'Creating a new section discards your unsaved changes',
    )
    expect(manager.text()).not.toContain('New section')

    findDialogButton('Cancel').click()
    await flushPromises()

    expect(manager.find('input').element.value).toBe('Typed Draft')
    expect(manager.text()).not.toContain('New section')

    dispatchHotkey(manager.element, { key: 'n' })
    await flushPromises()
    findDialogButton('Discard').click()
    await flushPromises()

    expect(manager.text()).toContain('New section')
  })

  it('saves a dirty draft once on mod+s and ignores repeats while pending', async () => {
    const manager = await mountManager()
    await dirtySelectedDraft(manager, 'Reactivity')

    let resolveUpdate: ((section: Section) => void) | undefined
    apiMock.updateSection.mockImplementation(
      () =>
        new Promise<Section>((resolve) => {
          resolveUpdate = resolve
        }),
    )

    const titleInput = manager.find('input').element
    dispatchHotkey(titleInput, { key: 's', ctrlKey: true })
    dispatchHotkey(titleInput, { key: 's', ctrlKey: true })
    await flushPromises()

    expect(apiMock.updateSection).toHaveBeenCalledTimes(1)
    expect(apiMock.updateSection).toHaveBeenCalledWith('vue-guide', 1, {
      title: 'Typed Draft',
      content: '',
    })

    resolveUpdate!(makeSection(1, null, 'Typed Draft', 1))
    await flushPromises()
    expect(apiMock.updateSection).toHaveBeenCalledTimes(1)
  })

  it('does not save on mod+s through an input when the draft is clean', async () => {
    const manager = await mountManager()
    await findRowTitle(manager, 'Reactivity').trigger('click')
    await flushPromises()
    expect(manager.find('input').element.value).toBe('Reactivity')

    dispatchHotkey(manager.find('input').element, { key: 's', ctrlKey: true })
    await flushPromises()

    expect(apiMock.updateSection).not.toHaveBeenCalled()
    expect(apiMock.createSection).not.toHaveBeenCalled()
  })
})
