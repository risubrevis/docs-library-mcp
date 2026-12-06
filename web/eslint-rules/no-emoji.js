// Custom ESLint rule enforcing the project-wide emoji ban (design D11):
// every icon in the SPA must come from lucide-vue-next, so emoji characters
// are treated as a defect in source files.
const EMOJI_PATTERN = new RegExp(
  [
    '\\u{1F004}',
    '\\u{1F0CF}',
    '[\\u{1F100}-\\u{1F1FF}]',
    '[\\u{1F200}-\\u{1F2FF}]',
    '[\\u{1F300}-\\u{1F5FF}]',
    '[\\u{1F600}-\\u{1F64F}]',
    '[\\u{1F680}-\\u{1F6FF}]',
    '[\\u{1F7E0}-\\u{1F7EB}]',
    '\\u{1F7F0}',
    '[\\u{1F900}-\\u{1F9FF}]',
    '[\\u{1FA00}-\\u{1FAFF}]',
    '[\\u{2600}-\\u{26FF}]',
    '[\\u{2700}-\\u{27BF}]',
    '[\\u{2B00}-\\u{2BFF}]',
    '\\u{203C}',
    '\\u{2049}',
    '\\u{2122}',
    '\\u{2139}',
    '\\u{24C2}',
    '[\\u{2934}-\\u{2935}]',
    '\\u{3030}',
    '\\u{303D}',
    '\\u{3297}',
    '\\u{3299}',
    '\\u{FE0F}',
  ].join('|'),
  'u',
)

export default {
  meta: {
    type: 'problem',
    docs: {
      description: 'Disallow emoji characters in source files',
    },
    schema: [],
    messages: {
      emoji:
        'Emoji characters are banned in the SPA; use lucide-vue-next icons instead (found "{{ emoji }}").',
    },
  },
  create(context) {
    return {
      Program() {
        const text = context.sourceCode.getText()
        const lines = text.split('\n')
        for (let index = 0; index < lines.length; index += 1) {
          const match = lines[index].match(EMOJI_PATTERN)
          if (!match) {
            continue
          }
          context.report({
            node: context.sourceCode.ast,
            loc: { line: index + 1, column: lines[index].indexOf(match[0]) },
            messageId: 'emoji',
            data: { emoji: match[0] },
          })
        }
      },
    }
  },
}
