import { readFileSync } from 'node:fs'
import { basename } from 'node:path'
import { parseRelease, releaseDownloads } from '../src/lib/releases.ts'

type JsonObject = Record<string, unknown>

function isObject(value: unknown): value is JsonObject {
  return typeof value === 'object' && value !== null && !Array.isArray(value)
}

function latestPublished(releases: unknown): JsonObject {
  if (!Array.isArray(releases)) throw new Error('Expected an array of GitHub releases.')

  let latest: JsonObject | undefined
  let latestTime = -Infinity
  for (const [index, release] of releases.entries()) {
    if (!isObject(release) || typeof release.draft !== 'boolean') {
      throw new Error(`Release at index ${index} has invalid draft metadata.`)
    }
    if (release.draft) continue

    const time = typeof release.published_at === 'string' ? Date.parse(release.published_at) : NaN
    if (!Number.isFinite(time)) throw new Error(`Invalid published_at at index ${index}.`)
    if (time > latestTime) {
      latest = release
      latestTime = time
    }
  }
  if (!latest) throw new Error('No published GitHub release was found.')
  return latest
}

function createManifest(release: JsonObject) {
  const version = release.tag_name
  if (typeof version !== 'string') throw new Error('Missing release tag_name.')
  if (!Array.isArray(release.assets))
    throw new Error(`Release ${version} is missing its assets array.`)

  const assets = new Map<string, JsonObject>()
  for (const asset of release.assets) {
    if (!isObject(asset) || typeof asset.name !== 'string') continue
    if (assets.has(asset.name))
      throw new Error(`Release ${version} has duplicate asset ${asset.name}.`)
    assets.set(asset.name, asset)
  }
  const legacy = releaseDownloads(version, false)
  const current = releaseDownloads(version, true)
  const hasPackage = (urls: Record<string, string>) =>
    Object.values(urls).some((url) => assets.has(basename(url)))
  const useCurrent = hasPackage(current.downloads) || hasPackage(current.cliDownloads ?? {})
  if (useCurrent && hasPackage(legacy.downloads)) {
    throw new Error(`Release ${version} mixes legacy and current package names.`)
  }

  const manifest = parseRelease({
    version,
    prerelease: release.prerelease,
    publishedAt: release.published_at,
    ...(useCurrent ? current : legacy),
  })
  for (const url of [
    ...Object.values(manifest.downloads),
    ...Object.values(manifest.cliDownloads ?? {}),
  ]) {
    const name = basename(url)
    const asset = assets.get(name)
    if (!asset) throw new Error(`Release ${version} is missing asset ${name}.`)
    if (asset.state !== 'uploaded') throw new Error(`Release asset ${name} is not uploaded.`)
    if (typeof asset.size !== 'number' || !Number.isSafeInteger(asset.size) || asset.size <= 0) {
      throw new Error(`Release asset ${name} is empty or has an invalid size.`)
    }
    if (asset.browser_download_url !== url) {
      throw new Error(`Release asset ${name} has an unexpected browser_download_url.`)
    }
  }
  return manifest
}

try {
  const releases: unknown = JSON.parse(readFileSync(0, 'utf8'))
  const manifest = createManifest(latestPublished(releases))
  process.stdout.write(`${JSON.stringify(manifest, null, 2)}\n`)
} catch (error) {
  console.error(error instanceof Error ? error.message : error)
  process.exitCode = 1
}
