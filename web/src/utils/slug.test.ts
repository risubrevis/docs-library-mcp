import { describe, expect, it } from 'vitest'
import { slugify } from './slug'

describe('slugify', () => {
  it('matches the parser library-id slug convention', () => {
    expect(slugify('Vue.js')).toBe('vue-js')
    expect(slugify('  My  Docs!  ')).toBe('my-docs')
    expect(slugify('C++')).toBe('c')
    expect(slugify('中文文档')).toBe('')
  })
})
