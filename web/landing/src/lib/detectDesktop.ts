import { platforms, type Architecture, type PlatformId } from '@/lib/releases'

type BrowserInfo = Pick<Navigator, 'userAgent' | 'maxTouchPoints'> & {
  userAgentData?: {
    platform: string
    mobile: boolean
    getHighEntropyValues?: (hints: string[]) => Promise<{ architecture?: string; bitness?: string }>
  }
}

export type DesktopMatch = { platform: PlatformId; arch?: Architecture }

function desktopPlatform({
  userAgentData,
  userAgent,
  maxTouchPoints,
}: BrowserInfo): PlatformId | undefined {
  if (userAgentData?.mobile || /Android|iPhone|iPad|iPod|Mobile|CrOS/i.test(userAgent)) return

  if (userAgentData?.platform) {
    return platforms.find(({ name }) => name === userAgentData.platform)?.id
  }

  // iPadOS can use a desktop Mac user agent.
  if (/Macintosh/i.test(userAgent)) return maxTouchPoints > 1 ? undefined : 'darwin'
  if (/Windows NT/i.test(userAgent)) return 'windows'
  if (/\bLinux\b/i.test(userAgent)) return 'linux'
}

export async function detectDesktop(browser: BrowserInfo): Promise<DesktopMatch | undefined> {
  const platform = desktopPlatform(browser)
  if (!platform) return

  const hints = browser.userAgentData
  if (!hints?.getHighEntropyValues) return { platform }

  try {
    const { architecture, bitness } = await hints.getHighEntropyValues(['architecture', 'bitness'])
    if (bitness === '64') {
      if (architecture === 'arm') return { platform, arch: 'arm64' }
      if (architecture === 'x86') return { platform, arch: 'amd64' }
    }
  } catch (error) {
    // A browser can deny access to detailed hints while still reporting the OS.
    if (!(error instanceof DOMException)) throw error
  }
  return { platform }
}
