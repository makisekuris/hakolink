import { h } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { expect, it } from 'vitest'
import DesktopDownload from '@/components/DesktopDownload.vue'
import UsageGuide from '@/components/UsageGuide.vue'
import { publishedTag, releases, repository } from '@/lib/releases'
import LandingPage from '@/pages/LandingPage.vue'

it('renders the headline and links to the repository after downloads', async () => {
  const html = await renderToString(h(LandingPage))
  const page = new DOMParser().parseFromString(html, 'text/html')
  expect(page.querySelector('h1')?.textContent).toBe('装箱发送，点击可达')
  expect(Array.from(page.querySelectorAll('nav a'), (link) => link.getAttribute('href'))).toEqual([
    '#usage',
    '#download',
    repository,
  ])
  expect(page.querySelector('nav a:last-child')?.textContent?.trim()).toBe('GitHub')
  expect(page.querySelector('#faq, #download details')).toBeNull()
})

it('shows the same example file on both devices and describes receiving files', async () => {
  const html = await renderToString(h(LandingPage))
  const page = new DOMParser().parseFromString(html, 'text/html')
  const file = '重建维什戴尔.ptrs'
  const names = page.querySelectorAll('[data-scene="share"] strong')
  expect(Array.from(names, (name) => name.textContent)).toEqual([file, file])
  expect(page.querySelector('.hk-stage')?.getAttribute('aria-label')).toContain(file)
  const receiving = page.querySelector('.highlights li:last-child')
  expect(receiving?.querySelector('h2')?.textContent).toBe('一个链接收齐文件')
  expect(receiving?.querySelector('p')?.textContent).toBe('web直接拖入上传，一个链接接收全部文件')
})

it('includes both sets of instructions in the static HTML without a hidden panel', async () => {
  const html = await renderToString(h(UsageGuide))
  const page = new DOMParser().parseFromString(html, 'text/html')
  const panels = page.querySelectorAll<HTMLElement>('[role="tabpanel"]')
  expect(Array.from(panels, (panel) => panel.querySelector('h3')?.textContent)).toEqual([
    '发文件',
    '收文件',
  ])
  for (const panel of panels) {
    expect(panel.hidden).toBe(false)
    expect(panel.querySelectorAll('ol li')).toHaveLength(3)
  }
})

it('shows chip selection hints under the macOS and Windows headings only', async () => {
  const html = await renderToString(h(DesktopDownload))
  const page = new DOMParser().parseFromString(html, 'text/html')
  const hints = Array.from(page.querySelectorAll('#download h3'), (heading) => [
    heading.textContent?.trim(),
    heading.nextElementSibling?.textContent?.trim(),
  ])
  expect(hints).toEqual([
    ['macOS', 'M 系列选 Apple silicon，2020 年前的机型选 Intel'],
    ['Windows', '大多数电脑选 x64，骁龙机型选 ARM64'],
    ['Linux', undefined],
  ])
})

it('links each desktop choice to its published archive from the download anchor', async () => {
  const html = await renderToString(h(DesktopDownload))
  const page = new DOMParser().parseFromString(html, 'text/html')
  const links = page.querySelectorAll<HTMLAnchorElement>('#download li a')
  const prefix = `${releases}/download/${publishedTag}/hakolink-${publishedTag}-desktop-`
  expect(Object.fromEntries(Array.from(links, (link) => [link.ariaLabel, link.href]))).toEqual({
    '下载 macOS Apple silicon 版': prefix + 'darwin-arm64.zip',
    '下载 macOS Intel 芯片 版': prefix + 'darwin-amd64.zip',
    '下载 Windows x64 版': prefix + 'windows-amd64.zip',
    '下载 Windows ARM64 版': prefix + 'windows-arm64.zip',
    '下载 Linux x64 版': prefix + 'linux-amd64.tar.gz',
    '下载 Linux ARM64 版': prefix + 'linux-arm64.tar.gz',
  })
})
