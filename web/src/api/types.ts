export interface Library {
  id: string
  name: string
  version: string
  description: string
  tags: string[]
  is_active: boolean
  sort_order: number
  section_count: number
  created_at: string
  updated_at: string
}

export interface LibraryInput {
  name?: string
  version?: string
  description?: string
  tags?: string[]
}

export interface Section {
  id: number
  library_id: string
  parent_id: number | null
  title: string
  breadcrumb: string
  heading_level: number
  content: string
  token_estimate: number
  sort_order: number
  is_active: boolean
  created_at: string
  updated_at: string
}

export interface SectionInput {
  title: string
  content: string
  parent_id?: number | null
  heading_level?: number
}

export interface SectionUpdateInput {
  title?: string
  content?: string
}

export type SectionMoveDirection = 'up' | 'down'

// Mirrors the move endpoint contract: a sibling direction and a new parent id
// are mutually exclusive, and explicit `parent_id: null` promotes a section
// back to the root level.
export type SectionMove = { direction: SectionMoveDirection } | { parent_id: number | null }

export interface SearchResult {
  library_id: string
  library_name: string
  section_id: number
  breadcrumb: string
  title: string
  content: string
  score: number
}

export interface SearchResponse {
  results: SearchResult[]
  total_found: number
  truncated: boolean
  markdown: string
  // Optional budget policy echoed by the server; older responses omit it.
  limits?: SearchLimits
}

// Mirrors the server's budget policy bounds (internal/core/budget.go, D7):
// the default and maximum result limits plus the character budget applied
// across packed results. The SPA adopts published policies only when they are
// coherent (useSearch.ts: sanitizeLimits) and clamps max_chars to a 100k
// page budget.
export interface SearchLimits {
  default_limit: number
  max_limit: number
  max_chars: number
}

export interface VerifyLibrary {
  id: string
  name: string
  version: string
  description: string
  tags: string[]
  is_active: boolean
}

export interface VerifySection {
  title: string
  breadcrumb: string
  heading_level: number
  content: string
  token_estimate: number
  sort_order: number
}

export interface VerifyStats {
  section_count: number
  heading_tree: string
  avg_chunk_size: number
  max_chunk_size: number
  max_nesting_depth: number
}

export interface VerifyResponse {
  ok: boolean
  library: VerifyLibrary
  sections: VerifySection[]
  errors: string[]
  warnings: string[]
  stats: VerifyStats
}

export type ImportMode = 'create' | 'upsert' | 'replace'

export interface ImportResult {
  library_id: string
  section_count: number
  warnings: string[]
  replaced: boolean
}

export interface FileImportRequest {
  filename: string
  content: string
}

export interface FileImportResult {
  filename: string
  ok: boolean
  library_id?: string
  section_count?: number
  replaced: boolean
  warnings: string[]
  errors?: string[]
}

export interface BulkImportResult {
  error?: string
  results: FileImportResult[]
}
