import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import AppearanceToggle from '@/components/AppearanceToggle.vue'
import TransferDemo from '@/components/TransferDemo.vue'
import '@/style.css'

enableAutoUnmount(afterEach)

beforeEach(() => {
  document.head.insertAdjacentHTML('beforeend', '<meta name="color-scheme" content="light dark">')
  vi.stubGlobal('matchMedia', () => ({ matches: false }))
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  document.head.querySelector('meta[name="color-scheme"]')!.remove()
  delete document.documentElement.dataset.theme
  localStorage.clear()
})

it('remembers an override and follows the system again on the second click', async () => {
  const wrapper = mount(AppearanceToggle)
  await nextTick()
  const toggle = wrapper.get('button')

  await toggle.trigger('click')
  expect(document.documentElement.dataset.theme).toBe('dark')
  expect(localStorage.getItem('hakolink-appearance')).toBe('dark')

  await toggle.trigger('click')
  expect(document.documentElement.dataset.theme).toBeUndefined()
  expect(localStorage.getItem('hakolink-appearance')).toBeNull()
})

it('switches the current page when preference storage is unavailable', async () => {
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
    throw new DOMException('Storage unavailable', 'SecurityError')
  })
  const wrapper = mount(AppearanceToggle)
  await nextTick()
  await wrapper.get('button').trigger('click')
  expect(document.documentElement.dataset.theme).toBe('dark')
})

it('updates both device cards and their contents when the page switches themes', async () => {
  const toggle = mount(AppearanceToggle)
  const demo = mount(TransferDemo, {
    attachTo: document.body,
    props: { mode: 'share', playing: true },
  })
  await nextTick()
  const colors = () =>
    ['.hk-computer', '.hk-browser', '.hk-sheet', '.hk-browser-action'].map((selector) => {
      const { backgroundColor, color } = getComputedStyle(demo.get(selector).element)
      return { backgroundColor, color }
    })

  const light = colors()
  await toggle.get('button').trigger('click')
  colors().forEach(({ backgroundColor, color }, index) => {
    expect(backgroundColor).not.toBe(light[index].backgroundColor)
    expect(color).not.toBe(light[index].color)
  })
  await toggle.get('button').trigger('click')
  expect(colors()).toEqual(light)
})
