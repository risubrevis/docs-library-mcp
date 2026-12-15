import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { VerifyResponse } from '@/api/types'
import DropZone from '@/components/DropZone.vue'
import { PASTE_DELIMITER } from '@/composables/useImport'
import BulkImport from './BulkImport.vue'

const apiMock = vi.hoisted(() => ({
  verifyImport: vi.fn(),
  importLibrary: vi.fn(),
}))

vi.mock('@/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/api/client')>()
  return {
    ...actual,
    api: apiMock,
  }
})

const validDocument = [
  '---',
  'name: Vue Guide',
  'version: 1.0.0',
  'description: Component patterns for Vue.',
  'tags:',
  '  - vue',
  '  - guide',
  '---',
  '',
  '# Overview',
  'Patterns for structuring Vue applications.',
  '',
  '## Setup',
  'Install the package first.',
].join('\n')

function verifyReport(overrides: Partial<VerifyResponse> = {}): VerifyResponse {
  return {
    ok: true,
    library: {
      id: 'vue-guide-1-0-0',
      name: 'Vue Guide',
      version: '1.0.0',
      description: 'Component patterns for Vue.',
      tags: ['vue', 'guide'],
      is_active: true,
    },
    sections: [
      {
        title: 'Overview',
        breadcrumb: 'Overview',
        heading_level: 1,
        content: 'Patterns for structuring Vue applications.',
        token_estimate: 10,
        sort_order: 0,
      },
      {
        title: 'Setup',
        breadcrumb: 'Overview > Setup',
        heading_level: 2,
        content: 'Install the package first.',
        token_estimate: 6,
        sort_order: 1,
      },
    ],
    errors: [],
    warnings: ['empty section "Overview"'],
    stats: {
      section_count: 2,
      heading_tree: 'Overview\n  Setup',
      avg_chunk_size: 8,
      max_chunk_size: 10,
      max_nesting_depth: 2,
    },
    ...overrides,
  }
}

function findButton(view: VueWrapper, label: string) {
  const button = view
    .findAll('button')
    .find((candidate) => candidate.text().includes(label))
  if (button === undefined) {
    throw new Error(`Button not found: ${label}`)
  }
  return button
}

// ConfirmDialog teleports to document.body, so its buttons live outside the
// wrapper and are found there by exact visible label.
function findBodyButton(label: string): HTMLButtonElement {
  const buttons = [...document.body.querySelectorAll('button')]
  const found = buttons.find((button) => button.textContent?.trim() === label)
  if (found === undefined) {
    throw new Error(`Button not found: ${label}`)
  }
  return found
}

function selectFiles(view: VueWrapper, files: File[]) {
  const input = view.findComponent(DropZone).find('input[type="file"]')
  Object.defineProperty(input.element, 'files', { value: files })
  return input.trigger('change')
}

beforeEach(() => {
  vi.clearAllMocks()
})

afterEach(() => {
  // Teleported dialogs outlive the (detached) view instances between tests.
  document.body.innerHTML = ''
})

