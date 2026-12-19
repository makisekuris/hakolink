import { mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, nextTick, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { useLandingMotion } from '@/composables/useLandingMotion'

type IntersectionObserverCallback = (
  entries: IntersectionObserverEntry[],
  observer: IntersectionObserver,
) => void

class IntersectionObserverDouble {
  static instances: IntersectionObserverDouble[] = []

  readonly observed = new Set<Element>()
  disconnected = false

  constructor(private readonly callback: IntersectionObserverCallback) {
    IntersectionObserverDouble.instances.push(this)
  }

  observe(element: Element) {
    this.observed.add(element)
  }

  unobserve(element: Element) {
    this.observed.delete(element)
  }

  disconnect() {
    this.disconnected = true
    this.observed.clear()
  }

  emit(element: Element, intersectionRatio: number) {
    const entry = {
      target: element,
      isIntersecting: intersectionRatio > 0,
      intersectionRatio,
    } as IntersectionObserverEntry
    this.callback([entry], this as unknown as IntersectionObserver)
  }
}

class MediaQueryDouble {
  matches = false
  readonly listeners = new Set<() => void>()

  addEventListener(type: string, listener: () => void) {
    if (type === 'change') this.listeners.add(listener)
  }

  removeEventListener(type: string, listener: () => void) {
    if (type === 'change') this.listeners.delete(listener)
  }

  notify() {
    for (const listener of this.listeners) listener()
  }
}

const stage = ref<HTMLElement | null>(null)
let motion!: ReturnType<typeof useLandingMotion>
let activeWrapper: VueWrapper | undefined
let mediaQuery = new MediaQueryDouble()

const Harness = defineComponent({
  setup() {
    motion = useLandingMotion(stage)
    return { stage }
  },
  template: '<div ref="stage" data-motion-stage></div>',
})

async function mountMotion() {
  activeWrapper = mount(Harness)
  await nextTick()
  const stageElement = stage.value
  if (!stageElement) throw new Error('The motion stage was not mounted')

  const observer = IntersectionObserverDouble.instances.at(-1)
  if (!observer) throw new Error('The intersection observer was not created')
  observer.emit(stageElement, 1)

  return { observer, stageElement }
}

function setMediaMatch(matches: boolean) {
  mediaQuery.matches = matches
  mediaQuery.notify()
}

function setDocumentHidden(hidden: boolean) {
  Object.defineProperty(document, 'hidden', { configurable: true, value: hidden })
  document.dispatchEvent(new Event('visibilitychange'))
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.stubGlobal('IntersectionObserver', IntersectionObserverDouble)
  mediaQuery = new MediaQueryDouble()
  vi.stubGlobal('matchMedia', () => mediaQuery as unknown as MediaQueryList)
  IntersectionObserverDouble.instances = []
  setDocumentHidden(false)
})

afterEach(() => {
  activeWrapper?.unmount()
  activeWrapper = undefined
  vi.useRealTimers()
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  delete (document as unknown as Record<string, unknown>).hidden
})

describe('useLandingMotion', () => {
  it('starts static and switches scenes every seven seconds while visible', async () => {
    const { observer, stageElement } = await mountMotion()

    expect(motion.mode.value).toBe('share')
    expect(motion.playing.value).toBe(true)

    vi.advanceTimersByTime(6999)
    expect(motion.mode.value).toBe('share')
    vi.advanceTimersByTime(1)
    expect(motion.mode.value).toBe('receive')
    vi.advanceTimersByTime(7000)
    expect(motion.mode.value).toBe('share')
    expect(observer.observed.has(stageElement)).toBe(true)
  })

  it('keeps the initial scene still when reduced motion is already enabled', async () => {
    setMediaMatch(true)
    await mountMotion()

    expect(motion.playing.value).toBe(false)
    vi.advanceTimersByTime(7000)
    expect(motion.mode.value).toBe('share')
  })

  it('stops outside the viewport and starts a fresh interval after re-entry', async () => {
    const { observer, stageElement } = await mountMotion()

    vi.advanceTimersByTime(4000)
    observer.emit(stageElement, 0)
    expect(motion.playing.value).toBe(false)
    vi.advanceTimersByTime(10000)
    expect(motion.mode.value).toBe('share')

    observer.emit(stageElement, 1)
    expect(motion.playing.value).toBe(true)
    vi.advanceTimersByTime(6999)
    expect(motion.mode.value).toBe('share')
    vi.advanceTimersByTime(1)
    expect(motion.mode.value).toBe('receive')
  })

  it('stops in the background and resumes with a fresh interval when visible again', async () => {
    await mountMotion()

    vi.advanceTimersByTime(4000)
    setDocumentHidden(true)
    expect(motion.playing.value).toBe(false)
    vi.advanceTimersByTime(10000)
    expect(motion.mode.value).toBe('share')

    setDocumentHidden(false)
    expect(motion.playing.value).toBe(true)
    vi.advanceTimersByTime(6999)
    expect(motion.mode.value).toBe('share')
    vi.advanceTimersByTime(1)
    expect(motion.mode.value).toBe('receive')
  })

  it('stops for reduced motion and forced colors, then cleans up on unmount', async () => {
    const { observer, stageElement } = await mountMotion()

    setMediaMatch(true)
    expect(motion.playing.value).toBe(false)
    vi.advanceTimersByTime(10000)
    expect(motion.mode.value).toBe('share')

    setMediaMatch(false)
    expect(motion.playing.value).toBe(true)
    vi.advanceTimersByTime(7000)
    expect(motion.mode.value).toBe('receive')

    activeWrapper?.unmount()
    activeWrapper = undefined
    expect(observer.disconnected).toBe(true)
    expect(mediaQuery.listeners).toHaveLength(0)
    observer.emit(stageElement, 1)
    vi.advanceTimersByTime(7000)
    expect(motion.mode.value).toBe('receive')
  })
})
