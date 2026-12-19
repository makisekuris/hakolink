import { inject, type InjectionKey } from 'vue'

export const languages = [
  { code: 'en', name: 'English', path: '/en/' },
  { code: 'zh-CN', name: '简体中文', path: '/zh/' },
  { code: 'ja', name: '日本語', path: '/ja/' },
] as const

export type Locale = (typeof languages)[number]['code']
export const localeKey: InjectionKey<Locale> = Symbol('locale')
export const siteRootKey: InjectionKey<string> = Symbol('siteRoot')
const preferenceKey = 'hakolink-language'

export function useLocale() {
  return inject(localeKey, 'en')
}

export function useSiteRoot() {
  return inject(siteRootKey, './')
}

export function languageAt(pathname: string) {
  const path = pathname.replace(/index\.html$/, '').replace(/\/?$/, '/')
  return languages.find(({ path: suffix }) => path.endsWith(suffix))
}

export function preferredLanguage(preferences: readonly string[], saved: string | null) {
  const manual = languages.find(({ code }) => code === saved)
  if (manual) return manual
  for (const preference of preferences) {
    const primary = preference.toLowerCase().split('-')[0]
    const match = languages.find(({ code }) => code.split('-')[0] === primary)
    if (match) return match
  }
  return languages[0]
}

export function rememberLanguage(locale: Locale) {
  try {
    localStorage.setItem(preferenceKey, locale)
  } catch (error) {
    // The explicit language URL also works when the browser blocks storage.
    if (!(error instanceof DOMException)) throw error
  }
}

export function browserLanguage() {
  let saved = null
  try {
    saved = localStorage.getItem(preferenceKey)
  } catch (error) {
    if (!(error instanceof DOMException)) throw error
  }
  return preferredLanguage(
    navigator.languages?.length ? navigator.languages : [navigator.language],
    saved,
  )
}
