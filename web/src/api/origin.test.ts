import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const SOURCE_ROOT = join(import.meta.dirname, '..')
const EXTERNAL_URL_PATTERN = /https?:\/\/(?!127\.0\.0\.1)[^\s"']+/i

function collectFiles(dir: string): string[] {
  const entries = readdirSync(dir)
  return entries.flatMap((entry) => {
    const path = join(dir, entry)
    if (statSync(path).isDirectory()) {
      return collectFiles(path)
    }
    return path.endsWith('.ts') || path.endsWith('.vue') ? [path] : []
  })
}

// The SPA must never target any host but the app origin: the API client uses
// relative paths and the offline guarantee (single binary, no CDN) rests on it.
describe('offline origin gate', () => {
  it('keeps every source file free of external URL targets', () => {
    const offenders = collectFiles(SOURCE_ROOT).filter((path) => {
      const content = readFileSync(path, 'utf-8')
      return EXTERNAL_URL_PATTERN.test(content)
    })
    expect(offenders).toEqual([])
  })
})