describe('BulkImport view', () => {
  it('verifies pasted content and shows the prospective preview', async () => {
    apiMock.verifyImport.mockResolvedValue(verifyReport())
    const view = mount(BulkImport)

    await view.find('textarea').setValue(validDocument)
    await findButton(view, 'Add to list').trigger('click')

    expect(view.text()).toContain('pasted.md')
    expect(view.text()).toContain('Pending verification')
    expect(view.text()).toContain('Added 1 document to the batch.')

    await findButton(view, 'Verify 1 pending').trigger('click')
    await flushPromises()

    expect(apiMock.verifyImport).toHaveBeenCalledWith(validDocument, 'pasted.md')
    expect(view.text()).toContain('Verified and ready to import')
    expect(view.text()).toContain('Vue Guide')
    expect(view.text()).toContain('Prospective sections (2)')
    expect(view.text()).toContain('Overview > Setup')
    expect(view.text()).toContain('empty section "Overview"')
    expect(view.text()).toContain('Avg chunk size')
    expect(view.text()).toContain('Max nesting depth')
  })

  it('marks invalid documents and keeps the import disabled', async () => {
    apiMock.verifyImport.mockImplementation(
      async (content: string, _filename?: string) =>
        verifyReport({
          ok: content === validDocument,
          errors:
            content === validDocument
              ? []
              : ['missing required "name" field in front matter'],
        }),
    )
    const view = mount(BulkImport)

    const pasted = `${validDocument}\n${PASTE_DELIMITER}\n# Broken Guide\nno front matter`
    await view.find('textarea').setValue(pasted)
    await findButton(view, 'Add to list').trigger('click')
    await findButton(view, 'Verify 2 pending').trigger('click')
    await flushPromises()

    expect(apiMock.verifyImport).toHaveBeenCalledTimes(2)
    expect(view.text()).toContain('Verification failed')
    expect(view.text()).toContain('missing required "name" field in front matter')

    const importButton = findButton(view, 'Import 1 document')
    expect(importButton.attributes('disabled')).toBeDefined()
    expect(view.text()).toContain(
      'Resolve or remove documents with errors before importing.',
    )
    expect(apiMock.importLibrary).not.toHaveBeenCalled()
  })

  it('imports verified documents one by one and renders per-file results', async () => {
    apiMock.verifyImport.mockResolvedValue(verifyReport())
    const content = [
      '---',
      'name: First Guide',
      '---',
      PASTE_DELIMITER,
      '---',
      'name: Second Guide',
      '---',
      '# Body',
    ].join('\n')
    const view = mount(BulkImport)

    await view.find('textarea').setValue(content)
    await findButton(view, 'Add to list').trigger('click')
    expect(view.text()).toContain('pasted-1.md')
    expect(view.text()).toContain('pasted-2.md')

    await findButton(view, 'Verify 2 pending').trigger('click')
    await flushPromises()

    apiMock.importLibrary
      .mockResolvedValueOnce({
        library_id: 'first-guide',
        section_count: 2,
        warnings: [],
        replaced: false,
      })
      .mockRejectedValueOnce(
        new Error('Conflict: library "second-guide" already exists'),
      )

    await findButton(view, 'Import 2 documents').trigger('click')
    await flushPromises()

    expect(apiMock.importLibrary).toHaveBeenCalledTimes(2)
    expect(apiMock.importLibrary).toHaveBeenNthCalledWith(
      1,
      expect.stringContaining('name: First Guide'),
      'create',
      'pasted-1.md',
    )
    expect(view.text()).toContain('Imported')
    expect(view.text()).toContain('first-guide')
    expect(view.text()).toContain('with 2 sections')
    expect(view.text()).toContain(
      'Import failed: Conflict: library "second-guide" already exists',
    )
    expect(view.text()).toContain('1 imported')
    expect(view.text()).toContain('1 failed')
  })

  it('reads selected markdown files into the batch', async () => {
    apiMock.verifyImport.mockResolvedValue(verifyReport())
    const view = mount(BulkImport)

    const file = new File([validDocument], 'guide.md', { type: 'text/markdown' })
    await selectFiles(view, [file])
    await flushPromises()
    await new Promise((resolve) => setTimeout(resolve, 0))
    await flushPromises()

    expect(view.text()).toContain('guide.md')
    expect(view.text()).toContain('Added 1 document to the batch.')

    await findButton(view, 'Verify 1 pending').trigger('click')
    await flushPromises()

    expect(apiMock.verifyImport).toHaveBeenCalledWith(validDocument, 'guide.md')
  })

  it('skips files without a markdown extension', async () => {
    const view = mount(BulkImport)

    const file = new File(['data'], 'image.png', { type: 'text/plain' })
    await selectFiles(view, [file])
    await flushPromises()
    await new Promise((resolve) => setTimeout(resolve, 0))
    await flushPromises()

    expect(view.text()).toContain('Skipped 1 non-markdown file.')
    expect(view.text()).not.toContain('Pending verification')
  })

  it('selects the import mode and warns when replace is chosen', async () => {
    const view = mount(BulkImport)

    await view.find('textarea').setValue(validDocument)
    await findButton(view, 'Add to list').trigger('click')

    const radios = view.findAll('input[type="radio"]')
    expect(radios).toHaveLength(3)

    await radios[2].setValue(true)

    expect(view.text()).toContain(
      'Existing libraries with a matching id will be deleted before the import runs.',
    )
  })

  it('clears the batch only after confirmation', async () => {
    apiMock.verifyImport.mockResolvedValue(verifyReport())
    const view = mount(BulkImport)

    await view.find('textarea').setValue(validDocument)
    await findButton(view, 'Add to list').trigger('click')
    expect(view.text()).toContain('pasted.md')

    await findButton(view, 'Clear list').trigger('click')
    expect(document.body.textContent).toContain('Clear pending list?')
    expect(document.body.textContent).toContain(
      'Remove all 1 documents from the batch?',
    )

    findBodyButton('Cancel').click()
    await flushPromises()
    expect(view.text()).toContain('pasted.md')
    expect(view.text()).toContain('Documents (1)')

    await findButton(view, 'Clear list').trigger('click')
    findBodyButton('Confirm').click()
    await flushPromises()

    expect(view.text()).not.toContain('pasted.md')
    expect(view.text()).not.toContain('Documents (1)')
  })

  it('settles an entry whose import failed back to ready via re-verify', async () => {
    apiMock.verifyImport.mockResolvedValue(verifyReport())
    apiMock.importLibrary.mockRejectedValue(new Error('Server error: db closed'))
    const view = mount(BulkImport)

    await view.find('textarea').setValue(validDocument)
    await findButton(view, 'Add to list').trigger('click')
    await findButton(view, 'Verify 1 pending').trigger('click')
    await flushPromises()
    await findButton(view, 'Import 1 document').trigger('click')
    await flushPromises()

    expect(view.text()).toContain('Import failed: Server error: db closed')
    expect(view.text()).toContain('1 failed')

    await findButton(view, 'Re-verify').trigger('click')
    await flushPromises()

    expect(apiMock.verifyImport).toHaveBeenCalledTimes(2)
    expect(view.text()).toContain('Verified and ready to import')
  })
})
