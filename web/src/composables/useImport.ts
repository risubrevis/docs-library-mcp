import { computed, ref } from 'vue'
import { api } from '@/api/client'
import type {
  FileImportRequest,
  FileImportResult,
  ImportMode,
  ImportResult,
  VerifyResponse,
  VerifySection,
} from '@/api/types'
import { describeError, useApi } from './useApi'

// Lifecycle of one document inside the bulk import session:
// pending -> verifying -> ready/invalid -> importing -> imported/failed.
export type ImportEntryStatus =
  | 'pending'
  | 'verifying'
  | 'ready'
  | 'invalid'
  | 'importing'
  | 'imported'
  | 'failed'

// Transient statuses lock an entry: its result is in flight and may still land.
export function isTransient(status: ImportEntryStatus): boolean {
  return status === 'verifying' || status === 'importing'
}

export interface ImportEntry {
  id: number
  filename: string
  content: string
  status: ImportEntryStatus
  report: VerifyResponse | null
  verifyFailure: string | null
  result: ImportResult | null
  importFailure: string | null
}

interface VerifiedOutcome {
  entry: ImportEntry
  report: VerifyResponse | null
  failure: string | null
}

interface AppliedOutcome {
  entry: ImportEntry
  result: ImportResult | null
  failure: string | null
}

// Marks the boundary between pasted documents. Deliberately an HTML comment so
// it can never collide with YAML front matter (`---`), headings, or fenced code.
export const PASTE_DELIMITER = '<!-- split -->'

export function splitPastedDocuments(content: string): string[] {
  const documents: string[] = []
  let current: string[] = []
  for (const line of content.split('\n')) {
    if (line.trim() === PASTE_DELIMITER) {
      documents.push(current.join('\n'))
      current = []
    } else {
      current.push(line)
    }
  }
  documents.push(current.join('\n'))
  return documents
    .map((document) => document.trim())
    .filter((document) => document !== '')
}

// Flattened outline of a prospective section tree, ready for indentation
// rendering. Parents resolve with the same stack walk the backend importer
// uses, so previews match the stored tree even with skipped heading levels.
export interface OutlineNode {
  section: VerifySection
  depth: number
}

export function buildOutlineTree(sections: VerifySection[]): OutlineNode[] {
  const nodes: OutlineNode[] = sections.map((section) => ({ section, depth: 0 }))
  const ancestors: number[] = []
  for (const [index, node] of nodes.entries()) {
    while (
      ancestors.length > 0 &&
      nodes[ancestors[ancestors.length - 1]].section.heading_level >=
        node.section.heading_level
    ) {
      ancestors.pop()
    }
    if (ancestors.length > 0) {
      node.depth = nodes[ancestors[ancestors.length - 1]].depth + 1
    }
    ancestors.push(index)
  }
  return nodes
}

export function pluralize(
  count: number,
  singular: string,
  plural = `${singular}s`,
): string {
  return `${count} ${count === 1 ? singular : plural}`
}

