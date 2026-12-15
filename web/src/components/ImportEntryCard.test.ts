import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import type { ImportEntry } from '@/composables/useImport'
import ImportEntryCard from './ImportEntryCard.vue'

function makeEntry(overrides: Partial<ImportEntry> = {}): ImportEntry {
  return {
    id: 1,
    filename: 'guide.md',
    content: '---\nname: Guide\n---\n\n# Body',
    status: 'ready',
    report: null,
    verifyFailure: null,
    result: null,
    importFailure: null,
    ...overrides,
  }
}

describe('ImportEntryCard actions', () => {
  it('offers re-verify for an import failure and emits the entry id', async () => {
    const view = mount(ImportEntryCard, {
      props: {
        entry: makeEntry({
          status: 'failed',
          importFailure: 'Server error: db closed',
        }),
      },
    })

    expect(view.text()).toContain('Import failed')
    const reverify = view
      .findAll('button')
      .find((button) => button.text() === 'Re-verify')
    expect(reverify).toBeDefined()
    await reverify!.trigger('click')
    expect(view.emitted('reverify')).toStrictEqual([[1]])
  })

  it('keeps the re-verify affordance for failed verification reports', () => {
    const view = mount(ImportEntryCard, {
      props: {
        entry: makeEntry({
          status: 'invalid',
          verifyFailure: 'Server error: db closed',
        }),
      },
    })

    expect(
      view
        .findAll('button')
        .some((button) => button.text() === 'Re-verify'),
    ).toBe(true)
  })

  it('hides re-verify for a settled imported entry', () => {
    const view = mount(ImportEntryCard, {
      props: {
        entry: makeEntry({
          status: 'imported',
          result: { library_id: 'guide', section_count: 1, warnings: [], replaced: false },
        }),
      },
    })

    expect(
      view
        .findAll('button')
        .some((button) => button.text() === 'Re-verify'),
    ).toBe(false)
    expect(
      view.findAll('button[aria-label="Remove"]'),
    ).toHaveLength(1)
  })

  it('locks the entry actions while the session is busy', () => {
    const view = mount(ImportEntryCard, {
      props: {
        entry: makeEntry({
          status: 'failed',
          importFailure: 'Server error: db closed',
        }),
        busy: true,
      },
    })

    const reverify = view
      .findAll('button')
      .find((button) => button.text() === 'Re-verify')
    expect(reverify?.attributes('disabled')).toBeDefined()
  })
})
