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
      ['Intel', 'amd64'],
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
export type PackageKind = 'legacy' | 'desktop' | 'cli'

export type ReleaseManifest = {
  version: string
  prerelease: boolean
  publishedAt: string
  downloads: Record<DownloadKey, string>
  cliDownloads?: Record<DownloadKey, string>
}

const releaseTagPattern =
  /^v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)(?:-(?:alpha|beta|rc)\.(?:0|[1-9][0-9]*))?$/

export function downloadUrl(
  version: string,
  platform: PlatformId,
  arch: Architecture,
  kind: PackageKind = 'legacy',
): string {
  const zip = platform === 'windows' || (platform === 'darwin' && kind !== 'cli')
  const extension = zip ? 'zip' : 'tar.gz'
  const prefix = kind === 'cli' ? 'hako' : 'hakolink'
  const middle = kind === 'legacy' ? '-desktop' : ''
  const file = `${prefix}-${version}${middle}-${platform}-${arch}.${extension}`
  return `${releases}/download/${version}/${file}`
}

export function downloadManifest(
  version: string,
  kind: PackageKind = 'legacy',
): Record<DownloadKey, string> {
  const downloads = {} as Record<DownloadKey, string>
  for (const platform of platforms) {
    for (const [, arch] of platform.builds) {
      const key: DownloadKey = `${platform.id}-${arch}`
      downloads[key] = downloadUrl(version, platform.id, arch, kind)
    }
  }
  return downloads
}

export function releaseDownloads(
  version: string,
  includeCli: boolean,
): Pick<ReleaseManifest, 'downloads' | 'cliDownloads'> {
  if (!includeCli) return { downloads: downloadManifest(version, 'legacy') }
  return {
    downloads: downloadManifest(version, 'desktop'),
    cliDownloads: downloadManifest(version, 'cli'),
  }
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

function matchesDownloads(input: unknown, expected: ReleaseManifest['downloads']): boolean {
  if (!input || typeof input !== 'object' || Array.isArray(input)) return false
  const packages = Object.entries(expected)
  return (
    Object.keys(input).length === packages.length &&
    packages.every(([key, url]) => (input as Record<string, unknown>)[key] === url)
  )
}

export function parseRelease(value: unknown): ReleaseManifest {
  if (value === null || typeof value !== 'object' || Array.isArray(value)) invalidManifest()

  const { version, prerelease, publishedAt, downloads, cliDownloads } = value as Record<
    string,
    unknown
  >

  if (
    typeof version !== 'string' ||
    !releaseTagPattern.test(version) ||
    typeof prerelease !== 'boolean' ||
    prerelease !== version.includes('-') ||
    typeof publishedAt !== 'string' ||
    !isUtcIsoDate(publishedAt)
  ) {
    invalidManifest()
  }

  const expected = releaseDownloads(version, cliDownloads !== undefined)
  if (!matchesDownloads(downloads, expected.downloads)) {
    throw new TypeError('Incomplete or unexpected desktop download URLs')
  }
  if (expected.cliDownloads && !matchesDownloads(cliDownloads, expected.cliDownloads)) {
    throw new TypeError('Incomplete or unexpected CLI download URLs')
  }
  return { version, prerelease, publishedAt, ...expected }
}
