import DOMPurify from 'dompurify'
import hljs from 'highlight.js/lib/common'
import { marked } from 'marked'
import { markedHighlight } from 'marked-highlight'

import 'highlight.js/styles/github.css'

// Code fences with a language known to highlight.js get highlighted output;
// unknown or missing tags degrade to plaintext so rendering never throws.
function highlightCode(code: string, language: string): string {
  const resolved = hljs.getLanguage(language) ? language : 'plaintext'
  return hljs.highlight(code, { language: resolved, ignoreIllegals: true }).value
}

marked.use(
  markedHighlight({
    langPrefix: 'hljs language-',
    emptyLangClass: 'hljs',
    highlight: highlightCode,
  }),
)

export function renderMarkdown(markdown: string): string {
  // Untrusted markdown becomes HTML, so DOMPurify is the sanitation contract:
  // scripts, event handlers, and unsafe URL schemes drop out while benign
  // markup survives.
  return DOMPurify.sanitize(
    marked.parse(markdown, { async: false, gfm: true, breaks: true }),
  )
}
