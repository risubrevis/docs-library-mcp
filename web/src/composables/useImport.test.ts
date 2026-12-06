import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useImport } from './useImport'
import type { VerifyResponse } from '@/api/types'

const apiMock = vi.hoisted(() => ({
  verifyImport: vi.fn(),
  importLibrary: vi.fn(),
  importFiles: vi.fn(),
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

describe('useImport verification', () => {
  it('stores the dry-run report', async () => {
    apiMock.verifyImport.mockResolvedValue(report)
    const importStore = useImport()

    const verified = await importStore.verify('# Vue Guide', 'guide.md')

    expect(apiMock.verifyImport).toHaveBeenCalledWith('# Vue Guide', 'guide.md')
    expect(importStore.verification.value).toEqual(report)
    expect(verified).toEqual(report)
  })

  it('clears the report and reports failures', async () => {
    apiMock.verifyImport.mockResolvedValue(report)
    const importStore = useImport()
    await importStore.verify('# Vue Guide')

    apiMock.verifyImport.mockRejectedValue(new Error('Invalid request: unclosed fence'))
    await importStore.verify('broken')

    expect(importStore.verification.value).toBeNull()
    expect(importStore.error.value).toBe('Invalid request: unclosed fence')
  })
})

describe('useImport apply', () => {
  it('stores the single-file result', async () => {
    apiMock.importLibrary.mockResolvedValue({
      library_id: 'vue-guide',
      section_count: 1,
      warnings: [],
      replaced: false,
    })
    const importStore = useImport()

    const applied = await importStore.apply('# Vue Guide', 'create', 'guide.md')

    expect(apiMock.importLibrary).toHaveBeenCalledWith(
      '# Vue Guide',
      'create',
      'guide.md',
    )
    expect(importStore.lastImport.value?.library_id).toBe('vue-guide')
    expect(applied?.replaced).toBe(false)
  })

  it('collects per-file results from a bulk submission', async () => {
    apiMock.importFiles.mockResolvedValue({
      error: '1 of 2 file(s) failed to import',
      results: [
        { filename: 'a.md', ok: true, library_id: 'a', section_count: 2, warnings: [], replaced: false },
        { filename: 'b.md', ok: false, warnings: [], errors: ['missing name'] },
      ],
    })
    const importStore = useImport()

    const results = await importStore.applyFiles(
      [
        { filename: 'a.md', content: '# A' },
        { filename: 'b.md', content: 'broken' },
      ],
      'create',
    )

    expect(apiMock.importFiles).toHaveBeenCalledWith(
      [
        { filename: 'a.md', content: '# A' },
        { filename: 'b.md', content: 'broken' },
      ],
      'create',
    )
    expect(results).toHaveLength(2)
    expect(results[1]?.ok).toBe(false)
  })

  it('resets bulk results and reports failures', async () => {
    apiMock.importFiles.mockRejectedValue(new Error('Cannot reach the server. Confirm that docs-library-mcp is running.'))
    const importStore = useImport()

    const results = await importStore.applyFiles([{ filename: 'a.md', content: '# A' }], 'replace')

    expect(results).toEqual([])
    expect(importStore.error.value).toContain('Cannot reach the server')
  })
})
