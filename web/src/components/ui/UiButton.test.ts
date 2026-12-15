import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import UiButton from './UiButton.vue'

describe('UiButton', () => {
  it('renders variant and size classes', () => {
    const primary = mount(UiButton, { props: { variant: 'primary' } })
    expect(primary.classes()).toContain('bg-accent')
    expect(primary.classes()).toContain('h-9')

    const smallGhost = mount(UiButton, { props: { variant: 'ghost', size: 'sm' } })
    expect(smallGhost.classes()).toContain('h-7')
    expect(smallGhost.classes()).toContain('text-muted')
    expect(smallGhost.text()).toBe('')
  })

  it('defaults to a secondary button with type button', () => {
    const wrapper = mount(UiButton, { slots: { default: 'Save' } })
    expect(wrapper.classes()).toContain('bg-surface')
    expect(wrapper.attributes('type')).toBe('button')
    expect(wrapper.text()).toBe('Save')
  })

  it('submits forms when type is submit', () => {
    const wrapper = mount(UiButton, { props: { type: 'submit' } })
    expect(wrapper.attributes('type')).toBe('submit')
  })

  it('emits click', async () => {
    const wrapper = mount(UiButton)
    await wrapper.trigger('click')
    expect(wrapper.emitted('click')).toHaveLength(1)
  })

  it('loading disables the button and shows a spinner', () => {
    const wrapper = mount(UiButton, { props: { loading: true } })
    expect(wrapper.attributes('disabled')).toBeDefined()
    expect(wrapper.find('svg.animate-spin').exists()).toBe(true)

    const idle = mount(UiButton)
    expect(idle.attributes('disabled')).toBeUndefined()
    expect(idle.find('svg').exists()).toBe(false)
  })

  it('renders the danger-outline variant classes', () => {
    const wrapper = mount(UiButton, { props: { variant: 'danger-outline' } })
    expect(wrapper.classes()).toContain('border-danger/40')
    expect(wrapper.classes()).toContain('text-danger')
    expect(wrapper.classes()).toContain('hover:bg-danger-soft')
    expect(wrapper.classes()).toContain('focus-visible:ring-danger/60')
  })
})
