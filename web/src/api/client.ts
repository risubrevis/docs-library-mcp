import type {
  BulkImportResult,
  FileImportRequest,
  ImportMode,
  ImportResult,
  Library,
  LibraryInput,
  LibraryListEnvelope,
  LibraryListParams,
  SearchResponse,
  Section,
  SectionInput,
  SectionMove,
  SectionUpdateInput,
  VerifyResponse,
} from './types'

export class ApiError extends Error {
  readonly status: number
  readonly body: unknown

  constructor(status: number, message: string, body: unknown = undefined) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.body = body
  }
}

export type FetchLike = typeof fetch

const NETWORK_ERROR_MESSAGE =
  'Cannot reach the server. Confirm that docs-library-mcp is running.'

interface RequestOptions {
  method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'
  body?: unknown
}

interface ListEnvelope<T> {
  [key: string]: T[] | undefined
}

function errorDetailFromBody(body: unknown): string | undefined {
  if (typeof body !== 'object' || body === null) {
    return undefined
  }
  const detail = (body as { error?: unknown }).error
  if (typeof detail !== 'string' || detail === '') {
    return undefined
  }
  return detail
}

// Maps HTTP statuses to short UI-facing sentences, keeping the server-provided
// detail (the JSON "error" field) so messages stay actionable.
function statusMessage(status: number, body: unknown): string {
  const detail = errorDetailFromBody(body)
  const suffix = detail === undefined ? '' : `: ${detail}`
  if (status === 400) {
    return `Invalid request${suffix}`
  }
  if (status === 404) {
    return `Not found${suffix}`
  }
  if (status === 409) {
    return `Conflict${suffix}`
  }
  if (status >= 500) {
    return `Server error${suffix}`
  }
  return `Request failed with status ${status}${suffix}`
}

async function parseBody(response: Response): Promise<unknown> {
  try {
    return await response.json()
  } catch {
    return undefined
  }
}

async function send(
  path: string,
  options: RequestOptions,
  fetchFn: FetchLike,
): Promise<Response> {
  let response: Response
  try {
    response = await fetchFn(path, {
      method: options.method ?? 'GET',
      headers:
        options.body === undefined
          ? undefined
          : { 'Content-Type': 'application/json' },
      body:
        options.body === undefined ? undefined : JSON.stringify(options.body),
    })
  } catch {
    throw new ApiError(0, NETWORK_ERROR_MESSAGE)
  }
  if (!response.ok) {
    const body = await parseBody(response)
    throw new ApiError(response.status, statusMessage(response.status, body), body)
  }
  return response
}

async function requestJson<T>(
  path: string,
  options: RequestOptions,
  fetchFn: FetchLike,
): Promise<T | undefined> {
  const response = await send(path, options, fetchFn)
  if (response.status === 204) {
    return undefined
  }
  return (await response.json()) as T
}

function hasArrayKey(body: unknown, key: string): body is Record<string, unknown> {
  if (typeof body !== 'object' || body === null) {
    return false
  }
  return Array.isArray((body as Record<string, unknown>)[key])
}

function encodeId(id: string): string {
  return encodeURIComponent(id)
}

export class ApiClient {
  private readonly fetchFn: FetchLike

  constructor(fetchFn: FetchLike = globalThis.fetch) {
    this.fetchFn = fetchFn
  }

  // Builds the GET /api/libraries query string: values are percent-encoded via
  // URLSearchParams and empty or undefined entries are skipped entirely, so
  // the server defaults apply to omitted filters.
  async listLibrariesPage(
    params: LibraryListParams = {},
  ): Promise<LibraryListEnvelope> {
    const query = new URLSearchParams()
    const setText = (key: string, value: string | undefined): void => {
      if (value !== undefined && value.trim() !== '') {
        query.set(key, value.trim())
      }
    }
    const setInt = (key: string, value: number | undefined): void => {
      if (value !== undefined && Number.isInteger(value)) {
        query.set(key, String(value))
      }
    }
    setText('q', params.q)
    setText('active', params.active)
    setText('tag', params.tag)
    setText('sort', params.sort)
    setInt('page', params.page)
    setInt('per_page', params.perPage)
    const suffix = query.size === 0 ? '' : `?${query.toString()}`
    const body = await requestJson<LibraryListEnvelope>(
      `/api/libraries${suffix}`,
      {},
      this.fetchFn,
    )
    return body ?? { libraries: [], total: 0, page: 1, per_page: 0 }
  }

  async getLibrary(id: string): Promise<Library> {
    const library = await requestJson<Library>(
      `/api/libraries/${encodeId(id)}`,
      {},
      this.fetchFn,
    )
    return requireValue(library, `library ${id}`)
  }

  async createLibrary(input: LibraryInput): Promise<Library> {
    const library = await requestJson<Library>(
      '/api/libraries',
      { method: 'POST', body: input },
      this.fetchFn,
    )
    return requireValue(library, 'created library')
  }

  async updateLibrary(id: string, input: LibraryInput): Promise<Library> {
    const library = await requestJson<Library>(
      `/api/libraries/${encodeId(id)}`,
      { method: 'PUT', body: input },
      this.fetchFn,
    )
    return requireValue(library, `library ${id}`)
  }

  async deleteLibrary(id: string): Promise<void> {
    await requestJson<void>(
      `/api/libraries/${encodeId(id)}`,
      { method: 'DELETE' },
      this.fetchFn,
    )
  }

