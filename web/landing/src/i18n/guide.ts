import type { Locale } from './locale'

export type GuideDirectionCopy = {
  label: string
  description: string
  steps: readonly [string, string][]
}

export type GuideCopy = {
  sectionTitle: string
  directionsLabel: string
  share: GuideDirectionCopy
  receive: GuideDirectionCopy
  preview: {
    enlarge: (label: string) => string
    dialog: string
    close: string
  }
}

export const guides = {
  'zh-CN': {
    sectionTitle: '使用方式',
    directionsLabel: '选择收发方向',
    share: {
      label: '发文件',
      description: '共享文件列表中，每个文件都有独立的分享按钮和开关。',
      steps: [
        ['选好文件', '点「添加共享」，或把文件拖进「共享文件」。'],
        ['确认共享', '可以限制有效期和下载次数。选好后点「确认共享」。'],
        ['把链接发给对方', '点文件旁的分享图标，复制局域网链接。对方用浏览器打开，下载就会开始。'],
      ],
    },
    receive: {
      label: '收文件',
      description: '接收会话 1 正在接收「春日影.mov」，已完成 64%。',
      steps: [
        [
          '创建接收链接',
          '在「接收文件」里点「添加接收链接」。设好有效期和文件大小上限，点「确认开启」。',
        ],
        [
          '请对方选文件',
          '点分享图标，复制局域网链接发给对方。对方打开链接，点「选择文件」就能上传。',
        ],
        ['查看收到的文件', '在电脑上查看上传进度。传完后，点文件路径就能打开所在文件夹。'],
      ],
    },
    preview: {
      enlarge: (label) => `放大查看${label}界面`,
      dialog: 'HakoLink 桌面版界面',
      close: '关闭预览',
    },
  },
  en: {
    sectionTitle: 'How it works',
    directionsLabel: 'Choose a transfer direction',
    share: {
      label: 'Send files',
      description: 'Every file in the shared files list has its own share button and toggle.',
      steps: [
        ['Choose a file', 'Click “Add share”, or drag a file into “Shared files”.'],
        [
          'Confirm sharing',
          'Set an expiration time and download limit, then click “Confirm share”.',
        ],
        [
          'Send the link',
          'Click the share icon beside the file and copy the LAN link. The recipient opens it in a browser to start the download.',
        ],
      ],
    },
    receive: {
      label: 'Receive files',
      description: 'Receive session 1 is receiving “Spring Shadow.mov”, 64% complete.',
      steps: [
        [
          'Create a receive link',
          'In “Receive files”, click “Add receive link”. Set the expiration time and file-size limit, then click “Start receiving”.',
        ],
        [
          'Share the upload link',
          'Click the share icon and copy the local link. Send it to anyone who needs to upload a file from their browser.',
        ],
        [
          'Check received files',
          'Watch the upload progress on your computer. When it finishes, click the file path to open its folder.',
        ],
      ],
    },
    preview: {
      enlarge: (label) => `Enlarge the “${label}” screenshot`,
      dialog: 'HakoLink desktop interface',
      close: 'Close preview',
    },
  },
  ja: {
    sectionTitle: '使い方',
    directionsLabel: '送受信の方向を選択',
    share: {
      label: '送信',
      description: '共有ファイル一覧の各ファイルには、専用の共有ボタンとスイッチがあります。',
      steps: [
        [
          'ファイルを選ぶ',
          '「共有を追加」をクリックするか、ファイルを「共有ファイル」へドラッグします。',
        ],
        ['共有を確定', '有効期限とダウンロード回数を設定して、「共有を確定」をクリックします。'],
        [
          'リンクを送る',
          'ファイル横の共有アイコンをクリックして LAN リンクをコピーします。相手がブラウザーで開くとダウンロードが始まります。',
        ],
      ],
    },
    receive: {
      label: '受信',
      description: '受信セッション 1 で「春日影.mov」を受信中（64% 完了）。',
      steps: [
        [
          '受信リンクを作成',
          '「ファイルを受信」で「受信リンクを追加」をクリックします。有効期限とファイルサイズ上限を設定し、「受信を開始」をクリックします。',
        ],
        [
          '相手にファイルを選んでもらう',
          '共有アイコンをクリックして LAN リンクをコピーし、相手に送ります。相手はリンクを開き、「ファイルを選択」をクリックしてアップロードできます。',
        ],
        [
          '受信したファイルを確認',
          'パソコンでアップロードの進み具合を確認します。完了後、ファイルパスをクリックすると保存先フォルダーを開けます。',
        ],
      ],
    },
    preview: {
      enlarge: (label) => `「${label}」画面を拡大表示`,
      dialog: 'HakoLink デスクトップ版の画面',
      close: 'プレビューを閉じる',
    },
  },
} satisfies Record<Locale, GuideCopy>
