import { h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import DesktopDownload from '@/components/DesktopDownload.vue'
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
    wrapper.get('#download').element.querySelectorAll<HTMLAnchorElement>('.package-picker a'),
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
  expect(wrapper.get('.release-info span').text()).toBe(`${publishedTag} 预览版`)
  const staticLinks = packageLinks(wrapper)

  resolveFetch({ ok: true, json: async () => runtimeManifest })
  await flushPromises()

  expect(fetchMock).toHaveBeenCalledWith('./release.json', { cache: 'no-cache' })
  expect(wrapper.get('.release-info span').text()).toBe(`${runtimeVersion} 预览版`)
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

  expect(wrapper.get('.release-info span').text()).toBe(`${publishedTag} 预览版`)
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
  expect(html).not.toContain('预览版')
  for (const url of Object.values(downloadManifest('v2.0.0'))) expect(html).toContain(url)
})
