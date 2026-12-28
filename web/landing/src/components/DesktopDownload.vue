<script setup lang="ts">
import { ArrowUpRight, Download } from '@lucide/vue'
import { onMounted, shallowRef } from 'vue'
import appLight from '../../../../assets/App/Desktop/HakoLink-App-Light-Desktop-256.png'
import appDark from '../../../../assets/App/Desktop/HakoLink-App-Dark-Desktop-256.png'
import { detectDesktop, type DesktopMatch } from '@/lib/detectDesktop'
import { useLocale, useSiteRoot } from '@/i18n/locale'
import { downloadCopy } from '@/i18n/download'
import {
  appleSilicon,
  releaseDownloads,
  parseRelease,
  platforms,
  publishedTag,
  releases,
  type Architecture,
  type PlatformId,
  type ReleaseManifest,
} from '@/lib/releases'

const locale = useLocale()
const root = useSiteRoot()
const copy = downloadCopy[locale]
const desktop = shallowRef<DesktopMatch>()
const staticVersion = import.meta.env.VITE_RELEASE_TAG || publishedTag
const staticHasCli = import.meta.env.VITE_RELEASE_CLI === 'true'

type DisplayRelease = Pick<ReleaseManifest, 'version' | 'prerelease' | 'downloads' | 'cliDownloads'>

const release = shallowRef<DisplayRelease>({
  version: staticVersion,
  prerelease: staticVersion.includes('-'),
  ...releaseDownloads(staticVersion, staticHasCli),
})

async function refreshRelease() {
  try {
    const response = await fetch(`${root}release.json`, { cache: 'no-cache' })
    if (!response.ok) throw new Error(`release.json returned HTTP ${response.status}`)
    const manifest: unknown = await response.json()
    release.value = parseRelease(manifest)
  } catch (error) {
    console.warn(
      'Using the downloads from the last build because the release update failed.',
      error,
    )
  }
}

onMounted(async () => {
  void refreshRelease()
  desktop.value = await detectDesktop(navigator)
})

function isRecommended(platform: PlatformId, arch: Architecture) {
  return desktop.value?.platform === platform && desktop.value.arch === arch
}

function releaseDownload(platform: PlatformId, arch: Architecture) {
  return release.value.downloads[`${platform}-${arch}`]
}

function chipName(chip: string) {
  return chip === 'Intel' ? copy.intel : chip
}
</script>

<template>
  <section id="download" class="downloads" aria-labelledby="download-title" tabindex="-1">
    <div class="site-width download-layout">
      <div class="download-intro">
        <img :src="appLight" class="in-light" width="76" height="76" alt="" loading="lazy" />
        <img :src="appDark" class="in-dark" width="76" height="76" alt="" loading="lazy" />
        <h2 id="download-title" class="section-title">{{ copy.title }}</h2>
        <div class="release-info">
          <span>{{ release.version }}{{ release.prerelease ? ' ' + copy.prerelease : '' }}</span>
          <a :href="releases" class="text-link">
            {{ copy.allReleases }} <ArrowUpRight aria-hidden="true" />
          </a>
        </div>
      </div>

      <ul class="package-picker desktop-package-picker">
        <li v-for="platform in platforms" :key="platform.id">
          <div class="platform-label">
            <h3>
              {{ platform.name }}
              <span v-if="desktop?.platform === platform.id && !desktop.arch">{{
                copy.currentSystem
              }}</span>
            </h3>
            <p v-if="platform.id === 'darwin'">
              {{ copy.hints.darwin.prefix }}<strong>{{ appleSilicon }}</strong
              >{{ copy.hints.darwin.suffix }}
            </p>
            <p v-else-if="platform.id === 'windows'">
              {{ copy.hints.windows }}
            </p>
          </div>
          <a
            v-for="[chip, arch] in platform.builds"
            :key="arch"
            :href="releaseDownload(platform.id, arch)"
            :aria-label="copy.download(platform.name, chipName(chip))"
            :aria-describedby="isRecommended(platform.id, arch) ? 'recommended-build' : undefined"
          >
            <span :class="{ 'font-bold': chip === appleSilicon }">{{ chipName(chip) }}</span>
            <span
              v-if="isRecommended(platform.id, arch)"
              id="recommended-build"
              class="recommendation"
              >{{ copy.recommended }}</span
            >
            <Download v-else aria-hidden="true" />
          </a>
        </li>
      </ul>

      <details v-if="release.cliDownloads" class="cli-downloads">
        <summary>{{ copy.cliTitle }} · hako</summary>
        <p>{{ copy.cliDescription }}</p>
        <ul class="package-picker">
          <li v-for="platform in platforms" :key="platform.id">
            <div class="platform-label">
              <h3>{{ platform.name }}</h3>
            </div>
            <a
              v-for="[chip, arch] in platform.builds"
              :key="arch"
              :href="release.cliDownloads[`${platform.id}-${arch}`]"
              :aria-label="copy.cliDownload(platform.name, chipName(chip))"
            >
              <span :class="{ 'font-bold': chip === appleSilicon }">{{ chipName(chip) }}</span>
              <Download aria-hidden="true" />
            </a>
          </li>
        </ul>
      </details>
    </div>
  </section>
