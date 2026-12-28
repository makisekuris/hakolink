import type { Locale } from './locale'

export type DownloadCopy = {
  title: string
  prerelease: string
  allReleases: string
  cliTitle: string
  cliDescription: string
  cliDownload: (platform: string, chip: string) => string
  currentSystem: string
  recommended: string
  download: (platform: string, chip: string) => string
  intel: string
  hints: {
    darwin: {
      prefix: string
      suffix: string
    }
    windows: string
  }
}

export const downloadCopy: Record<Locale, DownloadCopy> = {
  en: {
    title: 'Download HakoLink',
    prerelease: 'preview',
    allReleases: 'All releases',
    cliTitle: 'Command-line interface',
    cliDescription: 'Run hako from your terminal or scripts.',
    cliDownload: (platform, chip) => `Download CLI for ${platform} ${chip}`,
    currentSystem: 'Current system',
    recommended: 'Recommended',
    download: (platform, chip) => `Download ${platform} ${chip} build`,
    intel: 'Intel',
    hints: {
      darwin: {
        prefix: 'M-series Macs use ',
        suffix: '. Older Macs use Intel.',
      },
      windows: 'Most PCs use x64. Snapdragon PCs use ARM64.',
    },
  },
  'zh-CN': {
    title: '下载 HakoLink',
    prerelease: '预览版',
    allReleases: '所有版本',
    cliTitle: '命令行版本',
    cliDescription: '在终端或脚本中运行 hako。',
    cliDownload: (platform, chip) => `下载 ${platform} ${chip} 命令行版`,
    currentSystem: '当前系统',
    recommended: '推荐',
    download: (platform, chip) => `下载 ${platform} ${chip} 版`,
    intel: 'Intel 芯片',
    hints: {
      darwin: {
        prefix: 'M 系列选 ',
        suffix: '，2020 年前的机型选 Intel',
      },
      windows: '大多数电脑选 x64，骁龙机型选 ARM64',
    },
  },
  ja: {
    title: 'ダウンロード',
    prerelease: 'プレビュー版',
    allReleases: 'すべてのリリース',
    cliTitle: 'コマンドライン版',
    cliDescription: 'ターミナルやスクリプトから hako を実行できます。',
    cliDownload: (platform, chip) => `${platform} ${chip}用 CLI をダウンロード`,
    currentSystem: '現在のシステム',
    recommended: 'おすすめ',
    download: (platform, chip) => `${platform} ${chip}版をダウンロード`,
    intel: 'Intel',
    hints: {
      darwin: {
        prefix: 'Mシリーズは ',
        suffix: '、2020年より前のモデルは Intel',
      },
      windows: 'ほとんどのPCは x64、Snapdragon搭載機は ARM64',
    },
  },
}
