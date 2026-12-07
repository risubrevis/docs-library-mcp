import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('renderMarkdown', () => {
  it('renders commonmark constructs to html', () => {
    const html = renderMarkdown('# Setup\n\nA **bold** intro.\n\n- one\n- two')

    expect(html).toContain('<h1>Setup</h1>')
    expect(html).toContain('<strong>bold</strong>')
    expect(html).toContain('<ul>')
    expect(html).toContain('<li>one</li>')
  })

  it('renders gfm task lists', () => {
    const html = renderMarkdown('- [x] done\n- [ ] todo')

    expect(html).toContain('type="checkbox"')
  })

  it('highlights fenced code blocks with hljs classes', () => {
    const html = renderMarkdown('```ts\nconst x: number = 1\n```')

    expect(html).toContain('<code class="hljs language-ts">')
    expect(html).toContain('hljs-keyword')
  })

  it('falls back to plaintext highlighting for unknown languages', () => {
    const html = renderMarkdown('```fancy-lang\nplain body\n```')

    expect(html).toContain('<code class="hljs language-fancy-lang">')
    expect(html).not.toContain('<span')
  })

  it('adds the hljs base class to fences without a language', () => {
    const html = renderMarkdown('```\nplain body\n```')

    expect(html).toContain('<code class="hljs">')
  })

  it('inerts dangerous markup instead of executing it', () => {
    const html = renderMarkdown(
      '<img src="x" onerror="alert(1)"> <script>alert(1)</script>world',
    )

    expect(html).toContain('<img src="x">')
    expect(html).not.toContain('onerror')
    expect(html).not.toContain('<script')
    expect(html).toContain('world')
  })

  it('strips unsafe link urls while keeping safe ones', () => {
    const html = renderMarkdown(
      '[bad](javascript:void) [ok](https://127.0.0.1/docs)',
    )

    expect(html).toContain('<a>bad</a>')
    expect(html).toContain('<a href="https://127.0.0.1/docs">ok</a>')
  })
})