</template>

<style scoped>
.downloads {
  background: var(--tint);
}

.download-layout {
  display: grid;
  grid-template-columns: minmax(0, 5fr) minmax(0, 7fr);
  align-items: center;
  gap: 1rem clamp(2rem, 5vw, 5rem);
  padding-block: var(--section-space);
}

.download-intro img {
  margin-inline-start: -0.3rem;
  margin-block-end: 0.875rem;
}

.release-info,
.package-picker a,
.package-picker h3 {
  display: flex;
  align-items: center;
}

.release-info {
  gap: 1.35rem;
  margin-block-start: 0.75rem;
  font-size: 0.925rem;
  color: var(--muted);
  flex-wrap: wrap;
  row-gap: 0;
}

.release-info a {
  color: var(--copper-on-tint);
}

.release-info a:hover {
  text-decoration: underline;
  text-underline-offset: 0.25em;
}

.package-picker {
  container-type: inline-size;
}

.cli-downloads {
  grid-column: 1 / -1;
  margin-block-start: 0.5rem;
  padding-block-start: 1rem;
  border-block-start: 1px solid color-mix(in srgb, var(--ink) 12%, transparent);
}

.cli-downloads summary {
  cursor: pointer;
  color: var(--copper-on-tint);
  font-size: 1.05rem;
  font-weight: 600;
}

.cli-downloads summary:hover {
  text-decoration: underline;
  text-underline-offset: 0.25em;
}

.cli-downloads > p {
  margin-block: 0.55rem 0.25rem;
  color: var(--muted);
  font-size: 0.9rem;
}

.package-picker li {
  display: grid;
  align-items: center;
  grid-template-columns: minmax(10rem, 1fr) repeat(2, minmax(8.5rem, 10rem));
  gap: 0.75rem;
  padding-block: 0.95rem;
}

.package-picker li + li {
  border-block-start: 1px solid color-mix(in srgb, var(--ink) 12%, transparent);
}

.package-picker h3 {
  gap: 0.65rem;
  font-size: 1.2rem;
  letter-spacing: -0.02em;
  font-weight: 600;
}

.platform-label p {
  margin-block-start: 0.2rem;
  color: var(--muted);
  font-size: 0.825rem;
  line-height: 1.6;
}

.platform-label p strong {
  white-space: nowrap;
}

.package-picker a {
  justify-content: space-between;
  min-block-size: 2.8rem;
  padding-inline: 0.8rem;
  background: var(--paper);
  border: 1px solid color-mix(in srgb, var(--ink) 13%, transparent);
  border-radius: 0.55rem;
  font-size: 0.95rem;
  font-weight: 540;
  transition:
    border-color 160ms,
    color 160ms;
}

.package-picker a:hover {
  border-color: var(--copper);
  color: var(--copper);
}

.package-picker svg {
  width: 1.05rem;
  height: 1.05rem;
  flex: none;
  color: var(--copper);
}

.package-picker h3 span,
.recommendation {
  font-size: 0.785rem;
  letter-spacing: 0;
  font-weight: 560;
}

.package-picker h3 span {
  color: var(--copper-on-tint);
}

.package-picker a:has(.recommendation) {
  background: var(--box);
  border-color: var(--box);
  color: white;
}

.package-picker a:has(.recommendation):is(:lang(en), :lang(ja)) {
  flex-direction: column;
  justify-content: center;
  line-height: 1.3;
}

.package-picker a:has(.recommendation):hover {
  background: color-mix(in oklab, var(--box) 89%, black);
}

@media (max-width: 49rem) {
  .download-layout {
    grid-template-columns: minmax(0, 1fr);
    gap: 1rem;
  }
}

@container (max-width: 31.5rem) {
  .package-picker li {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .platform-label {
    grid-column: 1 / -1;
  }
}

@container (max-width: 20rem) {
  .package-picker a {
    padding-inline: 0.5rem;
    font-size: 0.875rem;
  }
}

@media (forced-colors: active) {
  .package-picker a {
    border-color: LinkText;
  }
}
</style>
