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

  it('inserts two spaces on Tab instead of moving focus', async () => {
    const wrapper = mount(MarkdownEditor, {
      props: {
        label: 'Markdown content',
        modelValue: 'alpha\nbeta',
      },
    })

    const textarea = wrapper.find('textarea')
    textarea.element.setSelectionRange(6, 6)

    await textarea.trigger('keydown', { key: 'Tab' })

    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['alpha\n  beta'])
  })

  it('wraps the textarea selection with bold markers', async () => {
    const wrapper = mount(MarkdownEditor, {
      props: {
        label: 'Markdown content',
        modelValue: 'hello world',
      },
    })

    const textarea = wrapper.find('textarea')
    textarea.element.setSelectionRange(0, 5)

    await wrapper.get('button[aria-label="Bold"]').trigger('click')

    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['**hello** world'])
  })

  function findModeButton(wrapper: Awaited<ReturnType<typeof mount>>, label: string) {
    const button = wrapper
      .findAll('[aria-label="Editor view mode"] button')
      .find((candidate) => candidate.text() === label)
    if (button === undefined) {
      throw new Error(`View mode button not found: ${label}`)
    }
    return button
  }

  function mountWithContent(modelValue: string) {
    return mount(MarkdownEditor, {
      props: {
        label: 'Markdown content',
        modelValue,
      },
    })
  }

  it('shows the textarea and hides the preview in write mode', async () => {
    const wrapper = mountWithContent('# Setup\n\nRun the tests.')

    expect(findModeButton(wrapper, 'Write').attributes('aria-pressed')).toBe('false')
    await findModeButton(wrapper, 'Write').trigger('click')

    expect(findModeButton(wrapper, 'Write').attributes('aria-pressed')).toBe('true')
    expect(findModeButton(wrapper, 'Preview').attributes('aria-pressed')).toBe('false')
    expect(wrapper.find('textarea').isVisible()).toBe(true)
    expect(wrapper.find('.markdown-preview').exists()).toBe(false)
  })

  it('hides the textarea through v-show and shows the preview in preview mode', async () => {
    const wrapper = mountWithContent('# Setup\n\nRun the tests.')

    await findModeButton(wrapper, 'Preview').trigger('click')

    expect(findModeButton(wrapper, 'Preview').attributes('aria-pressed')).toBe('true')
    expect(findModeButton(wrapper, 'Write').attributes('aria-pressed')).toBe('false')
    // The write pane stays mounted behind the v-show toggle.
    expect(wrapper.find('textarea').exists()).toBe(true)
    expect(
      (wrapper.get('textarea').element.parentElement as HTMLElement).style.display,
    ).toBe('none')
    expect(wrapper.find('.markdown-preview').exists()).toBe(true)
  })
})
