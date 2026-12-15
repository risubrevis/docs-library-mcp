import { beforeEach, describe, expect, it, vi } from 'vitest'
import {
  PASTE_DELIMITER,
  buildOutlineTree,
  splitPastedDocuments,
  useImport,
} from './useImport'
import type { ImportResult, VerifyResponse, VerifySection } from '@/api/types'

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

const report: VerifyResponse = {
  ok: true,
  library: {
    id: 'vue-guide',
    name: 'Vue Guide',
    version: '1.0.0',
    description: '',
    tags: [],
    is_active: true,
  },
  sections: [
    {
      title: 'Overview',
      breadcrumb: 'Overview',
      heading_level: 1,
      content: 'hello',
      token_estimate: 1,
      sort_order: 0,
    },
  ],
  errors: [],
  warnings: ['empty section'],
  stats: {
    section_count: 1,
    heading_tree: 'Overview',
    avg_chunk_size: 5,
    max_chunk_size: 5,
    max_nesting_depth: 1,
  },
}

beforeEach(() => {
  vi.clearAllMocks()
})

describe('splitPastedDocuments', () => {
  it('splits pasted content on a delimiter line', () => {
    const content = [
      '---',
      'name: First Guide',
      '---',
      'body one',
      PASTE_DELIMITER,
      '---',
      'name: Second Guide',
      '---',
      'body two',
    ].join('\n')

    const documents = splitPastedDocuments(content)

    expect(documents).toHaveLength(2)
    expect(documents[0]).toContain('name: First Guide')
    expect(documents[1]).toContain('name: Second Guide')
  })

  it('keeps a single document intact without a delimiter', () => {
    expect(splitPastedDocuments('# Solo\nbody')).toEqual(['# Solo\nbody'])
  })

  it('drops empty fragments between delimiters', () => {
    expect(
      splitPastedDocuments(`${PASTE_DELIMITER}\n\n${PASTE_DELIMITER}\n`),
    ).toEqual([])
  })
})

describe('buildOutlineTree', () => {
  function outlineSection(
    title: string,
    headingLevel: number,
    sortOrder: number,
  ): VerifySection {
    return {
      title,
      breadcrumb: title,
      heading_level: headingLevel,
      content: '',
      token_estimate: 0,
      sort_order: sortOrder,
    }
  }

  it('nests each section under the nearest shallower heading', () => {
    const outline = buildOutlineTree([
      outlineSection('Overview', 1, 0),
      outlineSection('Setup', 2, 1),
      outlineSection('Install', 3, 2),
      outlineSection('Usage', 2, 3),
    ])

    expect(outline.map((node) => node.section.title)).toEqual([
      'Overview',
      'Setup',
      'Install',
      'Usage',
    ])
    expect(outline.map((node) => node.depth)).toEqual([0, 1, 2, 1])
  })

  it('treats skipped heading levels as children of the last open heading', () => {
    const outline = buildOutlineTree([
      outlineSection('Overview', 1, 0),
      outlineSection('Deep Dive', 3, 1),
    ])

    expect(outline[1]?.depth).toBe(1)
  })
})

describe('useImport bulk session', () => {
  it('adds pasted documents as pending entries and verifies them', async () => {
    apiMock.verifyImport.mockResolvedValue(report)
    const importStore = useImport()
    const content = '---\nname: Solo Guide\n---\n# Solo'

    expect(importStore.addPasted(content)).toBe(1)
    expect(importStore.entries.value.map((entry) => entry.status)).toEqual([
      'pending',
    ])
    expect(importStore.pendingCount.value).toBe(1)

    await importStore.verifyPending()

    expect(apiMock.verifyImport).toHaveBeenCalledWith(content, 'pasted.md')
    expect(importStore.entries.value[0]?.status).toBe('ready')
    expect(importStore.readyCount.value).toBe(1)
    expect(importStore.importBlockReason.value).toBeNull()
  })

  it('splits a multi-document paste into numbered entries', () => {
    const importStore = useImport()
    const content = [
      '---',
      'name: First',
      '---',
      PASTE_DELIMITER,
      '---',
      'name: Second',
      '---',
    ].join('\n')

    expect(importStore.addPasted(content)).toBe(2)
    expect(importStore.entries.value.map((entry) => entry.filename)).toEqual([
      'pasted-1.md',
      'pasted-2.md',
    ])
  })

  it('records a per-file failure and blocks importing until errors are resolved', async () => {
    apiMock.verifyImport
      .mockResolvedValueOnce(report)
      .mockRejectedValueOnce(new Error('Invalid request: unclosed fence'))
    const importStore = useImport()
    importStore.addDocuments([
      { filename: 'good.md', content: '# Good' },
      { filename: 'bad.md', content: '# Bad' },
    ])

    await importStore.verifyPending()

    expect(importStore.readyCount.value).toBe(1)
    expect(importStore.invalidCount.value).toBe(1)
    expect(importStore.entries.value[1]?.verifyFailure).toBe(
      'Invalid request: unclosed fence',
    )
    expect(importStore.importBlockReason.value).toBe(
      'Resolve or remove documents with errors before importing.',
    )
  })

  it('imports ready entries in order and reports per-file outcomes', async () => {
    apiMock.verifyImport.mockResolvedValue(report)
    const importStore = useImport()
    importStore.addPasted(
      [
        '---',
        'name: First',
        '---',
        PASTE_DELIMITER,
        '---',
        'name: Second',
        '---',
      ].join('\n'),
    )
    await importStore.verifyPending()

    apiMock.importLibrary
      .mockResolvedValueOnce({
        library_id: 'first-1-0-0',
        section_count: 2,
        warnings: [],
        replaced: false,
      })
      .mockRejectedValueOnce(
        new Error('Conflict: library "second-1-0-0" already exists'),
      )

    await importStore.importReady('create')

    expect(apiMock.importLibrary).toHaveBeenCalledTimes(2)
    expect(apiMock.importLibrary).toHaveBeenNthCalledWith(
      1,
      expect.stringContaining('name: First'),
      'create',
      'pasted-1.md',
    )
    expect(importStore.entries.value[0]?.status).toBe('imported')
    expect(importStore.entries.value[0]?.result?.library_id).toBe('first-1-0-0')
    expect(importStore.entries.value[1]?.status).toBe('failed')
    expect(importStore.entries.value[1]?.importFailure).toBe(
      'Conflict: library "second-1-0-0" already exists',
    )
    expect(importStore.importedCount.value).toBe(1)
    expect(importStore.failedCount.value).toBe(1)
    expect(importStore.importBlockReason.value).toBe(
      'No verified documents left to import.',
    )
  })

  it('removes a single entry and clears the whole session', async () => {
    apiMock.verifyImport.mockResolvedValue(report)
    const importStore = useImport()
    importStore.addPasted('# First')
    importStore.addPasted('# Second')
    const [first] = importStore.entries.value

    importStore.removeEntry(first.id)

    expect(importStore.entries.value).toHaveLength(1)

    await importStore.verifyPending()
    importStore.clearEntries()

    expect(importStore.entries.value).toHaveLength(0)
    expect(importStore.readyCount.value).toBe(0)
  })
})

