<script setup lang="ts">
import { Globe, Monitor, Umbrella, Wine } from '@lucide/vue'
import type { LandingMode } from '@/composables/useLandingMotion'
import { demos } from '@/i18n/demo'
import { useLocale } from '@/i18n/locale'

const props = defineProps<{
  mode: LandingMode
  playing: boolean
}>()

const locale = useLocale()
const copy = demos[locale]
const transferFile = {
  name: copy.fileName,
  extension: '.ptrs',
  size: '114.514GB',
} as const
const fileBadge = transferFile.extension.slice(1).toUpperCase()

const stageLabels = {
  share: copy.shareStage(transferFile.name, transferFile.extension, transferFile.size),
  receive: copy.receiveStage,
} as const
</script>

<template>
  <figure
    class="hk-demo"
    :data-mode="props.mode"
    :data-playing="props.playing ? '' : undefined"
    :aria-label="copy.directionLabel"
  >
    <div class="hk-stage" role="img" :aria-label="stageLabels[props.mode]">
      <div class="hk-tape" aria-hidden="true"></div>

      <svg class="hk-route" viewBox="0 0 480 300" preserveAspectRatio="none" aria-hidden="true">
        <path class="hk-cut" d="M-8 226 H165 L309 82 H488" fill="none" />
        <path class="hk-thread" d="M-8 226 H165 L309 82 H488" fill="none" />
        <g class="hk-direction" fill="none" stroke-linecap="round" stroke-linejoin="round">
          <path d="M230 161 L244 147 M235 147 H244 V156" />
        </g>
      </svg>

      <div class="hk-handling" aria-hidden="true">
        <Wine aria-hidden="true" />
        <Umbrella aria-hidden="true" />
      </div>

      <div class="hk-slot" aria-hidden="true">
        <div class="hk-end hk-browser">
          <div class="hk-caption">
            <Globe aria-hidden="true" />
            <span>{{ copy.otherParty }}</span>
          </div>
          <div class="hk-browser-body hk-swap">
            <div data-scene="share">
              <strong
                >{{ transferFile.name
                }}<span class="hk-extension">{{ transferFile.extension }}</span></strong
              >
              <div class="hk-browser-line">
                <span class="hk-measure">{{ transferFile.size }}</span>
                <span class="hk-browser-action bg-primary text-primary-foreground">{{
                  copy.downloadAction
                }}</span>
              </div>
            </div>
            <div data-scene="receive">
              <strong>{{ copy.uploadAction }}</strong>
              <div class="hk-browser-line">
                <span class="hk-measure">{{ copy.oneFile }}</span>
                <span class="hk-browser-action bg-primary text-primary-foreground">{{
                  copy.chooseFile
                }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>

      <div class="hk-slot" aria-hidden="true">
        <div class="hk-end hk-computer">
          <div class="hk-caption">
            <Monitor aria-hidden="true" />
            <span>{{ copy.localDevice }}</span>
            <span class="hk-status hk-swap">
              <span data-scene="share">{{ copy.shareStatus }}</span>
              <span data-scene="receive">{{ copy.receiveStatus }}</span>
            </span>
          </div>
          <div class="hk-swap">
            <div class="hk-file-row" data-scene="share">
              <span class="hk-sheet">{{ fileBadge }}</span>
              <div>
                <strong
                  >{{ transferFile.name
                  }}<span class="hk-extension">{{ transferFile.extension }}</span></strong
                >
                <span class="hk-measure">{{ transferFile.size }}</span>
              </div>
            </div>
            <div class="hk-file-row" data-scene="receive">
              <span class="hk-sheet hk-sheet--in">↓</span>
              <div>
                <strong>{{ copy.receiveSession }}</strong>
                <span class="hk-measure">{{ copy.lifetime }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </figure>
</template>

<style scoped>
.hk-demo {
  --hk-bg: var(--paper);
  --hk-ink: light-dark(#0a0a0a, #fafafa);
  --hk-copper: var(--copper);
  --hk-tape: light-dark(#edc391, #f6c993);
  --hk-paper: light-dark(#f3e7d5, #292522);
  --hk-field: color-mix(in oklab, var(--hk-paper) 90%, var(--hk-bg));
  --hk-seam: color-mix(in oklab, var(--hk-copper) 66%, var(--hk-field));
  --hk-computer-width: min(80%, clamp(245px, 59cqw, 326px));
  container-type: inline-size;
  position: relative;
  isolation: isolate;
  display: block;
  width: 100%;
  max-width: 100%;
  margin: 0;
  color: var(--hk-ink);
  font:
    400 15px/1.55 -apple-system,
    BlinkMacSystemFont,
    'Segoe UI',
    'PingFang SC',
    'Microsoft YaHei',
    sans-serif;
}

.hk-demo *,
.hk-demo *::before,
.hk-demo *::after {
  box-sizing: border-box;
}

.hk-stage {
  position: relative;
  isolation: isolate;
  width: 100%;
  height: clamp(276px, 66cqw, 375px);
  overflow: hidden;
  border-radius: 12px;
  background: var(--hk-field);
}

.hk-route {
  position: absolute;
  inset: 0;
  z-index: 0;
  display: block;
  width: 100%;
  height: 100%;
  pointer-events: none;
}

.hk-cut {
  stroke: var(--hk-bg);
  stroke-width: 14;
}

.hk-thread {
  stroke: var(--hk-seam);
  stroke-width: 1.5;
}

.hk-direction {
  stroke: var(--hk-copper);
  stroke-width: 3;
}

.hk-tape {
  position: absolute;
  inset-block-start: 0;
  left: 50%;
  z-index: 1;
  width: 22.222%;
  height: 28.125%;
  border-radius: 0 0 3px 3px;
  background: color-mix(in oklab, var(--hk-tape) 80%, var(--hk-field));
  pointer-events: none;
  translate: -50% 0;
}

.hk-tape::after {
  position: absolute;
  inset-block: 0;
  left: 50%;
  width: 1px;
  background: color-mix(in oklab, var(--hk-copper) 23%, transparent);
  content: '';
}

.hk-handling {
  --hk-stamp-size: clamp(23px, 7cqw, 34px);
  position: absolute;
  inset-inline: calc(7% + var(--hk-computer-width)) 4%;
  bottom: 7%;
  z-index: 3;
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 5px;
  color: color-mix(in oklab, var(--hk-copper) 68%, var(--hk-ink));
  pointer-events: none;
}

.hk-handling :deep(svg) {
  display: block;
  flex: none;
  width: var(--hk-stamp-size);
  height: var(--hk-stamp-size);
  padding: 2px;
  border: 1.5px solid currentColor;
  stroke-width: 2.3;
}

.hk-handling :deep(svg) :is(path, line, polyline, rect, circle) {
  vector-effect: non-scaling-stroke;
}

.hk-handling :deep(path[d$='z' i]) {
  fill: currentColor;
}

.hk-slot {
  position: absolute;
  inset: 0;
  z-index: 2;
  pointer-events: none;
  --hk-anchor-x: 4%;
  --hk-anchor-y: 93%;
  --hk-align-x: 0%;
  --hk-align-y: -100%;
  translate: var(--hk-anchor-x) 0;
  transform: translateY(var(--hk-anchor-y));
}

.hk-demo[data-mode='share'] .hk-slot:has(> .hk-browser),
.hk-demo[data-mode='receive'] .hk-slot:has(> .hk-computer) {
  z-index: 4;
  --hk-anchor-x: 96%;
  --hk-anchor-y: 7%;
  --hk-align-x: -100%;
  --hk-align-y: 0%;
}

.hk-end {
  position: absolute;
  top: 0;
  left: 0;
  translate: var(--hk-align-x) 0;
  transform: translateY(var(--hk-align-y));
  overflow: hidden;
  color-scheme: light;
  border: 1px solid #e4e4e7;
  border-radius: 9px;
  background: #fff;
  color: #18181b;
  box-shadow: 0 4px 10px rgb(72 47 29 / 0.075);
}

.hk-browser {
  width: min(75%, clamp(232px, 53cqw, 295px));
}

.hk-caption {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 34px;
  padding: 4px 12px;
  border-bottom: 1px solid #e4e4e7;
  background: #fff;
  color: #52525b;
  font-size: clamp(12px, 2.65cqw, 14px);
}

.hk-caption :deep(svg) {
  width: 14px;
  height: 14px;
  flex: none;
}

.hk-browser-body {
  padding: 9px 12px 11px;
}

.hk-end strong {
  display: block;
  overflow: visible;
  font-size: clamp(15px, 3.8cqw, 20px);
  font-weight: 630;
  line-height: 1.35;
  white-space: nowrap;
}

.hk-extension {
  white-space: nowrap;
}

.hk-browser-line {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 5px;
  margin-top: 6px;
}

.hk-measure {
  display: block;
  color: #52525b;
  font-size: clamp(11.5px, 2.5cqw, 13px);
  font-variant-numeric: tabular-nums;
}

.hk-browser-action {
  flex: none;
  padding: 3px 8px;
  border-radius: 5px;
  font-size: clamp(12px, 2.65cqw, 14px);
}

.hk-computer {
  width: var(--hk-computer-width);
}

.hk-status {
  margin-left: auto;
  padding: 1px 6px;
  border: 1px solid color-mix(in srgb, currentColor 50%, transparent);
  border-radius: 5px;
  font-weight: 570;
  white-space: nowrap;
}

.hk-file-row {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 10px 12px 12px;
}

.hk-file-row > div {
  min-width: 0;
}

.hk-sheet {
  display: grid;
  flex: 0 0 auto;
  place-items: end center;
  width: 30px;
  height: 37px;
  padding-bottom: 4px;
  background: #f3e7d5;
  color: #71482e;
  clip-path: polygon(0 0, 65% 0, 100% 28%, 100% 100%, 0 100%);
  font:
    650 10px/1.2 ui-monospace,
    monospace;
}

.hk-sheet--in {
  font:
    19px/1.2 system-ui,
    sans-serif;
}

.hk-swap {
  display: grid;
}

.hk-swap > [data-scene] {
  grid-area: 1 / 1;
  min-width: 0;
  opacity: 0;
  pointer-events: none;
}

.hk-swap > [data-scene='share'] {
  --hk-offset: 5px;
}

.hk-swap > [data-scene='receive'] {
  --hk-offset: -5px;
}

.hk-demo[data-mode='share'] [data-scene='share'],
.hk-demo[data-mode='receive'] [data-scene='receive'] {
  opacity: 1;
  --hk-offset: 0px;
}

@media (prefers-reduced-motion: no-preference) {
  .hk-demo[data-playing] :is(.hk-slot, .hk-end) {
    transition:
      transform 520ms cubic-bezier(0.45, 0, 0.23, 1),
      translate 560ms cubic-bezier(0.48, 0, 0.24, 1) 140ms;
  }

  .hk-demo[data-playing] [data-scene] {
    translate: 0 var(--hk-offset);
    transition:
      opacity 170ms ease var(--hk-enter-delay, 0ms),
      translate 240ms ease-out var(--hk-enter-delay, 0ms);
  }

  .hk-demo[data-mode='share'][data-playing] [data-scene='share'],
  .hk-demo[data-mode='receive'][data-playing] [data-scene='receive'] {
    --hk-enter-delay: 210ms;
  }
}

@container (max-width: 400px) {
  .hk-file-row {
    gap: 6px;
  }
}

@media (forced-colors: active) {
  .hk-stage {
    background: Canvas;
  }

  .hk-cut {
    stroke: Canvas;
  }

  .hk-thread,
  .hk-direction {
    stroke: CanvasText;
  }

  .hk-tape {
    border-inline: 1px solid CanvasText;
    background: Canvas;
  }

  .hk-tape::after {
    background: CanvasText;
  }

  .hk-end {
    border-color: CanvasText;
    background: Canvas;
    color: CanvasText;
    box-shadow: none;
  }

  .hk-caption {
    border-bottom: 1px solid CanvasText;
    background: Canvas;
    color: CanvasText;
  }

  .hk-status {
    border-color: CanvasText;
    background: Canvas;
    color: CanvasText;
  }

  .hk-browser-action {
    background: ButtonText;
    color: ButtonFace;
  }

  .hk-sheet {
    border: 1px solid CanvasText;
    background: Canvas;
    color: CanvasText;
    clip-path: none;
  }

  .hk-handling :deep(svg) {
    border-color: CanvasText;
    color: CanvasText;
  }
}
</style>
