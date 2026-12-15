import { mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, describe, expect, it } from 'vitest'
import UiModal from './UiModal.vue'
import { useBodyScrollLock, useOverlayStack } from '@/composables/useOverlayUi'

// Teleported dialogs are asserted directly on document.body, mirroring the
// ConfirmDialog patterns used by the view tests.
let wrapper: VueWrapper | null = null

async function openModal(props: Record<string, unknown> = {}): Promise<VueWrapper> {
  const instance = mount(UiModal, {
    props: {
      modelValue: true,
      'onUpdate:modelValue': (value: boolean) => instance.setProps({ modelValue: value }),
      ...props,
    },
    slots: {
      default: '<button id="first">First</button><button id="second">Second</button>',
    },
  })
  wrapper = instance
  await nextTick()
  await nextTick()
  return instance
}

function dialog(): HTMLElement {
  const el = document.body.querySelector<HTMLElement>('[role="dialog"]')
  if (el === null) throw new Error('modal dialog is not open')
  return el
}

function pressKey(key: string, init: Partial<KeyboardEventInit> = {}): void {
  window.dispatchEvent(new KeyboardEvent('keydown', { key, ...init }))
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  document.body.innerHTML = ''
})

describe('UiModal', () => {
  it('renders an aria-modal dialog when open', async () => {
    await openModal({ title: 'Confirm' })

    const el = dialog()
    expect(el.getAttribute('aria-modal')).toBe('true')
    expect(el.getAttribute('aria-label')).toBe('Confirm')
    expect(document.body.textContent).toContain('First')
    expect(document.body.textContent).toContain('Second')
  })

  it('locks body scroll while open and unlocks after close', async () => {
    const instance = await openModal()
    expect(document.body.style.overflow).toBe('hidden')

    await instance.setProps({ modelValue: false })

    expect(document.body.style.overflow).toBe('')
  })

  it('Escape closes the modal', async () => {
    const instance = await openModal({ title: 'Confirm' })

    pressKey('Escape')

    expect(instance.emitted('update:modelValue')).toEqual([[false]])
    await nextTick()
    expect(document.body.style.overflow).toBe('')
  })

  it('clicking the backdrop closes the modal', async () => {
    const instance = await openModal()
    // Test-utils wraps transitions in stub elements, so the backdrop is not
    // the dialog's direct parent. Target it by its classes instead.
    const backdrop = document.body.querySelector<HTMLDivElement>('.fixed.inset-0')
    if (backdrop === null) throw new Error('backdrop not found')

    backdrop.dispatchEvent(new MouseEvent('click'))

    expect(instance.emitted('update:modelValue')).toEqual([[false]])
  })

  it('moves focus into the dialog on open and restores it on close', async () => {
    const outside = document.createElement('button')
    outside.textContent = 'Outside'
    document.body.appendChild(outside)
    outside.focus()
    expect(document.activeElement).toBe(outside)

    const instance = await openModal()
    expect(dialog().contains(document.activeElement)).toBe(true)

    await instance.setProps({ modelValue: false })

    expect(document.activeElement).toBe(outside)
  })

  it('Tab cycles focus inside the dialog', async () => {
    await openModal()

    // Without a title the header holds only the Close button, so the focus
    // cycle is Close -> First -> Second -> Close.
    const close = document.body.querySelector<HTMLButtonElement>('button[aria-label="Close"]')
    const first = document.body.querySelector<HTMLButtonElement>('#first')
    const second = document.body.querySelector<HTMLButtonElement>('#second')
    if (first === null || second === null || close === null) {
      throw new Error('dialog focusables not found')
    }

    expect(document.activeElement).toBe(close)

    pressKey('Tab')
    expect(document.activeElement).toBe(first)

    pressKey('Tab')
    expect(document.activeElement).toBe(second)

    pressKey('Tab')
    expect(document.activeElement).toBe(close)
  })

  it('disableClose blocks Escape', async () => {
    const instance = await openModal({ title: 'Busy', disableClose: true })

    pressKey('Escape')

    expect(instance.emitted('update:modelValue')).toBeUndefined()
    expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()
  })

  it('backdrop clicks do nothing when close is disabled', async () => {
    const instance = await openModal({ disableClose: true })
    const backdrop = document.body.querySelector<HTMLDivElement>('.fixed.inset-0')
    if (backdrop === null) throw new Error('backdrop not found')

    backdrop.dispatchEvent(new MouseEvent('click'))

    expect(instance.emitted('update:modelValue')).toBeUndefined()
    expect(document.body.querySelector('[role="dialog"]')).not.toBeNull()
  })

  it('keeps the body locked while a second overlay holds its own lock', async () => {
    const instance = await openModal()
    expect(document.body.style.overflow).toBe('hidden')

    // Mimics the palette opening above the modal: a second lock must not
    // restore scrolling for the modal still on the stack.
    const secondLock = useBodyScrollLock()
    secondLock.lock()
    expect(document.body.style.overflow).toBe('hidden')

    secondLock.unlock()
    expect(document.body.style.overflow).toBe('hidden')

    await instance.setProps({ modelValue: false })
    expect(document.body.style.overflow).toBe('')
  })

  it('Escape does not close the modal when it is not the topmost overlay', async () => {
    const instance = await openModal({ title: 'Confirm' })
    const overlay = useOverlayStack()
    const coveringToken = overlay.acquire()

    pressKey('Escape')
    expect(instance.emitted('update:modelValue')).toBeUndefined()

    overlay.release(coveringToken)

    pressKey('Escape')
    expect(instance.emitted('update:modelValue')).toEqual([[false]])
  })

  it('Tab with no focusable elements keeps focus on the dialog card', async () => {
    // disableClose removes the header close button; without a title or slots
    // the card holds no focusable element at all.
    const instance = mount(UiModal, {
      props: {
        modelValue: true,
        disableClose: true,
        'onUpdate:modelValue': (value: boolean) => instance.setProps({ modelValue: value }),
      },
    })
    wrapper = instance
    await nextTick()
    await nextTick()

    pressKey('Tab')

    expect(document.activeElement).toBe(dialog())
  })
})
