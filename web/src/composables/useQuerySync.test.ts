import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { createMemoryHistory, createRouter, useRoute, useRouter } from 'vue-router'
import type { Router } from 'vue-router'
import { afterEach, describe, expect, it } from 'vitest'
import { readQueryValue, useQuerySync } from './useQuerySync'

const Host = defineComponent({
  setup() {
    const route = useRoute()
    const router = useRouter()
    const q = useQuerySync(route, router, ['q', 'tag']).bind('q')
    return () =>
      h('input', {
        value: String(q.value),
        onInput: (event: Event) => {
          q.value = (event.target as HTMLInputElement).value
        },
      })
  },
})

let wrapper: VueWrapper | null = null
let router: Router | null = null

async function makeRouter(initialQuery?: Record<string, string | string[]>): Promise<Router> {
  const instance = createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/',
        name: 'home',
        component: { render: () => null },
      },
    ],
  })
  await instance.push({ path: '/', query: initialQuery })
  await instance.isReady()
  return instance
}

async function mountHost(): Promise<VueWrapper> {
  if (router === null) throw new Error('router must be created first')
  wrapper = mount(Host, { global: { plugins: [router] } })
  await flushPromises()
  return wrapper
}

function inputElement(instance: VueWrapper): HTMLInputElement {
  return instance.find('input').element as HTMLInputElement
}

afterEach(() => {
  wrapper?.unmount()
  wrapper = null
  router = null
})

describe('useQuerySync', () => {
  it('bind get returns an empty string when the key is absent', async () => {
    router = await makeRouter()
    const instance = await mountHost()

    expect(inputElement(instance).value).toBe('')
  })

  it('set writes the value into the URL query', async () => {
    router = await makeRouter({ other: 'keep' })
    const instance = await mountHost()

    await instance.find('input').setValue('hello')
    await flushPromises()

    expect(router.currentRoute.value.query.q).toBe('hello')
    expect(router.currentRoute.value.query.other).toBe('keep')
  })

  it('setting an empty value removes the key', async () => {
    router = await makeRouter()
    const instance = await mountHost()

    await instance.find('input').setValue('hello')
    await flushPromises()
    expect(router.currentRoute.value.query.q).toBe('hello')

    await instance.find('input').setValue('')
    await flushPromises()
    expect(router.currentRoute.value.query.q).toBeUndefined()
  })

  it('reads array query values as the first item', async () => {
    router = await makeRouter({ q: ['first', 'second'] })
    const instance = await mountHost()

    expect(inputElement(instance).value).toBe('first')
  })

  it('reads stay reactive to route.query changes', async () => {
    router = await makeRouter()
    const instance = await mountHost()

    await router.push({ query: { q: 'changed' } })
    await flushPromises()

    expect(inputElement(instance).value).toBe('changed')
  })
})

describe('readQueryValue', () => {
  it('returns the string value of a scalar query param', async () => {
    router = await makeRouter({ q: 'hello' })

    expect(readQueryValue(router.currentRoute.value, 'q')).toBe('hello')
  })

  it('returns the first item of an array query param', async () => {
    router = await makeRouter({ q: ['first', 'second'] })

    expect(readQueryValue(router.currentRoute.value, 'q')).toBe('first')
  })

  it('returns an empty string when the key is absent', async () => {
    router = await makeRouter()

    expect(readQueryValue(router.currentRoute.value, 'missing')).toBe('')
  })
})
