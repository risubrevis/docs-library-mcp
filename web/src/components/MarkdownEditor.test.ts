import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import MarkdownEditor from './MarkdownEditor.vue'

describe('MarkdownEditor', () => {
  it('renders a live preview from the bound content', async () => {
    const wrapper = mount(MarkdownEditor, {
      props: {
        label: 'Markdown content',
        modelValue: '# Setup\n\nRun the tests.',
      },
    })

    const preview = wrapper.find('.markdown-preview')
    expect(preview.html()).toContain('<h1>Setup</h1>')
    expect(preview.html()).toContain('Run the tests.')
  })

  it('re-renders the preview and counts characters when content changes', async () => {
    const wrapper = mount(MarkdownEditor, {
      props: {
        label: 'Markdown content',
        modelValue: '',
      },
    })

    await wrapper.setProps({ modelValue: '```ts\nconst a = 1\n```' })

    const preview = wrapper.find('.markdown-preview')
    expect(preview.html()).toContain('hljs-keyword')
    expect(wrapper.text()).toContain('21 chars')
  })

  it('keeps raw html inert in the preview', async () => {
    const wrapper = mount(MarkdownEditor, {
      props: {
        label: 'Markdown content',
        modelValue: '',
      },
    })

    await wrapper.setProps({ modelValue: '<img src=x onerror=alert(1)>' })

    const preview = wrapper.find('.markdown-preview')
    expect(preview.html()).toContain('<img src="x">')
    expect(preview.html()).not.toContain('onerror')
  })
})
