import { describe, expect, it } from 'vitest'
import { downloadManifest, downloadUrl, parseRelease } from '@/lib/releases'

const version = 'v1.2.3-beta.4'

function manifest(overrides: Record<string, unknown> = {}) {
  return {
    version,
    prerelease: true,
    publishedAt: '2026-01-02T03:04:05Z',
    downloads: downloadManifest(version),
    ...overrides,
  }
}

function currentManifest(overrides: Record<string, unknown> = {}) {
  return {
    version,
    prerelease: true,
    publishedAt: '2026-01-02T03:04:05Z',
    downloads: downloadManifest(version, 'desktop'),
    cliDownloads: downloadManifest(version, 'cli'),
    ...overrides,
  }
}

describe('release manifest contract', () => {
  it('builds the six release archive URLs from a version', () => {
    expect(downloadUrl('v1.2.3', 'darwin', 'arm64')).toBe(
      'https://github.com/makisekuris/hakolink/releases/download/v1.2.3/hakolink-v1.2.3-desktop-darwin-arm64.zip',
    )
    expect(downloadUrl('v1.2.3', 'linux', 'amd64')).toBe(
      'https://github.com/makisekuris/hakolink/releases/download/v1.2.3/hakolink-v1.2.3-desktop-linux-amd64.tar.gz',
    )
    expect(downloadUrl('v1.2.3', 'darwin', 'arm64', 'desktop')).toBe(
      'https://github.com/makisekuris/hakolink/releases/download/v1.2.3/hakolink-v1.2.3-darwin-arm64.zip',
    )
    expect(downloadUrl('v1.2.3', 'darwin', 'arm64', 'cli')).toBe(
      'https://github.com/makisekuris/hakolink/releases/download/v1.2.3/hako-v1.2.3-darwin-arm64.tar.gz',
    )
    expect(downloadUrl('v1.2.3', 'windows', 'amd64', 'cli')).toBe(
      'https://github.com/makisekuris/hakolink/releases/download/v1.2.3/hako-v1.2.3-windows-amd64.zip',
    )
    expect(Object.keys(downloadManifest(version))).toHaveLength(6)
  })

  it('accepts a complete manifest with trusted URLs', () => {
    const input = manifest()
    expect(parseRelease(input)).toEqual(input)
    expect(parseRelease(manifest({ publishedAt: '2026-01-02T03:04:05.123Z' })).publishedAt).toBe(
      '2026-01-02T03:04:05.123Z',
    )
  })

  it('accepts a current GUI and CLI manifest', () => {
    const input = currentManifest()
    expect(parseRelease(input)).toEqual(input)
  })

  it.each([
    null,
    [],
    {},
    manifest({ version: '1.2.3' }),
    manifest({ version: 'v1.2.3-dev.1' }),
    manifest({ version: 'v1.02.3' }),
    manifest({ version: 'v1.2.3', prerelease: true }),
    manifest({ prerelease: 'true' }),
    manifest({ publishedAt: '2026-02-29T03:04:05Z' }),
    manifest({ publishedAt: '2026-01-02T03:04:05+00:00' }),
    manifest({
      downloads: {
        ...downloadManifest(version),
        'other-amd64': 'https://example.test',
      },
    }),
    manifest({
      downloads: {
        ...downloadManifest(version),
        'darwin-arm64': 'https://example.test/untrusted.zip',
      },
    }),
    manifest({ cliDownloads: downloadManifest(version, 'cli') }),
    currentManifest({ cliDownloads: undefined }),
    currentManifest({ cliDownloads: null }),
    currentManifest({
      cliDownloads: {
        ...downloadManifest(version, 'cli'),
        'linux-amd64': 'https://example.test/hako.tar.gz',
      },
    }),
  ])('rejects malformed or untrusted input: %j', (input) => {
    expect(() => parseRelease(input)).toThrow(TypeError)
  })
})
