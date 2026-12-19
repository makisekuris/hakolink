export const repository = 'https://github.com/makisekuris/hakolink'
export const releases = `${repository}/releases`

// The desktop source version may be ahead of the published packages.
export const publishedTag = 'v0.1.0-alpha.1'

const pcBuilds = [
  ['x64', 'amd64'],
  ['ARM64', 'arm64'],
] as const

export const platforms = [
  {
    name: 'macOS',
    id: 'darwin',
    builds: [
      ['Apple 芯片', 'arm64'],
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

export function downloadUrl(platform: PlatformId, arch: Architecture) {
  const extension = platform === 'linux' ? 'tar.gz' : 'zip'
  const file = `hakolink-${publishedTag}-desktop-${platform}-${arch}.${extension}`
  return `${releases}/download/${publishedTag}/${file}`
}
