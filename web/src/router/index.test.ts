import { describe, expect, it } from 'vitest'
import router from './index'

describe('router routes', () => {
  it('resolves the home route to the merged dashboard', async () => {
    await router.push('/')
    await router.isReady()

    expect(router.currentRoute.value.name).toBe('home')
  })

  it('resolves /search to the dedicated search view', async () => {
    await router.push('/search')
    await router.isReady()

    expect(router.currentRoute.value.path).toBe('/search')
    expect(router.currentRoute.value.name).toBe('search')
  })
})

describe('document titles per navigation', () => {
  it('titles the home dashboard', async () => {
    await router.push('/')
    await router.isReady()

    expect(document.title).toBe('Home · Docs Library')
  })

  it('titles the bulk import view', async () => {
    await router.push('/import')
    await router.isReady()

    expect(document.title).toBe('Bulk import · Docs Library')
  })

  it('titles the section manager view', async () => {
    await router.push('/libraries/vue-guide')
    await router.isReady()

    expect(document.title).toBe('Section manager · Docs Library')
  })

  it('titles the search view', async () => {
    await router.push('/search')
    await router.isReady()

    expect(document.title).toBe('Search · Docs Library')
  })
})
