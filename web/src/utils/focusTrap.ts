// Shared keyboard focus behavior for overlay surfaces (modals, the command
// palette): element discovery, Tab cycling confined to the overlay, and
// save/restore of the element that had focus before an overlay opened.
export const FOCUSABLE_SELECTOR =
  'a[href],button:not(:disabled),input,select,textarea,[tabindex]:not([tabindex="-1"])'

export function focusableElements(container: HTMLElement): HTMLElement[] {
  return [...container.querySelectorAll<HTMLElement>(FOCUSABLE_SELECTOR)]
}

export function captureSavedFocus(): HTMLElement | null {
  return document.activeElement instanceof HTMLElement ? document.activeElement : null
}

export function restoreFocus(savedFocus: HTMLElement | null): void {
  if (savedFocus) {
    savedFocus.focus()
  }
}

export function focusFirstElement(container: HTMLElement): void {
  const target = focusableElements(container)[0] ?? container
  target.focus()
}

export function trapFocus(container: HTMLElement, event: KeyboardEvent): void {
  const items = focusableElements(container)
  if (items.length === 0) {
    event.preventDefault()
    container.focus()
    return
  }
  const activeIndex = items.indexOf(document.activeElement as HTMLElement)
  let next: HTMLElement | undefined
  if (event.shiftKey) {
    next = activeIndex <= 0 ? items[items.length - 1] : items[activeIndex - 1]
  } else {
    next = activeIndex === -1 || activeIndex === items.length - 1 ? items[0] : items[activeIndex + 1]
  }
  if (next) {
    event.preventDefault()
    next.focus()
  }
}
