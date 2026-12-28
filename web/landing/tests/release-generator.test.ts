// @vitest-environment node
import { spawnSync } from 'node:child_process'
import { basename } from 'node:path'
import { expect, it } from 'vitest'
import { downloadManifest, type PackageKind } from '@/lib/releases'

function release(
  version: string,
  publishedAt = '2026-01-01T00:00:00Z',
  kinds: PackageKind[] = ['legacy'],
) {
  const assets = kinds.flatMap((kind) =>
    Object.values(downloadManifest(version, kind)).map((url) => ({
      name: basename(url),
      browser_download_url: url,
      size: 1,
      state: 'uploaded',
    })),
  )
  return {
    tag_name: version,
    draft: false,
    prerelease: version.includes('-'),
    published_at: publishedAt,
    assets,
  }
}

function run(input: unknown) {
  return spawnSync(process.execPath, ['scripts/release.ts'], {
    input: JSON.stringify(input),
    encoding: 'utf8',
  })
}

function expectFailure(input: unknown, message: string) {
  const result = run(input)
  expect(result.status).toBe(1)
  expect(result.stdout).toBe('')
  expect(result.stderr).toContain(message)
}

it('chooses the most recently published release, including prereleases, and ignores drafts', () => {
  const preview = release('v1.2.3-alpha.1', '2026-02-01T00:00:00Z')
  const draft = { draft: true, published_at: '2026-03-01T00:00:00Z' }
  const result = run([release('v1.2.2'), preview, draft])

  expect(result.status).toBe(0)
  expect(result.stderr).toBe('')
  expect(JSON.parse(result.stdout)).toEqual({
    version: preview.tag_name,
    prerelease: true,
    publishedAt: preview.published_at,
    downloads: downloadManifest(preview.tag_name),
  })
})

it('publishes current GUI and CLI packages together', () => {
  const current = release('v1.2.3', '2026-02-01T00:00:00Z', ['desktop', 'cli'])
  const result = run([current])

  expect(result.status).toBe(0)
  expect(JSON.parse(result.stdout)).toEqual({
    version: current.tag_name,
    prerelease: false,
    publishedAt: current.published_at,
    downloads: downloadManifest(current.tag_name, 'desktop'),
    cliDownloads: downloadManifest(current.tag_name, 'cli'),
  })
})

it('publishes a stable version and skips SHA256SUMS', () => {
  const stable = release('v1.2.3')
  const result = run([{ ...stable, assets: [...stable.assets, { name: 'SHA256SUMS' }] }])
  expect(result.status).toBe(0)
  expect(JSON.parse(result.stdout)).toMatchObject({ version: 'v1.2.3', prerelease: false })
})

it('refuses an incomplete release even when an older version has all six packages', () => {
  const latest = release('v1.2.3', '2026-02-01T00:00:00Z')
  latest.assets.pop()
  expectFailure([latest, release('v1.2.2')], 'v1.2.3 is missing asset')
})

it('refuses mixed, duplicate and partial current package sets', () => {
  const mixed = release('v1.2.3', '2026-02-01T00:00:00Z', ['desktop', 'cli'])
  const legacyURL = downloadManifest('v1.2.3', 'legacy')['darwin-amd64']
  mixed.assets.push({
    name: basename(legacyURL),
    browser_download_url: legacyURL,
    size: 1,
    state: 'uploaded',
  })
  expectFailure([mixed], 'mixes legacy')

  const duplicate = release('v1.2.3')
  duplicate.assets.push({ ...duplicate.assets[0] })
  expectFailure([duplicate], 'duplicate asset')

  const partial = release('v1.2.3', '2026-02-01T00:00:00Z', ['desktop', 'cli'])
  partial.assets = partial.assets.filter((asset) => !asset.name.startsWith('hako-'))
  expectFailure([partial], 'missing asset hako-')
})

it.each([
  [[], 'No published'],
  [[{ tag_name: 'v1.2.3' }], 'draft metadata'],
  [[{ ...release('v1.2.3'), published_at: null }], 'published_at'],
  [[{ ...release('v1.2.3'), assets: undefined }], 'missing its assets array'],
] as const)('rejects invalid release metadata (%s)', (input, message) => {
  expectFailure(input, message)
})

it.each([
  [{ size: 0 }, 'empty'],
  [{ state: 'new' }, 'not uploaded'],
  [{ name: 'wrong-name.zip' }, 'missing asset'],
  [{ browser_download_url: 'https://example.test/wrong.zip' }, 'unexpected browser_download_url'],
] as const)('rejects an invalid package (%j)', (changes, message) => {
  const latest = release('v1.2.3')
  Object.assign(latest.assets[0], changes)
  expectFailure([latest], message)
})
