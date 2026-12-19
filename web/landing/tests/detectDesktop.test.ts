import { expect, it, vi } from 'vitest'
import { detectDesktop } from '@/lib/detectDesktop'

it.each([
  ['macOS', 'arm', 'darwin', 'arm64'],
  ['macOS', 'x86', 'darwin', 'amd64'],
  ['Windows', 'x86', 'windows', 'amd64'],
  ['Windows', 'arm', 'windows', 'arm64'],
  ['Linux', 'x86', 'linux', 'amd64'],
  ['Linux', 'arm', 'linux', 'arm64'],
])(
  'recommends the 64-bit %s %s build using client hints',
  async (system, architecture, platform, arch) => {
    const getHighEntropyValues = vi.fn().mockResolvedValue({ architecture, bitness: '64' })
    const result = await detectDesktop({
      userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7)',
      maxTouchPoints: 0,
      userAgentData: { platform: system, mobile: false, getHighEntropyValues },
    })
    expect(result).toEqual({ platform, arch })
    expect(getHighEntropyValues).toHaveBeenCalledWith(['architecture', 'bitness'])
  },
)

it.each([
  ['Macintosh; Intel Mac OS X 10_15_7', 0, 'darwin'],
  ['Windows NT 10.0; Win64; x64', 10, 'windows'],
  ['X11; Linux x86_64', 0, 'linux'],
  ['Macintosh; Intel Mac OS X 10_15_7', 5, undefined],
  ['iPhone; CPU iPhone OS 18_0 like Mac OS X', 5, undefined],
  ['Linux; Android 13; Tablet', 5, undefined],
  ['X11; CrOS x86_64', 0, undefined],
  ['Unknown', 0, undefined],
] as const)(
  'uses %s with %i touch points only as an OS hint',
  async (ua, maxTouchPoints, platform) => {
    const result = await detectDesktop({ userAgent: `Mozilla/5.0 (${ua})`, maxTouchPoints })
    expect(result).toEqual(platform ? { platform } : undefined)
  },
)

it.each([
  ['Android', false],
  ['Linux', true],
  ['Chrome OS', false],
] as const)('skips architecture checks for %s with mobile=%s', async (platform, mobile) => {
  const getHighEntropyValues = vi.fn()
  const result = await detectDesktop({
    userAgent: 'Mozilla/5.0 (X11; Linux x86_64)',
    maxTouchPoints: 1,
    userAgentData: { platform, mobile, getHighEntropyValues },
  })
  expect(result).toBeUndefined()
  expect(getHighEntropyValues).not.toHaveBeenCalled()
})

it.each([
  {},
  { architecture: 'arm' },
  { architecture: 'riscv', bitness: '64' },
  { architecture: 'x86', bitness: '32' },
  new DOMException('Unavailable', 'NotAllowedError'),
])('keeps only the OS when build hints are insufficient (%j)', async (hints) => {
  const result = await detectDesktop({
    userAgent: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64)',
    maxTouchPoints: 0,
    userAgentData: {
      platform: 'Windows',
      mobile: false,
      async getHighEntropyValues() {
        if (hints instanceof DOMException) throw hints
        return hints
      },
    },
  })
  expect(result).toEqual({ platform: 'windows' })
})
