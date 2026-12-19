import { computed, ref, watch, type Ref } from 'vue'

export type LandingMode = 'share' | 'receive'

export function useLandingMotion(stage: Readonly<Ref<HTMLElement | null>>) {
  const mode = ref<LandingMode>('share')
  const motionAllowed = ref(false)
  const stageVisible = ref(false)
  const pageVisible = ref(false)
  const playing = computed(() => motionAllowed.value && stageVisible.value && pageVisible.value)

  watch(
    stage,
    (element, _, onCleanup) => {
      if (!element) return

      const preference = window.matchMedia(
        '(prefers-reduced-motion: reduce), (forced-colors: active)',
      )
      const syncPreference = () => {
        motionAllowed.value = !preference.matches
      }
      const syncVisibility = () => {
        pageVisible.value = !document.hidden
      }
      const visibleRatio = 0.25
      const observer = new IntersectionObserver(
        (entries) => {
          const latest = entries[entries.length - 1]
          stageVisible.value = latest.isIntersecting && latest.intersectionRatio >= visibleRatio
        },
        { threshold: [0, visibleRatio] },
      )

      observer.observe(element)
      preference.addEventListener('change', syncPreference)
      document.addEventListener('visibilitychange', syncVisibility)
      syncPreference()
      syncVisibility()

      onCleanup(() => {
        observer.disconnect()
        preference.removeEventListener('change', syncPreference)
        document.removeEventListener('visibilitychange', syncVisibility)
        stageVisible.value = false
        motionAllowed.value = false
      })
    },
    { immediate: true, flush: 'post' },
  )

  watch(
    playing,
    (active, _, onCleanup) => {
      if (!active) return
      const timer = window.setInterval(() => {
        mode.value = mode.value === 'share' ? 'receive' : 'share'
      }, 7000)
      onCleanup(() => window.clearInterval(timer))
    },
    { flush: 'sync' },
  )

  return { mode, playing }
}
