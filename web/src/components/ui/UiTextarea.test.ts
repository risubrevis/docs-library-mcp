import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import UiTextarea from './UiTextarea.vue'

describe('UiTextarea', () => {
  it('renders the bound value with label association and default rows', () => {
    const wrapper = mount(UiTextarea, {
      props: { modelValue: 'hello world', label: 'Content' },
    })

    const textarea = wrapper.find('textarea')
    expect((textarea.element as HTMLTextAreaElement).value).toBe('hello world')
    expect(textarea.attributes('rows')).toBe('3')
    expect(wrapper.find('label').attributes('for')).toBe(textarea.attributes('id'))
  })

  it('emits update:modelValue on input', async () => {
    const wrapper = mount(UiTextarea, {
      props: { modelValue: '' },
    })

    await wrapper.find('textarea').setValue('new text')

    expect(wrapper.emitted('update:modelValue')).toEqual([['new text']])
  })

  it('error replaces hint and styles the border as danger', () => {
    const withError = mount(UiTextarea, {
      props: { modelValue: 'x', error: 'Required', hint: 'Markdown only' },
    })
    expect(withError.text()).toContain('Required')
    expect(withError.text()).not.toContain('Markdown only')
    expect(withError.find('textarea').classes()).toContain('border-danger')

    const withHint = mount(UiTextarea, {
      props: { modelValue: 'x', hint: 'Markdown only' },
    })
    expect(withHint.text()).toContain('Markdown only')
    expect(withHint.text()).not.toContain('Required')
    expect(withHint.find('textarea').classes()).not.toContain('border-danger')
  })

  it('applies mono and resize options with custom rows', () => {
    const wrapper = mount(UiTextarea, {
      props: { modelValue: '', mono: true, resize: 'vertical', rows: 5 },
    })
    const textarea = wrapper.find('textarea')
    expect(textarea.classes()).toContain('font-mono')
    expect(textarea.classes()).toContain('resize-y')
    expect(textarea.attributes('rows')).toBe('5')

    const plain = mount(UiTextarea, { props: { modelValue: '' } })
    expect(plain.find('textarea').classes()).not.toContain('font-mono')
    expect(plain.find('textarea').classes()).toContain('resize-none')
  })

  it('uses a caller-provided id for the native element and label', () => {
    const wrapper = mount(UiTextarea, {
      props: { modelValue: '', label: 'Body', id: 'section-body' },
    })
    expect(wrapper.find('textarea').attributes('id')).toBe('section-body')
    expect(wrapper.find('label').attributes('for')).toBe('section-body')
  })
})
