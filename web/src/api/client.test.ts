import { describe, expect, it, vi } from 'vitest'
import { ApiClient, ApiError } from './client'
import type { Library, Section } from './types'

const library: Library = {
  id: 'vue-guide',
  name: 'Vue Guide',
  version: '1.0.0',
  description: 'A guide',
  tags: ['vue'],
  is_active: true,
  sort_order: 0,
  section_count: 3,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const section: Section = {
  id: 7,
  library_id: 'vue-guide',
  parent_id: null,
  title: 'Reactivity',
  breadcrumb: 'Reactivity',
  heading_level: 1,
  content: 'ref and computed',
  token_estimate: 4,
  sort_order: 0,
  is_active: true,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

function textResponse(status: number, body: string): Response {
  return new Response(body, { status })
}

function clientWith(response: Response): { client: ApiClient; fetchMock: ReturnType<typeof vi.fn> } {
  const fetchMock = vi.fn().mockResolvedValue(response)
  return { client: new ApiClient(fetchMock as unknown as typeof fetch), fetchMock }
}

describe('ApiClient request building', () => {
  it('lists libraries through the wrapped libraries envelope', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { libraries: [library], total: 1, page: 1, per_page: 25 }),
    )

    await expect(client.listLibrariesPage()).resolves.toEqual({
      libraries: [library],
      total: 1,
      page: 1,
      per_page: 25,
    })
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/libraries',
      expect.objectContaining({ method: 'GET' }),
    )
  })

  it('builds the listing query string from the given params', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { libraries: [], total: 0, page: 2, per_page: 25 }),
    )

    await client.listLibrariesPage({
      q: 'vue guide',
      active: 'inactive',
      tag: 'tag a',
      sort: '-name',
      page: 2,
      perPage: 25,
    })
    expect(fetchMock.mock.calls[0][0]).toBe(
      '/api/libraries?q=vue+guide&active=inactive&tag=tag+a&sort=-name&page=2&per_page=25',
    )
  })

  it('skips empty listing params so server defaults apply', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { libraries: [], total: 0, page: 1, per_page: 0 }),
    )

    await client.listLibrariesPage({ q: '   ', active: 'all', tag: undefined, sort: 'manual' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/libraries?active=all&sort=manual')
  })

  // The server's legacy unpaginated mode triggers only when the query carries
  // NEITHER page nor per_page: encoding per_page=0 would be clamped to the
  // default page size of 20 instead.
  it('omits page and per_page for the unpaginated listing', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { libraries: [library], total: 1, page: 1, per_page: 0 }),
    )

    await client.listLibrariesPage({})
    expect(fetchMock.mock.calls[0][0]).toBe('/api/libraries')
  })

  it('sends exactly the two params of the full manual-order listing', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { libraries: [library], total: 1, page: 1, per_page: 0 }),
    )

    await client.listLibrariesPage({ active: 'all', sort: 'manual' })
    expect(fetchMock.mock.calls[0][0]).toBe('/api/libraries?active=all&sort=manual')
  })

  it('posts JSON bodies with the JSON content type', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(201, library))

    await expect(
      client.createLibrary({ name: 'Vue Guide', tags: ['vue'] }),
    ).resolves.toEqual(library)
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(path).toBe('/api/libraries')
    expect(init.method).toBe('POST')
    expect(init.headers).toEqual({ 'Content-Type': 'application/json' })
    expect(JSON.parse(init.body as string)).toEqual({ name: 'Vue Guide', tags: ['vue'] })
  })

  it('encodes path ids', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(200, library))

    await client.getLibrary('vue guide/2')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/libraries/vue%20guide%2F2')
  })

  it('toggles library state with an explicit is_active body', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(200, library))

    await client.toggleLibraryActive('vue-guide', false)
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(init.method).toBe('PATCH')
    expect(JSON.parse(init.body as string)).toEqual({ is_active: false })
  })

  it('updates library order with a sort_order body', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(200, library))

    await client.updateLibraryOrder('vue-guide', 3)
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body as string)).toEqual({ sort_order: 3 })
  })

  it('maps the delete confirmation to DELETE with no body', async () => {
    const { client, fetchMock } = clientWith(new Response(null, { status: 204 }))

    await expect(client.deleteLibrary('vue-guide')).resolves.toBeUndefined()
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(path).toBe('/api/libraries/vue-guide')
    expect(init.method).toBe('DELETE')
    expect(init.body).toBeUndefined()
  })

  it('unwraps the sections envelope', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(200, { sections: [section] }))

    await expect(client.listSections('vue-guide')).resolves.toEqual([section])
    expect(fetchMock.mock.calls[0][0]).toBe('/api/libraries/vue-guide/sections')
  })

  it('sends a sibling direction move without parent_id', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(200, section))

    await client.moveSection('vue-guide', 7, { direction: 'up' })
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body as string)).toEqual({ direction: 'up' })
  })

  it('sends an explicit null parent_id to promote a section to root', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(200, section))

    await client.moveSection('vue-guide', 7, { parent_id: null })
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(JSON.parse(init.body as string)).toEqual({ parent_id: null })
  })

  it('sends a numeric parent_id to reparent a section', async () => {
    const { client, fetchMock } = clientWith(jsonResponse(200, section))

    await client.moveSection('vue-guide', 7, { parent_id: 12 })
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(JSON.parse(init.body as string)).toEqual({ parent_id: 12 })
  })

  it('verifies an import draft before applying it', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { ok: true, library: {}, sections: [], errors: [], warnings: [], stats: {} }),
    )

    await client.verifyImport('# Guide', 'guide.md')
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(path).toBe('/api/import/verify')
    expect(init.method).toBe('POST')
    expect(JSON.parse(init.body as string)).toEqual({ content: '# Guide', filename: 'guide.md' })
  })

  it('omits the filename for pasted import content', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(201, { library_id: 'vue-guide', section_count: 1, warnings: [], replaced: false }),
    )

    await client.importLibrary('# Guide', 'upsert')
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(init.method).toBe('POST')
    expect(JSON.parse(init.body as string)).toEqual({ mode: 'upsert', content: '# Guide' })
  })

  it('returns per-file bulk results even when the bulk import answers 400', async () => {
    const bulkBody = {
      error: '1 of 2 file(s) failed to import',
      results: [
        { filename: 'a.md', ok: true, library_id: 'a', section_count: 2, warnings: [], replaced: false },
        { filename: 'b.md', ok: false, warnings: [], errors: ['missing name'] },
      ],
    }
    const { client } = clientWith(jsonResponse(400, bulkBody))

    await expect(
      client.importFiles(
        [
          { filename: 'a.md', content: '# A' },
          { filename: 'b.md', content: 'broken' },
        ],
        'create',
      ),
    ).resolves.toEqual(bulkBody)
  })

  it('exports a library as a markdown document', async () => {
    const { client, fetchMock } = clientWith(textResponse(200, '# Vue Guide\n\nHello'))

    await expect(client.exportLibrary('vue-guide')).resolves.toBe('# Vue Guide\n\nHello')
    expect(fetchMock.mock.calls[0][0]).toBe('/api/libraries/vue-guide/export')
  })

  it('searches with the encoded budget body and omits the first-page offset', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { results: [], total_found: 0, truncated: false, markdown: '' }),
    )

    await client.search('vue-guide', 'ref', 3, 2000)
    const [path, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(path).toBe('/api/search')
    expect(JSON.parse(init.body as string)).toEqual({
      library_id: 'vue-guide',
      query: 'ref',
      limit: 3,
      max_chars: 2000,
    })
  })

  it('sends the search offset only when it advances past the first window', async () => {
    const first = clientWith(jsonResponse(200, { results: [], total_found: 0, truncated: false, markdown: '' }))
    await first.client.search('vue-guide', 'ref', 3, 2000, 6)
    const [, init] = first.fetchMock.mock.calls[0] as [string, RequestInit]
    expect(JSON.parse(init.body as string)).toEqual({
      library_id: 'vue-guide',
      query: 'ref',
      limit: 3,
      max_chars: 2000,
      offset: 6,
    })

    // A zero offset reuses the legacy four-field request shape.
    const second = clientWith(jsonResponse(200, { results: [], total_found: 0, truncated: false, markdown: '' }))
    await second.client.search('vue-guide', 'ref', 3, 2000, 0)
    const [, zeroInit] = second.fetchMock.mock.calls[0] as [string, RequestInit]
    expect(JSON.parse(zeroInit.body as string)).not.toHaveProperty('offset')
  })

  it('searches the global mode with an empty library id', async () => {
    const { client, fetchMock } = clientWith(
      jsonResponse(200, { results: [], total_found: 0, truncated: false, markdown: '' }),
    )

    await client.search('', 'ref', 5, 6000)
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit]
    expect(JSON.parse(init.body as string)).toEqual({
      library_id: '',
      query: 'ref',
      limit: 5,
      max_chars: 6000,
    })
  })
})

