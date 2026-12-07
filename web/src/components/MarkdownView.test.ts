import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import MarkdownView from './MarkdownView.vue'

// MarkdownView delegates to the shared renderer in src/utils/markdown.ts
// (marked + DOMPurify + highlight.js), so these tests pin its user-visible
// contract: inline formatting, sanitization, and GFM structures.
function render(text: string) {
  return mount(MarkdownView, { props: { text } })
}

describe('MarkdownView', () => {
  it('renders paragraphs with inline code, emphasis, and links', () => {
    const view = render(
      'Use `watchEffect` for **side effects** and read the [guide](https://127.0.0.1/docs).',
    )

    const html = view.html()
    expect(html).toContain('<code>watchEffect</code>')
    expect(html).toContain('<strong>side effects</strong>')
    expect(html).toContain('<a href="https://127.0.0.1/docs"')
    expect(html).toContain('>guide</a>')
  })

  it('never executes embedded script from raw markup', () => {
    const view = render('<img src="x" onerror="alert(1)"> plain text')

    expect(view.find('img[onerror]').exists()).toBe(false)
    expect(view.find('script').exists()).toBe(false)
    expect(view.text()).toContain('plain text')

    const scripted = render('<script>alert(1)</script>safe')
    expect(scripted.find('script').exists()).toBe(false)
    expect(scripted.text()).toContain('safe')
  })

  it('renders fenced code blocks with the language class', () => {
    const view = render('```ts\nconst total = 1 + 2\n```')

    const code = view.find('code.language-ts')
    expect(code.exists()).toBe(true)
    expect(view.find('pre').exists()).toBe(true)
    expect(code.text()).toBe('const total = 1 + 2')
  })

  it('renders headings and lists', () => {
    const view = render('## Layout\n\n- alpha\n- beta\n\n1. one\n2. two')

    expect(view.find('h2').text()).toBe('Layout')
    expect(view.findAll('ul li')).toHaveLength(2)
    expect(view.findAll('ol li')).toHaveLength(2)
  })

  it('renders pipe tables when a separator row is present', () => {
    const view = render('| Name | Default |\n| ---- | ------- |\n| limit | 5 |')

    const headers = view.findAll('th')
    expect(headers.map((header) => header.text())).toEqual(['Name', 'Default'])
    expect(view.findAll('tbody td')).toHaveLength(2)
  })

  it('falls back to a paragraph for malformed tables', () => {
    const view = render('| Name | Default |\n| limit | 5 |')

    expect(view.find('table').exists()).toBe(false)
    expect(view.text()).toContain('| Name | Default |')
  })

  it('never turns javascript: URLs into live link targets', () => {
    const view = render('[bad](javascript:void) [ok](https://127.0.0.1/brave)')

    expect(view.html()).not.toContain('javascript:')
    const safeHref = view
      .findAll('a')
      .find((anchor) => anchor.attributes('href') === 'https://127.0.0.1/brave')
    expect(safeHref).toBeDefined()
    expect(view.text()).toContain('bad')
  })

  it('renders blockquotes and horizontal rules', () => {
    const view = render('> note to self\n\n---')

    expect(view.find('blockquote').text()).toBe('note to self')
    expect(view.find('hr').exists()).toBe(true)
  })
})
