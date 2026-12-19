<script setup lang="ts">
import { ArrowUp, ArrowUpRight, Download, FileBox, FolderDown, Timer } from '@lucide/vue'
import { useTemplateRef } from 'vue'
import logoDark from '../../../../assets/Web/HakoLink-Lockup-Dark.svg'
import logoLight from '../../../../assets/Web/HakoLink-Lockup-Light.svg'
import AppearanceToggle from '@/components/AppearanceToggle.vue'
import DesktopDownload from '@/components/DesktopDownload.vue'
import FoldBackground from '@/components/FoldBackground.vue'
import LanguageMenu from '@/components/LanguageMenu.vue'
import TransferDemo from '@/components/TransferDemo.vue'
import UsageGuide from '@/components/UsageGuide.vue'
import { Button } from '@/components/ui/button'
import { useLandingMotion } from '@/composables/useLandingMotion'
import { home } from '@/i18n/home'
import { useLocale } from '@/i18n/locale'
import { repository } from '@/lib/releases'

const text = home[useLocale()]
const stage = useTemplateRef<HTMLDivElement>('stage')
const { mode, playing } = useLandingMotion(stage)
</script>

<template>
  <header id="top" class="topbar">
    <a class="skip-link" href="#hero-title">{{ text.skip }}</a>
    <div class="site-width masthead">
      <a class="brand" href="#top" :aria-label="text.home">
        <img :src="logoLight" class="in-light" width="139" height="29" alt="" />
        <img :src="logoDark" class="in-dark" width="139" height="29" alt="" />
      </a>
      <nav class="header-nav" :aria-label="text.navigation">
        <a href="#usage">{{ text.guide }}</a>
        <a href="#download">{{ text.download }}</a>
        <a class="text-link" :href="repository"> GitHub <ArrowUpRight aria-hidden="true" /> </a>
      </nav>
      <div class="appearance-tools">
        <LanguageMenu />
        <AppearanceToggle />
      </div>
    </div>
  </header>

  <main>
    <section class="hero" aria-labelledby="hero-title">
      <FoldBackground :stage="stage" :mode="mode" :playing="playing" />
      <div class="site-width hero-layout">
        <div class="hero-copy">
          <h1 id="hero-title" tabindex="-1">
            {{ text.heading }}<br /><em>{{ text.accent }}</em>
          </h1>
          <p class="hero-intro">{{ text.intro }}</p>
          <div class="hero-actions">
            <Button as-child class="release-link">
              <a href="#download"><Download aria-hidden="true" />{{ text.desktop }}</a>
            </Button>
            <a class="text-link" :href="repository"> GitHub <ArrowUpRight aria-hidden="true" /> </a>
          </div>
        </div>
        <div ref="stage" class="demo-wrap">
          <TransferDemo :mode="mode" :playing="playing" />
        </div>
      </div>
    </section>

    <ul class="site-width highlights" :aria-label="text.features">
      <li>
        <FileBox aria-hidden="true" />
        <div>
          <h2>{{ text.large }}</h2>
          <p>{{ text.largeDetail }}</p>
        </div>
      </li>
      <li>
        <Timer aria-hidden="true" />
        <div>
          <h2>{{ text.limits }}</h2>
          <p>{{ text.limitsDetail }}</p>
        </div>
      </li>
      <li>
        <FolderDown aria-hidden="true" />
        <div>
          <h2>{{ text.collect }}</h2>
          <p>{{ text.collectDetail }}</p>
        </div>
      </li>
    </ul>

    <UsageGuide />
    <DesktopDownload />
  </main>

  <footer class="site-width site-footer">
    <a href="#top" :aria-label="text.home" class="brand">
      <img :src="logoLight" class="in-light" width="139" height="29" alt="" />
      <img :src="logoDark" class="in-dark" width="139" height="29" alt="" />
    </a>
    <a :href="`${repository}/blob/main/LICENSE`">{{ text.license }}</a>
    <a :href="`${repository}/issues`" class="text-link"
      >{{ text.issues }} <ArrowUpRight aria-hidden="true"
    /></a>
    <a href="#top" class="to-top" :aria-label="text.top"><ArrowUp aria-hidden="true" /></a>
  </footer>
</template>
