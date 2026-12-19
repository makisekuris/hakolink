import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import AppearanceToggle from '@/components/AppearanceToggle.vue'

enableAutoUnmount(afterEach)

beforeEach(() => {
  document.head.innerHTML = '<meta name="color-scheme" content="light dark">'
  vi.stubGlobal('matchMedia', () => ({ matches: false }))
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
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