describe('useImport reverify', () => {
  it('lands a failed verification request on failed with verifyFailure set', async () => {
    apiMock.verifyImport.mockRejectedValue(new Error('Cannot reach the server.'))
    const importStore = useImport()
    importStore.addPasted('# Retry me')

    await importStore.verifyPending()

    const [entry] = importStore.entries.value
    expect(entry.status).toBe('invalid')
    expect(entry.verifyFailure).toBe('Cannot reach the server.')

    let failReverify: ((cause: Error) => void) | undefined
    apiMock.verifyImport.mockImplementation(
      () =>
        new Promise((_resolve, reject) => {
          failReverify = reject
        }),
    )
    const run = importStore.reverify(entry.id)
    expect(entry.status).toBe('verifying')
    expect(entry.verifyFailure).toBeNull()

    failReverify?.(new Error('Cannot reach the server.'))
    await run

    expect(entry.status).toBe('failed')
    expect(entry.verifyFailure).toBe('Cannot reach the server.')
    expect(entry.report).toBeNull()
  })

  it('re-verifies a failed entry to ready without touching other entries', async () => {
    apiMock.verifyImport
      .mockRejectedValueOnce(new Error('Cannot reach the server.'))
      .mockResolvedValue(report)
    const importStore = useImport()
    importStore.addPasted('# First')
    importStore.addPasted('# Second')

    await importStore.verifyPending()

    const [first, second] = importStore.entries.value
    expect(first.status).toBe('invalid')
    expect(second.status).toBe('ready')
    const secondSnapshot = { ...second }

    await importStore.reverify(first.id)

    expect(apiMock.verifyImport).toHaveBeenLastCalledWith(
      first.content,
      first.filename,
    )
    expect(first.status).toBe('ready')
    expect(first.report).toEqual(report)
    expect(first.verifyFailure).toBeNull()
    expect({ ...second }).toEqual(secondSnapshot)
  })

  it('is a no-op while the session is busy', async () => {
    apiMock.verifyImport.mockResolvedValue(report)
    const importStore = useImport()
    importStore.addPasted('# Only')

    await importStore.verifyPending()

    const [entry] = importStore.entries.value
    let releaseImport: ((result: ImportResult) => void) | undefined
    apiMock.importLibrary.mockImplementation(
      () =>
        new Promise<ImportResult>((resolve) => {
          releaseImport = resolve
        }),
    )
    const run = importStore.importReady('create')
    expect(entry.status).toBe('importing')

    await importStore.reverify(entry.id)

    expect(apiMock.verifyImport).toHaveBeenCalledTimes(1)
    expect(entry.status).toBe('importing')

    releaseImport?.({
      library_id: 'only-1-0-0',
      section_count: 1,
      warnings: [],
      replaced: false,
    })
    await run

    expect(entry.status).toBe('imported')
  })

  it('ignores reverify for an unknown entry id', async () => {
    apiMock.verifyImport.mockResolvedValue(report)
    const importStore = useImport()
    importStore.addPasted('# Solo')

    await importStore.reverify(999)

    expect(apiMock.verifyImport).not.toHaveBeenCalled()
    expect(importStore.entries.value[0]?.status).toBe('pending')
  })
})
