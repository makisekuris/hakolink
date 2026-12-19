<script setup lang="ts">
import { computed, shallowRef, useTemplateRef, watch } from 'vue'
import type { LandingMode } from '@/composables/useLandingMotion'

const props = defineProps<{ stage: HTMLElement | null; mode: LandingMode; playing: boolean }>()
const layer = useTemplateRef<SVGSVGElement>('layer')
const area = shallowRef({
  width: 1024,
  height: 490,
  stageTop: 80,
  stageBottom: 410,
  stacked: false,
})

watch(
  [layer, () => props.stage],
  ([svg, stage], _, onCleanup) => {
    if (!svg || !stage) return
    const measure = () => {
      const bounds = svg.getBoundingClientRect()
      const card = stage.getBoundingClientRect()
      area.value = {
        width: bounds.width,
        height: bounds.height,
        stageTop: card.top - bounds.top,
        stageBottom: card.bottom - bounds.top,
        stacked: card.width > bounds.width * 0.6,
      }
    }
    const observer = new ResizeObserver(measure)
    observer.observe(svg)
    observer.observe(stage)
    measure()
    onCleanup(() => observer.disconnect())
  },
  { flush: 'post' },
)

const period = computed(() => Math.max(400, area.value.width * 0.79))
const folds = computed(() => {
  const { width, stageTop, stageBottom, stacked } = area.value
  function crease(
    y: number,
    turn: number,
    rise: number,
    opacity: number,
    packetAt?: number,
    dotted = false,
  ) {
    const x = width * turn
    return {
      path: `M-32 ${y}H${x}l${rise} ${-rise}H${width + 32}`,
      opacity,
      dotted,
      start: packetAt === undefined ? undefined : -(32 + width * packetAt),
    }
  }
  if (stacked) {
    return [
      crease(Math.min(38, width * 0.07) - 5, 0.3, 28, 0.22, 0.24),
      crease(stageTop - 12, 0.54, 42, 0.25, 0.4),
      crease(stageBottom + 16, 0.56, 26, 0.18, 0.13, true),
    ]
  }
  const top = Math.min(stageTop - 22, 80)
  const bottom = stageBottom + 36
  const shortFold = Math.min(52, width * 0.06)
  const longFold = Math.min(165, width * 0.16)
  return [
    crease(top - 11, 0.28, shortFold, 0.15, undefined, true),
    crease(top, 0.3, shortFold, 0.28, 0.17),
    crease(top + 10, 0.32, shortFold, 0.14),
    crease(bottom - 9, 0.31, longFold, 0.15),
    crease(bottom + 3, 0.33, longFold, 0.27, 0.37),
    crease(bottom + 15, 0.35, longFold, 0.18, 0.71, true),
  ]
})

let distance = 0
watch(
  [layer, () => props.playing],
  ([svg, playing], _, onCleanup) => {
    if (!svg || !playing) return
    const style = svg.style
    let previous: number | undefined
    let frame = requestAnimationFrame(tick)
    function tick(now: number) {
      previous ??= now
      const elapsed = now - previous
      if (elapsed >= 32) {
        const speed = props.mode === 'share' ? 30 : -30
        distance = (distance + (Math.min(elapsed, 100) * speed) / 1000) % period.value
        style.setProperty('--fold-distance', `${distance}px`)
        previous = now
      }
      frame = requestAnimationFrame(tick)
    }
    onCleanup(() => cancelAnimationFrame(frame))
  },
  { flush: 'post' },
)
</script>

<template>
  <svg
    ref="layer"
    class="fold-background"
    :viewBox="`0 0 ${area.width} ${area.height}`"
    preserveAspectRatio="none"
    aria-hidden="true"
    focusable="false"
    fill="none"
    stroke="currentColor"
    stroke-linecap="round"
    stroke-linejoin="round"
  >
    <g v-for="(fold, index) in folds" :key="index">
      <path
        :d="fold.path"
        :opacity="fold.opacity"
        :stroke-dasharray="fold.dotted ? '2 6' : undefined"
      />
      <path
        v-if="fold.start !== undefined"
        :d="fold.path"
        class="fold-packet"
        stroke-width="2.4"
        opacity=".65"
        :stroke-dasharray="`15 5 2 ${period - 22}`"
        :style="{ '--fold-start': `${fold.start}px` }"
      />
    </g>
  </svg>
</template>

<style scoped>
.fold-background {
  position: absolute;
  inset: 0;
  z-index: -1;
  width: 100%;
  height: 100%;
  color: var(--copper);
  overflow: hidden;
  pointer-events: none;
  mask-image: linear-gradient(to bottom, black calc(100% - 18px), transparent);
}

.fold-packet {
  stroke-dashoffset: calc(var(--fold-start) - var(--fold-distance, 0px));
}

@media (forced-colors: active) {
  .fold-background {
    display: none;
  }
}
</style>
