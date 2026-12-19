import { readFileSync } from 'node:fs'
import { basename } from 'node:path'
import { downloadManifest, parseRelease } from '../src/lib/releases.ts'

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

  const manifest = parseRelease({
    version,
    prerelease: release.prerelease,
    publishedAt: release.published_at,
    downloads: downloadManifest(version),
  })
  const assets = release.assets.filter(isObject)
  for (const url of Object.values(manifest.downloads)) {
    const name = basename(url)
    const asset = assets.find((candidate) => candidate.name === name)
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
