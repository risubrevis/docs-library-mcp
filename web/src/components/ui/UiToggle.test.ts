import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import UiToggle from './UiToggle.vue'

describe('UiToggle', () => {
  it('toggles the model on click', async () => {
    const wrapper = mount(UiToggle, { props: { modelValue: false } })
    expect(wrapper.attributes('aria-checked')).toBe('false')

    await wrapper.trigger('click')

    expect(wrapper.emitted('update:modelValue')).toEqual([[true]])
  })

  it('clicking from on emits false and reflects aria-checked', async () => {
    const wrapper = mount(UiToggle, { props: { modelValue: true } })
    expect(wrapper.attributes('aria-checked')).toBe('true')

    await wrapper.trigger('click')

    expect(wrapper.emitted('update:modelValue')).toEqual([[false]])
  })

  it('renders the visible label', () => {
    const wrapper = mount(UiToggle, { props: { modelValue: false, label: 'Autosave' } })
    expect(wrapper.text()).toContain('Autosave')
    expect(wrapper.attributes('aria-label')).toBe('Autosave')
    expect(wrapper.attributes('role')).toBe('switch')
  })

  it('disabled blocks toggling', async () => {
    const wrapper = mount(UiToggle, {
      props: { modelValue: false, label: 'Locked', disabled: true },
    })
    expect(wrapper.attributes('disabled')).toBeDefined()

    await wrapper.trigger('click')

    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })
})
