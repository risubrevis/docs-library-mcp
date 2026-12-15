import { readdirSync, readFileSync, statSync } from 'node:fs'
import { join } from 'node:path'
import { describe, expect, it } from 'vitest'

const SOURCE_ROOT = join(import.meta.dirname, '..')

// A URL targets an external host unless the host portion is exactly the
// loopback address: the lookahead after "127.0.0.1" must see a host boundary
// (path separator, query/hash, port, separator punctuation, whitespace, quote,
// or end of line), so a longer host keeps offending.
const EXTERNAL_URL_PATTERN =
  /https?:\/\/(?!127\.0\.0\.1(?=[/?#:,;)]|\s|["'`]|$))[^\s"']+/i

// Scheme-relative targets ("//host") resolve against whatever scheme serves
// the page, so they face the same gate without a scheme anchor. The host
// token must carry a dot-separated suffix so ordinary line comments (which
// usually start with a space or an unpointed word) do not match.
const SCHEME_RELATIVE_PATTERN =
  /(?<![:/\w])\/\/(?!127\.0\.0\.1(?=[/?#:,;)]|\s|["'`]|$))[a-z0-9][a-z0-9._%~+-]*\.[a-z0-9]{2,}(?=[/?#:,;)]|\s|["'`]|$)/i

const SCANNED_EXTENSIONS = ['.ts', '.vue', '.js', '.html', '.json', '.css']

// The gate's own test file embeds deliberately forbidden URLs as pattern
// assertions, so it is the one file the content scan skips.
const GATE_TEST_FILE = 'origin.test.ts'

function isScanned(path: string): boolean {
  if (path.endsWith(GATE_TEST_FILE)) {
    return false
  }
  return SCANNED_EXTENSIONS.some((extension) => path.endsWith(extension))
}

function collectFiles(dir: string): string[] {
  const entries = readdirSync(dir)
  return entries.flatMap((entry) => {
    const path = join(dir, entry)
    if (statSync(path).isDirectory()) {
      return collectFiles(path)
    }
    return isScanned(path) ? [path] : []
  })
}

// The SPA must never target any host but the app origin: the API client uses
// relative paths and the offline guarantee (single binary, no CDN) rests on it.
describe('offline origin gate', () => {
  it('keeps every source file free of external URL targets', () => {
    const offenders = collectFiles(SOURCE_ROOT).filter((path) => {
      const content = readFileSync(path, 'utf-8')
      return EXTERNAL_URL_PATTERN.test(content) || SCHEME_RELATIVE_PATTERN.test(content)
    })
    expect(offenders).toEqual([])
  })

  it('rejects external hosts, including longer hosts that start with the loopback address', () => {
    expect(EXTERNAL_URL_PATTERN.test('http://evil.example/docs')).toBe(true)
    // The previous scan exempted any URL whose host merely STARTED with
    // 127.0.0.1, so this host slipped through:
    expect(EXTERNAL_URL_PATTERN.test('http://127.0.0.1.evil.example/x')).toBe(true)
    // The exempted host portion is exact, not a host-shaped prefix.
    expect(EXTERNAL_URL_PATTERN.test('http://127.0.0.11/docs')).toBe(true)
  })

  it('keeps the exact loopback origin exempt', () => {
    expect(EXTERNAL_URL_PATTERN.test('https://127.0.0.1/docs')).toBe(false)
    expect(EXTERNAL_URL_PATTERN.test('http://127.0.0.1:8765/api')).toBe(false)
  })

  it('flags scheme-relative targets that inherit the serving scheme, but not loopback ones', () => {
    // A bare "//host" inherits the page scheme, which the scheme-anchored
    // pattern never saw:
    expect(SCHEME_RELATIVE_PATTERN.test('//evil.example/asset.js')).toBe(true)
    expect(SCHEME_RELATIVE_PATTERN.test('//127.0.0.1.evil.example/x')).toBe(true)
    expect(SCHEME_RELATIVE_PATTERN.test('//127.0.0.1/asset.js')).toBe(false)
  })
})
