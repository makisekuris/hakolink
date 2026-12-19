export const repository = 'https://github.com/makisekuris/hakolink'
export const releases = `${repository}/releases`

// Local builds work offline. Pages supplies the verified tag at build time.
export const publishedTag = 'v0.1.0-alpha.1'

export const appleSilicon = 'Apple silicon'

const pcBuilds = [
  ['x64', 'amd64'],
  ['ARM64', 'arm64'],
] as const

export const platforms = [
  {
    name: 'macOS',
    id: 'darwin',
    builds: [
      [appleSilicon, 'arm64'],
      ['Intel 芯片', 'amd64'],
    ],
  },
  {
    name: 'Windows',
    id: 'windows',
    builds: pcBuilds,
  },
  {
    name: 'Linux',
    id: 'linux',
    builds: pcBuilds,
  },
] as const

type Platform = (typeof platforms)[number]
export type PlatformId = Platform['id']
export type Architecture = Platform['builds'][number][1]
type DownloadKey = `${PlatformId}-${Architecture}`

export type ReleaseManifest = {
  version: string
  prerelease: boolean
  publishedAt: string
  downloads: Record<DownloadKey, string>
}

const releaseTagPattern =
  /^v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)(?:-(?:alpha|beta|rc)\.(?:0|[1-9][0-9]*))?$/

export function downloadUrl(version: string, platform: PlatformId, arch: Architecture): string {
  const extension = platform === 'linux' ? 'tar.gz' : 'zip'
  const file = `hakolink-${version}-desktop-${platform}-${arch}.${extension}`
  return `${releases}/download/${version}/${file}`
}

export function downloadManifest(version: string): Record<DownloadKey, string> {
  const downloads = {} as Record<DownloadKey, string>
  for (const platform of platforms) {
    for (const [, arch] of platform.builds) {
      const key: DownloadKey = `${platform.id}-${arch}`
      downloads[key] = downloadUrl(version, platform.id, arch)
    }
  }
  return downloads
}

function isUtcIsoDate(value: string): boolean {
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return false
  const iso = date.toISOString()
  return value === iso || value === iso.replace('.000Z', 'Z')
}

function invalidManifest(): never {
  throw new TypeError('Invalid release manifest')
}

export function parseRelease(value: unknown): ReleaseManifest {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) invalidManifest()

  const { version, prerelease, publishedAt, downloads } = value as Record<string, unknown>

  if (
    typeof version !== 'string' ||
    !releaseTagPattern.test(version) ||
    typeof prerelease !== 'boolean' ||
    prerelease !== version.includes('-') ||
    typeof publishedAt !== 'string' ||
    !isUtcIsoDate(publishedAt) ||
    downloads === null ||
    typeof downloads !== 'object' ||
    Array.isArray(downloads)
  ) {
    invalidManifest()
  }

  const inputDownloads = downloads as Record<string, unknown>
  const expectedDownloads = downloadManifest(version)
  const packages = Object.entries(expectedDownloads)
  if (
    Object.keys(inputDownloads).length !== packages.length ||
    packages.some(([key, url]) => inputDownloads[key] !== url)
  ) {
    throw new TypeError('Incomplete or unexpected desktop download URLs')
  }

  return { version, prerelease, publishedAt, downloads: expectedDownloads }
}
