import { ref } from 'vue'
import { api } from '@/api/client'
import type {
  FileImportRequest,
  FileImportResult,
  ImportMode,
  ImportResult,
  VerifyResponse,
} from '@/api/types'
import { useApi } from './useApi'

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

  return {
    verification,
    lastImport,
    fileResults,
    loading: apiState.loading,
    error: apiState.error,
    verify,
    apply,
    applyFiles,
  }
}
