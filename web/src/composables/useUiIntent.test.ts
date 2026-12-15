import { describe, expect, it } from 'vitest'
import { consumeCreateLibrary, requestCreateLibrary, useUiIntent } from './useUiIntent'

describe('useUiIntent', () => {
  it('starts empty and stays empty until a request arrives', () => {
    expect(useUiIntent().value).toBeNull()
    expect(consumeCreateLibrary()).toBe(false)
    expect(useUiIntent().value).toBeNull()
  })

  it('stores a one-shot create-library intent that clears on consume', () => {
    requestCreateLibrary()
    expect(useUiIntent().value).toBe('create-library')
    expect(consumeCreateLibrary()).toBe(true)
    expect(useUiIntent().value).toBeNull()
    expect(consumeCreateLibrary()).toBe(false)
  })
})