describe('ApiClient error mapping', () => {
  const cases: Array<{ status: number; expectedPrefix: string }> = [
    { status: 400, expectedPrefix: 'Invalid request' },
    { status: 404, expectedPrefix: 'Not found' },
    { status: 409, expectedPrefix: 'Conflict' },
    { status: 500, expectedPrefix: 'Server error' },
    { status: 502, expectedPrefix: 'Server error' },
  ]

  it.each(cases)('maps status $status to "$expectedPrefix"', async ({ status, expectedPrefix }) => {
    const { client } = clientWith(jsonResponse(status, { error: 'library "x" not found' }))
    const failure = await client.getLibrary('x').catch((cause: unknown) => cause)

    expect(failure).toBeInstanceOf(ApiError)
    expect((failure as ApiError).message).toBe(`${expectedPrefix}: library "x" not found`)
    expect((failure as ApiError).status).toBe(status)
  })

  it('keeps a bare error body without detail', async () => {
    const { client } = clientWith(jsonResponse(404, {}))

    await expect(client.getLibrary('x')).rejects.toThrow('Not found')
  })

  it('surfaces unknown statuses verbatim', async () => {
    const { client } = clientWith(jsonResponse(418, { error: 'teapot' }))

    await expect(client.getLibrary('x')).rejects.toThrow('Request failed with status 418: teapot')
  })

  it('reports unreachable servers when fetch rejects', async () => {
    const fetchMock = vi.fn().mockRejectedValue(new TypeError('network down'))
    const client = new ApiClient(fetchMock as unknown as typeof fetch)

    await expect(client.listLibrariesPage()).rejects.toThrow('Cannot reach the server')
  })

  it('propagates the server error body for failed single-file imports', async () => {
    const { client } = clientWith(
      jsonResponse(400, { error: 'missing front matter name', errors: ['missing front matter name'], warnings: [] }),
    )

    const failure = await client.importLibrary('broken', 'create').catch((cause: unknown) => cause)
    expect((failure as ApiError).body).toEqual({
      error: 'missing front matter name',
      errors: ['missing front matter name'],
      warnings: [],
    })
  })
})
