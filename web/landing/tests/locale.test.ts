import { mount } from '@vue/test-utils'
import LanguageMenu from '@/components/LanguageMenu.vue'
import { afterEach, expect, it, vi } from 'vitest'
import {
  localeKey,
  siteRootKey,
  browserLanguage,
  languageAt,
  preferredLanguage,
  rememberLanguage,
} from '@/i18n/locale'

afterEach(() => {
  vi.restoreAllMocks()
  localStorage.clear()
})

it.each([
  { preferences: ['en-GB', 'ja'], expected: 'en' },
  { preferences: ['de-DE', 'JA-jp', 'en-US'], expected: 'ja' },
  { preferences: ['zh-Hans-CN', 'en-US'], expected: 'zh-CN' },
  { preferences: ['zh-TW'], expected: 'zh-CN' },
  { preferences: ['es', 'ko-KR'], expected: 'en' },
  { preferences: [], expected: 'en' },
])('matches browser preferences $preferences in order', ({ preferences, expected }) => {
  expect(preferredLanguage(preferences, null).code).toBe(expected)
})

it('respects a saved language and ignores unsupported preferences', () => {
  vi.spyOn(navigator, 'languages', 'get').mockReturnValue(['ja-JP'])
  rememberLanguage('en')
  expect(browserLanguage().code).toBe('en')
  expect(preferredLanguage(['ja-JP'], 'unknown').code).toBe('ja')
})

it('uses the primary browser language when storage and the language list are unavailable', () => {
  vi.spyOn(navigator, 'languages', 'get').mockReturnValue([])
  vi.spyOn(navigator, 'language', 'get').mockReturnValue('zh-CN')
  const blocked = () => {
    throw new DOMException('Storage unavailable', 'SecurityError')
  }
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked)
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked)
  rememberLanguage('en')
  expect(browserLanguage().code).toBe('zh-CN')
})

it('distinguishes explicit language pages from the default entry under a project path', () => {
  expect(languageAt('/')).toBeUndefined()
  expect(languageAt('/hakolink/index.html')).toBeUndefined()
  expect(languageAt('/hakolink/ja/index.html')?.code).toBe('ja')
  expect(languageAt('/zh/')?.code).toBe('zh-CN')
  expect(languageAt('/hakolink/en/')?.code).toBe('en')
})

it('keeps the current section and remembers an explicit choice from a nested page', async () => {
  history.replaceState(null, '', '/hakolink/ja/?source=app#download')
  const wrapper = mount(LanguageMenu, {
    attachTo: document.body,
    global: { provide: { [localeKey]: 'ja', [siteRootKey]: '../' } },
  })
  try {
    await wrapper.get('summary').trigger('click')
    const english = wrapper.get('a[lang="en"]')
    expect(english.attributes('href')).toBe('../en/?source=app#download')
    english.element.addEventListener('click', (event) => event.preventDefault())
    await english.trigger('click')
    expect(localStorage.getItem('hakolink-language')).toBe('en')
    await english.trigger('keydown', { key: 'Escape' })
    expect(wrapper.get('details').element.open).toBe(false)
    expect(document.activeElement).toBe(wrapper.get('summary').element)
  } finally {
    wrapper.unmount()
    history.replaceState(null, '', '/')
  }
})
