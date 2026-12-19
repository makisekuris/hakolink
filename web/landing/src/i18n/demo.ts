import type { Locale } from './locale'

export type DemoCopy = {
  fileName: string
  directionLabel: string
  shareStage: (name: string, extension: string, size: string) => string
  receiveStage: string
  otherParty: string
  localDevice: string
  shareStatus: string
  receiveStatus: string
  downloadAction: string
  uploadAction: string
  chooseFile: string
  oneFile: string
  receiveSession: string
  lifetime: string
}

export const demos = {
  'zh-CN': {
    fileName: '重建维什戴尔',
    directionLabel: '局域网文件传输方向',
    shareStage: (name, extension, size) =>
      `共享文件。电脑共享${name}${extension}，大小为 ${size}。对方在浏览器里打开链接，下载这份文件。`,
    receiveStage: '接收文件。电脑开启十分钟的接收链接，对方在浏览器里选择文件，上传到这台电脑。',
    otherParty: '对方',
    localDevice: '本地',
    shareStatus: '共享中',
    receiveStatus: '接收中',
    downloadAction: '下载文件',
    uploadAction: '上传文件',
    chooseFile: '选择文件',
    oneFile: '每次 1 个文件',
    receiveSession: '接收会话 1',
    lifetime: '有效期 10 分钟',
  },
  en: {
    fileName: "Rebuild Wiš'adel",
    directionLabel: 'Local network file transfer direction',
    shareStage: (name, extension, size) =>
      `Send files. This computer is sharing ${name}${extension} (${size}). The recipient opens the link in a browser to download the file.`,
    receiveStage:
      'Receive files. The upload link stays open for ten minutes. The sender selects a file in their browser and uploads it to this computer.',
    otherParty: 'Browser',
    localDevice: 'This computer',
    shareStatus: 'Sharing',
    receiveStatus: 'Receiving',
    downloadAction: 'Download',
    uploadAction: 'Upload a file',
    chooseFile: 'Choose file',
    oneFile: '1 file at a time',
    receiveSession: 'Receive session 1',
    lifetime: 'Open for 10 minutes',
  },
  ja: {
    fileName: 'ウィシャデル再建',
    directionLabel: 'ローカルネットワークでのファイル転送方向',
    shareStage: (name, extension, size) =>
      `ファイルを送信。${name}${extension}（${size}）をこのパソコンで共有しています。相手がブラウザーでリンクを開くとダウンロードできます。`,
    receiveStage:
      'ファイルを受信。このパソコンで10分間有効な受信リンクを開いています。相手はブラウザーでファイルを選び、ここへアップロードします。',
    otherParty: 'ブラウザー',
    localDevice: 'このパソコン',
    shareStatus: '共有中',
    receiveStatus: '受信中',
    downloadAction: 'ダウンロード',
    uploadAction: 'アップロード',
    chooseFile: 'ファイル選択',
    oneFile: '1件ずつ',
    receiveSession: '受信セッション 1',
    lifetime: '有効期限 10分',
  },
} satisfies Record<Locale, DemoCopy>
