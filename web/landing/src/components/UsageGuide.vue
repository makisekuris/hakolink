<script setup lang="ts">
import { ArrowDownToLine, ArrowUpFromLine, Maximize2, X } from '@lucide/vue'
import { TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import { ref, useTemplateRef } from 'vue'
import shareLight from '@/assets/share-light.png'
import shareDark from '@/assets/share-dark.png'
import receiveLight from '@/assets/receive-light.png'
import receiveDark from '@/assets/receive-dark.png'
import type { LandingMode } from '@/composables/useLandingMotion'

const guides = {
  share: {
    label: '发文件',
    icon: ArrowUpFromLine,
    light: shareLight,
    dark: shareDark,
    description: '共享文件列表中，每个文件都有独立的分享按钮和开关。',
    steps: [
      ['选好文件', '点「添加共享」，或把文件拖进「共享文件」。'],
      ['确认共享', '可以限制有效期和下载次数。选好后点「确认共享」。'],
      ['把链接发给对方', '点文件旁的分享图标，复制局域网链接。对方用浏览器打开，下载就会开始。'],
    ],
  },
  receive: {
    label: '收文件',
    icon: ArrowDownToLine,
    light: receiveLight,
    dark: receiveDark,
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
} as const

const mode = ref<LandingMode>('share')
const preview = useTemplateRef<HTMLDialogElement>('preview')
</script>

<template>
  <section
    id="usage"
    class="site-width page-section guide"
    aria-labelledby="usage-title"
    tabindex="-1"
  >
    <TabsRoot v-model="mode" class="guide-copy">
      <h2 id="usage-title" class="section-title">使用方式</h2>
      <TabsList class="directions" aria-label="选择收发方向">
        <TabsTrigger v-for="(guide, key) in guides" :key="key" :value="key">
          <component :is="guide.icon" aria-hidden="true" />{{ guide.label }}
        </TabsTrigger>
      </TabsList>
      <div class="guide-steps">
        <TabsContent
          v-for="(guide, key) in guides"
          :key="key"
          :value="key"
          force-mount
          class="instructions"
        >
          <h3 class="static-heading">{{ guide.label }}</h3>
          <ol>
            <li v-for="[title, detail] in guide.steps" :key="title">
              <strong>{{ title }}</strong>
              <p>{{ detail }}</p>
            </li>
          </ol>
        </TabsContent>
      </div>
    </TabsRoot>
    <button
      class="product-view"
      type="button"
      :aria-label="`放大查看${guides[mode].label}界面`"
      aria-haspopup="dialog"
      @click="preview?.showModal()"
    >
      <img
        class="in-light"
        :src="guides[mode].light"
        alt=""
        width="1280"
        height="640"
        loading="lazy"
      />
      <img
        class="in-dark"
        :src="guides[mode].dark"
        alt=""
        width="1280"
        height="640"
        loading="lazy"
      />
      <Maximize2 aria-hidden="true" />
    </button>
    <dialog ref="preview" aria-label="HakoLink 桌面版界面" @click.self="preview?.close()">
      <button type="button" aria-label="关闭预览" @click="preview?.close()">
        <X aria-hidden="true" />
      </button>
      <img
        class="in-light"
        :src="guides[mode].light"
        :alt="guides[mode].description"
        loading="lazy"
      />
      <img
        class="in-dark"
        :src="guides[mode].dark"
        :alt="guides[mode].description"
        loading="lazy"
      />
    </dialog>
  </section>
</template>

<style scoped>
.guide {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr);
  align-items: center;
  gap: clamp(2rem, 6.8vw, 6.5rem);
}

.guide-copy {
  grid-column: 2;
}

.directions {
  display: flex;
  gap: 1.875rem;
  margin-block: 1.15rem 1.85rem;
  border-block-end: 1px solid var(--rule);
}

.directions button {
  display: flex;
  align-items: center;
  gap: 0.5rem;
  color: var(--muted);
  margin-block-end: -1px;
  padding: 0.75rem 0.125rem;
  border-block-end: 2px solid transparent;
  font-size: 1rem;
  font-weight: 570;
  cursor: pointer;
}

.directions button[data-state='active'] {
  border-color: currentColor;
  color: var(--copper);
}

.directions button:hover {
  color: var(--copper);
}

.directions svg {
  inline-size: 1.15rem;
  block-size: 1.15rem;
}

/* Sharing and receiving occupy the same space so switching keeps the guide still. */
.guide-steps {
  display: grid;
}

.instructions {
  grid-area: 1 / 1;
}

.instructions[data-state='inactive'] {
  visibility: hidden;
}

.instructions ol {
  display: grid;
  gap: 1.45rem;
  counter-reset: instruction;
}

.instructions li {
  position: relative;
  padding-inline-start: 2.6rem;
  counter-increment: instruction;
}

.instructions li::before {
  position: absolute;
  inset-inline-start: 0;
  inset-block-start: 0;
  content: counter(instruction);
  display: grid;
  place-items: center;
  border-radius: 50%;
  width: 1.7rem;
  height: 1.7rem;
  background: var(--tint);
  color: var(--copper-on-tint);
  font-size: 0.875rem;
  font-weight: 630;
  font-variant-numeric: tabular-nums;
}

.instructions strong {
  font-size: 1.075rem;
  line-height: 1.55;
  font-weight: 620;
}

.instructions p {
  margin-block-start: 0.28rem;
  color: var(--muted);
  font-size: 0.965rem;
  line-height: 1.75;
  text-wrap: pretty;
}

.product-view {
  grid-row: 1;
  grid-column: 1;
  position: relative;
  display: grid;
  place-items: center;
  min-width: 0;
  padding: 12% 7.5%;
  background-color: var(--tint);
  background-image: radial-gradient(
    color-mix(in srgb, var(--copper) 20%, transparent) 0.85px,
    transparent 1px
  );
  background-size: 16px 16px;
  border-radius: 0.85rem;
  cursor: zoom-in;
}

.product-view img {
  inline-size: 100%;
  border-radius: 0.65rem;
  box-shadow:
    0 16px 32px -12px light-dark(#5e3e262e, #000a),
    0 0 0 1px light-dark(#63442d1a, #ffffff17);
}

.product-view svg {
  position: absolute;
  inset: auto 1rem 1rem auto;
  inline-size: 1.1rem;
  block-size: 1.1rem;
  color: var(--muted);
}

.product-view:hover svg {
  color: var(--copper);
}

dialog {
  width: min(60rem, 94vw);
  max-width: none;
  margin: auto;
  padding: 3.25rem 0 0;
  background: transparent;
  color: white;
}

dialog::backdrop {
  background: rgb(0 0 0 / 0.68);
}

dialog button {
  position: absolute;
  inset-block-start: 0;
  inset-inline-end: 0;
  width: 2.75rem;
  height: 2.75rem;
  display: grid;
  place-items: center;
  cursor: pointer;
}

dialog img {
  width: 100%;
  max-height: calc(94dvh - 3.25rem);
  object-fit: contain;
  border-radius: 0.75rem;
}

.static-heading {
  display: none;
}

@media (scripting: none) {
  .directions,
  .product-view {
    display: none;
  }

  .guide-copy {
    grid-column: 1 / -1;
  }

  .guide-steps,
  .static-heading {
    display: block;
  }

  .instructions[data-state='inactive'] {
    visibility: visible;
  }

  .static-heading {
    margin-block: 2rem 1.25rem;
    font-size: 1.25rem;
    font-weight: 600;
  }
}

@media (prefers-reduced-motion: no-preference) {
  .product-view img {
    transition: translate 240ms ease;
  }

  .product-view:hover img {
    translate: 0 -3px;
  }

  .directions button {
    transition:
      color 160ms,
      border-color 160ms;
  }
}

@media (max-width: 49rem) {
  .guide {
    grid-template-columns: minmax(0, 1fr);
    gap: 2rem;
  }

  .guide-copy,
  .product-view {
    grid-column: 1;
  }

  .product-view {
    grid-row: auto;
  }

  .product-view svg {
    inset: auto 0.7rem 0.7rem auto;
    width: 0.95rem;
    height: 0.95rem;
  }
}
</style>
