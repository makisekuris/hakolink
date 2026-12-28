import { h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import DesktopDownload from '@/components/DesktopDownload.vue'
import { localeKey, siteRootKey } from '@/i18n/locale'
import { downloadManifest, publishedTag } from '@/lib/releases'

enableAutoUnmount(afterEach)

const runtimeVersion = 'v1.2.3-beta.4'
const runtimeManifest = {
  version: runtimeVersion,
  prerelease: true,
  publishedAt: '2026-01-02T03:04:05Z',
  downloads: downloadManifest(runtimeVersion),
}

function packageLinks(wrapper: ReturnType<typeof mount>) {
  return Array.from(
    wrapper
      .get('#download')
      .element.querySelectorAll<HTMLAnchorElement>('.desktop-package-picker a'),
    (link) => link.href,
  )
}

beforeEach(() => {
  vi.spyOn(console, 'warn').mockImplementation(() => {})
})

afterEach(() => {
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
  vi.unstubAllEnvs()
})

it('atomically replaces the static version and all package links from release.json', async () => {
  let resolveFetch!: (response: { ok: boolean; json: () => Promise<unknown> }) => void
  const fetchMock = vi.fn().mockReturnValue(
    new Promise<{ ok: boolean; json: () => Promise<unknown> }>((resolve) => {
      resolveFetch = resolve
    }),
  )
  vi.stubGlobal('fetch', fetchMock)

  const wrapper = mount(DesktopDownload)
  expect(wrapper.get('.release-info span').text()).toBe(`${publishedTag} preview`)
  const staticLinks = packageLinks(wrapper)

  resolveFetch({ ok: true, json: async () => runtimeManifest })
  await flushPromises()

  expect(fetchMock).toHaveBeenCalledWith('./release.json', { cache: 'no-cache' })
  expect(wrapper.get('.release-info span').text()).toBe(`${runtimeVersion} preview`)
  expect(packageLinks(wrapper)).not.toEqual(staticLinks)
  expect(packageLinks(wrapper)).toEqual(Object.values(runtimeManifest.downloads))
})

it.each([
  { ok: false, status: 503 },
  { ok: true, json: async () => ({ version: 'v1.2.3' }) },
  { ok: true, json: async () => runtimeManifest, reject: true },
])('keeps static links and reports a failed manifest refresh: %j', async (response) => {
  const fetchMock = vi.fn().mockImplementation(() => {
    if ('reject' in response && response.reject) return Promise.reject(new Error('offline'))
    return Promise.resolve(response)
  })
  vi.stubGlobal('fetch', fetchMock)

  const wrapper = mount(DesktopDownload)
  const staticLinks = packageLinks(wrapper)
  await flushPromises()

  expect(wrapper.get('.release-info span').text()).toBe(`${publishedTag} preview`)
  expect(packageLinks(wrapper)).toEqual(staticLinks)
  expect(console.warn).toHaveBeenCalled()
})

it('renders the verified build version and links without fetching metadata during SSR', async () => {
  const fetchMock = vi.fn()
  vi.stubGlobal('fetch', fetchMock)
  vi.stubEnv('VITE_RELEASE_TAG', 'v2.0.0')

  const html = await renderToString(h(DesktopDownload))

  expect(fetchMock).not.toHaveBeenCalled()
  expect(html).toContain('v2.0.0')
  expect(html).not.toContain('preview')
  for (const url of Object.values(downloadManifest('v2.0.0'))) expect(html).toContain(url)
})

it('renders the CLI section for a static release that publishes CLI packages', async () => {
  vi.stubEnv('VITE_RELEASE_TAG', 'v2.0.0')
  vi.stubEnv('VITE_RELEASE_CLI', 'true')

  const html = await renderToString(h(DesktopDownload))
  const document = new DOMParser().parseFromString(html, 'text/html')
  const details = document.querySelector<HTMLDetailsElement>('#download details')

  expect(details?.open).toBe(false)
  expect(details?.textContent).toContain('Command-line interface')
  expect(details?.querySelectorAll('a')).toHaveLength(6)
  for (const kind of ['desktop', 'cli'] as const) {
    for (const url of Object.values(downloadManifest('v2.0.0', kind))) expect(html).toContain(url)
  }
})

it('removes the CLI section when switching back to a desktop-only release', async () => {
  vi.stubEnv('VITE_RELEASE_CLI', 'true')
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => runtimeManifest }))
  const wrapper = mount(DesktopDownload)
  expect(wrapper.find('details').exists()).toBe(true)
  await flushPromises()
  expect(wrapper.find('details').exists()).toBe(false)
  expect(packageLinks(wrapper)).toEqual(Object.values(runtimeManifest.downloads))
})

it('adds CLI links when the runtime manifest contains them', async () => {
  const cliManifest = {
    ...runtimeManifest,
    downloads: downloadManifest(runtimeVersion, 'desktop'),
    cliDownloads: downloadManifest(runtimeVersion, 'cli'),
  }
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: true, json: async () => cliManifest }))

  const wrapper = mount(DesktopDownload)
  await flushPromises()

  expect(wrapper.get('#download details').text()).toContain('Command-line interface')
  expect(wrapper.get('#download details').element.querySelectorAll('a')).toHaveLength(6)
  expect(wrapper.get('#download details a').attributes('href')).toContain('/hako-v1.2.3-beta.4-')
})

it.each([
  ['zh-CN', '预览版', '下载 macOS Intel 芯片 版'],
  ['ja', 'プレビュー版', 'macOS Intel版をダウンロード'],
])('uses the site manifest and localized labels on the %s page', async (locale, preview, label) => {
  const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => runtimeManifest })
  vi.stubGlobal('fetch', fetchMock)
  const wrapper = mount(DesktopDownload, {
    global: { provide: { [localeKey]: locale, [siteRootKey]: '../' } },
  })
  await flushPromises()
  expect(fetchMock).toHaveBeenCalledWith('../release.json', { cache: 'no-cache' })
  expect(wrapper.get('.release-info span').text()).toBe(`${runtimeVersion} ${preview}`)
  expect(wrapper.get('a[href$="darwin-amd64.zip"]').attributes('aria-label')).toBe(label)
  expect(packageLinks(wrapper)).toEqual(Object.values(runtimeManifest.downloads))
})