export function useImport() {
  const apiState = useApi()

  const verification = ref<VerifyResponse | null>(null)
  const lastImport = ref<ImportResult | null>(null)
  const fileResults = ref<FileImportResult[]>([])

  async function verify(
    content: string,
    filename?: string,
  ): Promise<VerifyResponse | null> {
    const report = await apiState.execute(() => api.verifyImport(content, filename))
    verification.value = report ?? null
    return verification.value
  }

  async function apply(
    content: string,
    mode: ImportMode,
    filename?: string,
  ): Promise<ImportResult | null> {
    const result = await apiState.execute(() =>
      api.importLibrary(content, mode, filename),
    )
    lastImport.value = result ?? null
    return lastImport.value
  }

  async function applyFiles(
    files: FileImportRequest[],
    mode: ImportMode,
  ): Promise<FileImportResult[]> {
    const bulk = await apiState.execute(() => api.importFiles(files, mode))
    fileResults.value = bulk?.results ?? []
    return fileResults.value
  }

  const entries = ref<ImportEntry[]>([])
  let nextEntryId = 0

  function countByStatus(status: ImportEntryStatus): number {
    return entries.value.filter((entry) => entry.status === status).length
  }

  const pendingCount = computed(() => countByStatus('pending'))
  const readyCount = computed(() => countByStatus('ready'))
  const invalidCount = computed(() => countByStatus('invalid'))
  const importedCount = computed(() => countByStatus('imported'))
  const failedCount = computed(() => countByStatus('failed'))

  const isBusy = computed(
    () =>
      apiState.loading.value ||
      entries.value.some((entry) => isTransient(entry.status)),
  )

  // First applicable reason the batch cannot be imported right now, or null
  // when the import action is available.
  const importBlockReason = computed<string | null>(() => {
    if (pendingCount.value > 0) {
      return 'Run verification first so every document can be checked.'
    }
    if (countByStatus('verifying') > 0) {
      return 'Verification is still running.'
    }
    if (countByStatus('importing') > 0) {
      return 'The import is still running.'
    }
    if (invalidCount.value > 0) {
      return 'Resolve or remove documents with errors before importing.'
    }
    if (readyCount.value === 0) {
      return 'No verified documents left to import.'
    }
    return null
  })

  function createEntry(filename: string, content: string): ImportEntry {
    nextEntryId += 1
    return {
      id: nextEntryId,
      filename,
      content,
      status: 'pending',
      report: null,
      verifyFailure: null,
      result: null,
      importFailure: null,
    }
  }

  function addDocuments(
    documents: { filename: string; content: string }[],
  ): number {
    const fresh = documents
      .filter((document) => document.content.trim() !== '')
      .map((document) => createEntry(document.filename, document.content))
    entries.value.push(...fresh)
    return fresh.length
  }

  function addPasted(content: string): number {
    const documents = splitPastedDocuments(content)
    return addDocuments(
      documents.map((document, index) => ({
        filename:
          documents.length === 1 ? 'pasted.md' : `pasted-${index + 1}.md`,
        content: document,
      })),
    )
  }

  async function verifyPending(): Promise<void> {
    const targets = entries.value.filter((entry) => entry.status === 'pending')
    if (targets.length === 0) {
      return
    }
    targets.forEach((entry) => {
      entry.status = 'verifying'
    })
    // Dry-run verification is read-only, so the batch runs in parallel.
    const verified = await apiState.execute(() =>
      Promise.all(targets.map((entry) => verifyEntry(entry))),
    )
    for (const outcome of verified ?? []) {
      outcome.entry.report = outcome.report
      outcome.entry.verifyFailure = outcome.failure
      outcome.entry.status =
        outcome.report?.ok === true ? 'ready' : 'invalid'
    }
  }

  async function importReady(mode: ImportMode): Promise<void> {
    const targets = entries.value.filter((entry) => entry.status === 'ready')
    if (targets.length === 0) {
      return
    }
    targets.forEach((entry) => {
      entry.status = 'importing'
    })
    const applied = await apiState.execute(async () => {
      // Sequential writes: every document is its own library transaction, and
      // one failure must not mask or reorder the remaining outcomes.
      const outcomes: AppliedOutcome[] = []
      for (const entry of targets) {
        outcomes.push(await importEntry(entry, mode))
      }
      return outcomes
    })
    for (const outcome of applied ?? []) {
      outcome.entry.result = outcome.result
      outcome.entry.importFailure = outcome.failure
      outcome.entry.status = outcome.result === null ? 'failed' : 'imported'
    }
  }

  function removeEntry(id: number): void {
    entries.value = entries.value.filter(
      (entry) => entry.id !== id || isTransient(entry.status),
    )
  }

  function clearEntries(): void {
    if (entries.value.some((entry) => isTransient(entry.status))) {
      return
    }
    entries.value = []
  }

  async function verifyEntry(entry: ImportEntry): Promise<VerifiedOutcome> {
    try {
      const report = await api.verifyImport(entry.content, entry.filename)
      return { entry, report, failure: null }
    } catch (cause) {
      return { entry, report: null, failure: describeError(cause) }
    }
  }

  async function importEntry(
    entry: ImportEntry,
    mode: ImportMode,
  ): Promise<AppliedOutcome> {
    try {
      const result = await api.importLibrary(entry.content, mode, entry.filename)
      return { entry, result, failure: null }
    } catch (cause) {
      return { entry, result: null, failure: describeError(cause) }
    }
  }

  return {
    verification,
    lastImport,
    fileResults,
    loading: apiState.loading,
    error: apiState.error,
    verify,
    apply,
    applyFiles,
    entries,
    pendingCount,
    readyCount,
    invalidCount,
    importedCount,
    failedCount,
    isBusy,
    importBlockReason,
    addDocuments,
    addPasted,
    verifyPending,
    importReady,
    removeEntry,
    clearEntries,
  }
}
