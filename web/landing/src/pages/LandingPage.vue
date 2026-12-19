<script setup lang="ts">
import { ArrowUp, ArrowUpRight, Download, FileBox, FolderDown, Timer } from '@lucide/vue'
import { useTemplateRef } from 'vue'
import logoDark from '../../../../assets/Web/HakoLink-Lockup-Dark.svg'
import logoLight from '../../../../assets/Web/HakoLink-Lockup-Light.svg'
import AppearanceToggle from '@/components/AppearanceToggle.vue'
import DesktopDownload from '@/components/DesktopDownload.vue'
import FoldBackground from '@/components/FoldBackground.vue'
import TransferDemo from '@/components/TransferDemo.vue'
import UsageGuide from '@/components/UsageGuide.vue'
import { Button } from '@/components/ui/button'
import { useLandingMotion } from '@/composables/useLandingMotion'
import { repository } from '@/lib/releases'

const stage = useTemplateRef<HTMLDivElement>('stage')
const { mode, playing } = useLandingMotion(stage)
</script>

<template>
  <header id="top" class="topbar">
    <a class="skip-link" href="#hero-title">跳至正文</a>
    <div class="site-width masthead">
      <a class="brand" href="#top" aria-label="HakoLink 首页">
        <img :src="logoLight" class="in-light" width="139" height="29" alt="" />
        <img :src="logoDark" class="in-dark" width="139" height="29" alt="" />
      </a>
      <nav class="header-nav" aria-label="首页导航">
        <a href="#usage">使用方式</a>
        <a href="#download">下载</a>
        <a class="text-link" :href="repository"> GitHub <ArrowUpRight aria-hidden="true" /> </a>
      </nav>
      <div class="appearance-tools">
        <AppearanceToggle />
      </div>
    </div>
  </header>

  <main>
    <section class="hero" aria-labelledby="hero-title">
      <FoldBackground :stage="stage" :mode="mode" :playing="playing" />
      <div class="site-width hero-layout">
        <div class="hero-copy">
          <h1 id="hero-title" tabindex="-1">装箱发送，<br /><em>点击可达</em></h1>
          <p class="hero-intro">局域网内文件点对点互传</p>
          <div class="hero-actions">
            <Button as-child class="release-link">
              <a href="#download"><Download aria-hidden="true" />下载桌面版</a>
            </Button>
            <a class="text-link" :href="repository"> GitHub <ArrowUpRight aria-hidden="true" /> </a>
          </div>
        </div>
        <div ref="stage" class="demo-wrap">
          <TransferDemo :mode="mode" :playing="playing" />
        </div>
      </div>
    </section>

    <ul class="site-width highlights" aria-label="可以用 HakoLink 做什么">
      <li>
        <FileBox aria-hidden="true" />
        <div>
          <h2>大文件直接传</h2>
          <p>直接从你的设备快速下载原文件，几十G的大文件无需走一遍服务器</p>
        </div>
      </li>
      <li>
        <Timer aria-hidden="true" />
        <div>
          <h2>限时或限次分享</h2>
          <p>你可以设置有效期，也可以让链接在对方完整下载一次后失效。</p>
        </div>
      </li>
      <li>
        <FolderDown aria-hidden="true" />
        <div>
          <h2>一个链接收齐原图</h2>
          <p>聚会散场前，把接收链接发到群里。大家传来的照片都存进你选的文件夹。</p>
        </div>
      </li>
    </ul>

    <UsageGuide />
    <DesktopDownload />
  </main>

  <footer class="site-width site-footer">
    <a href="#top" aria-label="HakoLink 首页" class="brand">
      <img :src="logoLight" class="in-light" width="139" height="29" alt="" />
      <img :src="logoDark" class="in-dark" width="139" height="29" alt="" />
    </a>
    <a :href="`${repository}/blob/main/LICENSE`">MIT 许可</a>
    <a :href="`${repository}/issues`" class="text-link"
      >反馈问题 <ArrowUpRight aria-hidden="true"
    /></a>
    <a href="#top" class="to-top" aria-label="回到顶部"><ArrowUp aria-hidden="true" /></a>
  </footer>
</template>