  async toggleLibraryActive(id: string, isActive: boolean): Promise<Library> {
    const library = await requestJson<Library>(
      `/api/libraries/${encodeId(id)}/active`,
      { method: 'PATCH', body: { is_active: isActive } },
      this.fetchFn,
    )
    return requireValue(library, `library ${id}`)
  }

  async updateLibraryOrder(id: string, sortOrder: number): Promise<Library> {
    const library = await requestJson<Library>(
      `/api/libraries/${encodeId(id)}/order`,
      { method: 'PUT', body: { sort_order: sortOrder } },
      this.fetchFn,
    )
    return requireValue(library, `library ${id}`)
  }

  async listSections(libraryId: string): Promise<Section[]> {
    const body = await requestJson<ListEnvelope<Section>>(
      `/api/libraries/${encodeId(libraryId)}/sections`,
      {},
      this.fetchFn,
    )
    return body?.sections ?? []
  }

  async createSection(
    libraryId: string,
    input: SectionInput,
  ): Promise<Section> {
    const section = await requestJson<Section>(
      `/api/libraries/${encodeId(libraryId)}/sections`,
      { method: 'POST', body: input },
      this.fetchFn,
    )
    return requireValue(section, 'created section')
  }

  async updateSection(
    libraryId: string,
    sectionId: number,
    input: SectionUpdateInput,
  ): Promise<Section> {
    const section = await requestJson<Section>(
      `/api/libraries/${encodeId(libraryId)}/sections/${sectionId}`,
      { method: 'PUT', body: input },
      this.fetchFn,
    )
    return requireValue(section, `section ${sectionId}`)
  }

  async deleteSection(libraryId: string, sectionId: number): Promise<void> {
    await requestJson<void>(
      `/api/libraries/${encodeId(libraryId)}/sections/${sectionId}`,
      { method: 'DELETE' },
      this.fetchFn,
    )
  }

  async toggleSectionActive(
    libraryId: string,
    sectionId: number,
    isActive: boolean,
  ): Promise<Section> {
    const section = await requestJson<Section>(
      `/api/libraries/${encodeId(libraryId)}/sections/${sectionId}/active`,
      { method: 'PATCH', body: { is_active: isActive } },
      this.fetchFn,
    )
    return requireValue(section, `section ${sectionId}`)
  }

  async moveSection(
    libraryId: string,
    sectionId: number,
    move: SectionMove,
  ): Promise<Section> {
    const body = 'direction' in move ? move : { parent_id: move.parent_id }
    const section = await requestJson<Section>(
      `/api/libraries/${encodeId(libraryId)}/sections/${sectionId}/move`,
      { method: 'PUT', body },
      this.fetchFn,
    )
    return requireValue(section, `section ${sectionId}`)
  }

  async verifyImport(content: string, filename?: string): Promise<VerifyResponse> {
    const body: Record<string, string> = { content }
    if (filename !== undefined) {
      body.filename = filename
    }
    const report = await requestJson<VerifyResponse>(
      '/api/import/verify',
      { method: 'POST', body },
      this.fetchFn,
    )
    return requireValue(report, 'verify report')
  }

  async importLibrary(
    content: string,
    mode: ImportMode,
    filename?: string,
  ): Promise<ImportResult> {
    const body: Record<string, string> = { mode, content }
    if (filename !== undefined) {
      body.filename = filename
    }
    const result = await requestJson<ImportResult>(
      '/api/import',
      { method: 'POST', body },
      this.fetchFn,
    )
    return requireValue(result, 'import result')
  }

  // Bulk submissions report per-file outcomes in the response body even when
  // the request as a whole fails with 400 or 500, so a failed status with a
  // well-formed "results" array is a normal result, not an error to throw.
  async importFiles(
    files: FileImportRequest[],
    mode: ImportMode,
  ): Promise<BulkImportResult> {
    try {
      const result = await requestJson<BulkImportResult>(
        '/api/import',
        { method: 'POST', body: { mode, files } },
        this.fetchFn,
      )
      return result ?? { results: [] }
    } catch (cause) {
      if (cause instanceof ApiError && hasArrayKey(cause.body, 'results')) {
        return cause.body as unknown as BulkImportResult
      }
      throw cause
    }
  }

  async exportLibrary(id: string): Promise<string> {
    const response = await send(
      `/api/libraries/${encodeId(id)}/export`,
      {},
      this.fetchFn,
    )
    return response.text()
  }

  async search(
    libraryId: string,
    query: string,
    limit?: number,
    maxChars?: number,
    offset?: number,
  ): Promise<SearchResponse> {
    const body: Record<string, unknown> = {
      library_id: libraryId,
      query,
      limit: limit ?? 0,
      max_chars: maxChars ?? 0,
    }
    // The offset is omitted for the first page so older servers that only
    // expect the four-field request keep working unchanged.
    if (offset !== undefined && offset > 0) {
      body.offset = Math.floor(offset)
    }
    const report = await requestJson<SearchResponse>(
      '/api/search',
      { method: 'POST', body },
      this.fetchFn,
    )
    return requireValue(report, 'search response')
  }
}

function requireValue<T>(value: T | undefined, subject: string): T {
  if (value === undefined) {
    throw new ApiError(500, `Server error: empty response for ${subject}`)
  }
  return value
}

export const api = new ApiClient()
